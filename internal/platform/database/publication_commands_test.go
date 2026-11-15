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
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openPublicationCommandsFixture(t *testing.T) (*StateStore, *pgx.Conn) {
	t.Helper()
	store, connection, _ := openDirectoryFixture(t)
	if _, err := connection.Exec(context.Background(), `UPDATE admin_users SET role='reviewer' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	return store, connection
}

func publicationCommandRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "works", "publications", "publication_pages", "publication_reviews", "publication_command_receipts", "editor_revisions", "asset_references", "media_access_references", "user_notifications", "user_activity_events", "audit_logs", "generation_jobs", "job_attempts", "async_worker_tasks"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal(err)
		}
		result[table] = body
	}
	return result
}

func TestPublicationCommandCurrentSourceReplayReviewAndWithdrawal(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	adminActor := identity.Actor{AdminID: "admin", Role: "finance", DisplayName: "伪造显示名"}
	input := commandDocument(t, store, "first-work", "当前作者准备发布的星页")
	input.Pages[0].Objects[0].Props["text"] = "作者当前正文 0123456789"
	if _, err := store.SaveDocumentCommand(ctx, author, "first-work", input); err != nil {
		t.Fatal(err)
	}
	current, err := store.LoadDocument(ctx, "owner", "first-work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_publication_unrelated_user() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'publication command wrote unrelated users'; END $$;CREATE TRIGGER reject_publication_unrelated_user BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION reject_publication_unrelated_user()`); err != nil {
		t.Fatal(err)
	}
	options := community.PublicationOptions{RequestKey: "original-publication-request", ExpectedRevision: &current.Revision}
	publication, err := store.PublishWorkCommand(ctx, author, "first-work", options, false)
	if err != nil || publication.Publication == nil || publication.Publication.Pages[0].Objects[0].Props["text"] != "作者当前正文 0123456789" || publication.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("发布没有读取当前SQL原文档和作者字体", err)
	}
	if _, err := store.LoadPublication(ctx, "", "first-work-publication"); err != nil {
		t.Fatal("新待审版本提前关闭旧公开版本", err)
	}
	if _, err := store.LoadPublication(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("待审新快照提前公开")
	}
	before := publicationCommandRows(t, connection)
	replay, err := store.PublishWorkCommand(ctx, author, "first-work", options, false)
	if err != nil || !projectionEqual(replay, publication) || !reflect.DeepEqual(before, publicationCommandRows(t, connection)) {
		t.Fatal("原发布请求重复生成快照、通知或历史", err)
	}
	current.Meta.Title = "提交审核后的新草稿"
	if _, err := store.SaveDocumentCommand(ctx, author, "first-work", *current); err != nil {
		t.Fatal(err)
	}
	approved, err := store.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, true, community.ReviewInput{Note: "审核原冻结版本", RequestKey: "original-approve-request", PublicationID: publication.Publication.ID})
	if err != nil || approved.Review.Status != "approved" || approved.Review.ReviewerName == adminActor.DisplayName {
		t.Fatal("审核未使用当前管理员与冻结原版本", err)
	}
	visible, err := store.LoadPublication(ctx, "", publication.Publication.ID)
	if err != nil || visible.Publication.Title != publication.Publication.Title {
		t.Fatal("批准改写了原快照或使用后续草稿", err)
	}
	if _, err := store.LoadPublication(ctx, "", "first-work-publication"); err == nil {
		t.Fatal("批准新版本后旧公开版本仍可读")
	}
	before = publicationCommandRows(t, connection)
	if _, err := store.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, true, community.ReviewInput{Note: "审核原冻结版本", RequestKey: "original-approve-request", PublicationID: publication.Publication.ID}); err != nil || !reflect.DeepEqual(before, publicationCommandRows(t, connection)) {
		t.Fatal("原批准请求重复审计或通知", err)
	}
	if _, err := store.UnpublishWorkCommand(ctx, author, "first-work", community.PublicationOptions{RequestKey: "original-unpublish-request"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadPublication(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("撤回后原快照仍公开")
	}
	latest, err := store.PublishWorkCommand(ctx, author, "first-work", community.PublicationOptions{RequestKey: "new-after-withdraw-request"}, false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, false, community.ReviewInput{Reason: "迟到审批"})
	requireCommandBusinessError(t, err, 409)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("直接发布补丁丢失旧状态或原回执，无法继续兼容提交", err)
	}
	queried, err := store.LoadPublicationCommand(ctx, author, "first-work", options.RequestKey)
	if err != nil || queried.Publication.ID != publication.Publication.ID {
		t.Fatal("后续发布后无法查询原提交", err)
	}
	if latest.Publication.ID == publication.Publication.ID {
		t.Fatal("显式新请求没有创建新冻结版本")
	}
}

