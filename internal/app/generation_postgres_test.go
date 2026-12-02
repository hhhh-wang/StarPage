package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

func TestPostgresJobCreationReservationQueueAndLeasedProcessing(t *testing.T) {
	service, cfg, _ := postgresServiceFixture(t)
	ctx := context.Background()
	var owner string
	for id, user := range service.users {
		if user.Role == "user" && user.OrganizationID == "" && !user.Minor {
			owner = id
			break
		}
	}
	if owner == "" {
		t.Fatal("generation owner fixture missing")
	}
	before := service.accounts[owner].Balance
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, ai.CreateJobInput{Capability: ai.CapText, Prompt: "生成隔离测试文本"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	view, err := replica.BillingOverview(owner)
	if err != nil || view.Account.Balance != before-job.Cost || view.Account.Held < job.Cost {
		t.Fatal("实例没有读取真实预扣账户", err)
	}
	queue := service.stateStore.(*database.StateStore)
	var claimed *database.WorkerTask
	for range 20 {
		claimed, err = queue.ClaimWorkerTask(ctx, "generation-test-worker", time.Minute)
		if err != nil || claimed == nil {
			t.Fatal("已保存任务没有对应外部队列", err)
		}
		if claimed.ID == job.ID {
			break
		}
		if err := queue.CompleteWorkerTask(ctx, claimed.ID, claimed.WorkerID, "canceled", "isolated fixture ignored"); err != nil {
			t.Fatal(err)
		}
	}
	if claimed.ID != job.ID {
		t.Fatal("test task not claimed")
	}
	if _, err := service.ProcessLeasedJob(ctx, job.ID, ""); err == nil {
		t.Fatal("外部 Worker 没有租约也能执行")
	}
	result, err := service.ProcessLeasedJob(ctx, job.ID, claimed.WorkerID)
	if err != nil || result.Status != ai.JobSucceeded {
		t.Fatal("当前认领无法完成真实任务与结算", result, err)
	}
	actual, err := replica.GetJob(owner, job.ID)
	if err != nil || actual.Status != ai.JobSucceeded || actual.Output["text"] == nil {
		t.Fatal("旧实例没有读取真实任务结果", actual, err)
	}
	view, err = replica.BillingOverview(owner)
	if err != nil || view.Account.Held != 0 || view.Account.Balance != before-job.Cost {
		t.Fatal("任务完成没有同事务结算预扣", view, err)
	}
}

func TestPostgresSameWorkerLeaseExecutesAndSettlesOnlyOnce(t *testing.T) {
	service, cfg, _ := postgresServiceFixture(t)
	ctx := context.Background()
	var owner string
	for id, user := range service.users {
		if user.Role == "user" && user.OrganizationID == "" && !user.Minor {
			owner = id
			break
		}
	}
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, ai.CreateJobInput{Capability: ai.CapText, Prompt: "同租约只执行一次"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	queue := service.stateStore.(*database.StateStore)
	claimed, err := queue.ClaimWorkerTask(ctx, "duplicate-test", time.Minute)
	if err != nil || claimed == nil || claimed.ID != job.ID {
		t.Fatal("the new isolated task was not claimed", claimed, err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	type result struct {
		job *ai.Job
		err error
	}
	completed := make(chan result, 1)
	go func() {
		actual, err := service.ProcessLeasedJob(ctx, job.ID, claimed.WorkerID)
		completed <- result{actual, err}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		current, err := queue.LoadJob(ctx, owner, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if current.Status == ai.JobRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first real execution did not reach running")
		}
		time.Sleep(5 * time.Millisecond)
	}
	_, duplicateErr := replica.ProcessLeasedJob(ctx, job.ID, claimed.WorkerID)
	var domainError *apperr.Error
	if !errors.As(duplicateErr, &domainError) || domainError.Status != 409 {
		t.Fatal("a second API instance restarted the same lease", duplicateErr)
	}
	actual := <-completed
	if actual.err != nil || actual.job.Status != ai.JobSucceeded || actual.job.Attempts != 1 {
		t.Fatal("duplicate execution interfered with the original", actual.job, actual.err)
	}
	if _, err := replica.ProcessLeasedJob(ctx, job.ID, claimed.WorkerID); err != nil {
		t.Fatal("a terminal replay was not idempotent", err)
	}
	if _, err := service.ProcessJobNow(job.ID); err == nil {
		t.Fatal("a direct call bypassed external worker lease checks")
	}
	view, err := queue.LoadAccountLedger(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	settlements := 0
	for _, entry := range view.Ledger {
		if entry.RefID == job.ID && entry.Type == billing.LedgerSettle {
			settlements++
		}
	}
	if settlements != 1 || view.Account.Held != 0 {
		t.Fatal("duplicate requests settled the reservation twice", settlements, view.Account)
	}
	service.mu.RLock()
	state, _, _ := service.snapshotLocked()
	service.mu.RUnlock()
	if state.JobExecutions[job.ID].Key == "" || state.JobExecutions[job.ID].Attempt != 1 {
		t.Fatal("the internal execution receipt was not persisted")
	}
}

func TestPostgresGenerationRequestReplayDoesNotReserveTwiceAcrossInstances(t *testing.T) {
	service, cfg, _ := postgresServiceFixture(t)
	ctx := context.Background()
	var owner string
	for id, user := range service.users {
		if user.Role == "user" && user.OrganizationID == "" && !user.Minor {
			owner = id
			break
		}
	}
	input := ai.CreateJobInput{Capability: ai.CapText, Prompt: "同一原请求的测试内容", RequestKey: "request-test-original"}
	before := service.accounts[owner].Balance
	var original *ai.Job
	if err := service.runStateStep(ctx, func() error { var err error; original, err = service.CreateJob(owner, input); return err }); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	for _, instance := range []*Service{service, replica} {
		for range 2 {
			if err := instance.runStateStep(ctx, func() error {
				replayed, err := instance.CreateJob(owner, input)
				if err == nil && replayed.ID != original.ID {
					t.Error("同一请求返回了新任务")
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	view, err := replica.BillingOverview(owner)
	if err != nil || view.Account.Balance != before-original.Cost || view.Account.Held != original.Cost {
		t.Fatal("跨实例重放重复预扣积分", view, err)
	}
	changed := input
	changed.Prompt = "不能沿用同请求的新内容"
	if _, err := replica.CreateJob(owner, changed); err == nil {
		t.Fatal("同请求改变参数仍接受扣费")
	}
}

func TestPostgresWorkerFailureConfirmationRollbackAndReplayReleaseOnce(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	owner := generationOwner(t, service)
	before := service.accounts[owner].Balance
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, ai.CreateJobInput{Capability: ai.CapText, Prompt: "执行失败时释放预扣"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	queue := service.stateStore.(*database.StateStore)
	claimed, err := queue.ClaimWorkerTask(ctx, "abort-test", time.Minute)
	if err != nil || claimed == nil || claimed.ID != job.ID {
		t.Fatal(claimed, err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_point_release() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.type='release' THEN RAISE EXCEPTION 'test release rollback'; END IF; RETURN NEW; END $$;
	CREATE TRIGGER reject_point_release BEFORE INSERT ON point_ledger FOR EACH ROW EXECUTE FUNCTION reject_point_release()`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.FailLeasedJob(ctx, job.ID, claimed.WorkerID); err == nil {
		t.Fatal("a failed release still acknowledged the business failure")
	}
	actual, err := queue.LoadJob(ctx, owner, job.ID)
	view, accountErr := queue.LoadAccountLedger(ctx, owner)
	if err != nil || accountErr != nil || actual.Status != ai.JobQueued || view.Account.Held != job.Cost || view.Account.Balance != before-job.Cost {
		t.Fatal("failure confirmation did not roll back the job and reservation together", actual, view, err, accountErr)
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_point_release ON point_ledger"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		actual, err = service.FailLeasedJob(ctx, job.ID, claimed.WorkerID)
		if err != nil || actual.Status != ai.JobFailed || !actual.DeadLetter {
			t.Fatal(actual, err)
		}
	}
	view, err = queue.LoadAccountLedger(ctx, owner)
	if err != nil || view.Account.Balance != before || view.Account.Held != 0 || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 1 {
		t.Fatal("a failure replay released the reservation twice", view, err)
	}
}

func TestPostgresGenerationRetriesKeepReservationAndFinalFailureReleasesIt(t *testing.T) {
	service, _, _ := postgresServiceFixture(t)
	ctx := context.Background()
	owner := generationOwner(t, service)
	before := service.accounts[owner].Balance
	blockedUpload := filepath.Join(service.cfg.UploadDir, "users", owner, "generated-audio")
	if err := os.MkdirAll(filepath.Dir(blockedUpload), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blockedUpload, []byte("isolated output failure fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, ai.CreateJobInput{Capability: ai.CapTTS, Prompt: "音频输出失败重试验证"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	queue := service.stateStore.(*database.StateStore)
	for attempt := 1; attempt <= maxAutomaticAttempts; attempt++ {
		claimed, err := queue.ClaimWorkerTask(ctx, "retry-test", time.Minute)
		if err != nil || claimed == nil || claimed.ID != job.ID {
			t.Fatal(claimed, err)
		}
		actual, err := service.ProcessLeasedJob(ctx, job.ID, claimed.WorkerID)
		if err != nil || actual.Attempts != attempt {
			t.Fatal(actual, err)
		}
		view, err := queue.LoadAccountLedger(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		if attempt < maxAutomaticAttempts {
			if actual.Status != ai.JobQueued || view.Account.Held != job.Cost || view.Account.Balance != before-job.Cost || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 0 {
				t.Fatal("an automatic retry released or reserved points again", actual, view)
			}
			if err := queue.RequeueWorkerTask(ctx, job.ID, claimed.WorkerID, 0, "isolated output retry"); err != nil {
				t.Fatal(err)
			}
		} else if actual.Status != ai.JobFailed || !actual.DeadLetter || view.Account.Held != 0 || view.Account.Balance != before || countJobLedger(view.Ledger, job.ID, billing.LedgerRelease) != 1 || countJobLedger(view.Ledger, job.ID, billing.LedgerReserve) != 1 {
			t.Fatal("final output failure did not release the original reservation exactly once", actual, view)
		}
	}
}

func generationOwner(t *testing.T, service *Service) string {
	t.Helper()
	for id, user := range service.users {
		if user.Role == "user" && user.OrganizationID == "" && !user.Minor {
			return id
		}
	}
	t.Fatal("generation owner fixture missing")
	return ""
}

func countJobLedger(entries []billing.LedgerEntry, jobID, kind string) int {
	count := 0
	for _, entry := range entries {
		if entry.RefID == jobID && entry.Type == kind {
			count++
		}
	}
	return count
}

func TestPostgresLocalWorkerUsesCommittedQueueAndRecoversAcrossRestart(t *testing.T) {
	service, cfg, _ := postgresServiceFixture(t)
	ctx := context.Background()
	owner := generationOwner(t, service)
	var job *ai.Job
	if err := service.runStateStep(ctx, func() error {
		var err error
		job, err = service.CreateJob(owner, ai.CreateJobInput{Capability: ai.CapText, Prompt: "重启后恢复本地持久任务"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	service.Close()
	cfg.ExternalWorker = false
	restarted, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.Close)
	deadline := time.Now().Add(20 * time.Second)
	for {
		actual, err := restarted.GetJob(owner, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if actual.Status == ai.JobSucceeded {
			if actual.Attempts != 1 || actual.RequestID != job.RequestID {
				t.Fatal("local queue recovery duplicated an execution or lost its trace", actual)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a committed queued job was not recovered by local workers", actual.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
	queue := restarted.stateStore.(*database.StateStore)
	view, err := queue.LoadAccountLedger(ctx, owner)
	if err != nil || view.Account.Held != 0 || countJobLedger(view.Ledger, job.ID, billing.LedgerSettle) != 1 {
		t.Fatal("local recovery did not settle the original reservation", err)
	}
}
