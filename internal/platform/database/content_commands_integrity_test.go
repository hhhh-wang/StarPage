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

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func installContentCommandFailure(t *testing.T, connection *pgx.Conn, table, operation string) {
	t.Helper()
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_content_command() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated content rollback';END $$;CREATE TRIGGER fail_content_command BEFORE `+operation+` ON `+pgx.Identifier{table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_content_command()`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP TRIGGER fail_content_command ON `+pgx.Identifier{table}.Sanitize()+`;DROP FUNCTION fail_content_command()`); err != nil {
			t.Error(err)
		}
	})
}

func contentCommandRestrictedStore(t *testing.T, store *StateStore, connection *pgx.Conn) *StateStore {
	t.Helper()
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_") {
		t.Fatal("内容RLS测试必须使用隔离schema")
	}
	quoted, role := pgx.Identifier{schema}.Sanitize(), pgx.Identifier{schema + "_content_rls"}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA `+quoted+` TO `+role+`;GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA `+quoted+` TO `+role); err != nil {
		t.Fatal("无法准备非超级用户内容连接")
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error("隔离内容角色清理失败")
		}
	})
	config := store.pool.Config()
	config.AfterConnect = func(ctx context.Context, connection *pgx.Conn) error {
		_, err := connection.Exec(ctx, `SET search_path TO `+quoted+`,public;SET ROLE `+role)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("非超级用户内容连接失败")
	}
	limited := &StateStore{pool: pool}
	t.Cleanup(limited.Close)
	return limited
}

func TestContentCommandsCreationRollsBackEveryWrite(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_work", RequestKey: "content-rollback-create", WorkInput: &content.CreateWorkInput{Title: "所有写入必须一起提交"}})
	for _, target := range []struct{ table, operation string }{{"media_access_resources", "INSERT"}, {"generated_file_intents", "UPDATE"}, {"works", "INSERT"}, {"books", "INSERT"}, {"editor_documents", "INSERT"}, {"editor_revisions", "INSERT"}, {"user_activity_events", "INSERT"}, {"content_command_receipts", "INSERT"}, {"audit_logs", "INSERT"}, {"application_state", "UPDATE"}, {"application_state_commits", "INSERT"}} {
		t.Run(target.table, func(t *testing.T) {
			installContentCommandFailure(t, connection, target.table, target.operation)
			before := contentCommandRows(t, connection)
			_, err := store.ApplyContentCommand(ctx, actor, input, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated content rollback") || store.pendingCommit != nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("内容失败留下作品、文档、历史、封面权限、审计或原回执", target.table, err)
			}
		})
	}
	if _, err := store.ApplyContentCommand(ctx, actor, input, runtime); err != nil {
		t.Fatal("明确回滚后原封面和请求不能显式重试", err)
	}
}

func TestContentCommandsCharacterRollbackReuseAndForeignReferences(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createContentCommandWork(t, store, actor, "content-character-integrity-work")
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "add_character", RequestKey: "content-character-rollback", WorkID: created.WorkID, CharacterInput: &content.CreateCharacterInput{Name: "原角色库来源"}})
	for _, target := range []struct{ table, operation string }{{"library_characters", "INSERT"}, {"book_characters", "INSERT"}, {"books", "UPDATE"}, {"works", "UPDATE"}, {"media_access_references", "INSERT"}, {"content_command_receipts", "INSERT"}, {"application_state_commits", "INSERT"}} {
		t.Run(target.table, func(t *testing.T) {
			installContentCommandFailure(t, connection, target.table, target.operation)
			before := contentCommandRows(t, connection)
			_, err := store.ApplyContentCommand(ctx, actor, input, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated content rollback") || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("角色创建失败留下部分设定、角色库、素材或回执", target.table, err)
			}
		})
	}
	character, err := store.ApplyContentCommand(ctx, actor, input, runtime)
	if err != nil {
		t.Fatal(err)
	}
	other := createContentCommandWork(t, store, actor, "content-character-second-work")
	reused, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "use_library_character", RequestKey: "content-character-reuse", WorkID: other.WorkID, CharacterID: character.CharacterID}, content.CommandRuntime{})
	if err != nil || reused.CharacterID == character.CharacterID || reused.Character.SourceLibraryID != character.CharacterID {
		t.Fatal("角色复用没有保留独立角色身份和真实来源", err)
	}
	var useCount int
	if err := connection.QueryRow(ctx, `SELECT use_count FROM library_characters WHERE id=$1`, character.CharacterID).Scan(&useCount); err != nil || useCount != 2 {
		t.Fatal("角色复用没有使用当前实际引用计数", err)
	}
	before := contentCommandRows(t, connection)
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "use_library_character", RequestKey: "content-character-reuse", WorkID: other.WorkID, CharacterID: character.CharacterID}, content.CommandRuntime{}); err != nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("原复用请求再次增加角色或库计数", err)
	}
	for name, patch := range map[string]content.BookPatch{
		"another_work_character": {Characters: &[]content.Character{{ID: character.CharacterID, Name: "不能接管另一作品角色"}}},
		"another_work_page":      {Shots: &[]content.Shot{{ID: "content-foreign-page-shot", PageID: created.Document.Pages[0].ID}}},
		"different_source":       {Characters: &[]content.Character{{ID: reused.CharacterID, Name: "不能更换来源"}}},
	} {
		_, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_book", RequestKey: "content-invalid-" + name, WorkID: other.WorkID, BookPatch: &patch}, content.CommandRuntime{})
		if err == nil {
			t.Fatal("无效引用被接受", name)
		}
		requireCommandBusinessError(t, err, 400)
		if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
			t.Fatal("无效角色或分镜输入留下部分创作设定", name)
		}
	}
	t.Run("delete_rollback", func(t *testing.T) {
		installContentCommandFailure(t, connection, "book_characters", "DELETE")
		_, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_character", RequestKey: "content-delete-character", WorkID: other.WorkID, CharacterID: reused.CharacterID}, content.CommandRuntime{})
		if err == nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
			t.Fatal("删除角色失败未恢复原设定和引用", err)
		}
	})
	deleted, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_character", RequestKey: "content-delete-character", WorkID: other.WorkID, CharacterID: reused.CharacterID}, content.CommandRuntime{})
	if err != nil || len(deleted.Book.Characters) != 0 {
		t.Fatal("合法删除角色没有移除作品中的实例", err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM library_characters WHERE id=$1`, character.CharacterID).Scan(&useCount); err != nil || useCount != 1 {
		t.Fatal("删除实例误删了独立角色库来源", err)
	}
}