func TestPublicationCommandRollbackEverySideEffect(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner"}
	for _, target := range []struct{ table, operation string }{{"editor_revisions", "INSERT"}, {"publications", "INSERT"}, {"publication_pages", "INSERT"}, {"publication_reviews", "INSERT"}, {"user_notifications", "INSERT"}, {"user_activity_events", "INSERT"}, {"publication_command_receipts", "INSERT"}, {"application_state_commits", "INSERT"}} {
		t.Run(target.table, func(t *testing.T) {
			if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_publication_command() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated publication rollback';END $$;CREATE TRIGGER fail_publication_command BEFORE `+target.operation+` ON `+pgx.Identifier{target.table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_publication_command()`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := connection.Exec(ctx, `DROP TRIGGER fail_publication_command ON `+pgx.Identifier{target.table}.Sanitize()+`;DROP FUNCTION fail_publication_command()`); err != nil {
					t.Error(err)
				}
			})
			before := publicationCommandRows(t, connection)
			_, err := store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "rollback-original-publish"}, false)
			if err == nil || !strings.Contains(err.Error(), "isolated publication rollback") || !reflect.DeepEqual(before, publicationCommandRows(t, connection)) {
				t.Fatal("发布失败留下部分作品、快照、历史、通知、引用或原回执", target.table, err)
			}
		})
	}
	if _, err := store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "rollback-original-publish"}, false); err != nil {
		t.Fatal("明确回滚后原请求不能重新提交", err)
	}
}

func TestPublicationCommandQueuedMachineModerationAndLateWithdrawal(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner"}
	adminActor := identity.Actor{AdminID: "admin"}
	publication, err := store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "machine-original-publish"}, true)
	if err != nil || publication.TaskID == "" || publication.Review.MachineStatus != ai.JobQueued {
		t.Fatal("发布审核任务没有与快照一起提交", err)
	}
	_, err = store.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, true, community.ReviewInput{Note: "任务未完成"})
	requireCommandBusinessError(t, err, 409)
	lease, err := store.ClaimWorkerTask(ctx, "publication-worker", time.Minute)
	if err != nil || lease == nil || lease.ID != publication.TaskID {
		t.Fatal("持久队列没有返回原审核任务", err)
	}
	workerCtx := WithWorkerLease(ctx, lease.ID, lease.WorkerID)
	plan, err := store.StartPublicationModeration(workerCtx, lease.ID)
	if err != nil || plan == nil || plan.Job.Status != ai.JobRunning || plan.Text == "" {
		t.Fatal("未提交开始状态或丢失冻结审核内容", err)
	}
	if _, err := store.UnpublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "withdraw-running-review"}); err != nil {
		t.Fatal(err)
	}
	job, err := store.FinishPublicationModeration(workerCtx, *plan, &ai.ModerationResult{Risk: "low"}, "", false)
	if err != nil || job.Status != ai.JobCanceled {
		t.Fatal("迟到的供应商结果重新执行已撤回发布", err)
	}
	var status, machine string
	if err := connection.QueryRow(ctx, `SELECT status,machine_status FROM publication_reviews WHERE id=$1`, publication.Review.ID).Scan(&status, &machine); err != nil || status != "canceled" || machine != ai.JobCanceled {
		t.Fatal("撤回没有取消旧审核记录和机器状态", err)
	}
	_, err = store.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, true, community.ReviewInput{Note: "迟到批准"})
	requireCommandBusinessError(t, err, 409)
}

