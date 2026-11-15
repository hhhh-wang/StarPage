package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/jackc/pgx/v5"
)

func contentCommandRows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "users", "admin_users", "sessions", "works", "series", "books", "book_characters", "book_shots", "library_characters", "library_character_versions", "video_projects", "video_shots", "card_sets", "cards", "editor_documents", "editor_revisions", "content_command_receipts", "media_access_resources", "media_access_references", "asset_references", "generated_file_intents", "publications", "publication_pages", "publication_reviews", "publication_reading_progress", "org_featured_works", "audit_logs", "user_activity_events"} {
		var body string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&body); err != nil {
			t.Fatal(err)
		}
		result[table] = body
	}
	return result
}

func prepareContentCommandArtifact(t *testing.T, store *StateStore, actor identity.Actor, input content.Command) (content.Command, content.CommandRuntime) {
	t.Helper()
	ctx := context.Background()
	plan, err := store.PrepareContentCommand(ctx, actor, input)
	if err != nil {
		t.Fatal("内容准备未核对当前SQL身份和来源", err)
	}
	if plan.Artwork == nil {
		return plan.Command, content.CommandRuntime{}
	}
	id := idgen.New("img")
	body := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="960"><rect width="1280" height="960" fill="#e1e7fb"/></svg>`)
	hash := sha256.Sum256(body)
	artwork := &content.CommandArtwork{ID: id, OwnerID: plan.Artwork.OwnerID, OrganizationID: plan.Artwork.OrganizationID, URL: "/artworks/" + id + ".svg", MimeType: "image/svg+xml", Hash: hex.EncodeToString(hash[:]), Size: int64(len(body)), CreatedAt: time.Now().UTC().Truncate(time.Microsecond), StorageKey: "state/artworks/" + id + ".svg"}
	file := media.GeneratedFile{StorageKey: artwork.StorageKey, Kind: "artwork", ResourceID: id, OwnerID: artwork.OwnerID, URL: artwork.URL, Hash: artwork.Hash, Size: artwork.Size}
	if _, err := store.PrepareGeneratedFiles(ctx, []media.GeneratedFile{file}); err != nil {
		t.Fatal("封面暂存登记失败", err)
	}
	location := filepath.Join(t.TempDir(), "cover.svg")
	if err := store.WriteGeneratedFile(ctx, file, func() error { return os.WriteFile(location, body, 0600) }); err != nil {
		t.Fatal("封面未在独立受保护写入口保存", err)
	}
	return plan.Command, content.CommandRuntime{Artwork: artwork, WorkUpdatedAt: plan.WorkUpdatedAt, BookUpdatedAt: plan.BookUpdatedAt}
}

func createContentCommandWork(t *testing.T, store *StateStore, actor identity.Actor, key string) *content.CommandResult {
	t.Helper()
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_work", RequestKey: key, WorkInput: &content.CreateWorkInput{Title: "直接事务星页", Theme: "保留作者原内容", Ratio: "4:3"}})
	result, err := store.ApplyContentCommand(context.Background(), actor, input, runtime)
	if err != nil || result.Work == nil || result.Book == nil || result.Document == nil {
		t.Fatal("当前SQL创建星页失败", err)
	}
	return result
}

func TestContentCommandsCreationSeriesOriginalRequestAndCurrentActor(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access", Role: "super_admin"}
	var currentNickname string
	if err := connection.QueryRow(ctx, `SELECT nickname FROM users WHERE id=$1`, actor.UserID).Scan(&currentNickname); err != nil {
		t.Fatal(err)
	}
	seriesInput, seriesRuntime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_series", RequestKey: "original-content-series", SeriesInput: &content.SeriesInput{Title: "当前SQL系列", Tags: []string{"读书", "读书"}}})
	series, err := store.ApplyContentCommand(ctx, actor, seriesInput, seriesRuntime)
	if err != nil || series.Series == nil || series.Series.OwnerID != actor.UserID {
		t.Fatal("新系列没有使用真实作者", err)
	}
	input, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "create_work", RequestKey: "original-content-work", WorkInput: &content.CreateWorkInput{Title: "直接创建的星页", SeriesID: series.SeriesID}})
	created, err := store.ApplyContentCommand(ctx, actor, input, runtime)
	if err != nil || created.Work.Type != "book" || created.Work.OwnerName != currentNickname || created.Document.Revision != 1 || len(created.Document.Pages) != 1 {
		t.Fatal("新作品文档或当前作者不准确", err)
	}
	before := contentCommandRows(t, connection)
	replay, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(replay, created) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("原创建请求又创建文档、封面、历史或审计", err)
	}
	loaded, err := store.LoadContentCommand(ctx, actor, input.RequestKey)
	if err != nil || !projectionEqual(loaded, created) {
		t.Fatal("原创建结果不能只读恢复", err)
	}
	foreign, err := store.LoadContentCommand(ctx, identity.Actor{UserID: "foreign"}, input.RequestKey)
	if err != nil || foreign != nil {
		t.Fatal("原请求没有按当前作者隔离", err)
	}
	changed := input
	copy := *input.WorkInput
	copy.Title = "另一个输入"
	changed.WorkInput = &copy
	_, err = store.ApplyContentCommand(ctx, actor, changed, content.CommandRuntime{})
	requireCommandBusinessError(t, err, 409)
	order := []string{created.WorkID, created.WorkID}
	ordered, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "reorder_series", RequestKey: "content-order", SeriesID: series.SeriesID, WorkOrder: order}, content.CommandRuntime{})
	if err != nil || len(ordered.Series.WorkOrder) != 1 || ordered.Series.WorkCount != 1 {
		t.Fatal("系列排序未沿用去重或真实作品计数", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE id='user-session'`); err != nil {
		t.Fatal(err)
	}
	_, err = store.LoadContentCommand(ctx, actor, input.RequestKey)
	requireCommandBusinessError(t, err, 401)
}

