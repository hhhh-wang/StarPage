package database

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEditorMutationCurrentRowsHistoryCopyDeleteRestoreAndOriginalReceipt(t *testing.T) {
	store, _, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	current := commandDocument(t, store, "private-work", "仅用于读取")
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_mutation_unrelated_user() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'editor mutation wrote unrelated users'; END $$; CREATE TRIGGER reject_mutation_unrelated_user BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION reject_mutation_unrelated_user()`); err != nil {
		t.Fatal(err)
	}
	manual, err := store.CreateVersionCommand(ctx, actor, "private-work", editor.CreateVersionInput{Label: "原始手动记录", ExpectedRevision: &current.Revision, RequestKey: "original-manual-version"})
	if err != nil || manual.Version == nil || manual.Revision != current.Revision || !manual.UpdatedAt.Equal(current.UpdatedAt) || manual.Version.Automatic {
		t.Fatal("手动版本没有使用当前 SQL 文档或错误推进文档时间", manual, err)
	}
	copyInput := editor.AddPageInput{CopyID: current.Pages[0].ID, After: current.Pages[0].ID, ExpectedRevision: &current.Revision, RequestKey: "original-copy-page"}
	added, err := store.AddPageCommand(ctx, actor, "private-work", copyInput)
	if err != nil || added.Page == nil || added.Page.Index != 1 || added.Revision != current.Revision+1 || len(added.Document.Pages) != 2 {
		t.Fatal("复制页命令没有提交真实页序/版本", added, err)
	}
	if added.Document.Pages[0].Objects[0].ID != current.Pages[0].Objects[0].ID || added.Page.Objects[0].ID == current.Pages[0].Objects[0].ID || added.Page.Objects[0].Props["fontFamily"] != "KaiTi" {
		t.Fatal("复制页改写原对象标识或字体", added.Document)
	}
	deleted, err := store.DeletePageCommand(ctx, actor, "private-work", added.Page.ID, editor.CommandOptions{RequestKey: "original-delete-page", ExpectedRevision: &added.Revision})
	if err != nil || !deleted.Deleted || deleted.Revision != added.Revision+1 || len(deleted.Document.Pages) != 1 {
		t.Fatal("删页没有同事务推进当前文档和版本", deleted, err)
	}
	input := commandDocument(t, store, "private-work", "恢复前的当前草稿")
	if _, err := store.SaveDocumentCommand(ctx, actor, "private-work", input); err != nil {
		t.Fatal(err)
	}
	input = commandDocument(t, store, "private-work", "仅用于读取")
	restoreOptions := editor.CommandOptions{RequestKey: "original-restore-version", ExpectedRevision: &input.Revision}
	restored, err := store.RestoreVersionCommand(ctx, actor, "private-work", manual.Version.ID, restoreOptions)
	if err != nil || restored.Document.Meta.Title != manual.Version.Document.Meta.Title || restored.Revision != input.Revision+1 {
		t.Fatal("恢复没有读取不可变 SQL 原历史并在当前版本后提交", restored, err)
	}
	before := editorCommandRows(t, connection)
	replay, err := store.AddPageCommand(ctx, actor, "private-work", copyInput)
	if err != nil || !projectionEqual(replay, added) || !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
		t.Fatal("原增页请求在后续删页/恢复后重复执行", replay, err)
	}
	queried, err := store.LoadEditorCommand(ctx, actor, "private-work", restoreOptions.RequestKey)
	if err != nil || !projectionEqual(queried, restored) || !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
		t.Fatal("原恢复查询没有保留精确原结果或产生写入", queried, err)
	}
	_, err = store.DeletePageCommand(ctx, actor, "private-work", added.Page.ID, editor.CommandOptions{RequestKey: copyInput.RequestKey})
	requireCommandBusinessError(t, err, 409)
	_, err = store.CreateVersionCommand(ctx, actor, "first-work", editor.CreateVersionInput{RequestKey: copyInput.RequestKey})
	requireCommandBusinessError(t, err, 409)
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("直接命令后普通兼容写入丢失或改写原回执", err)
	}
	queried, err = store.LoadEditorCommand(ctx, actor, "private-work", restoreOptions.RequestKey)
	if err != nil || !projectionEqual(queried, restored) {
		t.Fatal("兼容刷新没有保留原命令结果", queried, err)
	}
}

func TestEditorMutationSameRequestConcurrencyAndCurrentDocumentConflict(t *testing.T) {
	first, second, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	current := commandDocument(t, first, "private-work", "当前")
	input := editor.AddPageInput{RequestKey: "concurrent-page-original", ExpectedRevision: &current.Revision}
	results := make(chan *editor.CommandResult, 2)
	errorsOut := make(chan error, 2)
	var group sync.WaitGroup
	for _, store := range []*StateStore{first, second} {
		group.Add(1)
		go func(store *StateStore) {
			defer group.Done()
			result, err := store.AddPageCommand(ctx, actor, "private-work", input)
			results <- result
			errorsOut <- err
		}(store)
	}
	group.Wait()
	a, b := <-results, <-results
	if err := <-errorsOut; err != nil {
		t.Fatal(err)
	}
	if err := <-errorsOut; err != nil || !projectionEqual(a, b) {
		t.Fatal("并发同请求没有复用原页和时间", a, b, err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM editor_command_receipts WHERE request_key=$1`, input.RequestKey).Scan(&count); err != nil || count != 1 {
		t.Fatal("并发同请求产生重复回执", count, err)
	}
	var conflict *editor.RevisionConflictError
	if _, err := second.AddPageCommand(ctx, actor, "private-work", editor.AddPageInput{RequestKey: "different-old-page-input", ExpectedRevision: &current.Revision}); !errors.As(err, &conflict) || conflict.Current != a.Revision {
		t.Fatal("新请求以旧版本覆盖当前文档", err)
	}
}

