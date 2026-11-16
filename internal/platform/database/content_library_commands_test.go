package database

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func createLibraryCommandFixtureCharacter(t *testing.T, store *StateStore, actor identity.Actor, key string) *content.CommandResult {
	t.Helper()
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_library_character", RequestKey: key, LibraryInput: &content.LibraryCharacterInput{Name: "作者原创角色", Category: "作者分类", Role: "主角", Age: "八岁", Gender: "自定义性别", Appearance: "作者原创外形", Style: "作者自定义画风", Prompt: "保留作者原提示词", Actions: []string{"挥手", "阅读"}, Expressions: []string{"微笑", "好奇"}}})
	result, err := store.ApplyContentCommand(context.Background(), actor, input, runtime)
	if err != nil || result == nil || result.LibraryCharacter == nil || result.LibraryCharacter.OwnerID != actor.UserID {
		t.Fatal("角色库创建没有使用当前SQL作者或受保护形象", err)
	}
	return result
}

func prepareLibraryCommand(t *testing.T, store *StateStore, actor identity.Actor, input content.Command) (content.Command, content.CommandRuntime) {
	t.Helper()
	plan, err := store.PrepareContentCommand(context.Background(), actor, input)
	if err != nil || plan == nil || plan.Result != nil || plan.Artwork != nil {
		t.Fatal("角色来源准备没有读取当前SQL版本", err)
	}
	return plan.Command, content.CommandRuntime{LibraryUpdatedAt: plan.LibraryUpdatedAt}
}