func TestContentCommandsBookCharacterAndDuplicatePreserveCurrentSource(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createContentCommandWork(t, store, actor, "content-created-for-copy")
	add, runtime := prepareContentCommandArtifact(t, store, actor, content.Command{Operation: "add_character", RequestKey: "content-character", WorkID: created.WorkID, CharacterInput: &content.CreateCharacterInput{Name: "作者角色", Actions: []string{"站立", "无效动作", "站立"}}})
	character, err := store.ApplyContentCommand(ctx, actor, add, runtime)
	if err != nil || character.Character == nil || len(character.Character.Actions) != 1 {
		t.Fatal("新增角色没有同步真实创作设定和动作字段", err)
	}
	story := "从当前SQL剧情读取中文内容"
	shots := []content.Shot{{ID: "content-test-shot", Title: "第一镜", PageID: created.Document.Pages[0].ID}}
	book, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "patch_book", RequestKey: "content-book-patch", WorkID: created.WorkID, BookPatch: &content.BookPatch{Story: &story, Shots: &shots, ExpectedUpdatedAt: &character.Book.UpdatedAt}}, content.CommandRuntime{})
	if err != nil || book.Book.Story != story || book.Book.StoryVersion != 1 {
		t.Fatal("剧情直接命令未保留版本或原分镜页序", err)
	}
	document, err := store.LoadDocument(ctx, actor.UserID, created.WorkID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects = append(document.Pages[0].Objects, editor.CanvasObject{ID: "content-copy-text", Type: "text", Width: 480, Height: 100, Visible: true, Props: map[string]any{"text": "原作者字体文本", "fontFamily": "KaiTi", "characterId": character.CharacterID}})
	if _, err := store.SaveDocumentCommand(ctx, actor, created.WorkID, *document); err != nil {
		t.Fatal(err)
	}
	copy, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "duplicate_work", RequestKey: "content-duplicate", WorkID: created.WorkID}, content.CommandRuntime{})
	if err != nil || copy.WorkID == created.WorkID || copy.Document.Pages[0].ID == document.Pages[0].ID || copy.Book.Characters[0].ID == character.CharacterID || copy.Book.Shots[0].PageID != copy.Document.Pages[0].ID || copy.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || copy.Document.Pages[0].Objects[0].Props["characterId"] != copy.Book.Characters[0].ID {
		t.Fatal("复制未按当前SQL原稿重映射角色、页面和对象引用", err)
	}
	before := contentCommandRows(t, connection)
	replay, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "duplicate_work", RequestKey: "content-duplicate", WorkID: created.WorkID}, content.CommandRuntime{})
	if err != nil || !projectionEqual(replay, copy) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("原复制请求重复创建作品或不可变版本", err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("内容直接命令后的兼容快照不能往返", err)
	}
}