func TestPublicationCommandMachineSuccessAllowsOriginalReview(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner"}
	adminActor := identity.Actor{AdminID: "admin"}
	publication, err := store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "machine-success-original"}, true)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimWorkerTask(ctx, "machine-success-worker", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(err)
	}
	workerCtx := WithWorkerLease(ctx, lease.ID, lease.WorkerID)
	plan, err := store.StartPublicationModeration(workerCtx, lease.ID)
	if err != nil {
		t.Fatal(err)
	}
	job, err := store.FinishPublicationModeration(workerCtx, *plan, &ai.ModerationResult{Risk: "low"}, "", false)
	if err != nil || job.Status != ai.JobSucceeded {
		t.Fatal("机器审核成功未提交终态", err)
	}
	if _, err := store.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, true, community.ReviewInput{Note: "冻结快照复核通过"}); err != nil {
		t.Fatal("自动审核成功后无法人工批准", err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM job_attempts WHERE job_id=$1 AND status='succeeded' AND completed_at IS NOT NULL`, job.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("真实任务尝试没有保存开始和终态", count, err)
	}
	if _, err := store.LoadPublication(ctx, "", publication.Publication.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPublicationCommandNonSuperuserScopesAndUnknownCommit(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_publication"}.Sanitize()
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
	author := identity.Actor{UserID: "owner"}
	adminActor := identity.Actor{AdminID: "admin"}
	publication, err := limited.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "rls-original-publication"}, false)
	if err != nil {
		t.Fatal("非超级用户发布失败", err)
	}
	if _, err := limited.ReviewPublicationCommand(ctx, adminActor, publication.Review.ID, true, community.ReviewInput{Note: "实际RLS批准"}); err != nil {
		t.Fatal("非超级用户审核失败", err)
	}
	_, err = limited.LoadPublicationCommand(ctx, identity.Actor{UserID: "foreign"}, "private-work", publication.RequestKey)
	requireCommandBusinessError(t, err, 403)
	fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, false)
	armed.Store(true)
	_, err = fault.UnpublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "lost-original-withdrawal"})
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) || fault.pendingCommit == nil {
		t.Fatal("COMMIT响应丢失没有保留未确认状态", err)
	}
	outcome, err := fault.ResolvePendingCommit(ctx)
	if err != nil || !outcome.Known || !outcome.Committed {
		t.Fatal("原撤回结果无法通过精确回执确认", err)
	}
	if _, _, err := fault.Load(ctx); err != nil {
		t.Fatal(err)
	}
	before := publicationCommandRows(t, connection)
	if _, err := fault.UnpublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "lost-original-withdrawal"}); err != nil || !reflect.DeepEqual(before, publicationCommandRows(t, connection)) {
		t.Fatal("核对后原撤回被重复执行", err)
	}
}

func TestPublicationCommandReceiptProjectionCannotLoseOriginalEvidence(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	if _, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "private-work", community.PublicationOptions{RequestKey: "immutable-original-publication"}, false); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{`DELETE FROM publication_command_receipts`, `UPDATE publication_command_receipts SET input_hash=repeat('0',64)`} {
		if _, err := connection.Exec(ctx, statement); err == nil {
			t.Fatal("原发布回执可删除或改写")
		}
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]json.RawMessage
	if err := json.Unmarshal(payload, &value); err != nil {
		t.Fatal(err)
	}
	delete(value, "publicationCommands")
	changed, _ := json.Marshal(value)
	if err := store.Save(ctx, 1, changed); err == nil {
		t.Fatal("兼容快照能够丢弃原发布请求证据")
	}
}

func TestPublicationCommandMachineFailuresAreBoundedAndCannotBeApproved(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	publication, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "private-work", community.PublicationOptions{RequestKey: "bounded-review-original"}, true)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		lease, err := store.ClaimWorkerTask(ctx, "bounded-review-worker", time.Minute)
		if err != nil || lease == nil {
			t.Fatal("失败任务未能重新认领", err)
		}
		workerCtx := WithWorkerLease(ctx, lease.ID, lease.WorkerID)
		plan, err := store.StartPublicationModeration(workerCtx, lease.ID)
		if err != nil {
			t.Fatal(err)
		}
		job, err := store.FinishPublicationModeration(workerCtx, *plan, nil, "隔离供应商审核故障", false)
		if err != nil {
			t.Fatal(err)
		}
		if attempt < 3 {
			if job.Status != ai.JobQueued {
				t.Fatal("失败未保持有界重试状态")
			}
			if err := store.RequeueWorkerTask(ctx, lease.ID, lease.WorkerID, 0, "isolated retry"); err != nil {
				t.Fatal(err)
			}
		} else if job.Status != ai.JobFailed {
			t.Fatal("超出三次未停止自动重试")
		}
	}
	_, err = store.ReviewPublicationCommand(ctx, identity.Actor{AdminID: "admin"}, publication.Review.ID, true, community.ReviewInput{Note: "失败审核不能批准"})
	requireCommandBusinessError(t, err, 409)
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM job_attempts WHERE job_id=$1 AND status='failed'`, publication.TaskID).Scan(&count); err != nil || count != 3 {
		t.Fatal("尝试失败历史不完整", err)
	}
}

