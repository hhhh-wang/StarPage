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
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openEditorCommandFixture(t *testing.T) (*StateStore, *StateStore, *pgx.Conn, map[string]any) {
	t.Helper()
	writer, reader, connection, body := openMediaAccessFixture(t)
	body["jobsById"] = map[string]any{}
	if err := writer.Save(context.Background(), 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reader.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return writer, reader, connection, body
}

func commandDocument(t *testing.T, store *StateStore, workID, title string) editor.Document {
	t.Helper()
	document, err := store.LoadDocument(context.Background(), "owner", workID)
	if err != nil {
		t.Fatal(err)
	}
	document.Meta.Title = title
	return *document
}

func editorCommandRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "works", "editor_documents", "editor_revisions", "editor_save_receipts", "editor_command_receipts", "asset_references", "media_access_references"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal(err)
		}
		result[table] = body
	}
	return result
}

func requireCommandBusinessError(t *testing.T, err error, status int) {
	t.Helper()
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != status {
		t.Fatalf("直接保存未返回预期业务错误 %d: %v", status, err)
	}
}

func TestEditorDocumentCommandUsesCurrentRowsWithoutReplayingAggregate(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access", Role: "finance"}
	current := commandDocument(t, store, "first-work", "SQL 已保存的原文档")
	current.Revision = 7
	current.UpdatedAt = time.Now().UTC().Truncate(time.Microsecond)
	current.Pages[0].Objects[0].Props["text"] = "作者保存的中文正文 0123456789"
	encoded, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE editor_documents SET revision=$2,document=$3::jsonb,updated_at=$4 WHERE work_id=$1`, current.WorkID, current.Revision, string(encoded), current.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE works SET title='当前 SQL 作品标题',subtitle='保留当前 SQL 副标题' WHERE id='first-work'; UPDATE users SET nickname='无关 SQL 用户字段' WHERE id='foreign'`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_unrelated_command_user() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'document command wrote unrelated users'; END $$; CREATE TRIGGER reject_unrelated_command_user BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION reject_unrelated_command_user()`); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Revision()
	input := commandDocument(t, store, "first-work", "直接保存后的星页")
	result, err := store.SaveDocumentCommand(ctx, actor, "first-work", input)
	if err != nil || result == nil || result.Revision != 8 || !result.UpdatedAt.After(current.UpdatedAt) {
		t.Fatal("当前 SQL 文档没有独立于旧聚合缓存保存", result, err)
	}
	if loaded, _ := store.Revision(); loaded != before {
		t.Fatal("直接保存把尚未读取的补丁当成了本地快照")
	}
	actual, err := store.LoadDocument(ctx, "owner", "first-work")
	if err != nil || actual.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || actual.Pages[0].Objects[0].Props["text"] != current.Pages[0].Objects[0].Props["text"] {
		t.Fatal("作者字体或正文被直接保存改写", actual, err)
	}
	var compatibility []byte
	var revision int64
	if err := connection.QueryRow(ctx, `SELECT payload,state_revision FROM application_state`).Scan(&compatibility, &revision); err != nil || revision != before+1 {
		t.Fatal("直接保存没有仅推进一次兼容提交", revision, err)
	}
	var saved editorProjection
	if err := json.Unmarshal(compatibility, &saved); err != nil || saved.Documents["first-work"].Revision != 8 || saved.Works["first-work"].Subtitle != "保留当前 SQL 副标题" {
		t.Fatal("兼容补丁没有保留当前工作元信息", err)
	}
	var nickname string
	if err := connection.QueryRow(ctx, `SELECT nickname FROM users WHERE id='foreign'`).Scan(&nickname); err != nil || nickname != "无关 SQL 用户字段" || saved.Users["foreign"].Nickname != body["users"].(map[string]*identity.User)["foreign"].Nickname {
		t.Fatal("文档命令重放了无关聚合数据", err)
	}
	newer := commandDocument(t, store, "first-work", "之后继续保存")
	if _, err := store.SaveDocumentCommand(ctx, actor, "first-work", newer); err != nil {
		t.Fatal(err)
	}
	committed := editorCommandRows(t, connection)
	replay, err := store.SaveDocumentCommand(ctx, actor, "first-work", input)
	if err != nil || replay.Revision != result.Revision || !replay.UpdatedAt.Equal(result.UpdatedAt) || !reflect.DeepEqual(committed, editorCommandRows(t, connection)) {
		t.Fatal("原输入回执没有保留原版本/时间或产生额外写入", replay, err)
	}
	input.Meta.Title = "旧版本另一修改"
	var conflict *editor.RevisionConflictError
	if _, err := store.SaveDocumentCommand(ctx, actor, "first-work", input); !errors.As(err, &conflict) || conflict.Current != 9 {
		t.Fatal("不同旧输入覆盖了当前 SQL 文档", err)
	}
}

func TestEditorDocumentCommandConcurrentWorksAndSameDocumentConflict(t *testing.T) {
	first, second, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	before, _ := first.Revision()
	inputs := []editor.Document{commandDocument(t, first, "first-work", "两个作品之一"), commandDocument(t, second, "private-work", "两个作品之二")}
	results := make(chan error, 2)
	var group sync.WaitGroup
	for index, store := range []*StateStore{first, second} {
		group.Add(1)
		go func(i int, store *StateStore) {
			defer group.Done()
			_, err := store.SaveDocumentCommand(ctx, actor, inputs[i].WorkID, inputs[i])
			results <- err
		}(index, store)
	}
	group.Wait()
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal("不同作品因全站快照版本过期而互相覆盖或冲突", err)
		}
	}
	for _, input := range inputs {
		actual, err := first.LoadDocument(ctx, "owner", input.WorkID)
		if err != nil || actual.Meta.Title != input.Meta.Title || actual.Revision != 2 {
			t.Fatal("并发作品修改没有同时提交", input.WorkID, actual, err)
		}
	}
	var revision int64
	if err := connection.QueryRow(ctx, `SELECT state_revision FROM application_state`).Scan(&revision); err != nil || revision != before+2 {
		t.Fatal("并发命令丢失了兼容补丁", revision, err)
	}
	inputs = []editor.Document{commandDocument(t, first, "first-work", "同页保存一"), commandDocument(t, second, "first-work", "同页保存二")}
	for index, store := range []*StateStore{first, second} {
		group.Add(1)
		go func(i int, store *StateStore) {
			defer group.Done()
			_, err := store.SaveDocumentCommand(ctx, actor, "first-work", inputs[i])
			results <- err
		}(index, store)
	}
	group.Wait()
	succeeded, conflicts := 0, 0
	for range 2 {
		err := <-results
		var conflict *editor.RevisionConflictError
		if err == nil {
			succeeded++
		} else if errors.As(err, &conflict) && conflict.Current == 3 {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if succeeded != 1 || conflicts != 1 {
		t.Fatal("同一文档没有保留一个成功和一个真实版本冲突", succeeded, conflicts)
	}
}

func TestEditorDocumentCommandRejectsPrivateMediaAndPreservesHistoryReferences(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	input := commandDocument(t, store, "private-work", "素材权限核对")
	assets := body["assets"].(map[string]storedMediaAsset)
	before := editorCommandRows(t, connection)
	input.Pages[0].Background = assets["foreign-image"].URL
	_, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input)
	requireCommandBusinessError(t, err, 403)
	if !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
		t.Fatal("私有素材拒绝后仍创建了本人授权或历史")
	}
	input.Pages[0].Background = assets["pending-image"].URL
	if _, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input); err != nil {
		t.Fatal("原作者不能保存待审核素材", err)
	}
	if _, err := store.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessUser, Actor: actor}, media.ResourceAsset, "pending-image"); err != nil {
		t.Fatal("当前文档媒体权限没有提交", err)
	}
	next := commandDocument(t, store, "private-work", "移除当前素材")
	next.Pages[0].Background = ""
	if _, err := store.SaveDocumentCommand(ctx, actor, next.WorkID, next); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM asset_references WHERE asset_id='pending-image' AND resource_type IN ('documents','editor_documents') AND resource_id='private-work'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("当前文档移除素材后仍保留当前引用", count, err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM asset_references WHERE asset_id='pending-image' AND resource_type IN ('revisions','editor_revisions')`).Scan(&count); err != nil || count != 2 {
		t.Fatal("移除当前素材误删了不可变历史引用", count, err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM media_access_references WHERE resource_id='pending-image' AND source_type='editor_history' AND scope='user' AND subject_id='owner'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("原作者不能读取已保存的历史素材", count, err)
	}
	if _, err := store.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessPublic}, media.ResourceAsset, "pending-image"); err == nil {
		t.Fatal("私有自动保存公开了待审素材")
	}
	if _, err := connection.Exec(ctx, `UPDATE assets SET deleted_at=clock_timestamp(),status='deleted' WHERE id='pending-image'`); err != nil {
		t.Fatal(err)
	}
	next = commandDocument(t, store, "private-work", "删除素材不可重新引用")
	next.Pages[0].Background = assets["pending-image"].URL
	_, err = store.SaveDocumentCommand(ctx, actor, next.WorkID, next)
	requireCommandBusinessError(t, err, 409)
	if _, err := connection.Exec(ctx, `INSERT INTO generated_file_intents(storage_key,kind,resource_id,owner_id,resource_url,sha256,size_bytes,status,available_at) VALUES('isolated-deleted-file.pdf','artifact','removed-file','owner','https://media.invalid/api/v1/exports/removed-file.pdf',repeat('a',64),10,'deleted',clock_timestamp())`); err != nil {
		t.Fatal(err)
	}
	next.Pages[0].Background = "https://media.invalid/api/v1/exports/removed-file.pdf"
	_, err = store.SaveDocumentCommand(ctx, actor, next.WorkID, next)
	requireCommandBusinessError(t, err, 409)
	// 正文里提到素材标识只保护历史删除，不把普通文字变成媒体使用授权。
	next.Pages[0].Background = ""
	next.Pages[0].Objects[0].Props["text"] = "foreign-image"
	if _, err := store.SaveDocumentCommand(ctx, actor, next.WorkID, next); err != nil {
		t.Fatal("普通正文被错误当成私有媒体加载字段", err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM media_access_references WHERE resource_id='foreign-image' AND scope='user' AND subject_id='owner'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("普通正文通过素材标识为自己授予了私有访问权", count, err)
	}
}