func TestLibraryCommandsSQLPreserveAuthorHistoryAndOriginalResults(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createLibraryCommandFixtureCharacter(t, store, actor, "library-original-create")
	original := *created.LibraryCharacter
	versions, err := store.LoadCharacterVersions(ctx, actor.UserID, original.ID)
	if err != nil || len(versions) != 1 || !projectionEqual(versions[0].Snapshot, original) {
		t.Fatal("角色初始版本没有冻结完整作者字段", err)
	}
	first := versions[0]
	if _, err := connection.Exec(ctx, `CREATE FUNCTION keep_library_original_media_refs() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF OLD.source_type='characterVersions' AND EXISTS(SELECT 1 FROM library_character_versions WHERE id=OLD.source_id AND version=1) THEN RAISE EXCEPTION 'original library history media must not be rewritten'; END IF; RETURN OLD; END $$; CREATE TRIGGER keep_library_original_media_refs BEFORE DELETE OR UPDATE ON media_access_references FOR EACH ROW EXECUTE FUNCTION keep_library_original_media_refs()`); err != nil {
		t.Fatal("无法保护原角色历史引用证据")
	}
	input := content.LibraryCharacterInput{Name: "修改后的作者角色", Category: original.Category, Role: "配角", Age: "九岁", Gender: original.Gender, Appearance: "修改后外形", Style: "修改后的作者画风", Prompt: "作者第二版提示词", RefImageURL: original.ImageURL, Actions: []string{"站立", "阅读"}, Expressions: []string{"坚定"}}
	command, runtime := prepareLibraryCommand(t, store, actor, content.Command{Operation: "patch_library_character", RequestKey: "library-original-patch", CharacterID: original.ID, LibraryInput: &input, ExpectedUpdatedAt: &original.UpdatedAt})
	patched, err := store.ApplyContentCommand(ctx, actor, command, runtime)
	if err != nil || patched.LibraryCharacter == nil || patched.LibraryCharacter.Version != 2 || patched.LibraryCharacter.ImageURL != original.ImageURL || !patched.LibraryCharacter.CreatedAt.Equal(original.CreatedAt) {
		t.Fatal("角色修改没有保留形象、身份和创建时间", err)
	}
	frozenPatch := *patched.LibraryCharacter
	command, runtime = prepareLibraryCommand(t, store, actor, content.Command{Operation: "restore_library_character", RequestKey: "library-original-restore", CharacterID: original.ID, VersionID: first.ID, ExpectedUpdatedAt: &frozenPatch.UpdatedAt})
	restored, err := store.ApplyContentCommand(ctx, actor, command, runtime)
	if err != nil || restored.LibraryCharacter == nil || restored.LibraryCharacter.Version != 3 || restored.LibraryCharacter.Name != original.Name || restored.LibraryCharacter.Prompt != original.Prompt || restored.LibraryCharacter.Style != original.Style {
		t.Fatal("历史恢复没有使用原作者快照并递增版本", err)
	}
	versions, err = store.LoadCharacterVersions(ctx, actor.UserID, original.ID)
	if err != nil || len(versions) != 3 || !projectionEqual(versions[2], first) || !projectionEqual(versions[1].Snapshot, frozenPatch) {
		t.Fatal("恢复改写了原历史或丢失第二版完整字段", err)
	}
	for key, expected := range map[string]*content.CommandResult{"library-original-create": created, "library-original-patch": patched, "library-original-restore": restored} {
		result, err := store.LoadContentCommand(ctx, actor, key)
		if err != nil || !projectionEqual(result, expected) {
			t.Fatal("角色原回执被当前版本覆盖", err)
		}
	}
	if _, err := connection.Exec(ctx, `UPDATE library_characters SET name='SQL当前作者名称',prompt='SQL当前作者提示词' WHERE id=$1`, original.ID); err != nil {
		t.Fatal("无法准备非缓存当前作者字段")
	}
	command, runtime = prepareLibraryCommand(t, store, actor, content.Command{Operation: "duplicate_library_character", RequestKey: "library-independent-copy", CharacterID: original.ID})
	duplicate, err := store.ApplyContentCommand(ctx, actor, command, runtime)
	if err != nil || duplicate.LibraryCharacter == nil || duplicate.CharacterID == original.ID || duplicate.LibraryCharacter.Name != "SQL当前作者名称 副本" || duplicate.LibraryCharacter.Prompt != "SQL当前作者提示词" || duplicate.LibraryCharacter.ImageURL != original.ImageURL || duplicate.LibraryCharacter.UseCount != 0 || duplicate.LibraryCharacter.Version != 1 {
		t.Fatal("独立副本读取了旧缓存或丢失作者形象和设定", err)
	}
	before := contentCommandRows(t, connection)
	replay, err := store.ApplyContentCommand(ctx, actor, command, content.CommandRuntime{})
	if err != nil || !projectionEqual(replay, duplicate) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("原复制请求生成了第二份角色、历史或审计", err)
	}
	if result, err := store.LoadContentCommand(ctx, identity.Actor{UserID: "foreign"}, command.RequestKey); err != nil || result != nil {
		t.Fatal("角色原结果没有隔离其他作者")
	}
	_, err = store.ApplyContentCommand(ctx, identity.Actor{UserID: "foreign"}, content.Command{Operation: "duplicate_library_character", RequestKey: "foreign-library-copy", CharacterID: original.ID}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 404)
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := setOwnerContext(ctx, tx, actor.UserID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE library_character_versions SET label='非法改写原历史' WHERE id=$1`, first.ID); err == nil {
		t.Fatal("兼容投影绕过了角色历史不可变保护")
	}
	_ = tx.Rollback(ctx)
	if _, err := connection.Exec(ctx, `DROP TRIGGER keep_library_original_media_refs ON media_access_references; DROP FUNCTION keep_library_original_media_refs()`); err != nil {
		t.Fatal(err)
	}
	command, runtime = prepareLibraryCommand(t, store, actor, content.Command{Operation: "delete_library_character", RequestKey: "library-delete-tombstone", CharacterID: original.ID})
	deleted, err := store.ApplyContentCommand(ctx, actor, command, runtime)
	if err != nil || deleted.LibraryCharacter != nil || deleted.CharacterID != original.ID || !deleted.Purged {
		t.Fatal("角色删除没有保留纯删除回执", err)
	}
	for _, key := range []string{"library-original-create", "library-original-patch", "library-original-restore"} {
		if value, err := store.LoadContentCommand(ctx, actor, key); err != nil || value != nil {
			t.Fatal("删除后原角色快照仍保留或清理报错", err)
		}
	}
	if value, err := store.LoadContentCommand(ctx, actor, "library-independent-copy"); err != nil || !projectionEqual(value, duplicate) {
		t.Fatal("删除来源角色误删了独立副本的原回执", err)
	}
	before = contentCommandRows(t, connection)
	if value, err := store.ApplyContentCommand(ctx, actor, command, content.CommandRuntime{}); err != nil || !projectionEqual(value, deleted) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("删除原请求重试没有使用原删除回执", err)
	}
	var characters, history, image int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM library_characters WHERE id=$1),(SELECT count(*) FROM library_character_versions WHERE character_id=$1),(SELECT count(*) FROM media_access_resources WHERE kind='artwork' AND metadata->>'url'=$2)`, original.ID, original.ImageURL).Scan(&characters, &history, &image); err != nil || characters != 0 || history != 0 || image != 1 {
		t.Fatal("合法角色删除未清精确历史或删除了副本仍使用的媒体")
	}
}

