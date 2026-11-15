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
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func moderationCommandRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := publicationCommandRows(t, connection)
	for _, table := range []string{"reports", "content_moderation_command_receipts"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal(err)
		}
		result[table] = body
	}
	return result
}

func moderationPendingMachine(t *testing.T, store *StateStore) (*community.PublicationCommandResult, context.Context, *community.PublicationModerationPlan) {
	t.Helper()
	ctx := context.Background()
	publication, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "first-work", community.PublicationOptions{RequestKey: "moderation-original-machine"}, true)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimWorkerTask(ctx, "moderation-test-worker", time.Minute)
	if err != nil || lease == nil || lease.ID != publication.TaskID {
		t.Fatal("自动审核任务未持久认领", err)
	}
	workerCtx := WithWorkerLease(ctx, lease.ID, lease.WorkerID)
	plan, err := store.StartPublicationModeration(workerCtx, lease.ID)
	if err != nil || plan == nil || plan.Job.Status != ai.JobRunning {
		t.Fatal("自动审核开始状态未提交", err)
	}
	return publication, workerCtx, plan
}

func TestModerationCommandCurrentRowsFrozenRestoreAndOriginalReplay(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "finance", DisplayName: "伪造操作员"}
	publication, workerCtx, plan := moderationPendingMachine(t, store)
	if _, err := connection.Exec(ctx, `UPDATE works SET title='SQL当前作者标题',updated_at=clock_timestamp() WHERE id='first-work';CREATE FUNCTION reject_moderation_unrelated() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'moderation wrote an unrelated document'; END $$;CREATE TRIGGER reject_moderation_unrelated BEFORE UPDATE ON editor_documents FOR EACH ROW EXECUTE FUNCTION reject_moderation_unrelated()`); err != nil {
		t.Fatal(err)
	}
	var documentBefore string
	if err := connection.QueryRow(ctx, `SELECT document::text FROM editor_documents WHERE work_id='first-work'`).Scan(&documentBefore); err != nil {
		t.Fatal(err)
	}
	input := community.ModerationCommand{Operation: "takedown", WorkID: "first-work", PublicationID: "first-work-publication", Reason: "复核后暂时下架", RequestKey: "original-moderation-takedown"}
	result, err := store.ApplyModerationCommand(ctx, actor, input)
	if err != nil || result.Work == nil || result.Work.Title != "SQL当前作者标题" || result.Work.Status != content.StatusDraft {
		t.Fatal("下架未读取当前SQL作品", err)
	}
	before := moderationCommandRows(t, connection)
	replay, err := store.ApplyModerationCommand(ctx, actor, input)
	if err != nil || !projectionEqual(result, replay) || !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("原下架重复写入或改变原结果", err)
	}
	if _, err := store.LoadPublication(ctx, "", "first-work-publication"); err == nil {
		t.Fatal("下架后旧快照仍然公开")
	}
	late, err := store.FinishPublicationModeration(workerCtx, *plan, &ai.ModerationResult{Risk: "low"}, "", false)
	if err != nil || late.Status != ai.JobCanceled {
		t.Fatal("迟到机器结果恢复了下架快照", err)
	}
	_, err = store.ReviewPublicationCommand(ctx, actor, publication.Review.ID, true, community.ReviewInput{Note: "迟到批准"})
	requireCommandBusinessError(t, err, 409)
	restore := community.ModerationCommand{Operation: "restore", WorkID: "first-work", PublicationID: "first-work-publication", Reason: "按原公开版本恢复", RequestKey: "original-moderation-restore"}
	resumed, err := store.ApplyModerationCommand(ctx, actor, restore)
	if err != nil || resumed.Work.Status != content.StatusPublished {
		t.Fatal("原通过审核快照不能恢复", err)
	}
	visible, err := store.LoadPublication(ctx, "", "first-work-publication")
	if err != nil || visible.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("恢复没有保留原作者字体和正文", err)
	}
	var documentAfter string
	if err := connection.QueryRow(ctx, `SELECT document::text FROM editor_documents WHERE work_id='first-work'`).Scan(&documentAfter); err != nil || documentAfter != documentBefore {
		t.Fatal("处置改写了作者草稿", err)
	}
	input.RequestKey = "later-moderation-takedown"
	if _, err := store.ApplyModerationCommand(ctx, actor, input); err != nil {
		t.Fatal(err)
	}
	before = moderationCommandRows(t, connection)
	original, err := store.ApplyModerationCommand(ctx, actor, restore)
	if err != nil || !projectionEqual(original, resumed) || !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("后续下架后原恢复被再次执行", err)
	}
	changed := restore
	changed.Reason = "不同操作原因"
	_, err = store.ApplyModerationCommand(ctx, actor, changed)
	requireCommandBusinessError(t, err, 409)
	changed = restore
	changed.Operation = "takedown"
	_, err = store.ApplyModerationCommand(ctx, actor, changed)
	requireCommandBusinessError(t, err, 409)
	read, err := store.LoadModerationCommand(ctx, actor, restore.RequestKey)
	if err != nil || !projectionEqual(read, resumed) {
		t.Fatal("原结果只读查询不准确", err)
	}
	encoded, _ := json.Marshal(read)
	for _, hidden := range []string{"digest", "input_hash", "subjectIds", "actorId", "伪造操作员"} {
		if strings.Contains(string(encoded), hidden) {
			t.Fatal("原结果返回私有摘要或伪造身份字段", hidden)
		}
	}
}

