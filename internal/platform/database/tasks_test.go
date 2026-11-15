package database

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
)

func TestWorkerQueueCommitIsAtomicWithBusinessSnapshot(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000006_application_state.sql", "000029_async_worker_tasks.sql", "000040_application_state_revision.sql", "000042_application_state_commits.sql")
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	store.EnableWorkerQueue(true)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, []byte(`{"jobsById":{}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_queue_insert() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test atomic queue rollback'; END $$;
	CREATE TRIGGER reject_queue_insert BEFORE INSERT ON async_worker_tasks FOR EACH ROW EXECUTE FUNCTION reject_queue_insert()`); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"jobsById": map[string]*ai.Job{"job-test": {ID: "job-test", Status: ai.JobQueued, OwnerID: "owner-test"}}})
	if err := store.Save(ctx, 1, body); err == nil {
		t.Fatal("入队失败仍提交了业务任务")
	}
	var queueCount, revision int
	if err := connection.QueryRow(ctx, "SELECT state_revision,(SELECT count(*) FROM async_worker_tasks) FROM application_state").Scan(&revision, &queueCount); err != nil || revision != 1 || queueCount != 0 {
		t.Fatal("失败入队没有回滚兼容快照", revision, queueCount, err)
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_queue_insert ON async_worker_tasks"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, body); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.ClaimWorkerTask(ctx, "worker-test", time.Minute)
	if err != nil || claimed == nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, body); err != nil {
		t.Fatal(err)
	}
	var token, status string
	if err := connection.QueryRow(ctx, "SELECT worker_id,status FROM async_worker_tasks WHERE id='job-test'").Scan(&token, &status); err != nil || token != claimed.WorkerID || status != "running" {
		t.Fatal("普通业务提交重置了 Worker 租约", err)
	}
	if err := store.EnqueueWorkerTask(ctx, "job-test", "ai_job", claimed.Payload, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, "SELECT worker_id,status FROM async_worker_tasks WHERE id='job-test'").Scan(&token, &status); err != nil || token != claimed.WorkerID || status != "running" {
		t.Fatal("重复入队覆盖了已认领任务", err)
	}
}

func TestWorkerQueueLeaseFencesOldCompletionAndRequeue(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000029_async_worker_tasks.sql")
	ctx := context.Background()
	first, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(first.Close)
	second, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(second.Close)
	if err := first.EnqueueWorkerTask(ctx, "job-test", "ai_job", []byte(`{"jobId":"job-test"}`), time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	jobs := make(chan *WorkerTask, 2)
	failures := make(chan error, 2)
	var wait sync.WaitGroup
	for _, store := range []*StateStore{first, second} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			task, err := store.ClaimWorkerTask(ctx, "shared-worker-name", time.Minute)
			jobs <- task
			failures <- err
		}()
	}
	wait.Wait()
	close(jobs)
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	var claimed *WorkerTask
	count := 0
	for task := range jobs {
		if task != nil {
			claimed, count = task, count+1
		}
	}
	if count != 1 {
		t.Fatal("两个连接重复认领同任务")
	}
	if _, err := connection.Exec(ctx, "UPDATE async_worker_tasks SET lease_until=now()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	replacement, err := second.ClaimWorkerTask(ctx, "shared-worker-name", time.Minute)
	if err != nil || replacement == nil || replacement.WorkerID == claimed.WorkerID {
		t.Fatal("同进程名重领时没有独立租约令牌", err)
	}
	if err := first.CompleteWorkerTask(ctx, claimed.ID, claimed.WorkerID, "succeeded", ""); !errors.Is(err, ErrWorkerLeaseLost) {
		t.Fatal("旧租约可以完成新认领", err)
	}
	if err := first.RequeueWorkerTask(ctx, claimed.ID, claimed.WorkerID, 0, "old retry"); !errors.Is(err, ErrWorkerLeaseLost) {
		t.Fatal("旧租约可以重排新认领", err)
	}
	if err := second.CompleteWorkerTask(ctx, replacement.ID, replacement.WorkerID, "succeeded", ""); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerQueueRestoresUnfinishedBusinessJobsWithoutResettingActiveLeases(t *testing.T) {
	url, schema, connection := databaseFixture(t, "000006_application_state.sql", "000029_async_worker_tasks.sql", "000040_application_state_revision.sql", "000042_application_state_commits.sql")
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	store.EnableWorkerQueue(true)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"jobsById": map[string]*ai.Job{"legacy-running": {ID: "legacy-running", Status: ai.JobRunning}}})
	if missing, err := store.MissingWorkerTasks(ctx, body); err != nil || !missing {
		t.Fatal("a legacy running job without a queue was ignored", missing, err)
	}
	if err := store.Save(ctx, 1, body); err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimWorkerTask(ctx, "restore-test", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(err)
	}
	if missing, err := store.MissingWorkerTasks(ctx, body); err != nil || missing {
		t.Fatal("an active queue lease was treated as missing", missing, err)
	}
	if err := store.Save(ctx, 1, body); err != nil {
		t.Fatal(err)
	}
	var token string
	if err := connection.QueryRow(ctx, "SELECT worker_id FROM async_worker_tasks WHERE id='legacy-running'").Scan(&token); err != nil || token != lease.WorkerID {
		t.Fatal("recovery changed an active lease", err)
	}
	if err := store.CompleteWorkerTask(ctx, lease.ID, lease.WorkerID, "failed", "legacy queue finished without the business result"); err != nil {
		t.Fatal(err)
	}
	if missing, err := store.MissingWorkerTasks(ctx, body); err != nil || !missing {
		t.Fatal("an unfinished business job in a terminal legacy queue was ignored", missing, err)
	}
	if err := store.Save(ctx, 1, body); err != nil {
		t.Fatal(err)
	}
	replacement, err := store.ClaimWorkerTask(ctx, "restore-test", time.Minute)
	if err != nil || replacement == nil || replacement.Attempts != 2 || replacement.WorkerID == lease.WorkerID {
		t.Fatal("legacy queue recovery reset the attempt count or reused the previous lease", replacement, err)
	}
}
