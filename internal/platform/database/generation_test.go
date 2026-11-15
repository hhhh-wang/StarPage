package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/jackc/pgx/v5"
)

func generationBody(t *testing.T, base contentProjection, account billing.Account, ledger []*billing.LedgerEntry, job *ai.Job) []byte {
	t.Helper()
	var state map[string]any
	if err := json.Unmarshal(encodeContent(t, base), &state); err != nil {
		t.Fatal(err)
	}
	state["accounts"] = map[string]billing.Account{account.UserID: account}
	state["ledger"] = ledger
	state["providers"] = map[string]*ai.Provider{"provider-test": {ID: "provider-test", Name: "隔离文本网关", Kind: "text", BaseURL: "gateway://text", Status: "healthy", Priority: 1, Capacity: 10, LastCheckedAt: base.Users["owner"].CreatedAt}}
	state["models"] = map[string]*ai.ModelInfo{"model-test": {ID: "model-test", ProviderID: "provider-test", Name: "隔离文本模型", Capabilities: []string{ai.CapText}, Enabled: true, Weight: 100}}
	jobs := map[string]*ai.Job{}
	if job != nil {
		jobs[job.ID] = job
	}
	state["jobsById"] = jobs
	body, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestGenerationAccountLedgerAndQueueRollbackTogether(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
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
	base := contentProjectionFixture()
	now := base.Users["owner"].CreatedAt
	account := billing.Account{UserID: "owner", Balance: 100, LifetimeEarned: 100, UpdatedAt: now}
	ledger := []*billing.LedgerEntry{{ID: "grant-test", UserID: "owner", Type: billing.LedgerGrant, Amount: 100, BalanceAfter: 100, Scene: "测试积分", CreatedAt: now}}
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_generation_job() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test generation rollback'; END $$;
	CREATE TRIGGER reject_generation_job BEFORE INSERT ON generation_jobs FOR EACH ROW EXECUTE FUNCTION reject_generation_job()`); err != nil {
		t.Fatal(err)
	}
	account.Balance, account.Held, account.UpdatedAt = 97, 3, now.Add(time.Second)
	ledger = append(ledger, &billing.LedgerEntry{ID: "reserve-test", UserID: "owner", Type: billing.LedgerReserve, Amount: -3, BalanceAfter: 97, HeldAfter: 3, Scene: "text", RefID: "job-test", CreatedAt: account.UpdatedAt})
	job := &ai.Job{ID: "job-test", OwnerID: "owner", WorkID: "work", Capability: ai.CapText, Provider: "provider-test", Model: "model-test", Status: ai.JobQueued, Input: map[string]any{"prompt": "隔离测试文本", "provider": "provider-test", "model": "model-test"}, Cost: 3, OriginalCost: 3, Discount: 100, QueueName: "text", CreatedAt: account.UpdatedAt}
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger, job)); err == nil {
		t.Fatal("生成任务写入失败仍接受预扣")
	}
	view, err := store.LoadAccountLedger(ctx, "owner")
	if err != nil || view.Account.Balance != 100 || view.Account.Held != 0 || len(view.Ledger) != 1 {
		t.Fatal("生成失败没有回滚积分和追加账本", view, err)
	}
	var queueCount int
	if err := connection.QueryRow(ctx, "SELECT count(*) FROM async_worker_tasks").Scan(&queueCount); err != nil || queueCount != 0 {
		t.Fatal("生成事务失败留下了独立队列项", queueCount, err)
	}
	if _, err := connection.Exec(ctx, "DROP TRIGGER reject_generation_job ON generation_jobs"); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger, job)); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.LoadJob(ctx, "owner", "job-test")
	if err != nil || !reflect.DeepEqual(*job, *loaded) {
		t.Fatal("SQL 生成任务丢失了参数、成本或原模型", loaded, err)
	}
	view, err = store.LoadAccountLedger(ctx, "owner")
	if err != nil || view.Account.Balance != 97 || view.Account.Held != 3 || len(view.Ledger) != 2 || view.Ledger[0].RefID != job.ID {
		t.Fatal("任务及预扣没有一起提交", view, err)
	}
	lease, err := store.ClaimWorkerTask(ctx, "worker-test", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(err)
	}
	started := now.Add(1500 * time.Millisecond)
	job.Status, job.Progress, job.Attempts, job.StartedAt = ai.JobRunning, 12, 1, &started
	if err := store.Save(WithWorkerLease(ctx, job.ID, lease.WorkerID), 1, generationBody(t, base, account, ledger, job)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, "UPDATE async_worker_tasks SET lease_until=now()-interval '1 second'"); err != nil {
		t.Fatal(err)
	}
	job.Status, job.Progress, job.Attempts = ai.JobSucceeded, 100, 1
	completed := now.Add(2 * time.Second)
	job.CompletedAt = &completed
	account.Held, account.LifetimeSpent, account.UpdatedAt = 0, 3, completed
	ledger = append(ledger, &billing.LedgerEntry{ID: "settle-test", UserID: "owner", Type: billing.LedgerSettle, BalanceAfter: 97, Scene: "text", RefID: job.ID, CreatedAt: completed})
	if err := store.Save(WithWorkerLease(ctx, job.ID, lease.WorkerID), 1, generationBody(t, base, account, ledger, job)); !errors.Is(err, ErrWorkerLeaseLost) {
		t.Fatal("过期 Worker 可以提交任务结果和积分结算", err)
	}
	view, err = store.LoadAccountLedger(ctx, "owner")
	if err != nil || view.Account.Held != 3 || len(view.Ledger) != 2 {
		t.Fatal("失效租约结算没有回滚", err)
	}
	replacement, err := store.ClaimWorkerTask(ctx, "worker-test", time.Minute)
	if err != nil || replacement == nil {
		t.Fatal(err)
	}
	if err := store.Save(WithWorkerLease(ctx, job.ID, replacement.WorkerID), 1, generationBody(t, base, account, ledger, job)); err != nil {
		t.Fatal(err)
	}
	view, err = store.LoadAccountLedger(ctx, "owner")
	if err != nil || view.Account.Held != 0 || view.Account.LifetimeSpent != 3 || len(view.Ledger) != 3 {
		t.Fatal("有效新租约没有保存结算结果", err)
	}
	ledger[0].Amount = 99
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger, job)); err == nil {
		t.Fatal("原积分账本被后续快照改写")
	}
	ledger[0].Amount = 100
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger[1:], job)); err == nil {
		t.Fatal("原积分账本被后续快照删除")
	}
}

func TestGenerationInitialBackfillAndRLSProtectBillingHistory(t *testing.T) {
	url, schema, connection := databaseFixture(t, editorMigrations...)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base := contentProjectionFixture()
	now := base.Users["owner"].CreatedAt
	account := billing.Account{UserID: "owner", Balance: 100, LifetimeEarned: 100, UpdatedAt: now}
	ledger := []*billing.LedgerEntry{{ID: "grant-test", UserID: "owner", Type: billing.LedgerGrant, Amount: 100, BalanceAfter: 100, Scene: "test", Note: "真实SQL原记录", CreatedAt: now}}
	job := &ai.Job{ID: "job-test", OwnerID: "owner", WorkID: "work", Capability: ai.CapText, Provider: "provider-test", Model: "model-test", Status: ai.JobQueued, Input: map[string]any{}, Discount: 100, QueueName: "text", CreatedAt: now}
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger, job)); err != nil {
		t.Fatal(err)
	}
	ledger[0].Note = "快照中的不同记录"
	if _, err := connection.Exec(ctx, "UPDATE application_state SET payload=$1::jsonb,generation_projection_version=0", string(generationBody(t, base, account, ledger, job))); err != nil {
		t.Fatal(err)
	}
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, payload); err == nil {
		t.Fatal("首次回填覆盖了真实 SQL 账本")
	}
	var note string
	if err := connection.QueryRow(ctx, "SELECT note FROM point_ledger").Scan(&note); err != nil || note != "真实SQL原记录" {
		t.Fatal("冲突回填仍改写了原积分历史", err)
	}
	role := pgx.Identifier{schema + "_billing"}.Sanitize()
	if _, err := connection.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+role+"; GRANT SELECT ON ALL TABLES IN SCHEMA "+pgx.Identifier{schema}.Sanitize()+" TO "+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), "DROP OWNED BY "+role+"; DROP ROLE "+role); err != nil {
			t.Error("billing reader role cleanup failed")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"", "foreign-owner", "owner"} {
		if err := setOwnerContext(ctx, tx, owner, ""); err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"point_accounts", "point_ledger", "generation_jobs"} {
			var count int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || owner == "owner" && count != 1 || owner != "owner" && count != 0 {
				t.Fatal("账务或任务绕过了作者 RLS", table, owner, count, err)
			}
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000045_generation_billing_repository.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err = connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, strings.Split(string(body), "-- +goose Down")[1]); err == nil {
		t.Fatal("降级丢失了原任务关联和模型信息")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestGenerationInitialMetadataConflictPreservesSavedSQL(t *testing.T) {
	for _, testCase := range []struct {
		name, mutation, query string
	}{
		{"provider-config", `UPDATE ai_providers SET config=jsonb_set(config,'{keyConfigured}','true')`, `SELECT config->>'keyConfigured' FROM ai_providers WHERE id='provider-test'`},
		{"discount", `UPDATE generation_jobs SET discount_percent=75`, `SELECT discount_percent::text FROM generation_jobs WHERE id='job-test'`},
		{"dead-letter", `UPDATE generation_jobs SET dead_letter=true`, `SELECT dead_letter::text FROM generation_jobs WHERE id='job-test'`},
		{"execution", `UPDATE generation_jobs SET execution_key=repeat('a',64),execution_attempt=1`, `SELECT execution_key FROM generation_jobs WHERE id='job-test'`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			url, schema, connection := databaseFixture(t, editorMigrations...)
			ctx := context.Background()
			store, err := OpenStateStore(ctx, url, schema)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(store.Close)
			if _, _, err := store.Load(ctx); err != nil {
				t.Fatal(err)
			}
			base := contentProjectionFixture()
			now := base.Users["owner"].CreatedAt
			account := billing.Account{UserID: "owner", Balance: 100, UpdatedAt: now}
			job := &ai.Job{ID: "job-test", OwnerID: "owner", Capability: ai.CapText, Provider: "provider-test", Model: "model-test", Status: ai.JobQueued, Input: map[string]any{}, Discount: 100, QueueName: "text", CreatedAt: now}
			if err := store.Save(ctx, 1, generationBody(t, base, account, nil, job)); err != nil {
				t.Fatal(err)
			}
			if _, err := connection.Exec(ctx, testCase.mutation+"; UPDATE application_state SET generation_projection_version=0"); err != nil {
				t.Fatal(err)
			}
			var before, after string
			if err := connection.QueryRow(ctx, testCase.query).Scan(&before); err != nil {
				t.Fatal(err)
			}
			version, body, err := store.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.InitializeEditorProjection(ctx, version, body); err == nil {
				t.Fatal("initial projection overwrote conflicting provider or job metadata")
			}
			if err := connection.QueryRow(ctx, testCase.query).Scan(&after); err != nil || after != before {
				t.Fatal("failed metadata backfill changed SQL", before, after, err)
			}
		})
	}
}

func TestGenerationSQLLedgerRejectsRewriteDeleteAndSecondTerminalEntry(t *testing.T) {
	url, schema, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base := contentProjectionFixture()
	now := base.Users["owner"].CreatedAt
	account := billing.Account{UserID: "owner", Balance: 97, LifetimeEarned: 100, LifetimeSpent: 3, UpdatedAt: now}
	ledger := []*billing.LedgerEntry{{ID: "reserve-test", UserID: "owner", Type: billing.LedgerReserve, Amount: -3, BalanceAfter: 97, HeldAfter: 3, RefID: "job-test", Scene: "text", CreatedAt: now}, {ID: "settle-test", UserID: "owner", Type: billing.LedgerSettle, BalanceAfter: 97, RefID: "job-test", Scene: "text", CreatedAt: now}}
	if err := store.Save(ctx, 1, generationBody(t, base, account, ledger, nil)); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"UPDATE point_ledger SET amount=amount+1 WHERE id='reserve-test'",
		"DELETE FROM point_ledger WHERE id='reserve-test'",
		"UPDATE point_ledger SET ledger_order=ledger_order+10 WHERE id='reserve-test'",
		"INSERT INTO point_ledger(id,user_id,type,amount,balance_after,held_after,scene,ref_id) VALUES('release-test','owner','release',3,100,0,'cancel','job-test')",
	} {
		if _, err := connection.Exec(ctx, query); err == nil {
			t.Fatal("SQL accepted an immutable ledger rewrite or second terminal entry", query)
		}
	}
	view, err := store.LoadAccountLedger(ctx, "owner")
	if err != nil || len(view.Ledger) != 2 || view.Ledger[0].ID != "settle-test" || view.Ledger[1].Amount != -3 {
		t.Fatal("failed ledger writes changed the original history", view, err)
	}
}

func TestGenerationJobPageFiltersTraceAndClampsAfterHistoryDeletion(t *testing.T) {
	url, schema, _ := identityDatabaseFixture(t)
	ctx := context.Background()
	store, err := OpenStateStore(ctx, url, schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	base := contentProjectionFixture()
	now := base.Users["owner"].CreatedAt
	foreign := *base.Users["owner"]
	foreign.ID, foreign.Phone = "foreign-owner", "10000000001"
	foreign.InviteCode, foreign.Email = "", ""
	base.Users[foreign.ID] = &foreign
	account := billing.Account{UserID: "owner", Balance: 100, UpdatedAt: now}
	var body map[string]any
	if err := json.Unmarshal(generationBody(t, base, account, nil, nil), &body); err != nil {
		t.Fatal(err)
	}
	jobs := map[string]*ai.Job{}
	for _, id := range []string{"page-job-a", "page-job-b", "page-job-c"} {
		jobs[id] = &ai.Job{ID: id, OwnerID: "owner", RequestID: "page-query-trace", Capability: ai.CapText, Provider: "provider-test", Model: "model-test", Status: ai.JobQueued, Input: map[string]any{"parameters": map[string]any{"tool": "chat"}}, Discount: 100, QueueName: "text", CreatedAt: now}
	}
	body["jobsById"] = jobs
	encode := func() []byte {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		return encoded
	}
	if err := store.Save(ctx, 1, encode()); err != nil {
		t.Fatal(err)
	}
	query := ai.JobQuery{RequestID: "page-query-trace", Tool: "chat", Capability: ai.CapText, Status: "all", Page: 99, PageSize: 2}
	page, err := store.LoadJobPage(ctx, "owner", query)
	if err != nil || page.Total != 3 || page.Page != 2 || len(page.Items) != 1 || page.Items[0].ID != "page-job-a" {
		t.Fatal("SQL pagination lost filtering, ordering, or last-page recovery", page, err)
	}
	delete(jobs, "page-job-a")
	if err := store.Save(ctx, 1, encode()); err != nil {
		t.Fatal(err)
	}
	page, err = store.LoadJobPage(ctx, "owner", query)
	if err != nil || page.Total != 2 || page.Page != 1 || len(page.Items) != 2 || page.Items[0].ID != "page-job-c" {
		t.Fatal("deleted task history still affected the returned page", page, err)
	}
	page, err = store.LoadJobPage(ctx, "foreign-owner", query)
	if err != nil || page.Total != 0 || len(page.Items) != 0 {
		t.Fatal("job trace query crossed its owner scope", page, err)
	}
}