func TestPublicationCommandBlockedMachineResultRejectsOnlyItsFrozenSnapshot(t *testing.T) {
	store, _ := openPublicationCommandsFixture(t)
	ctx := context.Background()
	publication, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "first-work", community.PublicationOptions{RequestKey: "blocked-review-original"}, true)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := store.ClaimWorkerTask(ctx, "blocked-review-worker", time.Minute)
	if err != nil || lease == nil {
		t.Fatal(err)
	}
	workerCtx := WithWorkerLease(ctx, lease.ID, lease.WorkerID)
	plan, err := store.StartPublicationModeration(workerCtx, lease.ID)
	if err != nil {
		t.Fatal(err)
	}
	job, err := store.FinishPublicationModeration(workerCtx, *plan, &ai.ModerationResult{Risk: "blocked", Reason: "隔离审核拦截理由"}, "", false)
	if err != nil || job.Status != ai.JobSucceeded {
		t.Fatal("有效拦截结果未作为完成审核保存", err)
	}
	if _, err := store.LoadPublication(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("被拦截的新快照公开了")
	}
	if _, err := store.LoadPublication(ctx, "", "first-work-publication"); err != nil {
		t.Fatal("拦截新快照错误关闭已审核旧版本", err)
	}
}

func TestPublicationCommandMediaStatusAndGuardianScopeAreCurrent(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	author := identity.Actor{UserID: "owner"}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='reviewer' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	assets := body["assets"].(map[string]storedMediaAsset)
	document := commandDocument(t, store, "private-work", "原媒体快照")
	document.Pages[0].Background = assets["foreign-image"].URL
	encoded, _ := json.Marshal(document)
	if _, err := connection.Exec(ctx, `UPDATE editor_documents SET document=$1::jsonb WHERE work_id='private-work'`, string(encoded)); err != nil {
		t.Fatal(err)
	}
	_, err := store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "foreign-private-publication"}, false)
	requireCommandBusinessError(t, err, 403)
	document.Pages[0].Background = assets["public-image"].URL
	encoded, _ = json.Marshal(document)
	if _, err := connection.Exec(ctx, `UPDATE editor_documents SET document=$1::jsonb WHERE work_id='private-work'`, string(encoded)); err != nil {
		t.Fatal(err)
	}
	publication, err := store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "owned-ready-publication"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE assets SET status='rejected' WHERE id='public-image'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.ReviewPublicationCommand(ctx, identity.Actor{AdminID: "admin"}, publication.Review.ID, true, community.ReviewInput{Note: "素材已被拒绝"})
	requireCommandBusinessError(t, err, 409)
	if _, err := store.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, media.ResourceAsset, "public-image"); err == nil {
		t.Fatal("审核拒绝素材仍可公开读取")
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET minor=true WHERE id='owner'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "minor-without-consent"}, true)
	requireCommandBusinessError(t, err, 403)
	if _, err := connection.Exec(ctx, `INSERT INTO guardian_consents(id,minor_user_id,guardian_name,guardian_phone,relationship,scopes,policy_version,verified_at,expires_at) VALUES('publication-consent','owner','隔离监护授权',$1,'parent','["publish"]'::jsonb,'original-policy',clock_timestamp(),clock_timestamp()+interval '1 day')`, "1"+strings.Repeat("0", 10)); err != nil {
		t.Fatal(err)
	}
	_, err = store.PublishWorkCommand(ctx, author, "private-work", community.PublicationOptions{RequestKey: "minor-without-processing"}, true)
	requireCommandBusinessError(t, err, 403)
}

func TestPublicationCommandMigrationRoundTripPreservesOriginalReceipts(t *testing.T) {
	store, connection := openPublicationCommandsFixture(t)
	ctx := context.Background()
	if _, err := store.PublishWorkCommand(ctx, identity.Actor{UserID: "owner"}, "private-work", community.PublicationOptions{RequestKey: "migration-original-publish"}, false); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile("../../../db/migrations/000068_publication_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(body), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal("可表达回执不能安全降级", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
	if err := syncPublicationCommandProjection(ctx, tx, payload, payload, true); err != nil {
		t.Fatal("回填不能恢复精确原回执", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET payload=payload-'publicationCommands'`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, parts[1]); err == nil {
		t.Fatal("有损降级丢弃原请求证据")
	}
}
