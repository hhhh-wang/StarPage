package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/editor"
)

func TestPostgresHTTPEditorMutationOriginalHistoryPagesAndRestore(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	author := editorCommandHTTPAuthor(t, fixture, "2")
	path := editorCommandHTTPWork(t, fixture, author)
	workPath := path[:len(path)-len("/editor")]
	document := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	before := editorCommandHTTPRevision(t, connection)
	input := editor.CreateVersionInput{Label: "HTTP 原手动版本", RequestKey: "http-original-manual-version", ExpectedRevision: &document.Revision}
	version := cmsHTTPData[editor.Revision](t, fixture.request(t, http.MethodPost, workPath+"/versions", author.AccessToken, input, http.StatusCreated))
	if version.Revision != document.Revision || editorCommandHTTPRevision(t, connection) != before+1 {
		t.Fatal("手动版本没有单次提交真实原文档")
	}
	before = editorCommandHTTPRevision(t, connection)
	replay := cmsHTTPData[editor.Revision](t, fixture.request(t, http.MethodPost, workPath+"/versions", author.AccessToken, input, http.StatusCreated))
	if replay.ID != version.ID || !replay.CreatedAt.Equal(version.CreatedAt) || editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原手动版本请求重复新增历史")
	}
	addInput := editor.AddPageInput{CopyID: document.Pages[0].ID, After: document.Pages[0].ID, RequestKey: "http-original-copy-page", ExpectedRevision: &document.Revision}
	page := cmsHTTPData[editor.Page](t, fixture.request(t, http.MethodPost, workPath+"/pages", author.AccessToken, addInput, http.StatusCreated))
	actual := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if len(actual.Pages) != len(document.Pages)+1 || page.Index != 1 || actual.Revision != document.Revision+1 {
		t.Fatal("HTTP复制页面没有提交当前结构和版本")
	}
	query := fmt.Sprintf("?requestKey=http-original-delete-page&expectedRevision=%d", actual.Revision)
	fixture.request(t, http.MethodDelete, workPath+"/pages/"+page.ID+query, author.AccessToken, nil, http.StatusOK)
	before = editorCommandHTTPRevision(t, connection)
	fixture.request(t, http.MethodDelete, workPath+"/pages/"+page.ID+query, author.AccessToken, nil, http.StatusOK)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原删页请求重复执行")
	}
	actual = cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	options := editor.CommandOptions{RequestKey: "http-original-restore-version", ExpectedRevision: &actual.Revision}
	restored := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodPost, workPath+"/versions/"+version.ID+"/restore", author.AccessToken, options, http.StatusOK))
	if restored.Revision != actual.Revision+1 || len(restored.Pages) != len(version.Document.Pages) {
		t.Fatal("HTTP历史恢复没有在当前版本后保存原结构")
	}
	diff := cmsHTTPData[editor.VersionDiff](t, fixture.request(t, http.MethodGet, workPath+"/versions/"+version.ID+"/diff", author.AccessToken, nil, http.StatusOK))
	if diff.BaseRevision != version.Revision || diff.TargetRevision != restored.Revision {
		t.Fatal("HTTP历史对比没有读取同事务实际SQL版本", diff)
	}
	before = editorCommandHTTPRevision(t, connection)
	original := cmsHTTPData[editor.CommandResult](t, fixture.request(t, http.MethodGet, path+"/commands/"+options.RequestKey, author.AccessToken, nil, http.StatusOK))
	if original.Operation != editor.CommandRestore || original.Revision != restored.Revision || original.Document.Meta.Title != restored.Meta.Title || editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原恢复结果查询不准确或产生写入")
	}
	response, err := json.Marshal(original)
	if err != nil || strings.Contains(string(response), "digest") || strings.Contains(string(response), "input_hash") {
		t.Fatal("命令查询暴露私有执行摘要", err)
	}
	fixture.request(t, http.MethodPost, workPath+"/versions/"+version.ID+"/restore", author.AccessToken, options, http.StatusOK)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原恢复请求在当前版本后被重新执行")
	}
	fixture.request(t, http.MethodPost, workPath+"/pages", author.AccessToken, addInput, http.StatusCreated)
	if editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原增页请求在删页/恢复后重复执行")
	}
	fixture.request(t, http.MethodDelete, workPath+"/pages/"+document.Pages[0].ID+"?expectedRevision=1&requestKey=http-stale-delete-page", author.AccessToken, nil, http.StatusConflict)
	fixture.request(t, http.MethodDelete, workPath+"/pages/"+document.Pages[0].ID+"?expectedRevision=bad", author.AccessToken, nil, http.StatusBadRequest)
	other := editorCommandHTTPAuthor(t, fixture, "3")
	fixture.request(t, http.MethodGet, path+"/commands/"+options.RequestKey, other.AccessToken, nil, http.StatusForbidden)
}

func TestPostgresHTTPEditorMutationReceiptFailurePreservesOriginalDocument(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	author := editorCommandHTTPAuthor(t, fixture, "2")
	path := editorCommandHTTPWork(t, fixture, author)
	workPath := path[:len(path)-len("/editor")]
	document := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	input := editor.AddPageInput{RequestKey: "http-failed-original-page", ExpectedRevision: &document.Revision}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_http_editor_command_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated HTTP command rollback'; END $$; CREATE TRIGGER reject_http_editor_command_receipt BEFORE INSERT ON editor_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_http_editor_command_receipt()`); err != nil {
		t.Fatal(err)
	}
	before := editorCommandHTTPRevision(t, connection)
	fixture.request(t, http.MethodPost, workPath+"/pages", author.AccessToken, input, http.StatusServiceUnavailable)
	actual := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, path, author.AccessToken, nil, http.StatusOK))
	if actual.Revision != document.Revision || len(actual.Pages) != len(document.Pages) || editorCommandHTTPRevision(t, connection) != before {
		t.Fatal("HTTP 原回执失败仍推进文档、历史或兼容状态")
	}
	response := fixture.request(t, http.MethodGet, path+"/commands/"+input.RequestKey, author.AccessToken, nil, http.StatusOK)
	var result envelope
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data != nil {
		t.Fatal("失败命令仍可查询到已提交的原结果", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_http_editor_command_receipt ON editor_command_receipts`); err != nil {
		t.Fatal(err)
	}
	fixture.request(t, http.MethodPost, workPath+"/pages", author.AccessToken, input, http.StatusCreated)
	fixture.request(t, http.MethodPost, workPath+"/versions", author.AccessToken, editor.CreateVersionInput{RequestKey: input.RequestKey}, http.StatusConflict)
}