func TestModerationCommandBatchReportsRetainsEachDecisionAndCancelsRunningAttempt(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	publication, workerCtx, plan := moderationPendingMachine(t, store)
	if _, err := connection.Exec(ctx, `INSERT INTO reports(id,reporter_id,reporter_name,publication_id,publication_title,work_ref,reason,detail,evidence,status,created_at,updated_at) SELECT 'second-report',reporter_id,reporter_name,publication_id,publication_title,work_ref,reason,detail,evidence,status,created_at,updated_at FROM reports WHERE id='report'`); err != nil {
		t.Fatal(err)
	}
	input := community.ModerationCommand{Operation: "batch_report", IDs: []string{"report", "missing", "second-report", "report"}, Action: "take_down", Reason: "核实后下架关联作品", RequestKey: "original-report-batch"}
	result, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input)
	if err != nil || result.Batch == nil || result.Batch.Requested != 3 || result.Batch.Succeeded != 2 || result.Batch.Failed != 1 || !reflect.DeepEqual(result.TargetIDs, []string{"report", "missing", "second-report"}) {
		t.Fatal("逐项业务失败和原目标顺序未保留", err)
	}
	var reports, pending, audits int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM reports WHERE status='resolved'`).Scan(&reports); err != nil || reports != 2 {
		t.Fatal("批量成功项未全部提交", err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM publications WHERE work_id='first-work' AND status IN ('pending','published')`).Scan(&pending); err != nil || pending != 0 {
		t.Fatal("举报下架留下公开或待审版本", err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE action IN ('admin.work.report_takedown','admin.report.resolve','admin.report.batch')`).Scan(&audits); err != nil || audits != 5 {
		t.Fatal("同作品多举报丢失决定或批量审计", err)
	}
	var attemptStatus string
	var completed *time.Time
	if err := connection.QueryRow(ctx, `SELECT status,completed_at FROM job_attempts WHERE job_id=$1`, publication.TaskID).Scan(&attemptStatus, &completed); err != nil || attemptStatus != "canceled" || completed == nil {
		t.Fatal("下架没有终止实际运行尝试", err)
	}
	before := moderationCommandRows(t, connection)
	if _, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input); err != nil || !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("原批量处置重复通知或审计", err)
	}
	late, err := store.FinishPublicationModeration(workerCtx, *plan, &ai.ModerationResult{Risk: "low"}, "", false)
	if err != nil || late.Status != ai.JobCanceled {
		t.Fatal("举报后迟到审核结果重新公开", err)
	}
}

func TestModerationCommandDatabaseFailureRollsBackAllBatchSideEffects(t *testing.T) {
	for _, table := range []string{"works", "publications", "publication_reviews", "generation_jobs", "job_attempts", "reports", "user_notifications", "audit_logs", "content_moderation_command_receipts", "application_state", "application_state_commits"} {
		t.Run(table, func(t *testing.T) {
			store, connection := openPublicationCommandsFixture(t)
			moderationPendingMachine(t, store)
			ctx := context.Background()
			before := moderationCommandRows(t, connection)
			if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_moderation_step() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated moderation failure'; END $$;CREATE TRIGGER reject_moderation_step BEFORE INSERT OR UPDATE ON `+pgx.Identifier{table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION reject_moderation_step()`); err != nil {
				t.Fatal(err)
			}
			input := community.ModerationCommand{Operation: "batch_report", IDs: []string{"missing", "report"}, Action: "take_down", Reason: "失败不能部分下架", RequestKey: "failed-original-batch"}
			if _, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input); err == nil {
				t.Fatal("数据库错误被伪装成逐项业务失败")
			}
			if !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
				t.Fatal("失败留下了状态、通知、任务、审计或回执")
			}
		})
	}
}

func TestModerationCommandRestoreRechecksAuthorGuardianAndConditionalVersion(t *testing.T) {
	for _, kind := range []string{"author-disabled", "minor-no-consent", "expired-consent", "revoked-consent", "wrong-snapshot", "stale-work"} {
		t.Run(kind, func(t *testing.T) {
			store, connection := openPublicationCommandsFixture(t)
			ctx := context.Background()
			actor := identity.Actor{AdminID: "admin"}
			if _, err := store.ApplyModerationCommand(ctx, actor, community.ModerationCommand{Operation: "takedown", WorkID: "first-work", Reason: "先暂停公开", RequestKey: "prepare-original-restore"}); err != nil {
				t.Fatal(err)
			}
			input := community.ModerationCommand{Operation: "restore", WorkID: "first-work", Reason: "当前权限复核", RequestKey: "current-rights-restore"}
			status := 403
			switch kind {
			case "author-disabled":
				if _, err := connection.Exec(ctx, `UPDATE users SET status='disabled' WHERE id='owner'`); err != nil {
					t.Fatal(err)
				}
			case "minor-no-consent", "expired-consent", "revoked-consent":
				if _, err := connection.Exec(ctx, `UPDATE users SET minor=true WHERE id='owner'`); err != nil {
					t.Fatal(err)
				}
				if kind != "minor-no-consent" {
					consentStatus, expiry := "active", time.Now().Add(-time.Hour)
					if kind == "revoked-consent" {
						consentStatus, expiry = "revoked", time.Now().Add(time.Hour)
					}
					if _, err := connection.Exec(ctx, `INSERT INTO guardian_consents(id,minor_user_id,guardian_name,guardian_phone,relationship,scopes,policy_version,status,verified_at,expires_at) VALUES('restore-consent','owner','隔离授权',$1,'parent','["publish"]'::jsonb,'policy',$2,clock_timestamp(),$3)`, "1"+strings.Repeat("0", 10), consentStatus, expiry); err != nil {
						t.Fatal(err)
					}
				}
			case "wrong-snapshot":
				input.PublicationID, status = "private-publication", 409
			case "stale-work":
				old := time.Unix(1, 0)
				input.ExpectedUpdatedAt, status = &old, 409
			}
			before := moderationCommandRows(t, connection)
			_, err := store.ApplyModerationCommand(ctx, actor, input)
			requireCommandBusinessError(t, err, status)
			if !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
				t.Fatal("当前授权失败仍恢复公开或写入回执")
			}
		})
	}
}

func TestModerationCommandMaximumReportBatchAndOriginalTerminalFailures(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	ids := []string{}
	for index := 0; index < 100; index++ {
		id := "maximum-report-" + strings.Repeat("x", index/10) + string(rune('a'+index%10))
		ids = append(ids, id)
		if _, err := connection.Exec(ctx, `INSERT INTO reports(id,reporter_id,publication_id,work_ref,reason,detail,status,created_at,updated_at) SELECT $1,reporter_id,publication_id,work_ref,reason,detail,'pending',created_at,updated_at FROM reports WHERE id='report'`, id); err != nil {
			t.Fatal(err)
		}
	}
	input := community.ModerationCommand{Operation: "batch_report", IDs: ids, Action: "resolve", Reason: "逐条完整核验", RequestKey: "maximum-original-batch"}
	result, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input)
	if err != nil || result.Batch == nil || result.Batch.Succeeded != 100 || result.Batch.Failed != 0 {
		t.Fatal("最大合法批量没有完整提交", err)
	}
	input.RequestKey = "maximum-terminal-batch"
	terminal, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input)
	if err != nil || terminal.Batch.Succeeded != 0 || terminal.Batch.Failed != 100 {
		t.Fatal("终态业务失败未保留逐项结果", err)
	}
	before := moderationCommandRows(t, connection)
	if _, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input); err != nil || !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("全失败原批量请求重新审计", err)
	}
}

func TestModerationCommandNonSuperuserCurrentPermissionAndPrivateReceipts(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_moderation"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(ctx, `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error(err)
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public;SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	limited := &StateStore{pool: pool}
	actor := identity.Actor{AdminID: "admin", Role: "finance"}
	input := community.ModerationCommand{Operation: "takedown", WorkID: "first-work", Reason: "真实RLS内容处置", RequestKey: "rls-original-moderation"}
	result, err := limited.ApplyModerationCommand(ctx, actor, input)
	if err != nil {
		t.Fatal("非超级用户下架失败", err)
	}
	read, err := limited.LoadModerationCommand(ctx, actor, input.RequestKey)
	if err != nil || !projectionEqual(result, read) {
		t.Fatal("真实RLS无法查询本人原结果", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM content_moderation_command_receipts`).Scan(&count); err != nil || count != 0 {
		t.Fatal("无管理员上下文可读原结果", err)
	}
	_, err = limited.LoadModerationCommand(ctx, identity.Actor{UserID: "owner"}, input.RequestKey)
	requireCommandBusinessError(t, err, 403)
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='finance' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	_, err = limited.LoadModerationCommand(ctx, actor, input.RequestKey)
	requireCommandBusinessError(t, err, 403)
	_, err = limited.ApplyModerationCommand(ctx, actor, input)
	requireCommandBusinessError(t, err, 403)
}

func TestModerationCommandLostCommitReplyRecoversExactOriginalBatch(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, false)
	input := community.ModerationCommand{Operation: "batch_takedown", IDs: []string{"first-work", "missing"}, Reason: "原批量下架", RequestKey: "lost-original-moderation-batch"}
	armed.Store(true)
	_, err := fault.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input)
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) {
		t.Fatal("提交回复丢失未保留未知状态", err)
	}
	if _, err := store.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, community.ModerationCommand{Operation: "restore", WorkID: "first-work", Reason: "后续已恢复公开", RequestKey: "later-moderation-restored"}); err != nil {
		t.Fatal(err)
	}
	outcome, err := fault.ResolvePendingCommit(ctx)
	if err != nil || !outcome.Known || !outcome.Committed {
		t.Fatal("新操作后原提交证据无法确认", err)
	}
	if _, _, err := fault.Load(ctx); err != nil {
		t.Fatal(err)
	}
	before := moderationCommandRows(t, connection)
	replay, err := fault.ApplyModerationCommand(ctx, identity.Actor{AdminID: "admin"}, input)
	if err != nil || replay.Batch.Succeeded != 1 || replay.Batch.Failed != 1 || !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("COMMIT故障恢复重放了旧批量处置", err)
	}
}

func TestModerationCommandProjectionImmutabilityAndMigrationRoundTrip(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin"}
	input := community.ModerationCommand{Operation: "takedown", WorkID: "first-work", Reason: "回填原处置", RequestKey: "migration-original-moderation"}
	if _, err := store.ApplyModerationCommand(ctx, actor, input); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000069_content_moderation_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal("保留原结果时不能安全降级", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		t.Fatal(err)
	}
	if err := syncModerationCommandProjection(ctx, tx, payload, payload, true); err != nil {
		t.Fatal("升级回填不能恢复精确原结果", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	before := moderationCommandRows(t, connection)
	var changed map[string]json.RawMessage
	if err := json.Unmarshal(payload, &changed); err != nil {
		t.Fatal(err)
	}
	delete(changed, "moderationCommands")
	encoded, _ := json.Marshal(changed)
	if err := store.Save(ctx, 1, encoded); err == nil || !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("普通兼容提交丢弃原回执", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE content_moderation_command_receipts SET result='{}'::jsonb`); err == nil {
		t.Fatal("原内容处置回执可被改写")
	}
	if _, err := connection.Exec(ctx, `DELETE FROM content_moderation_command_receipts`); err == nil {
		t.Fatal("没有合法资源清理上下文却删除原回执")
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET payload=payload-'moderationCommands',moderation_command_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	version, damaged, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, version, damaged); err == nil || !strings.Contains(err.Error(), "initial moderation commands would discard original SQL evidence") {
		t.Fatal("启动回填没有拒绝SQL中额外的原请求证据", err)
	}
	if _, err := connection.Exec(ctx, parts[1]); err == nil {
		t.Fatal("有损降级丢失原内容处置证据")
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM content_moderation_command_receipts`).Scan(&count); err != nil || count != 1 {
		t.Fatal("回填或降级失败删除原回执", err)
	}
}

func TestModerationCommandRestoreRejectsUnrelatedSuccessfulMachineTask(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin"}
	publication, workerCtx, plan := moderationPendingMachine(t, store)
	if _, err := store.FinishPublicationModeration(workerCtx, *plan, &ai.ModerationResult{Risk: "low"}, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReviewPublicationCommand(ctx, actor, publication.Review.ID, true, community.ReviewInput{Note: "原任务通过"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyModerationCommand(ctx, actor, community.ModerationCommand{Operation: "takedown", WorkID: "first-work", Reason: "暂停后复核", RequestKey: "machine-restore-prepare"}); err != nil {
		t.Fatal(err)
	}
	other, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "private-work", community.PublicationOptions{RequestKey: "other-machine-original"}, true)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimWorkerTask(ctx, "other-review-worker", time.Minute)
	if err != nil || lease == nil || lease.ID != other.TaskID {
		t.Fatal(err)
	}
	otherCtx := WithWorkerLease(ctx, lease.ID, lease.WorkerID)
	otherPlan, err := store.StartPublicationModeration(otherCtx, other.TaskID)
	if err != nil || otherPlan == nil {
		t.Fatal(err)
	}
	if _, err := store.FinishPublicationModeration(otherCtx, *otherPlan, &ai.ModerationResult{Risk: "low"}, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE publication_reviews SET machine_task_id=$1 WHERE id=$2`, other.TaskID, publication.Review.ID); err != nil {
		t.Fatal(err)
	}
	before := moderationCommandRows(t, connection)
	_, err = store.ApplyModerationCommand(ctx, actor, community.ModerationCommand{Operation: "restore", WorkID: "first-work", Reason: "不可借用其他成功审核", RequestKey: "foreign-machine-restore"})
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, moderationCommandRows(t, connection)) {
		t.Fatal("错配原任务仍恢复旧快照")
	}
	if _, err := connection.Exec(ctx, `UPDATE publication_reviews SET machine_task_id=$1 WHERE id=$2`, publication.TaskID, other.Review.ID); err != nil {
		t.Fatal(err)
	}
	_, err = store.ReviewPublicationCommand(ctx, actor, other.Review.ID, true, community.ReviewInput{Note: "不可借用其他成功审核"})
	requireCommandBusinessError(t, err, 409)
}