func TestLibraryCommandsSQLRejectStaleSourcesReferencesAndActiveGeneration(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createLibraryCommandFixtureCharacter(t, store, actor, "library-guard-create")
	character := created.LibraryCharacter
	input := content.LibraryCharacterInput{Name: "准备后仍需核对来源", Style: character.Style}
	command, runtime := prepareLibraryCommand(t, store, actor, content.Command{Operation: "patch_library_character", RequestKey: "library-stale-source", CharacterID: character.ID, LibraryInput: &input})
	if _, err := connection.Exec(ctx, `UPDATE library_characters SET updated_at=$2 WHERE id=$1`, character.ID, character.UpdatedAt.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	before := contentCommandRows(t, connection)
	_, err := store.ApplyContentCommand(ctx, actor, command, runtime)
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("来源版本冲突留下了历史、审计或兼容写入")
	}
	work := createContentCommandWork(t, store, actor, "library-reference-work")
	used, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "use_library_character", RequestKey: "library-real-book-source", CharacterID: character.ID, WorkID: work.WorkID}, content.CommandRuntime{})
	if err != nil || used.Character == nil || used.Character.SourceLibraryID != character.ID {
		t.Fatal("角色库没有被真实星页引用", err)
	}
	before = contentCommandRows(t, connection)
	_, err = store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_library_character", RequestKey: "library-refused-reference", CharacterID: character.ID}, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("有真实星页引用的拒绝留下了部分写入")
	}
	libraryRawDeleteMustFail(t, connection, actor.UserID, character.ID)
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_character", RequestKey: "library-release-reference", WorkID: work.WorkID, CharacterID: used.CharacterID}, content.CommandRuntime{}); err != nil {
		t.Fatal(err)
	}
	jobID := idgen.New("library-job")
	jobInput, _ := json.Marshal(map[string]any{"parameters": map[string]string{"characterId": character.ID}})
	if _, err := connection.Exec(ctx, `INSERT INTO generation_jobs(id,owner_id,capability,status,input,queue_name,idempotency_key) VALUES($1,$2,'character','queued',$3::jsonb,'ai',$1)`, jobID, actor.UserID, string(jobInput)); err != nil {
		t.Fatal("无法准备只存在SQL中的真实生成任务")
	}
	versions, err := store.LoadCharacterVersions(ctx, actor.UserID, character.ID)
	if err != nil || len(versions) == 0 {
		t.Fatal(err)
	}
	for _, status := range []string{"queued", "running"} {
		if _, err := connection.Exec(ctx, `UPDATE generation_jobs SET status=$2 WHERE id=$1`, jobID, status); err != nil {
			t.Fatal(err)
		}
		for _, operation := range []string{"patch_library_character", "restore_library_character", "delete_library_character"} {
			before = contentCommandRows(t, connection)
			_, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: operation, RequestKey: "library-active-" + status + "-" + operation, CharacterID: character.ID, VersionID: versions[0].ID, LibraryInput: &input}, content.CommandRuntime{})
			requireCommandBusinessError(t, err, 409)
			if !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
				t.Fatal("正在生成的角色操作留下部分事务")
			}
		}
		libraryRawDeleteMustFail(t, connection, actor.UserID, character.ID)
	}
	if _, err := connection.Exec(ctx, `UPDATE generation_jobs SET status='failed' WHERE id=$1`, jobID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_library_character", RequestKey: "library-after-terminal-job", CharacterID: character.ID}, content.CommandRuntime{}); err != nil {
		t.Fatal("已终态生成仍阻止合法角色删除", err)
	}
}