func TestEditorDocumentCommandCurrentActorSessionAndPageLimit(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	input := commandDocument(t, store, "private-work", "当前身份和权益")
	_, err := store.SaveDocumentCommand(ctx, identity.Actor{UserID: "foreign"}, input.WorkID, input)
	requireCommandBusinessError(t, err, 403)
	_, err = store.SaveDocumentCommand(ctx, identity.Actor{UserID: "owner", AdminID: "admin"}, input.WorkID, input)
	requireCommandBusinessError(t, err, 401)
	_, err = store.SaveDocumentCommand(ctx, actor, "missing-work", input)
	requireCommandBusinessError(t, err, 404)
	at := time.Now().UTC().Truncate(time.Microsecond)
	body["plans"] = map[string]*billing.Plan{"command-plan": {ID: "command-plan", Name: "命令当前套餐", Enabled: true, Level: 1, Benefits: []string{}}}
	body["subscriptions"] = map[string]*billing.Subscription{"owner": {ID: "command-subscription", UserID: "owner", PlanID: "command-plan", Status: "active", StartsAt: at, ExpiresAt: at.Add(24 * time.Hour)}}
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	for index := 1; index < 13; index++ {
		input.Pages = append(input.Pages, editor.Page{Ratio: "4:3", Objects: []editor.CanvasObject{}})
	}
	if _, err := connection.Exec(ctx, `UPDATE plans SET level=0 WHERE id='command-plan'`); err != nil {
		t.Fatal(err)
	}
	var invalid *editor.ValidationError
	if _, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input); !errors.As(err, &invalid) || invalid.Field != "pages" {
		t.Fatal("缓存的旧会员权益仍能保存超过当前上限的页面", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE plans SET level=3 WHERE id='command-plan'`); err != nil {
		t.Fatal(err)
	}
	result, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input)
	if err != nil || result.Revision != 2 {
		t.Fatal("当前 SQL 会员升级不能保存", result, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE subscriptions SET status='expired' WHERE id='command-subscription'`); err != nil {
		t.Fatal(err)
	}
	next := commandDocument(t, store, input.WorkID, "过期后另一次保存")
	if _, err := store.SaveDocumentCommand(ctx, actor, next.WorkID, next); !errors.As(err, &invalid) {
		t.Fatal("过期会员继续使用旧权益", err)
	}
	if replay, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input); err != nil || replay.Revision != result.Revision || !replay.UpdatedAt.Equal(result.UpdatedAt) {
		t.Fatal("会员过期后无法核对原成功保存回执", replay, err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveDocumentCommand(ctx, actor, input.WorkID, input)
	requireCommandBusinessError(t, err, 401)
	if _, err := connection.Exec(ctx, `UPDATE users SET status='disabled' WHERE id='owner'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.SaveDocumentCommand(ctx, identity.Actor{UserID: "owner"}, input.WorkID, input)
	requireCommandBusinessError(t, err, 401)
}

func TestEditorDocumentCommandRollsBackEveryWriteAndMakesHistoryImmutable(t *testing.T) {
	store, _, connection, body := openEditorCommandFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	input := commandDocument(t, store, "private-work", "全部写入需一起回滚")
	input.Pages[0].Background = body["assets"].(map[string]storedMediaAsset)["pending-image"].URL
	for _, target := range []struct{ table, operation string }{{"editor_revisions", "INSERT"}, {"works", "UPDATE"}, {"media_access_references", "INSERT"}, {"editor_save_receipts", "INSERT"}, {"application_state", "UPDATE"}, {"application_state_commits", "INSERT"}} {
		t.Run(target.table, func(t *testing.T) {
			if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_document_command() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated command write failure'; END $$; CREATE TRIGGER fail_document_command BEFORE `+target.operation+` ON `+pgx.Identifier{target.table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_document_command()`); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if _, err := connection.Exec(ctx, `DROP TRIGGER fail_document_command ON `+pgx.Identifier{target.table}.Sanitize()+`; DROP FUNCTION fail_document_command()`); err != nil {
					t.Error(err)
				}
			})
			before := editorCommandRows(t, connection)
			if _, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input); err == nil || !strings.Contains(err.Error(), "isolated command write failure") {
				t.Fatal("故障注入没有阻止文档命令提交", target.table, err)
			}
			if store.pendingCommit != nil || !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
				t.Fatal("文档、作品、历史、素材权限、回执或兼容补丁没有全部回滚", target.table)
			}
		})
	}
	if _, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input); err != nil {
		t.Fatal("明确回滚后不能显式重新保存", err)
	}
	for _, table := range []string{"editor_revisions", "editor_save_receipts"} {
		for _, statement := range []string{"UPDATE " + table + " SET work_id=work_id WHERE work_id='private-work'", "DELETE FROM " + table + " WHERE work_id='private-work'"} {
			if _, err := connection.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), "immutable") {
				t.Fatal("数据库允许修改或删除已提交原历史/回执", table, err)
			}
		}
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var latest map[string]json.RawMessage
	if err := json.Unmarshal(payload, &latest); err != nil {
		t.Fatal(err)
	}
	for _, collection := range []string{"works", "documents", "revisions"} {
		var rows map[string]json.RawMessage
		if err := json.Unmarshal(latest[collection], &rows); err != nil {
			t.Fatal(err)
		}
		delete(rows, "private-work")
		latest[collection], _ = json.Marshal(rows)
	}
	for collection, id := range map[string]string{"publications": "private-publication", "reviews": "legacy-key"} {
		var rows map[string]json.RawMessage
		if err := json.Unmarshal(latest[collection], &rows); err != nil {
			t.Fatal(err)
		}
		delete(rows, id)
		latest[collection], _ = json.Marshal(rows)
	}
	encoded, err := json.Marshal(latest)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, encoded); err != nil {
		t.Fatal("合法作品彻底删除被历史不可变保护阻断", err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM editor_revisions WHERE work_id='private-work')+(SELECT count(*) FROM editor_save_receipts WHERE work_id='private-work')`).Scan(&count); err != nil || count != 0 {
		t.Fatal("合法彻底删除残留作品历史或原回执", count, err)
	}
}

func TestEditorDocumentCommandNonSuperuserAndMigrationRoundTrip(t *testing.T) {
	store, _, connection, _ := openEditorCommandFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	role := pgx.Identifier{schema + "_document_command"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS; GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`; GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`; DROP ROLE `+role); err != nil {
			t.Error("document command role cleanup failed")
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, connection *pgx.Conn) error {
		_, err := connection.Exec(ctx, `SET search_path TO `+pgx.Identifier{schema}.Sanitize()+`,public; SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	limited := &StateStore{pool: pool}
	input := commandDocument(t, store, "private-work", "真实受限数据库连接保存")
	if result, err := limited.SaveDocumentCommand(ctx, identity.Actor{UserID: "owner", TokenID: "user-session-access"}, input.WorkID, input); err != nil || result.Revision != 2 {
		t.Fatal("非超级用户命令无法通过真实当前身份和领域写权限", result, err)
	}
	_, err = limited.SaveDocumentCommand(ctx, identity.Actor{UserID: "foreign"}, input.WorkID, input)
	requireCommandBusinessError(t, err, 403)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, "foreign", "org-b"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.editor_command_actor','foreign',true),set_config('app.editor_command_work','private-work',true)`); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{`UPDATE works SET title='越权' WHERE id='private-work'`, `DELETE FROM editor_documents WHERE work_id='private-work'`} {
		if result, err := tx.Exec(ctx, statement); err != nil || result.RowsAffected() != 0 {
			t.Fatal("工作查找策略授予了外国作者写权限", err)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../../../db/migrations/000066_editor_document_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	tx, err = connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM editor_save_receipts WHERE work_id='private-work'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("命令策略升级/降级改写了原保存回执", count, err)
	}
}

func TestEditorDocumentCommandUnknownCommitUsesOriginalReceiptAfterNewerWrite(t *testing.T) {
	for _, beforeCommit := range []bool{true, false} {
		t.Run(map[bool]string{true: "发送失败", false: "成功响应丢失"}[beforeCommit], func(t *testing.T) {
			_, replica, connection, _ := openEditorCommandFixture(t)
			ctx := context.Background()
			var schema string
			if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
				t.Fatal(err)
			}
			store, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, beforeCommit)
			actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
			input := commandDocument(t, store, "private-work", "需核对原提交的文档")
			armed.Store(true)
			_, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input)
			var unknown *StateCommitUnconfirmedError
			if !errors.As(err, &unknown) || armed.Load() || store.pendingCommit == nil {
				t.Fatal("实际 COMMIT 协议故障没有阻断后续提交", err)
			}
			before := editorCommandRows(t, connection)
			if _, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input); !errors.As(err, &unknown) || !reflect.DeepEqual(before, editorCommandRows(t, connection)) {
				t.Fatal("未确认原事务就自动重放了输入", err)
			}
			newer := commandDocument(t, replica, "first-work", "另一个实例后续更新")
			if _, err := replica.SaveDocumentCommand(ctx, actor, newer.WorkID, newer); err != nil {
				t.Fatal(err)
			}
			outcome, err := store.ResolvePendingCommit(ctx)
			if err != nil || !outcome.Known || outcome.Committed == beforeCommit {
				t.Fatal("新实例修改后无法凭精确原提交回执确认结果", outcome, err)
			}
			if _, _, err := store.Load(ctx); err != nil {
				t.Fatal(err)
			}
			result, err := store.SaveDocumentCommand(ctx, actor, input.WorkID, input)
			if err != nil || result.Revision != 2 {
				t.Fatal("核对结果后显式重试或查询原成功回执失败", result, err)
			}
			var count int
			if err := connection.QueryRow(ctx, `SELECT count(*) FROM editor_save_receipts WHERE work_id='private-work'`).Scan(&count); err != nil || count != 1 {
				t.Fatal("提交恢复重复保存了文档", count, err)
			}
		})
	}
}
