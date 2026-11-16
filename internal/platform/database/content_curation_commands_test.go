package database

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func openContentCurationFixture(t *testing.T) (*StateStore, *pgx.Conn, identity.Actor) {
	store, connection, actor, _ := openContentCurationFixtureWithLogin(t)
	return store, connection, actor
}

func openContentCurationFixtureWithLogin(t *testing.T) (*StateStore, *pgx.Conn, identity.Actor, func(time.Duration) identity.Actor) {
	t.Helper()
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	secret, _, _ := enrollAdminMFAFixture(t, store, password, runtime)
	login := func(shift time.Duration) identity.Actor {
		session := adminMFALogin(t, store, password, adminMFACode(t, secret, shift), idgen.New("curation_login"), runtime)
		return identity.Actor{AdminID: "admin", TokenID: session.Access.JTI, Role: "auditor"}
	}
	return store, connection, login(0), login
}

func createCurationSeries(t *testing.T, store *StateStore, actor identity.Actor, title string) *content.Series {
	t.Helper()
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_series", RequestKey: idgen.New("curation_series"), SeriesInput: &content.SeriesInput{Title: title}})
	result, err := store.ApplyContentCommand(context.Background(), actor, input, runtime)
	if err != nil || result.Series == nil {
		t.Fatal("整理测试的作者系列创建失败", err)
	}
	return result.Series
}

func requireCurationStatus(t *testing.T, err error, status int) {
	t.Helper()
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != status {
		t.Fatalf("整理错误状态不正确，期望 %d，实际 %v", status, err)
	}
}

func TestContentCurationCurrentSQLMetadataOriginalResultAndOldReplica(t *testing.T) {
	store, connection, actor := openContentCurationFixture(t)
	ctx := context.Background()
	owner := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	work := createContentCommandWork(t, store, owner, idgen.New("curation_work"))
	first, second := createCurationSeries(t, store, owner, "原系列"), createCurationSeries(t, store, owner, "新系列")
	attached, err := store.ApplyContentCommand(ctx, owner, content.Command{Operation: "patch_work", RequestKey: idgen.New("curation_attach"), WorkID: work.WorkID, ExpectedUpdatedAt: &work.Work.UpdatedAt, WorkPatch: &content.WorkPatch{SeriesID: &first.ID}}, content.CommandRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	replica, err := OpenStateStore(ctx, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if _, _, err := replica.Load(ctx); err != nil {
		t.Fatal(err)
	}
	title := "当前作者修改后的标题"
	current, err := store.ApplyContentCommand(ctx, owner, content.Command{Operation: "patch_work", RequestKey: idgen.New("curation_author"), WorkID: work.WorkID, ExpectedUpdatedAt: &attached.Work.UpdatedAt, WorkPatch: &content.WorkPatch{Title: &title}}, content.CommandRuntime{})
	if err != nil {
		t.Fatal(err)
	}
	before := contentCommandRows(t, connection)
	tags, style := []string{" 读书 ", "读书"}, "新分类"
	input := content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_original"), WorkID: work.WorkID, ExpectedUpdatedAt: &current.Work.UpdatedAt, CurationPatch: &content.CurationPatch{Tags: &tags, Style: &style, SeriesID: &second.ID}}
	result, err := replica.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || result.Work == nil || result.Work.Title != title || result.Work.SeriesID != second.ID || result.Work.Style != style || result.Book != nil || result.Document != nil || !reflect.DeepEqual(result.Work.Tags, []string{"读书"}) {
		t.Fatal("旧实例整理未使用当前SQL字段或返回了作者创作正文", err)
	}
	after := contentCommandRows(t, connection)
	for _, table := range []string{"books", "book_characters", "book_shots", "editor_documents", "editor_revisions", "publications", "publication_pages", "generated_file_intents"} {
		if before[table] != after[table] {
			t.Fatal("元信息整理改写了作者结构、字体、发布历史或文件", table)
		}
	}
	var oldCount, newCount int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM works WHERE series_id=$1 AND deleted_at IS NULL`, first.ID).Scan(&oldCount); err != nil {
		t.Fatal(err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM works WHERE series_id=$1 AND deleted_at IS NULL`, second.ID).Scan(&newCount); err != nil || oldCount != 0 || newCount != 1 {
		t.Fatal("关联两边没有反映真实成员", err)
	}
	style = "后来分类"
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_later"), WorkID: work.WorkID, ExpectedUpdatedAt: &result.Work.UpdatedAt, CurationPatch: &content.CurationPatch{Style: &style}}, content.CommandRuntime{}); err != nil {
		t.Fatal(err)
	}
	style = "新分类"
	frozen := contentCommandRows(t, connection)
	replayed, err := replica.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(replayed, result) || !reflect.DeepEqual(frozen, contentCommandRows(t, connection)) {
		t.Fatal("原整理回执重放重新应用旧资料或追加审计", err)
	}
	loaded, err := store.LoadContentCommand(ctx, actor, input.RequestKey)
	if err != nil || !projectionEqual(loaded, result) {
		t.Fatal("原整理结果无法按当前管理员只读恢复", err)
	}
	foreign, err := store.LoadContentCommand(ctx, owner, input.RequestKey)
	if err != nil || foreign != nil {
		t.Fatal("平台整理原结果泄露到作者命名空间", err)
	}
	_, err = store.ApplyContentCommand(ctx, actor, content.Command{Operation: "curate_series", RequestKey: input.RequestKey, SeriesID: second.ID, SeriesCurationPatch: &content.SeriesCurationPatch{}}, content.CommandRuntime{})
	requireCurationStatus(t, err, 409)
}