func TestEditorMutationRestoreRejectsUnownedMediaAndDeletedHistoryAssets(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	assets := body["assets"].(map[string]storedMediaAsset)
	current := commandDocument(t, store, "private-work", "原历史媒体")
	current.Pages[0].Background = assets["foreign-image"].URL
	source, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO editor_revisions(id,work_id,revision,label,automatic,schema_version,document,created_by,created_at) VALUES('unowned-media-history','private-work',$1,'需核验历史',false,1,$2::jsonb,'owner',clock_timestamp())`, current.Revision, string(source)); err != nil {
		t.Fatal(err)
	}
	before := editorCommandRows(t, connection)
	_, err = store.RestoreVersionCommand(ctx, actor, "private-work", "unowned-media-history", editor.CommandOptions{RequestKey: "restore-unowned-original"})
	requireCommandBusinessError(t, err, 403)
	if !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
		t.Fatal("恢复私有媒体失败仍为本人创建了访问授权")
	}
	current.Pages[0].Background = assets["pending-image"].URL
	if _, err := store.SaveDocumentCommand(ctx, actor, "private-work", current); err != nil {
		t.Fatal(err)
	}
	manual, err := store.CreateVersionCommand(ctx, actor, "private-work", editor.CreateVersionInput{RequestKey: "pending-original-history"})
	if err != nil {
		t.Fatal("原作者待审素材无法保留手动历史", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE assets SET deleted_at=clock_timestamp(),status='deleted' WHERE id='pending-image'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.RestoreVersionCommand(ctx, actor, "private-work", manual.Version.ID, editor.CommandOptions{RequestKey: "restore-deleted-original"})
	requireCommandBusinessError(t, err, 409)
	if _, err := store.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, media.ResourceAsset, "pending-image"); err == nil {
		t.Fatal("保存/恢复历史公开了私有待审素材")
	}
}

func TestEditorMutationRollbackReceiptImmutabilityAndProjectionRecovery(t *testing.T) {
	store, _, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	for _, target := range []struct{ table, operation string }{{"editor_revisions", "INSERT"}, {"editor_documents", "UPDATE"}, {"editor_command_receipts", "INSERT"}, {"application_state", "UPDATE"}, {"application_state_commits", "INSERT"}} {
		t.Run(target.table, func(t *testing.T) {
			if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_editor_mutation() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated mutation rollback'; END $$; CREATE TRIGGER fail_editor_mutation BEFORE `+target.operation+` ON `+pgx.Identifier{target.table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_editor_mutation()`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := connection.Exec(ctx, `DROP TRIGGER fail_editor_mutation ON `+pgx.Identifier{target.table}.Sanitize()+`; DROP FUNCTION fail_editor_mutation()`); err != nil {
					t.Error(err)
				}
			})
			before := editorCommandRows(t, connection)
			if _, err := store.AddPageCommand(ctx, actor, "private-work", editor.AddPageInput{RequestKey: "failed-original-page-request"}); err == nil || !strings.Contains(err.Error(), "isolated mutation rollback") || !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
				t.Fatal("命令、历史、引用和原回执没有整体回滚", target.table, err)
			}
		})
	}
	result, err := store.AddPageCommand(ctx, actor, "private-work", editor.AddPageInput{RequestKey: "failed-original-page-request"})
	if err != nil {
		t.Fatal("明确回滚后显式原请求不能保存", err)
	}
	for _, statement := range []string{`UPDATE editor_command_receipts SET input_hash=repeat('0',64)`, `DELETE FROM editor_command_receipts`} {
		if _, err := connection.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), "immutable") {
			t.Fatal("已提交命令原回执允许修改或删除", err)
		}
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(payload, &state); err != nil {
		t.Fatal(err)
	}
	delete(state, "editorCommands")
	changed, _ := json.Marshal(state)
	if err := store.Save(ctx, 1, changed); err == nil {
		t.Fatal("兼容快照丢弃原命令回执仍可提交")
	}
	if _, err := store.LoadEditorCommand(ctx, actor, "private-work", result.RequestKey); err != nil {
		t.Fatal("失败投影丢失原命令回执", err)
	}
	if _, _, err := store.Load(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET editor_command_projection_version=0,payload=payload-'editorCommands'`); err != nil {
		t.Fatal(err)
	}
	if err := store.InitializeEditorProjection(ctx, 1, changed); err == nil {
		t.Fatal("初次投影覆盖了SQL已有的原请求证据")
	}
}