func TestContentCommandsCurrentAdministratorAndTeacherAuthority(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{AdminID: "admin", Role: "finance", DisplayName: "传入的伪造名称", TokenID: "admin-session-access", RequestID: "content-actual-request-id"}
	subtitle := "管理员只修改目标作品元数据"
	input := content.Command{Operation: "patch_work", RequestKey: "content-admin-original", WorkID: "private-work", WorkPatch: &content.WorkPatch{Subtitle: &subtitle}}
	result, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || result.Work.Subtitle != subtitle {
		t.Fatal("当前SQL权限未覆盖传入的旧角色", err)
	}
	var auditName, requestID string
	if err := connection.QueryRow(ctx, `SELECT actor_name,request_id FROM audit_logs WHERE action='content.patch_work'`).Scan(&auditName, &requestID); err != nil || auditName == actor.DisplayName || requestID != actor.RequestID {
		t.Fatal("内容审计未使用真实管理员和传输requestId", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='auditor' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	before := contentCommandRows(t, connection)
	_, err = store.LoadContentCommand(ctx, actor, input.RequestKey)
	requireCommandBusinessError(t, err, 401)
	actor.TokenID, actor.Role = "", "super_admin"
	_, err = store.LoadContentCommand(ctx, actor, input.RequestKey)
	requireCommandBusinessError(t, err, 403)
	_, err = store.PrepareContentCommand(ctx, actor, input)
	requireCommandBusinessError(t, err, 403)
	_, err = store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 403)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("权限丢失后原请求恢复仍写入或泄露旧正文")
	}
	teacher := identity.Actor{UserID: "teacher", OrganizationID: "org-a", TokenID: "teacher-session-access", Role: "super_admin"}
	teacherInput, runtime := prepareContentCommandArtifact(t, store, teacher, content.Command{Operation: "create_work", RequestKey: "content-current-teacher", WorkInput: &content.CreateWorkInput{Title: "教师真实归属作品"}})
	created, err := store.ApplyContentCommand(ctx, teacher, teacherInput, runtime)
	if err != nil || created.Work.OwnerID != teacher.UserID || runtime.Artwork.OrganizationID != "org-a" {
		t.Fatal("教师创建没有取当前SQL作者和机构", err)
	}
	orgActor := identity.Actor{AdminID: "org-admin", OrganizationID: "org-a", TokenID: "org-session-access"}
	if _, err := store.LoadMediaResource(ctx, media.AccessPrincipal{Kind: media.AccessOrg, Actor: orgActor}, media.ResourceArtwork, runtime.Artwork.ID); err != nil {
		t.Fatal("当前机构缺少教师作品实际媒体引用", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE org_members SET status='disabled' WHERE id='teacher-member'`); err != nil {
		t.Fatal(err)
	}
	before = contentCommandRows(t, connection)
	_, err = store.LoadContentCommand(ctx, teacher, teacherInput.RequestKey)
	requireCommandBusinessError(t, err, 401)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("已失效的教师成员读取原请求改变了业务状态")
	}
}

func TestContentCommandsCrossInstanceOriginalAndVersionConcurrency(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	replica, err := OpenStateStore(ctx, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema)
	if err != nil {
		t.Fatal("第二内容实例连接失败")
	}
	t.Cleanup(replica.Close)
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_work", RequestKey: "content-concurrent-original", WorkInput: &content.CreateWorkInput{Title: "同一原请求只创建一次"}})
	results, failures := make([]*content.CommandResult, 2), make([]error, 2)
	start, group := make(chan struct{}), sync.WaitGroup{}
	for index, writer := range []*StateStore{store, replica} {
		group.Add(1)
		go func(index int, writer *StateStore) {
			defer group.Done()
			<-start
			results[index], failures[index] = writer.ApplyContentCommand(ctx, actor, input, runtime)
		}(index, writer)
	}
	close(start)
	group.Wait()
	if failures[0] != nil || failures[1] != nil || !projectionEqual(results[0], results[1]) {
		t.Fatal("两个实例重复创建原请求或不能还原原结果", failures)
	}
	var receipts, revisions int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM content_command_receipts WHERE request_key=$1),(SELECT count(*) FROM editor_revisions WHERE work_id=$2)`, input.RequestKey, results[0].WorkID).Scan(&receipts, &revisions); err != nil || receipts != 1 || revisions != 1 {
		t.Fatal("并发原创建增加了额外回执或历史", err)
	}
	start, group = make(chan struct{}), sync.WaitGroup{}
	for index, writer := range []*StateStore{store, replica} {
		group.Add(1)
		go func(index int, writer *StateStore) {
			defer group.Done()
			<-start
			title := []string{"并发作者标题一", "并发作者标题二"}[index]
			_, failures[index] = writer.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_work", RequestKey: []string{"content-version-one", "content-version-two"}[index], WorkID: results[0].WorkID, ExpectedUpdatedAt: &results[0].Work.UpdatedAt, WorkPatch: &content.WorkPatch{Title: &title}}, content.CommandRuntime{})
		}(index, writer)
	}
	close(start)
	group.Wait()
	successes, conflicts := 0, 0
	for _, err := range failures {
		var business *apperr.Error
		if err == nil {
			successes++
		} else if errors.As(err, &business) && business.Status == 409 {
			conflicts++
		} else {
			t.Fatal("并发当前版本返回非预期错误", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatal("两个实例用相同旧版本覆盖了彼此", failures)
	}
	before := contentCommandRows(t, connection)
	if replay, err := replica.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{}); err != nil || !projectionEqual(replay, results[0]) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("后续版本更新后原创建结果发生变化", err)
	}
}

func TestContentCommandsExactOriginalVersionAndReadDuringRateLimit(t *testing.T) {
	store, connection, body := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	works := body["works"].(map[string]*content.Work)
	actual := time.Now().UTC().Truncate(time.Microsecond).Add(187 * time.Nanosecond)
	works["private-work"].UpdatedAt = actual
	if err := store.Save(ctx, 1, encodeIdentityFixture(t, body)); err != nil {
		t.Fatal(err)
	}
	subtitle := "只接受精确来源版本"
	before := contentCommandRows(t, connection)
	for _, expected := range []time.Time{actual.Truncate(time.Microsecond), actual.Add(time.Nanosecond)} {
		_, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_work", RequestKey: "content-wrong-nanosecond", WorkID: "private-work", ExpectedUpdatedAt: &expected, WorkPatch: &content.WorkPatch{Subtitle: &subtitle}}, content.CommandRuntime{})
		requireCommandBusinessError(t, err, 409)
		if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
			t.Fatal("同微秒的不同来源版本被当成当前版本")
		}
	}
	input := content.Command{Operation: "patch_work", RequestKey: "content-exact-version-original", WorkID: "private-work", ExpectedUpdatedAt: &actual, WorkPatch: &content.WorkPatch{Subtitle: &subtitle}}
	original, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil {
		t.Fatal("精确原版本不能继续修改", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE users SET rate_limited_until=clock_timestamp()+interval '1 hour',rate_limit_reason='隔离创作限流' WHERE id=$1`, actor.UserID); err != nil {
		t.Fatal(err)
	}
	before = contentCommandRows(t, connection)
	read, err := store.LoadContentCommand(ctx, actor, input.RequestKey)
	if err != nil || !projectionEqual(read, original) {
		t.Fatal("创作限流期间无法只读核对原成功结果", err)
	}
	plan, err := store.PrepareContentCommand(ctx, actor, input)
	if err != nil || plan.Result == nil || plan.Artwork != nil || !projectionEqual(plan.Result, original) {
		t.Fatal("原准备请求在限流期间生成新文件或无法核对", err)
	}
	if replay, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{}); err != nil || !projectionEqual(replay, original) {
		t.Fatal("原回执核对被创作限流误阻断", err)
	}
	_, err = store.PrepareContentCommand(ctx, actor, content.Command{Operation: "create_work", RequestKey: "content-limited-new-work", WorkInput: &content.CreateWorkInput{Title: "限流应阻止新封面准备"}})
	requireCommandBusinessError(t, err, 429)
	input.RequestKey = "content-limited-new-patch"
	input.ExpectedUpdatedAt = nil
	_, err = store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 429)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("原查询或被限流的新写入产生了部分提交")
	}
}

func TestContentCommandsUnknownCommitUsesExactOriginalReceipt(t *testing.T) {
	for _, beforeCommit := range []bool{true, false} {
		t.Run(map[bool]string{true: "发送失败", false: "成功响应丢失"}[beforeCommit], func(t *testing.T) {
			store, connection, _ := openDirectoryFixture(t)
			ctx := context.Background()
			var schema string
			if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
				t.Fatal(err)
			}
			fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, beforeCommit)
			actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
			input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_work", RequestKey: "content-unknown-create", WorkInput: &content.CreateWorkInput{Title: "仅按原提交证据核对"}})
			armed.Store(true)
			_, err := fault.ApplyContentCommand(ctx, actor, input, runtime)
			var unknown *StateCommitUnconfirmedError
			if !errors.As(err, &unknown) || armed.Load() || fault.pendingCommit == nil {
				t.Fatal("真实COMMIT协议故障未保留未确认状态", err)
			}
			before := contentCommandRows(t, connection)
			if _, err := fault.ApplyContentCommand(ctx, actor, input, runtime); !errors.As(err, &unknown) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("未确认原事务就自动重复写入内容", err)
			}
			subtitle := "另一实例已提交后续修改"
			if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_work", RequestKey: "content-later-replica", WorkID: "first-work", WorkPatch: &content.WorkPatch{Subtitle: &subtitle}}, content.CommandRuntime{}); err != nil {
				t.Fatal(err)
			}
			resolution, err := fault.ResolvePendingCommit(ctx)
			if err != nil || !resolution.Known || resolution.Committed == beforeCommit {
				t.Fatal("后续提交后不能按精确原回执恢复结果", resolution, err)
			}
			original, err := fault.LoadContentCommand(ctx, actor, input.RequestKey)
			if err != nil || beforeCommit && original != nil || !beforeCommit && original == nil {
				t.Fatal("原请求只读结果与实际提交不一致", err)
			}
			if !beforeCommit {
				before = contentCommandRows(t, connection)
			}
			replayed, err := fault.ApplyContentCommand(ctx, actor, input, runtime)
			if err != nil || replayed.Document.Revision != 1 || !beforeCommit && !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("显式核对后重复创建封面、文档或历史", err)
			}
			var count int
			if err := connection.QueryRow(ctx, `SELECT count(*) FROM content_command_receipts WHERE request_key=$1`, input.RequestKey).Scan(&count); err != nil || count != 1 {
				t.Fatal("COMMIT恢复留下重复原结果", err)
			}
		})
	}
}

func TestContentCommandsBackfillPreservesOriginalResultAndSourceTime(t *testing.T) {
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
	body := statisticsFixtureBody(t)
	works := body["works"].(map[string]*content.Work)
	beforeWork := *works["private-work"]
	at := time.Now().UTC().Truncate(time.Microsecond).Add(321 * time.Nanosecond)
	subtitle := "原内存命令完成的副标题"
	patch := content.WorkPatch{Subtitle: &subtitle, ExpectedUpdatedAt: &beforeWork.UpdatedAt}
	input, err := content.NormalizeCommand(content.Command{Operation: "patch_work", RequestKey: "content-memory-backfill-original", WorkID: beforeWork.ID, WorkPatch: &patch})
	if err != nil {
		t.Fatal(err)
	}
	next, err := content.PrepareWorkPatch(beforeWork, patch, at)
	if err != nil {
		t.Fatal(err)
	}
	works[next.ID] = &next
	digest, err := content.CommandDigest(input)
	if err != nil {
		t.Fatal(err)
	}
	original := content.StoredCommand{CommandResult: content.CommandResult{RequestKey: input.RequestKey, Operation: input.Operation, WorkID: next.ID, Work: &next, Changed: true, UpdatedAt: next.UpdatedAt}, ActorKind: "user", ActorID: "owner", OwnerID: "owner", Digest: digest, WorkIDs: []string{next.ID}}
	body["contentCommands"] = map[string]content.StoredCommand{contentCommandKey("user", "owner", input.RequestKey): original}
	payload := encodeIdentityFixture(t, body)
	if err := store.InitializeEditorProjection(ctx, 1, payload); err != nil {
		t.Fatal("原内存命令回填失败", err)
	}
	before := contentCommandRows(t, connection)
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	replay, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(replay, original.CommandResult) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("回填后的原输入重复修改内容或丢失原精度", err)
	}
	var source []byte
	if err := connection.QueryRow(ctx, `SELECT source_timestamps FROM works WHERE id=$1`, next.ID).Scan(&source); err != nil {
		t.Fatal(err)
	}
	metadata, err := readSourceTimestamps(source)
	if err != nil || metadata.Values["updated_at"] == nil || !metadata.Values["updated_at"].Equal(next.UpdatedAt) {
		t.Fatal("回填丢失原命令纳秒来源时间", err)
	}
	for _, statement := range []string{`UPDATE content_command_receipts SET result=result`, `DELETE FROM content_command_receipts`} {
		if _, err := connection.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), "immutable") {
			t.Fatal("原内容回执可被修改或无范围删除", err)
		}
	}
	version, snapshot, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var damaged map[string]json.RawMessage
	if err := json.Unmarshal(snapshot, &damaged); err != nil {
		t.Fatal(err)
	}
	delete(damaged, "contentCommands")
	encoded, _ := json.Marshal(damaged)
	if err := store.Save(ctx, version, encoded); err == nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("兼容保存静默丢失仍存在作品的原请求", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE application_state SET payload=payload-'contentCommands',content_command_projection_version=0`); err != nil {
		t.Fatal(err)
	}
	version, snapshot, err = store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before = contentCommandRows(t, connection)
	if err := store.InitializeEditorProjection(ctx, version, snapshot); err == nil || !strings.Contains(err.Error(), "discard original SQL evidence") || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("启动回填丢失了SQL中额外的原回执", err)
	}
}