func TestContentCommandsDeleteRestorePurgeKeepsPublicationImmutableAndOriginalPurge(t *testing.T) {
	store, connection, _ := openDirectoryFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `UPDATE admin_users SET role='reviewer' WHERE id='admin'`); err != nil {
		t.Fatal(err)
	}
	actor := identity.Actor{UserID: "owner", TokenID: "user-session-access"}
	created := createContentCommandWork(t, store, actor, "content-created-for-purge")
	publication, err := store.PublishWorkCommand(ctx, actor, created.WorkID, community.PublicationOptions{RequestKey: "content-publish-before-delete"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReviewPublicationCommand(ctx, identity.Actor{AdminID: "admin"}, publication.Review.ID, true, community.ReviewInput{RequestKey: "content-review-before-delete", Note: "核对当前原稿"}); err != nil {
		t.Fatal(err)
	}
	var frozen string
	if err := connection.QueryRow(ctx, `SELECT snapshot::text FROM publications WHERE id=$1`, publication.Publication.ID).Scan(&frozen); err != nil {
		t.Fatal(err)
	}
	deleted, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_work", RequestKey: "content-soft-delete", WorkID: created.WorkID}, content.CommandRuntime{})
	if err != nil || deleted.Work.DeletedAt == nil || deleted.Work.Status != content.StatusArchived {
		t.Fatal("作品没有真实进入回收站", err)
	}
	if _, err := store.LoadPublication(ctx, "", publication.Publication.ID); err == nil {
		t.Fatal("回收站作品旧快照仍公开")
	}
	restored, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "restore_work", RequestKey: "content-restore", WorkID: created.WorkID}, content.CommandRuntime{})
	if err != nil || restored.Work.Status != content.StatusDraft || restored.Work.PublishedAt != nil {
		t.Fatal("恢复没有保持仅恢复草稿的原业务边界", err)
	}
	var unchanged string
	if err := connection.QueryRow(ctx, `SELECT snapshot::text FROM publications WHERE id=$1`, publication.Publication.ID).Scan(&unchanged); err != nil || unchanged != frozen {
		t.Fatal("删除或恢复改写了不可变发布原文", err)
	}
	if _, err := store.ApplyContentCommand(ctx, actor, content.Command{Operation: "delete_work", RequestKey: "content-delete-again", WorkID: created.WorkID}, content.CommandRuntime{}); err != nil {
		t.Fatal(err)
	}
	input := content.Command{Operation: "purge_work", RequestKey: "content-original-purge", WorkID: created.WorkID}
	purged, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !purged.Purged {
		t.Fatal("合法引用检查后的彻底删除失败", err)
	}
	before := contentCommandRows(t, connection)
	replay, err := store.ApplyContentCommand(ctx, actor, input, content.CommandRuntime{})
	if err != nil || !projectionEqual(replay, purged) || !reflect.DeepEqual(before, contentCommandRows(t, connection)) {
		t.Fatal("彻底删除后原请求不能按受限原结果核对", err)
	}
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var state contentCommandProjection
	if err := json.Unmarshal(payload, &state); err != nil || len(state.Commands) != 1 {
		t.Fatal("彻底删除未清理旧私有回执或丢失原purge结果", err)
	}
}