func libraryRawDeleteMustFail(t *testing.T, connection *pgx.Conn, ownerID, characterID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setOwnerContext(ctx, tx, ownerID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM library_characters WHERE id=$1`, characterID); err == nil {
		t.Fatal("兼容投影绕过了真实角色引用或生成保护")
	}
}

func TestLibraryCommandsSQLConcurrentOriginalCreationAndFailureAtomicity(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, store.pool.Config())
	if err != nil {
		t.Fatal("角色并发第二实例不可用")
	}
	t.Cleanup(pool.Close)
	replica := &StateStore{pool: pool}
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	original := content.Command{Operation: "create_library_character", RequestKey: "library-concurrent-original", LibraryInput: &content.LibraryCharacterInput{Name: "并发原请求角色", Prompt: "只允许一份作者内容"}}
	first, firstRuntime := prepareContentCommandArtifact(t, store, actor, original)
	second, secondRuntime := prepareContentCommandArtifact(t, replica, actor, original)
	type outcome struct {
		result *content.CommandResult
		err    error
	}
	results := make(chan outcome, 2)
	go func() {
		value, err := store.ApplyContentCommand(ctx, actor, first, firstRuntime)
		results <- outcome{value, err}
	}()
	go func() {
		value, err := replica.ApplyContentCommand(ctx, actor, second, secondRuntime)
		results <- outcome{value, err}
	}()
	one, two := <-results, <-results
	if one.err != nil || two.err != nil || one.result == nil || !projectionEqual(one.result, two.result) {
		t.Fatal("跨实例并发原角色创建没有返回同一份原结果")
	}
	var characters, history, receipts, registeredArtwork, committedFiles int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM library_characters WHERE id=$1),(SELECT count(*) FROM library_character_versions WHERE character_id=$1),(SELECT count(*) FROM content_command_receipts WHERE request_key=$2),(SELECT count(*) FROM media_access_resources WHERE kind='artwork' AND id=ANY($3::text[])),(SELECT count(*) FROM generated_file_intents WHERE resource_id=ANY($3::text[]) AND status='committed')`, one.result.CharacterID, original.RequestKey, []string{firstRuntime.Artwork.ID, secondRuntime.Artwork.ID}).Scan(&characters, &history, &receipts, &registeredArtwork, &committedFiles); err != nil || characters != 1 || history != 1 || receipts != 1 || registeredArtwork != 1 || committedFiles != 1 {
		t.Fatal("并发原请求额外登记了第二角色、历史、回执或形象")
	}
	fault, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_library_character", RequestKey: "library-create-atomic-failure", LibraryInput: &content.LibraryCharacterInput{Name: "必须整体回滚的角色"}})
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_library_creation_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated library create failure'; END $$; CREATE TRIGGER reject_library_creation_history BEFORE INSERT ON library_character_versions FOR EACH ROW EXECUTE FUNCTION reject_library_creation_history()`); err != nil {
		t.Fatal("角色创建原子失败注入不可用")
	}
	before := contentCommandRows(t, connection)
	result, err := store.ApplyContentCommand(ctx, actor, fault, runtime)
	if err == nil || result != nil || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("角色创建历史失败留下已登记形象、当前记录、回执或审计")
	}
}

func TestLibraryCommandsSQLJSONReadsZeroTimesInHistoricalTimezone(t *testing.T) {
	store, _, _ := openDirectoryFixture(t)
	ctx := context.Background()
	config := store.pool.Config()
	previousConnect := config.AfterConnect
	config.AfterConnect = func(ctx context.Context, connection *pgx.Conn) error {
		if previousConnect != nil {
			if err := previousConnect(ctx, connection); err != nil {
				return err
			}
		}
		_, err := connection.Exec(ctx, `SET TIME ZONE 'Asia/Shanghai'`)
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal("历史时区角色读取连接不可用")
	}
	t.Cleanup(pool.Close)
	reader := &StateStore{pool: pool}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setOwnerContext(ctx, tx, "owner", ""); err != nil {
		t.Fatal(err)
	}
	character := &content.LibraryCharacter{ID: "legacy-zero-time-library", OwnerID: "owner", Name: "旧零时间角色", Version: 1, CreatedAt: time.Now().UTC().Truncate(time.Microsecond).Add(123 * time.Nanosecond)}
	if err := syncLibraryCharacter(ctx, tx, character, false); err != nil {
		t.Fatal("旧角色零时间预置失败", err)
	}
	if err := syncLibraryVersions(ctx, tx, character, []*content.CharacterVersion{{ID: "legacy-zero-time-history", CharacterID: character.ID, Version: 1, Snapshot: *character}}); err != nil {
		t.Fatal("旧历史零时间预置失败", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	list, err := reader.LoadLibraryCharacters(ctx, "owner")
	if err != nil {
		t.Fatal("非UTC历史时区不能读取旧角色零时间", err)
	}
	found := false
	for _, value := range list {
		if value.ID == character.ID {
			found = value.CreatedAt.Equal(character.CreatedAt) && value.UpdatedAt.Equal(character.CreatedAt)
		}
	}
	if !found {
		t.Fatal("旧角色创建时间或更新时间回退口径丢失")
	}
	versions, err := reader.LoadCharacterVersions(ctx, "owner", character.ID)
	if err != nil || len(versions) != 1 || !versions[0].CreatedAt.IsZero() || !versions[0].Snapshot.UpdatedAt.IsZero() || !versions[0].Snapshot.CreatedAt.Equal(character.CreatedAt) {
		t.Fatal("非UTC历史时区无法保留旧版本内外层原零时间", err)
	}
}