func TestContentCommandsRealRLSAndMigrationEvidenceProtection(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	body, err := os.ReadFile("../../../db/migrations/000072_content_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(body), "-- +goose Down")
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, parts[1]); err != nil {
		t.Fatal("空回执的合法降级失败", err)
	}
	if _, err := tx.Exec(ctx, parts[0]); err != nil {
		t.Fatal("内容命令迁移重新升级失败", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	limited := contentCommandRestrictedStore(t, store, connection)
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createContentCommandWork(t, limited, actor, "content-real-rls-created")
	if read, err := limited.LoadContentCommand(ctx, actor, "content-real-rls-created"); err != nil || read.WorkID != created.WorkID {
		t.Fatal("非超级用户不能查询本人真实原回执", err)
	}
	var count int
	if err := limited.pool.QueryRow(ctx, `SELECT count(*) FROM content_command_receipts`).Scan(&count); err != nil || count != 0 {
		t.Fatal("没有当前身份上下文仍可读私有回执", err)
	}
	_, err = limited.ApplyContentCommand(ctx, identity.Actor{UserID: "foreign"}, content.Command{Operation: "duplicate_work", RequestKey: "content-foreign-rls-copy", WorkID: created.WorkID}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 404)
	foreignExhibitionTx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := foreignExhibitionTx.Exec(ctx, `ALTER TABLE org_exhibitions DISABLE TRIGGER org_exhibitions_command_guard`); err != nil {
		_ = foreignExhibitionTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := foreignExhibitionTx.Exec(ctx, `INSERT INTO org_exhibitions(id,organization_id,title,work_ids,start_at,end_at) VALUES('content-foreign-exhibition','org-b','另一机构仍在引用',$1,clock_timestamp(),clock_timestamp()+interval '1 hour')`, []string{created.WorkID}); err != nil {
		_ = foreignExhibitionTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := foreignExhibitionTx.Exec(ctx, `ALTER TABLE org_exhibitions ENABLE TRIGGER org_exhibitions_command_guard`); err != nil {
		_ = foreignExhibitionTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := foreignExhibitionTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_work", RequestKey: "content-real-rls-delete", WorkID: created.WorkID}, content.CommandRuntime{}); err != nil {
		t.Fatal(err)
	}
	before := contentCommandRows(t, connection)
	_, err = limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "purge_work", RequestKey: "content-real-rls-purge", WorkID: created.WorkID}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("RLS隐藏了另一机构展映引用或留下删除部分结果")
	}
	foreignExhibitionTx, err = connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := foreignExhibitionTx.Exec(ctx, `ALTER TABLE org_exhibitions DISABLE TRIGGER org_exhibitions_command_guard`); err != nil {
		_ = foreignExhibitionTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := foreignExhibitionTx.Exec(ctx, `DELETE FROM org_exhibitions WHERE id='content-foreign-exhibition'`); err != nil {
		_ = foreignExhibitionTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := foreignExhibitionTx.Exec(ctx, `ALTER TABLE org_exhibitions ENABLE TRIGGER org_exhibitions_command_guard`); err != nil {
		_ = foreignExhibitionTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := foreignExhibitionTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `INSERT INTO org_featured_works(organization_id,work_id,sort,featured_at) VALUES('org-b',$1,1,clock_timestamp())`, created.WorkID); err != nil {
		t.Fatal(err)
	}
	purged, err := limited.ApplyContentCommand(ctx, actor, content.Command{Operation: "purge_work", RequestKey: "content-real-rls-purge", WorkID: created.WorkID}, content.CommandRuntime{})
	if err != nil || !purged.Purged {
		t.Fatal("非超级用户合法purge不能清理精确作品引用", err)
	}
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM org_featured_works WHERE work_id=$1`, created.WorkID).Scan(&count); err != nil || count != 0 {
		t.Fatal("合法purge遗留其他机构目标推荐引用", err)
	}
	before = contentCommandRows(t, connection)
	tx, err = connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, parts[1]); err == nil || !strings.Contains(err.Error(), "discard original request evidence") {
		t.Fatal("有损降级没有保留原内容结果", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("失败降级丢失purge原回执或作品证据")
	}
}

func TestContentCommandsWorkTypesKeepExistingInitialization(t *testing.T) {
	store, _, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	for _, kind := range []string{content.WorkTypeVideo, content.WorkTypeCard, content.WorkTypeImage, content.WorkTypeAudio} {
		t.Run(kind, func(t *testing.T) {
			input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_work", RequestKey: "content-type-" + kind, WorkInput: &content.CreateWorkInput{Type: kind}})
			created, err := store.ApplyContentCommand(ctx, actor, input, runtime)
			if err != nil || created.Work.Type != kind || created.Book != nil || created.Document != nil || created.Work.Title != content.DefaultWorkTitle(kind) {
				t.Fatal("作品类型改变了原初始化边界", kind, err)
			}
			if kind == content.WorkTypeVideo && (created.Video == nil || created.Video.SubtitleFontSize != 42 || created.Video.SubtitlePosition != "bottom" || created.Video.Genre != "成长故事") {
				t.Fatal("视频通用创建没有保留原字体和创作默认")
			}
			if kind == content.WorkTypeCard && created.CardSet != nil {
				t.Fatal("通用卡牌作品创建凭空新增了主题或卡牌套组")
			}
			copy, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "duplicate_work", RequestKey: "content-type-copy-" + kind, WorkID: created.WorkID}, content.CommandRuntime{})
			if err != nil || copy.WorkID == created.WorkID || copy.Work.PageCount != created.Work.PageCount || copy.Work.CoverURL != created.Work.CoverURL {
				t.Fatal("通用作品复制丢失原页数、封面或类型", err)
			}
		})
	}
}

func TestContentCommandsPurgeRemovesOnlyTargetReadingProgress(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	publication, err := store.PublishWorkCommand(ctx, actor, "private-work", community.PublicationOptions{RequestKey: "content-progress-publication"}, false)
	if err != nil {
		t.Fatal(err)
	}
	version, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(payload, &body); err != nil {
		t.Fatal(err)
	}
	progress := map[string]map[string]*community.ReadingProgress{
		"owner":   {publication.Publication.ID: {UserID: "owner", PublicationID: publication.Publication.ID, TotalPages: 1, UpdatedAt: time.Now().UTC()}, "first-work-publication": {UserID: "owner", PublicationID: "first-work-publication", TotalPages: 1, ProgressPercent: 100, UpdatedAt: time.Now().UTC()}},
		"foreign": {publication.Publication.ID: {UserID: "foreign", PublicationID: publication.Publication.ID, TotalPages: 1, UpdatedAt: time.Now().UTC()}},
	}
	body["readingProgress"], _ = json.Marshal(progress)
	encoded, _ := json.Marshal(body)
	if err := store.Save(ctx, version, encoded); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_work", RequestKey: "content-progress-delete", WorkID: "private-work"}, content.CommandRuntime{}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "purge_work", RequestKey: "content-progress-purge", WorkID: "private-work"}, content.CommandRuntime{}); err != nil {
		t.Fatal(err)
	}
	_, payload, err = store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var current struct {
		Progress map[string]map[string]*community.ReadingProgress `json:"readingProgress"`
	}
	if err := json.Unmarshal(payload, &current); err != nil || current.Progress["owner"][publication.Publication.ID] != nil || current.Progress["foreign"][publication.Publication.ID] != nil || !projectionEqual(current.Progress["owner"]["first-work-publication"], progress["owner"]["first-work-publication"]) {
		t.Fatal("purge未精确清理所有读者目标进度或误删其他作品进度", err)
	}
	var count int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM publication_reading_progress WHERE publication_id=$1`, publication.Publication.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("purge遗留SQL原阅读进度", err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("purge后的兼容回填重新生成已移除进度", err)
	}
}