func TestContentCurationSeriesPlatformRulesAndAuditBeforeAfter(t *testing.T) {
	store, connection, actor := openContentCurationFixture(t)
	ctx := context.Background()
	series := createCurationSeries(t, store, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, "作者原系列")
	title, description, status, featured, order := "整理后的系列", "整理说明", "archived", false, 0
	tags := []string{"Read", "read", ""}
	input := content.Command{Operation: "curate_series", RequestKey: idgen.New("series_curation"), SeriesID: series.ID, ExpectedUpdatedAt: &series.UpdatedAt, SeriesCurationPatch: &content.SeriesCurationPatch{Title: &title, Description: &description, Tags: &tags, Status: &status, Featured: &featured, Sort: &order}}
	result, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || result.Series == nil || result.Series.OwnerID != "owner" || result.Series.Title != title || result.Series.Description != description || result.Series.Featured || result.Series.Sort != 0 || result.Series.Status != status || !reflect.DeepEqual(result.Series.Tags, []string{"Read"}) || result.Series.CoverURL != series.CoverURL || !reflect.DeepEqual(result.Series.WorkOrder, series.WorkOrder) {
		t.Fatal("平台系列规则、原作者编排或零值没有保留", err)
	}
	var auditCount int
	var beforeTitle, afterTitle, beforeDescription, afterDescription, ownerID string
	if err := connection.QueryRow(ctx, `SELECT count(*),min(before_value->>'title'),min(after_value->>'title'),min(before_value->>'description'),min(after_value->>'description') FROM audit_logs WHERE action='admin.series.patch' AND resource_id=$1`, series.ID).Scan(&auditCount, &beforeTitle, &afterTitle, &beforeDescription, &afterDescription); err != nil || auditCount != 1 || beforeTitle != series.Title || afterTitle != title || beforeDescription != series.Description || afterDescription != description {
		t.Fatal("平台整理没有保留一次完整前后值审计", err)
	}
	if err := connection.QueryRow(ctx, `SELECT owner_id FROM content_command_receipts WHERE actor_kind='admin' AND actor_id=$1 AND request_key=$2`, actor.AdminID, input.RequestKey).Scan(&ownerID); err != nil || ownerID != series.OwnerID {
		t.Fatal("系列原回执没有使用SQL真实作者", err)
	}
	before := contentCommandRows(t, connection)
	if _, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{}); err != nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("系列原请求重复写入资料或审计", err)
	}
}

func TestContentCurationRejectsForeignOwnerVersionsAndRevokedSession(t *testing.T) {
	store, connection, actor, login := openContentCurationFixtureWithLogin(t)
	ctx := context.Background()
	work := createContentCommandWork(t, store, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, idgen.New("curation_scope"))
	foreign := createCurationSeries(t, store, identity.Actor{UserID: "foreign"}, "另一作者系列")
	before := contentCommandRows(t, connection)
	input := content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_foreign"), WorkID: work.WorkID, CurationPatch: &content.CurationPatch{SeriesID: &foreign.ID}}
	_, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCurationStatus(t, err, 400)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("跨作者系列失败留下部分修改")
	}
	stale := work.Work.UpdatedAt.Add(-time.Second)
	input = content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_stale"), WorkID: work.WorkID, ExpectedUpdatedAt: &stale, CurationPatch: &content.CurationPatch{}}
	_, err = store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCurationStatus(t, err, 409)
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id=$1`, actor.AdminID); err != nil {
		t.Fatal(err)
	}
	actor.Role = "super_admin"
	input.ExpectedUpdatedAt = nil
	_, err = store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCurationStatus(t, err, 401)
	actor = login(30 * time.Second)
	actor.Role = "super_admin"
	_, err = store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCurationStatus(t, err, 403)
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE access_jti=$1`, actor.TokenID); err != nil {
		t.Fatal(err)
	}
	_, err = store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCurationStatus(t, err, 401)
}

func TestContentCurationRollbackAuditReceiptAndCompatibilityTogether(t *testing.T) {
	store, connection, actor := openContentCurationFixture(t)
	ctx := context.Background()
	work := createContentCommandWork(t, store, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, idgen.New("curation_rollback"))
	style := "一起回滚的分类"
	input := content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_rollback_key"), WorkID: work.WorkID, ExpectedUpdatedAt: &work.Work.UpdatedAt, CurationPatch: &content.CurationPatch{Style: &style}}
	for _, target := range []struct{ table, operation string }{{"works", "UPDATE"}, {"audit_logs", "INSERT"}, {"content_command_receipts", "INSERT"}, {"application_state", "UPDATE"}, {"application_state_commits", "INSERT"}} {
		t.Run(target.table, func(t *testing.T) {
			installContentCommandFailure(t, connection, target.table, target.operation)
			before := contentCommandRows(t, connection)
			if _, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{}); err == nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("整理失败留下分类、审计、原回执或兼容状态", target.table, err)
			}
		})
	}
	if _, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{}); err != nil {
		t.Fatal("明确回滚后不能显式重试同一请求", err)
	}
}