func TestEditorMutationUnknownCommitKeepsOriginalIntentAcrossLaterWrites(t *testing.T) {
	for _, beforeCommit := range []bool{false, true} {
		t.Run(map[bool]string{true: "发送失败", false: "响应丢失"}[beforeCommit], func(t *testing.T) {
			_, replica, connection, _ := openEditorCommandFixture(t)
			ctx := context.Background()
			var schema string
			if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
				t.Fatal(err)
			}
			store, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, beforeCommit)
			actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
			input := editor.AddPageInput{RequestKey: "unknown-original-page-command"}
			armed.Store(true)
			_, err := store.AddPageCommand(ctx, actor, "private-work", input)
			var unknown *StateCommitUnconfirmedError
			if !errors.As(err, &unknown) || store.pendingCommit == nil || armed.Load() {
				t.Fatal("真实COMMIT故障没有保留原未知提交", err)
			}
			before := editorCommandRows(t, connection)
			if _, err := store.AddPageCommand(ctx, actor, "private-work", input); !errors.As(err, &unknown) || !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
				t.Fatal("未知提交自动重放了原命令", err)
			}
			newer := commandDocument(t, replica, "first-work", "之后的另一作品保存")
			if _, err := replica.SaveDocumentCommand(ctx, actor, newer.WorkID, newer); err != nil {
				t.Fatal(err)
			}
			outcome, err := store.ResolvePendingCommit(ctx)
			if err != nil || !outcome.Known || outcome.Committed == beforeCommit {
				t.Fatal("后续实例更新后无法核对原命令结果", outcome, err)
			}
			if _, _, err := store.Load(ctx); err != nil {
				t.Fatal(err)
			}
			result, err := store.AddPageCommand(ctx, actor, "private-work", input)
			if err != nil || result.Revision != 2 {
				t.Fatal("核对后原请求显式重试重复推进版本", result, err)
			}
		})
	}
}

func TestEditorMutationNonSuperuserReceiptReadAndMigrationRoundTrip(t *testing.T) {
	store, _, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_editor_mutation"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(ctx, `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error(err)
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, err := conn.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	limited := &StateStore{pool: pool}
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	result, err := limited.AddPageCommand(ctx, actor, "private-work", editor.AddPageInput{RequestKey: "rls-original-page-command"})
	if err != nil {
		t.Fatal("真实非超级用户不能执行文档命令", err)
	}
	queried, err := limited.LoadEditorCommand(ctx, actor, "private-work", result.RequestKey)
	if err != nil || !projectionEqual(queried, result) {
		t.Fatal("真实RLS无法读取本人的原结果", queried, err)
	}
	_, err = limited.LoadEditorCommand(ctx, identity.Actor{UserID: "foreign"}, "private-work", result.RequestKey)
	requireCommandBusinessError(t, err, 403)
	migration, err := os.ReadFile("../../../db/migrations/000067_editor_mutation_receipts.sql")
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
		t.Fatal("可表达原回执不能安全降级", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET payload=payload-'editorCommands'`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, parts[1]); err == nil {
		t.Fatal("有损降级允许丢弃原请求证据")
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	_, err = limited.LoadEditorCommand(ctx, actor, "private-work", result.RequestKey)
	requireCommandBusinessError(t, err, 401)
}
