package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/jackc/pgx/v5"
)

func libraryHTTPEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := contentHTTPEvidence(t, connection)
	for _, table := range []string{"library_characters", "library_character_versions"} {
		var hash string
		if err := connection.QueryRow(context.Background(), `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&hash); err != nil {
			t.Fatal("HTTP角色库提交证据不可读")
		}
		result[table] = hash
	}
	return result
}

func TestPostgresHTTPLibraryCommandsTypedRoutesOriginalHistoryAndDelete(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	author := editorCommandHTTPAuthor(t, fixture, "4")
	other := editorCommandHTTPAuthor(t, fixture, "5")
	body := map[string]any{"name": "HTTP作者原创角色", "category": "作者原类别", "appearance": "HTTP作者外形", "style": "HTTP作者自定义画风", "prompt": "保留HTTP作者正文", "actions": []string{"阅读"}, "expressions": []string{"微笑"}, "requestKey": "http-library-created-original"}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	created := cmsHTTPData[content.LibraryCharacter](t, fixture.request(t, http.MethodPost, "/api/v1/characters", author.AccessToken, body, http.StatusCreated))
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if created.OwnerID != author.User.ID || created.Version != 1 || created.ImageURL == "" || created.Prompt != body["prompt"] || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("角色HTTP创建没有真实作者/形象或另保存了全站快照")
	}
	before := libraryHTTPEvidence(t, connection)
	if replay := cmsHTTPData[content.LibraryCharacter](t, fixture.request(t, http.MethodPost, "/api/v1/characters", author.AccessToken, body, http.StatusCreated)); !reflect.DeepEqual(replay, created) || !reflect.DeepEqual(before, libraryHTTPEvidence(t, connection)) {
		t.Fatal("角色原创建请求重复写入形象、角色或历史")
	}
	path := "/api/v1/characters/" + created.ID
	patch := map[string]any{"name": "作者第二版HTTP角色", "style": created.Style, "prompt": "作者第二版HTTP正文", "refImageUrl": created.ImageURL, "requestKey": "http-library-patch-original", "expectedUpdatedAt": created.UpdatedAt}
	fixture.request(t, http.MethodPatch, path, other.AccessToken, patch, http.StatusNotFound)
	if value := cmsHTTPData[*content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-library-created-original", other.AccessToken, nil, http.StatusOK)); value != nil {
		t.Fatal("其他作者读取了原角色结果")
	}
	patched := cmsHTTPData[content.LibraryCharacter](t, fixture.request(t, http.MethodPatch, path, author.AccessToken, patch, http.StatusOK))
	if patched.Version != 2 || patched.ImageURL != created.ImageURL || patched.RefImageURL != created.ImageURL || !patched.CreatedAt.Equal(created.CreatedAt) {
		t.Fatal("HTTP角色编辑没有保留原形象、身份和创建时间")
	}
	versions := cmsHTTPData[[]content.CharacterVersion](t, fixture.request(t, http.MethodGet, path+"/versions", author.AccessToken, nil, http.StatusOK))
	if len(versions) != 2 || !reflect.DeepEqual(versions[1].Snapshot, created) {
		t.Fatal("HTTP角色历史没有冻结原作者数据")
	}
	restored := cmsHTTPData[content.LibraryCharacter](t, fixture.request(t, http.MethodPost, path+"/versions/"+versions[1].ID+"/restore", author.AccessToken, map[string]any{"requestKey": "http-library-restore-original", "expectedUpdatedAt": patched.UpdatedAt}, http.StatusOK))
	if restored.Version != 3 || restored.Prompt != created.Prompt || restored.ImageURL != created.ImageURL {
		t.Fatal("HTTP恢复没有保留原作者形象、正文并追加版本")
	}
	frozen := cmsHTTPData[content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-library-patch-original", author.AccessToken, nil, http.StatusOK))
	if frozen.LibraryCharacter == nil || !reflect.DeepEqual(*frozen.LibraryCharacter, patched) {
		t.Fatal("HTTP原编辑结果被当前恢复版本覆盖")
	}
	copy := cmsHTTPData[content.LibraryCharacter](t, fixture.request(t, http.MethodPost, path+"/duplicate", author.AccessToken, map[string]any{"requestKey": "http-library-copy-original", "expectedUpdatedAt": restored.UpdatedAt}, http.StatusCreated))
	if copy.ID == created.ID || copy.Version != 1 || copy.UseCount != 0 || copy.ImageURL != created.ImageURL || copy.Prompt != created.Prompt {
		t.Fatal("HTTP独立副本丢失作者内容或沿用了来源身份")
	}
	deleteBody := map[string]any{"requestKey": "http-library-delete-original", "expectedUpdatedAt": restored.UpdatedAt}
	deleted := cmsHTTPData[map[string]bool](t, fixture.request(t, http.MethodDelete, path, author.AccessToken, deleteBody, http.StatusOK))
	if !deleted["deleted"] {
		t.Fatal("角色HTTP删除改变了原响应形状")
	}
	before = libraryHTTPEvidence(t, connection)
	fixture.request(t, http.MethodDelete, path, author.AccessToken, deleteBody, http.StatusOK)
	if !reflect.DeepEqual(before, libraryHTTPEvidence(t, connection)) {
		t.Fatal("HTTP删除原请求重复写入审计或状态")
	}
	if value := cmsHTTPData[*content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-library-created-original", author.AccessToken, nil, http.StatusOK)); value != nil {
		t.Fatal("角色合法删除仍保存了来源原快照")
	}
	copyReceipt := fixture.request(t, http.MethodGet, "/api/v1/content-commands/http-library-copy-original", author.AccessToken, nil, http.StatusOK)
	if copyReceipt.Header().Get("Cache-Control") != "private, no-store" || cmsHTTPData[content.CommandResult](t, copyReceipt).LibraryCharacter.ID != copy.ID {
		t.Fatal("角色删除误删独立副本原回执或允许缓存私有结果")
	}
	noBody := "/api/v1/characters/" + copy.ID + "?requestKey=http-library-compatible-no-body"
	fixture.request(t, http.MethodDelete, noBody, author.AccessToken, nil, http.StatusOK)
	fixture.request(t, http.MethodDelete, noBody, author.AccessToken, nil, http.StatusOK)
}

func TestPostgresHTTPLibraryCommandActualLostCommitReplyAndRollback(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "4")
	created := cmsHTTPData[content.LibraryCharacter](t, fixture.request(t, http.MethodPost, "/api/v1/characters", author.AccessToken, map[string]any{"name": "真实提交协议角色", "requestKey": "http-library-wire-created"}, http.StatusCreated))
	path := "/api/v1/characters/" + created.ID
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_library_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated library history failure'; END $$; CREATE TRIGGER reject_http_library_history BEFORE INSERT ON library_character_versions FOR EACH ROW EXECUTE FUNCTION reject_http_library_history()`); err != nil {
		t.Fatal("HTTP角色故障注入不可用")
	}
	before := libraryHTTPEvidence(t, connection)
	failure := fixture.request(t, http.MethodPatch, path, author.AccessToken, map[string]any{"name": "必须回滚的角色", "requestKey": "http-library-wire-failed", "expectedUpdatedAt": created.UpdatedAt}, http.StatusServiceUnavailable)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(failure.Body.Bytes(), &envelope); err != nil || envelope.Code == 1504 || !reflect.DeepEqual(before, libraryHTTPEvidence(t, connection)) {
		t.Fatal("HTTP角色明确失败留下部分历史或误报未知提交")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_http_library_history ON library_character_versions; DROP FUNCTION reject_http_library_history()`); err != nil {
		t.Fatal(err)
	}
	proxyURL, armed := contentHTTPCommitReplyProxy(t, cfg.DatabaseURL)
	proxyConfig := cfg
	proxyConfig.DatabaseURL = proxyURL
	service, err := app.Open(ctx, proxyConfig, commitTestLogger())
	if err != nil {
		t.Fatal("HTTP角色协议回归无法连接隔离数据库")
	}
	t.Cleanup(service.Close)
	proxyFixture := &cmsHTTPFixture{service: service, handler: NewRouterWithService(proxyConfig, commitTestLogger(), service)}
	body := map[string]any{"name": "已提交但响应丢失的角色", "prompt": "已提交作者内容", "requestKey": "http-library-lost-reply-original", "expectedUpdatedAt": created.UpdatedAt}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	armed.Store(true)
	unknown := proxyFixture.request(t, http.MethodPatch, path, author.AccessToken, body, http.StatusServiceUnavailable)
	if err := json.Unmarshal(unknown.Body.Bytes(), &envelope); err != nil || envelope.Code != 1504 || armed.Load() {
		t.Fatal("真实COMMIT回复丢失没有返回角色操作未确认")
	}
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("回复失联的角色事务没有真实且仅提交一次")
	}
	before = libraryHTTPEvidence(t, connection)
	original := cmsHTTPData[content.CommandResult](t, proxyFixture.request(t, http.MethodGet, "/api/v1/content-commands/http-library-lost-reply-original", author.AccessToken, nil, http.StatusOK))
	if original.Operation != "patch_library_character" || original.LibraryCharacter == nil || original.LibraryCharacter.Version != 2 || original.LibraryCharacter.Prompt != body["prompt"] {
		t.Fatal("真实响应失联后无法只读核对角色原成功结果")
	}
	replay := cmsHTTPData[content.LibraryCharacter](t, proxyFixture.request(t, http.MethodPatch, path, author.AccessToken, body, http.StatusOK))
	if !reflect.DeepEqual(replay, *original.LibraryCharacter) || !reflect.DeepEqual(before, libraryHTTPEvidence(t, connection)) {
		t.Fatal("角色原请求再提交又写入历史、回执或全站状态")
	}
}
