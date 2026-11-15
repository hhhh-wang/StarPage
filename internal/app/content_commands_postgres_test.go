package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

type contentCountingPostgresStore struct {
	*database.StateStore
	saves int
}

func (s *contentCountingPostgresStore) Save(ctx context.Context, version int, payload []byte) error {
	s.saves++
	return s.StateStore.Save(ctx, version, payload)
}

func contentPostgresCountingStore(t *testing.T, service *Service) *contentCountingPostgresStore {
	t.Helper()
	service.cancel()
	service.background.Wait()
	store, ok := service.stateStore.(*database.StateStore)
	if !ok {
		t.Fatal("内容事务计数需要真实PostgreSQL仓储")
	}
	counter := &contentCountingPostgresStore{StateStore: store}
	service.stateStore = counter
	return counter
}

func contentPostgresCommitCounts(t *testing.T, connection *pgx.Conn) (int64, int64) {
	t.Helper()
	var revision, commits int64
	if err := connection.QueryRow(context.Background(), `SELECT state_revision,(SELECT count(*) FROM application_state_commits) FROM application_state`).Scan(&revision, &commits); err != nil {
		t.Fatal("内容提交证据不可读")
	}
	return revision, commits
}

func contentPostgresEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "users", "sessions", "works", "books", "book_characters", "book_shots", "library_characters", "editor_documents", "editor_revisions", "content_command_receipts", "media_access_resources", "media_access_references", "asset_references", "audit_logs", "user_activity_events"} {
		var digest string
		if err := connection.QueryRow(context.Background(), `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&digest); err != nil {
			t.Fatal("内容事务证据不可读")
		}
		result[table] = digest
	}
	return result
}

func contentPostgresActor(t *testing.T, service *Service) identity.Actor {
	t.Helper()
	session, _ := identityRepositoryTestUser(t, service)
	claims, err := service.userTokens.Parse(session.AccessToken)
	if err != nil {
		t.Fatal("内容SQL测试访问会话无效")
	}
	return identity.Actor{UserID: session.User.ID, TokenID: claims.JTI, RequestID: orgTestSecret(t)}
}

func TestPostgresContentCommandsProtectedArtworkOnceAndCurrentSource(t *testing.T) {
	service, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	actor := contentPostgresActor(t, service)
	currentName := "关系表当前内容作者"
	if _, err := connection.Exec(ctx, `UPDATE users SET nickname=$2 WHERE id=$1`, actor.UserID, currentName); err != nil {
		t.Fatal(err)
	}
	counter := contentPostgresCountingStore(t, service)
	beforeRevision, beforeCommits := contentPostgresCommitCounts(t, connection)
	input := content.CreateWorkInput{Type: content.WorkTypeBook, Title: "应用真实受保护封面", Ratio: "4:3"}
	var created *WorkDetail
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		var err error
		created, err = service.CreateWorkContext(mutation, actor, input, "app-protected-content-original")
		return err
	}); err != nil || created == nil || created.Document == nil || created.Book == nil || created.Work.OwnerName != currentName || created.Document.Meta.Author != currentName {
		t.Fatal("真实应用创建没有读取当前SQL作者和结构化文档", err)
	}
	afterRevision, afterCommits := contentPostgresCommitCounts(t, connection)
	if afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 || counter.saves != 0 {
		t.Fatal("protected prepare/apply之后又保存了全站快照")
	}
	location, err := url.Parse(created.Work.CoverURL)
	if err != nil {
		t.Fatal("新封面地址无效")
	}
	filename := filepath.Base(location.Path)
	artworkID := strings.TrimSuffix(filename, ".svg")
	body, err := os.ReadFile(filepath.Join(cfg.UploadDir, "state", "artworks", filename))
	if err != nil || !bytes.Contains(body, []byte(`<svg xmlns="http://www.w3.org/2000/svg"`)) {
		t.Fatal("新封面没有实际生成并写入受保护文件入口")
	}
	hash := sha256.Sum256(body)
	var ownerID, status, digest string
	var size int64
	if err := connection.QueryRow(ctx, `SELECT owner_id,status,sha256,size_bytes FROM generated_file_intents WHERE kind='artwork' AND resource_id=$1`, artworkID).Scan(&ownerID, &status, &digest, &size); err != nil || ownerID != actor.UserID || status != "committed" || digest != hex.EncodeToString(hash[:]) || size != int64(len(body)) {
		t.Fatal("真实封面文件、所有权、hash与事务登记不一致", err)
	}
	var metadata []byte
	if err := connection.QueryRow(ctx, `SELECT metadata FROM media_access_resources WHERE kind='artwork' AND id=$1`, artworkID).Scan(&metadata); err != nil {
		t.Fatal(err)
	}
	var asset media.Asset
	if err := json.Unmarshal(metadata, &asset); err != nil || asset.OwnerID != actor.UserID || asset.Hash != digest || asset.Size != size || asset.MimeType != "image/svg+xml" || asset.Status != "ready" {
		t.Fatal("封面SQL元数据不是实际生成文件", err)
	}
	before := contentPostgresEvidence(t, connection)
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		replayed, err := service.CreateWorkContext(mutation, actor, input, "app-protected-content-original")
		if err == nil && !reflect.DeepEqual(replayed, created) {
			t.Error("应用原创建结果被当前查询替换")
		}
		return err
	}); err != nil || !reflect.DeepEqual(before, contentPostgresEvidence(t, connection)) || counter.saves != 0 {
		t.Fatal("原创建请求又生成封面、文档、审计或aggregate提交", err)
	}
	character, err := service.AddCharacterContext(ctx, actor, created.Work.ID, content.CreateCharacterInput{Name: "真实SQL角色对象"}, "app-content-character")
	if err != nil {
		t.Fatal(err)
	}
	document, err := service.GetDocument(actor.UserID, created.Work.ID)
	if err != nil {
		t.Fatal(err)
	}
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "app-content-font-text", Type: "text", Width: 320, Height: 100, Visible: true, Props: map[string]any{"text": "真实来源字体正文", "fontFamily": "KaiTi", "characterId": character.ID}}}
	if _, err := service.SaveDocumentContext(ctx, actor, created.Work.ID, *document); err != nil {
		t.Fatal(err)
	}
	shots := []content.Shot{{ID: "app-content-source-shot", PageID: document.Pages[0].ID}}
	if _, err := service.PatchBookContext(ctx, actor, created.Work.ID, content.BookPatch{Shots: &shots}, "app-content-source-book"); err != nil {
		t.Fatal(err)
	}
	copy, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "duplicate_work", RequestKey: "app-content-original-copy", WorkID: created.Work.ID})
	if err != nil || copy.Document.Pages[0].ID == document.Pages[0].ID || copy.Book.Characters[0].SourceLibraryID != character.ID || copy.Book.Shots[0].PageID != copy.Document.Pages[0].ID || copy.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || copy.Document.Pages[0].Objects[0].Props["characterId"] != copy.Book.Characters[0].ID {
		t.Fatal("应用副本未保留真实SQL原稿、字体和重新分配的引用", err)
	}
	if counter.saves != 0 {
		t.Fatal("直接角色/设定/复制命令回退为全站保存")
	}
}

func TestPostgresContentCommandsLateFailureAndPurgeKeepExactEvidence(t *testing.T) {
	service, _, connection := postgresServiceFixture(t)
	ctx := context.Background()
	actor := contentPostgresActor(t, service)
	counter := contentPostgresCountingStore(t, service)
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_app_content_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated app content receipt failure';END $$;CREATE TRIGGER reject_app_content_receipt BEFORE INSERT ON content_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_app_content_receipt()`); err != nil {
		t.Fatal(err)
	}
	input := content.CreateWorkInput{Title: "失败不得留下部分文档"}
	before, cache := contentPostgresEvidence(t, connection), copyValue(service.works)
	err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		_, err := service.CreateWorkContext(mutation, actor, input, "app-content-failed-original")
		return err
	})
	var business *apperr.Error
	if !errors.As(err, &business) || business.Status != 503 || business.Code == 1504 || !reflect.DeepEqual(before, contentPostgresEvidence(t, connection)) || !reflect.DeepEqual(cache, service.works) || counter.saves != 0 {
		t.Fatal("应用晚步骤失败留下候选、私有元数据或二次全站保存", err)
	}
	var staging int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM generated_file_intents WHERE owner_id=$1 AND status='staging'`, actor.UserID).Scan(&staging); err != nil || staging != 1 {
		t.Fatal("未提交文件没有保留可清理暂存登记", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_app_content_receipt ON content_command_receipts;DROP FUNCTION reject_app_content_receipt()`); err != nil {
		t.Fatal(err)
	}
	created, err := service.CreateWorkContext(ctx, actor, input, "app-content-failed-original")
	if err != nil || created.Document == nil {
		t.Fatal("明确回滚后原输入不能显式重试", err)
	}
	if _, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "delete_work", RequestKey: "app-content-purge-delete", WorkID: created.Work.ID}); err != nil {
		t.Fatal(err)
	}
	purged, err := service.RunContentCommandContext(ctx, actor, content.Command{Operation: "purge_work", RequestKey: "app-content-purge-original", WorkID: created.Work.ID})
	if err != nil || !purged.Purged || purged.Document != nil || purged.Book != nil {
		t.Fatal("真实应用purge未返回受限终态", err)
	}
	var privateRows, receipts int
	if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM works WHERE id=$1)+(SELECT count(*) FROM books WHERE work_id=$1)+(SELECT count(*) FROM editor_documents WHERE work_id=$1)+(SELECT count(*) FROM editor_revisions WHERE work_id=$1),(SELECT count(*) FROM content_command_receipts WHERE $1=ANY(work_ids))`, created.Work.ID).Scan(&privateRows, &receipts); err != nil || privateRows != 0 || receipts != 1 {
		t.Fatal("purge保留旧私有正文或丢失唯一原终态回执", err)
	}
	if old, err := service.ContentCommandContext(ctx, actor, "app-content-failed-original"); err != nil || old != nil {
		t.Fatal("purge后原创建结果仍返回旧私有正文", err)
	}
	before = contentPostgresEvidence(t, connection)
	if err := service.runStateStepContext(ctx, func(mutation context.Context) error {
		replay, err := service.RunContentCommandContext(mutation, actor, content.Command{Operation: "purge_work", RequestKey: "app-content-purge-original", WorkID: created.Work.ID})
		if err == nil && !reflect.DeepEqual(replay, purged) {
			t.Error("原purge结果未保持不可变")
		}
		return err
	}); err != nil || !reflect.DeepEqual(before, contentPostgresEvidence(t, connection)) || counter.saves != 0 {
		t.Fatal("原purge核对重复删除或产生aggregate保存", err)
	}
}