func TestContentCurationRealRLSCurrentAdministratorAndSeriesOwner(t *testing.T) {
	store, connection, actor := openContentCurationFixture(t)
	ctx := context.Background()
	owner := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	work := createContentCommandWork(t, store, owner, idgen.New("curation_rls_work"))
	series := createCurationSeries(t, store, owner, "真实RLS系列")
	limited := contentCommandRestrictedStore(t, store, connection)
	style := "真实管理员分类"
	if _, err := limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_rls"), WorkID: work.WorkID, CurationPatch: &content.CurationPatch{Style: &style, SeriesID: &series.ID}}, content.CommandRuntime{}); err != nil {
		t.Fatal("非超级用户管理员不能整理真实作者作品", err)
	}
	featured := true
	result, err := limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "curate_series", RequestKey: idgen.New("curation_rls_series"), SeriesID: series.ID, SeriesCurationPatch: &content.SeriesCurationPatch{Featured: &featured}}, content.CommandRuntime{})
	if err != nil || result.Series == nil || !result.Series.Featured {
		t.Fatal("实际作者派生写范围不能整理系列", err)
	}
	_, err = limited.ApplyContentCommand(ctx, owner, content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_user_denied"), WorkID: work.WorkID, CurationPatch: &content.CurationPatch{}}, content.CommandRuntime{})
	requireCurationStatus(t, err, 403)
}

func TestContentCurationVerifiedAdministratorReadScope(t *testing.T) {
	store, connection, actor := openContentCurationFixture(t)
	ctx := context.Background()
	work := createContentCommandWork(t, store, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, idgen.New("curation_scope_read"))
	limited := contentCommandRestrictedStore(t, store, connection)
	before := contentCommandRows(t, connection)
	var adminBefore, adminAfter, ownerUsers, ownerWorks int
	err := limited.readIdentity(ctx, func(tx pgx.Tx) error {
		if _, _, _, _, err := authorizeContentCommandActor(ctx, tx, actor, false); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM works WHERE id=$1`, work.WorkID).Scan(&adminBefore); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','content',true)`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM works WHERE id=$1`, work.WorkID).Scan(&adminAfter); err != nil {
			return err
		}
		var ownerID string
		if err := tx.QueryRow(ctx, `SELECT owner_id FROM works WHERE id=$1`, work.WorkID).Scan(&ownerID); err != nil {
			return err
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, ownerID, ""); err != nil {
			return err
		}
		owner, _, _, err := readIdentityUser(ctx, tx, ownerID)
		if err != nil {
			return err
		}
		if err := setOwnerContext(ctx, tx, owner.ID, owner.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','',true)`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE id=$1`, owner.ID).Scan(&ownerUsers); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 AND w.owner_id=$2`, work.WorkID, owner.ID).Scan(&ownerWorks)
	})
	if err != nil || adminBefore != 0 || adminAfter != 1 || ownerUsers != 1 || ownerWorks != 1 || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("已验证管理员/真实作者只读范围不正确或读取改写了业务表", err)
	}
	t.Logf("RLS只读范围：admin默认作品=%d，已验证内容目录作品=%d，真实作者用户=%d，真实作者作品=%d", adminBefore, adminAfter, ownerUsers, ownerWorks)
}

func TestContentCurationLostCommitReplyRecoversExactOriginal(t *testing.T) {
	store, connection, actor := openContentCurationFixture(t)
	ctx := context.Background()
	work := createContentCommandWork(t, store, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, idgen.New("curation_lost_work"))
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, false)
	style := "提交回复丢失的分类"
	input := content.Command{Operation: "curate_work", RequestKey: idgen.New("curation_lost_key"), WorkID: work.WorkID, ExpectedUpdatedAt: &work.Work.UpdatedAt, CurationPatch: &content.CurationPatch{Style: &style}}
	armed.Store(true)
	_, err := fault.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) || armed.Load() {
		t.Fatal("真实COMMIT回复丢失没有保留未知结果", err)
	}
	original, err := store.LoadContentCommand(ctx, actor, input.RequestKey)
	if err != nil || original == nil || original.Work.Style != style {
		t.Fatal("提交后不能只读查询原分类结果", err)
	}
	resolution, err := fault.ResolvePendingCommit(ctx)
	if err != nil || !resolution.Known || !resolution.Committed {
		t.Fatal("未确认提交无法核对真实提交证据", err)
	}
	before := contentCommandRows(t, connection)
	replayed, err := fault.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(replayed, original) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("原分类重试追加了审计或重新应用资料", err)
	}
}
