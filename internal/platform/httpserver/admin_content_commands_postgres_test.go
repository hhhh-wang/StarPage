package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/jackc/pgx/v5"
)

func adminContentHTTPEvidence(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := contentHTTPEvidence(t, connection)
	for _, table := range []string{"series", "publications", "publication_command_receipts"} {
		var hash string
		if err := connection.QueryRow(context.Background(), `SELECT encode(sha256(convert_to(COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text,'UTF8')),'hex') FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&hash); err != nil {
			t.Fatal("平台内容HTTP事务证据不可读")
		}
		result[table] = hash
	}
	return result
}

func TestPostgresHTTPAdminContentCurationTypedRoutesAndOriginalResults(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	admins := configurationHTTPAdmins(t, fixture, "operator", "finance", "reviewer")
	author := editorCommandHTTPAuthor(t, fixture, "6")
	created := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, contentHTTPCreateBody{CreateWorkInput: content.CreateWorkInput{Type: content.WorkTypeBook, Title: "平台整理保留作者作品", Ratio: "4:3"}, RequestKey: "http-admin-curation-created"}, http.StatusCreated))
	workPath := "/api/v1/works/" + created.Work.ID
	document := *created.Document
	document.Pages[0].Objects = append(document.Pages[0].Objects, editor.CanvasObject{ID: "http-admin-curation-font", Type: "text", X: 10, Y: 10, Width: 200, Height: 80, Visible: true, Props: map[string]any{"text": "保留作者的正文和字体", "fontFamily": "KaiTi"}})
	fixture.request(t, http.MethodPut, workPath+"/editor", author.AccessToken, document, http.StatusOK)
	document = cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, workPath+"/editor", author.AccessToken, nil, http.StatusOK))
	work := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodGet, workPath, author.AccessToken, nil, http.StatusOK)).Work
	series := cmsHTTPData[content.Series](t, fixture.request(t, http.MethodPost, "/api/v1/series", author.AccessToken, map[string]any{"title": "作者原系列", "description": "作者原说明", "requestKey": "http-admin-curation-series"}, http.StatusCreated))
	adminPath := "/api/admin/v1/works/" + work.ID
	body := map[string]any{"tags": []string{"平台精选"}, "style": "平台分类", "ageRange": "全年龄", "seriesId": series.ID, "expectedUpdatedAt": work.UpdatedAt, "requestKey": "http-admin-curation-work-original"}
	for _, attempt := range []struct {
		token  string
		status int
	}{
		{"", http.StatusUnauthorized},
		{author.AccessToken, http.StatusUnauthorized},
		{admins["finance"].AccessToken, http.StatusForbidden},
	} {
		denied := fixture.request(t, http.MethodPatch, adminPath, attempt.token, body, attempt.status)
		if denied.Header().Get("Cache-Control") != "private, no-store" || denied.Header().Get("Pragma") != "no-cache" {
			t.Fatal("平台鉴权前的整理失败响应允许缓存")
		}
	}
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	response := fixture.request(t, http.MethodPatch, adminPath, admins["operator"].AccessToken, body, http.StatusOK)
	patched := cmsHTTPData[content.Work](t, response)
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if response.Header().Get("Cache-Control") != "private, no-store" || patched.Title != work.Title || patched.OwnerID != author.User.ID || patched.SeriesID != series.ID || patched.Style != body["style"] || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("平台HTTP整理更改作者资料或没有唯一直接事务")
	}
	currentDocument := cmsHTTPData[editor.Document](t, fixture.request(t, http.MethodGet, workPath+"/editor", author.AccessToken, nil, http.StatusOK))
	if !reflect.DeepEqual(document, currentDocument) {
		t.Fatal("平台HTTP整理改变了作者文档、结构或字体")
	}
	before := adminContentHTTPEvidence(t, connection)
	if replay := cmsHTTPData[content.Work](t, fixture.request(t, http.MethodPatch, adminPath, admins["operator"].AccessToken, body, http.StatusOK)); !reflect.DeepEqual(replay, patched) || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("平台原请求重复整理、审计或提交了全站快照")
	}
	originalPath := "/api/admin/v1/content-commands/http-admin-curation-work-original"
	unauthorizedOriginal := fixture.request(t, http.MethodGet, originalPath, "", nil, http.StatusUnauthorized)
	if unauthorizedOriginal.Header().Get("Cache-Control") != "private, no-store" || unauthorizedOriginal.Header().Get("Pragma") != "no-cache" {
		t.Fatal("未登录的原内容结果响应允许缓存")
	}
	originalResponse := fixture.request(t, http.MethodGet, originalPath, admins["operator"].AccessToken, nil, http.StatusOK)
	original := cmsHTTPData[content.CommandResult](t, originalResponse)
	if originalResponse.Header().Get("Cache-Control") != "private, no-store" || original.Operation != "curate_work" || !reflect.DeepEqual(original.Work, &patched) || original.Document != nil || strings.Contains(originalResponse.Body.String(), "fontFamily") || strings.Contains(originalResponse.Body.String(), "digest") {
		t.Fatal("平台原结果未冻结整理资源、允许缓存或泄露私有输入")
	}
	deniedOriginal := fixture.request(t, http.MethodGet, originalPath, admins["reviewer"].AccessToken, nil, http.StatusForbidden)
	if deniedOriginal.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(deniedOriginal.Body.String(), patched.ID) || strings.Contains(deniedOriginal.Body.String(), patched.Style) {
		t.Fatal("无当前整理权限的管理员读取了原结果资料")
	}
	body["style"] = "同标识的不同分类"
	conflict := fixture.request(t, http.MethodPatch, adminPath, admins["operator"].AccessToken, body, http.StatusConflict)
	if conflict.Header().Get("Cache-Control") != "private, no-store" || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("原请求冲突留下写入或允许缓存失败响应")
	}
	body["requestKey"] = "http-admin-curation-work-stale"
	fixture.request(t, http.MethodPatch, adminPath, admins["operator"].AccessToken, body, http.StatusConflict)
	seriesRows := cmsHTTPData[[]content.AdministrationSeries](t, fixture.request(t, http.MethodGet, "/api/admin/v1/series", admins["operator"].AccessToken, nil, http.StatusOK))
	for _, row := range seriesRows {
		if row.Series.ID == series.ID {
			series = row.Series
		}
	}
	seriesBody := map[string]any{"title": "平台系列新名称", "description": "", "tags": []string{strings.Repeat("长", 21), "Read", "read", ""}, "status": "published", "featured": false, "sort": 0, "expectedUpdatedAt": series.UpdatedAt, "requestKey": "http-admin-curation-series-original"}
	beforeRevision, beforeCommits = contentHTTPCommitCounts(t, connection)
	seriesResponse := fixture.request(t, http.MethodPatch, "/api/admin/v1/series/"+series.ID, admins["operator"].AccessToken, seriesBody, http.StatusOK)
	curated := cmsHTTPData[content.Series](t, seriesResponse)
	afterRevision, afterCommits = contentHTTPCommitCounts(t, connection)
	if seriesResponse.Header().Get("Cache-Control") != "private, no-store" || curated.OwnerID != series.OwnerID || curated.CoverURL != series.CoverURL || !reflect.DeepEqual(curated.WorkOrder, series.WorkOrder) || curated.Description != "" || curated.Featured || curated.Sort != 0 || curated.Status != "published" || len(curated.Tags) != 2 || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("平台系列HTTP丢失零值、原作者规则或唯一事务")
	}
	before = adminContentHTTPEvidence(t, connection)
	if replay := cmsHTTPData[content.Series](t, fixture.request(t, http.MethodPatch, "/api/admin/v1/series/"+series.ID, admins["operator"].AccessToken, seriesBody, http.StatusOK)); !reflect.DeepEqual(replay, curated) || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("平台系列原请求重复更改作者编排或审计")
	}
	replica := adminMFAHTTPReplica(t, cfg)
	if frozen := cmsHTTPData[content.CommandResult](t, replica.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-admin-curation-series-original", admins["operator"].AccessToken, nil, http.StatusOK)); !reflect.DeepEqual(frozen.Series, &curated) {
		t.Fatal("旧HTTP实例无法核对平台系列原结果")
	}
	publication := cmsHTTPData[app.PublishResult](t, fixture.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, community.PublicationOptions{RequestKey: "http-admin-curation-publication", ExpectedRevision: &document.Revision}, http.StatusAccepted))
	fixture.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", admins["reviewer"].AccessToken, community.ReviewInput{PublicationID: publication.Publication.ID, Note: "核对平台回收站草稿恢复", RequestKey: "http-admin-curation-approved"}, http.StatusOK)
	fixture.request(t, http.MethodGet, "/api/public/v1/community/publications/"+publication.Publication.ID, "", nil, http.StatusOK)
	fixture.request(t, http.MethodDelete, workPath, author.AccessToken, map[string]any{"requestKey": "http-admin-curation-trash"}, http.StatusOK)
	trash := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodGet, adminPath, admins["operator"].AccessToken, nil, http.StatusOK)).Work
	restoreBody := map[string]any{"requestKey": "http-admin-curation-restored", "expectedUpdatedAt": trash.UpdatedAt}
	beforeRevision, beforeCommits = contentHTTPCommitCounts(t, connection)
	restoredResponse := fixture.request(t, http.MethodPost, adminPath+"/trash/restore", admins["operator"].AccessToken, restoreBody, http.StatusOK)
	restored := cmsHTTPData[content.Work](t, restoredResponse)
	afterRevision, afterCommits = contentHTTPCommitCounts(t, connection)
	if restored.Status != content.StatusDraft || restored.DeletedAt != nil || restored.PublishedAt != nil || restoredResponse.Header().Get("Cache-Control") != "private, no-store" || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("平台回收站HTTP恢复没有返回草稿或另存整站快照")
	}
	fixture.request(t, http.MethodGet, "/api/public/v1/community/publications/"+publication.Publication.ID, "", nil, http.StatusNotFound)
	before = adminContentHTTPEvidence(t, connection)
	if replay := cmsHTTPData[content.Work](t, fixture.request(t, http.MethodPost, adminPath+"/trash/restore", admins["operator"].AccessToken, restoreBody, http.StatusOK)); !reflect.DeepEqual(replay, restored) || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("平台原恢复请求重新发布或再次审计")
	}
	fixture.request(t, http.MethodDelete, workPath, author.AccessToken, map[string]any{"requestKey": "http-admin-curation-trash-again"}, http.StatusOK)
	trash = cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodGet, adminPath, admins["operator"].AccessToken, nil, http.StatusOK)).Work
	purgeBody := map[string]any{"requestKey": "http-admin-curation-purged", "expectedUpdatedAt": trash.UpdatedAt}
	beforeRevision, beforeCommits = contentHTTPCommitCounts(t, connection)
	purgedResponse := fixture.request(t, http.MethodDelete, adminPath+"/trash", admins["operator"].AccessToken, purgeBody, http.StatusOK)
	afterRevision, afterCommits = contentHTTPCommitCounts(t, connection)
	if !cmsHTTPData[map[string]bool](t, purgedResponse)["purged"] || purgedResponse.Header().Get("Cache-Control") != "private, no-store" || afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("平台彻底删除没有保留原响应或唯一事务")
	}
	before = adminContentHTTPEvidence(t, connection)
	fixture.request(t, http.MethodDelete, adminPath+"/trash", admins["operator"].AccessToken, purgeBody, http.StatusOK)
	if !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("平台彻底删除原请求重复写入")
	}
	if original := cmsHTTPData[content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-admin-curation-purged", admins["operator"].AccessToken, nil, http.StatusOK)); !original.Purged || original.WorkID != work.ID {
		t.Fatal("平台彻底删除后无法核对原结果")
	}
}

func TestPostgresHTTPAdminContentRollbackAndActualLostCommitReply(t *testing.T) {
	fixture, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	admin := configurationHTTPAdmins(t, fixture, "operator")["operator"]
	author := editorCommandHTTPAuthor(t, fixture, "6")
	created := cmsHTTPData[app.WorkDetail](t, fixture.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, contentHTTPCreateBody{CreateWorkInput: content.CreateWorkInput{Type: content.WorkTypeBook, Title: "平台原提交核对"}, RequestKey: "http-admin-curation-wire-created"}, http.StatusCreated))
	path := "/api/admin/v1/works/" + created.Work.ID
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_admin_curation_http_receipt() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated admin curation HTTP rollback'; END $$; CREATE TRIGGER reject_admin_curation_http_receipt BEFORE INSERT ON content_command_receipts FOR EACH ROW EXECUTE FUNCTION reject_admin_curation_http_receipt()`); err != nil {
		t.Fatal("平台HTTP回执故障注入不可用")
	}
	body := map[string]any{"style": "必须原子回滚的分类", "requestKey": "http-admin-curation-wire-failed", "expectedUpdatedAt": created.Work.UpdatedAt}
	before := adminContentHTTPEvidence(t, connection)
	failure := fixture.request(t, http.MethodPatch, path, admin.AccessToken, body, http.StatusServiceUnavailable)
	var envelope struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(failure.Body.Bytes(), &envelope); err != nil || envelope.Code == 1504 || failure.Header().Get("Cache-Control") != "private, no-store" || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("明确失败的平台整理留下部分分类、审计或额外提交")
	}
	if original := cmsHTTPData[*content.CommandResult](t, fixture.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-admin-curation-wire-failed", admin.AccessToken, nil, http.StatusOK)); original != nil {
		t.Fatal("明确回滚的平台整理产生了成功回执")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_admin_curation_http_receipt ON content_command_receipts; DROP FUNCTION reject_admin_curation_http_receipt()`); err != nil {
		t.Fatal(err)
	}
	proxyURL, armed := contentHTTPCommitReplyProxy(t, cfg.DatabaseURL)
	proxyConfig := cfg
	proxyConfig.DatabaseURL = proxyURL
	service, err := app.Open(ctx, proxyConfig, commitTestLogger())
	if err != nil {
		t.Fatal("平台HTTP提交协议测试无法连接隔离数据库")
	}
	t.Cleanup(service.Close)
	proxy := &cmsHTTPFixture{service: service, handler: NewRouterWithService(proxyConfig, commitTestLogger(), service)}
	body["style"], body["requestKey"] = "实际已提交的原分类", "http-admin-curation-lost-reply-original"
	beforeRevision, beforeCommits := contentHTTPCommitCounts(t, connection)
	armed.Store(true)
	unknown := proxy.request(t, http.MethodPatch, path, admin.AccessToken, body, http.StatusServiceUnavailable)
	if err := json.Unmarshal(unknown.Body.Bytes(), &envelope); err != nil || envelope.Code != 1504 || armed.Load() || unknown.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("真实COMMIT回复丢失没有保留平台操作未确认边界")
	}
	afterRevision, afterCommits := contentHTTPCommitCounts(t, connection)
	if afterRevision != beforeRevision+1 || afterCommits != beforeCommits+1 {
		t.Fatal("平台响应丢失的事务没有真实且仅提交一次")
	}
	before = adminContentHTTPEvidence(t, connection)
	original := cmsHTTPData[content.CommandResult](t, proxy.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-admin-curation-lost-reply-original", admin.AccessToken, nil, http.StatusOK))
	if original.Work == nil || original.Work.Style != body["style"] || original.Operation != "curate_work" || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("回复丢失后查询没有只读核对平台原结果")
	}
	if replay := cmsHTTPData[content.Work](t, proxy.request(t, http.MethodPatch, path, admin.AccessToken, body, http.StatusOK)); !reflect.DeepEqual(&replay, original.Work) || !reflect.DeepEqual(before, adminContentHTTPEvidence(t, connection)) {
		t.Fatal("核对回复丢失后重复提交了平台整理")
	}
	proxy.request(t, http.MethodPost, "/api/admin/v1/auth/logout", admin.AccessToken, nil, http.StatusOK)
	proxy.request(t, http.MethodGet, "/api/admin/v1/content-commands/http-admin-curation-lost-reply-original", admin.AccessToken, nil, http.StatusUnauthorized)
}
