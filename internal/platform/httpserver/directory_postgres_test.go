package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresHTTPDirectoryCurrentMetadataPreviewAndFailedReads(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	root := identity.Actor{}
	for _, account := range first.service.AdminAccounts() {
		if account.Admin.Role == "super_admin" {
			root.AdminID = account.Admin.ID
			break
		}
	}
	password := postgresHTTPSecret(t)
	func() {
		release, err := first.service.BeginStateMutation(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
		for _, role := range []string{"reviewer", "auditor", "admin_manager", "operator"} {
			if _, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "directory-http-" + role, DisplayName: "目录测试 " + role, Role: role, Password: password, Reason: "隔离目录路由验证"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := first.service.Persist(ctx); err != nil {
			t.Fatal(err)
		}
	}()
	sessions := map[string]app.AdminSession{}
	for _, role := range []string{"reviewer", "auditor", "admin_manager", "operator"} {
		sessions[role] = cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: "directory-http-" + role, Password: password}, http.StatusOK))
	}
	author := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "5", Password: password, Nickname: "目录 HTTP 原作者", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	work := cmsHTTPData[app.WorkDetail](t, first.request(t, http.MethodPost, "/api/v1/works", author.AccessToken, content.CreateWorkInput{Type: "book", Title: "目录 HTTP 原作品", Ratio: "4:3"}, http.StatusCreated)).Work
	workPath := "/api/v1/works/" + work.ID
	document := cmsHTTPData[editor.Document](t, first.request(t, http.MethodGet, workPath+"/editor", author.AccessToken, nil, http.StatusOK))
	document.Pages[0].Objects = []editor.CanvasObject{{ID: "directory-http-text", Type: "text", Width: 400, Height: 100, Visible: true, Props: map[string]any{"text": "private-directory-original", "fontFamily": "KaiTi"}}}
	first.request(t, http.MethodPut, workPath+"/editor", author.AccessToken, document, http.StatusOK)
	publication := cmsHTTPData[app.PublishResult](t, first.request(t, http.MethodPost, workPath+"/publish", author.AccessToken, nil, http.StatusAccepted))
	first.request(t, http.MethodPost, "/api/admin/v1/reviews/"+publication.Review.ID+"/approve", sessions["reviewer"].AccessToken, app.ApproveReviewInput{Note: "目录原快照审核"}, http.StatusOK)
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	detailPath := "/api/admin/v1/works/" + work.ID
	response := replica.request(t, http.MethodGet, detailPath, sessions["reviewer"].AccessToken, nil, http.StatusOK)
	detail := cmsHTTPData[app.AdminWorkDetail](t, response)
	if detail.Document == nil || detail.Publication == nil || detail.Publication.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || detail.PublicPublicationID != publication.Publication.ID || response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("真实目录详情没有按当前权限返回原结构/字体或关闭缓存")
	}
	response = replica.request(t, http.MethodGet, detailPath, sessions["auditor"].AccessToken, nil, http.StatusOK)
	detail = cmsHTTPData[app.AdminWorkDetail](t, response)
	if detail.Document != nil || detail.Book != nil || detail.Video != nil || detail.CardSet != nil || detail.Publication == nil || len(detail.Publication.Pages) != 0 || detail.Publication.Summary != "" || detail.PublicPublicationID != publication.Publication.ID || strings.Contains(response.Body.String(), "private-directory-original") {
		t.Fatal("只有元信息权限的真实路由包含草稿或发布正文")
	}
	replica.request(t, http.MethodGet, detailPath, author.AccessToken, nil, http.StatusUnauthorized)
	replica.request(t, http.MethodGet, "/api/admin/v1/admins", sessions["auditor"].AccessToken, nil, http.StatusForbidden)
	accounts := cmsHTTPData[[]app.AdminAccountRow](t, replica.request(t, http.MethodGet, "/api/admin/v1/admins", sessions["admin_manager"].AccessToken, nil, http.StatusOK))
	if len(accounts) < 5 {
		t.Fatal("当前管理员账号目录不完整")
	}
	userResponse := replica.request(t, http.MethodGet, "/api/admin/v1/users?q="+author.User.ID, sessions["reviewer"].AccessToken, nil, http.StatusOK)
	users := cmsHTTPData[[]app.AdminUserRow](t, userResponse)
	if len(users) != 1 || users[0].WorkCount != 1 || users[0].Published != 1 || userResponse.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("当前用户目录计数没有读取实际公开快照")
	}
	for _, privateField := range []string{"password_hash", "access_jti", "refresh_jti", "source_timestamps"} {
		if strings.Contains(userResponse.Body.String(), privateField) {
			t.Fatal("用户目录包含私有存储字段")
		}
	}
	replica.request(t, http.MethodGet, "/api/admin/v1/users/"+author.User.ID+"/sessions", sessions["reviewer"].AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodGet, "/api/admin/v1/course-schools", sessions["operator"].AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodPost, workPath+"/unpublish", author.AccessToken, nil, http.StatusOK)
	users = cmsHTTPData[[]app.AdminUserRow](t, replica.request(t, http.MethodGet, "/api/admin/v1/users?q="+author.User.ID, sessions["reviewer"].AccessToken, nil, http.StatusOK))
	if len(users) != 1 || users[0].Published != 0 {
		t.Fatal("撤回作品仍在用户目录计为公开")
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE works RENAME TO directory_http_works_unavailable`); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/admin/v1/works", detailPath, "/api/admin/v1/works/trash", "/api/admin/v1/series", "/api/admin/v1/users"} {
		failed := replica.request(t, http.MethodGet, path, sessions["reviewer"].AccessToken, nil, http.StatusServiceUnavailable)
		var envelope struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(failed.Body.Bytes(), &envelope); err != nil || envelope.Code != 1507 {
			t.Fatal("目录读取故障没有使用既有数据读取机器码", path, envelope.Code, err)
		}
		for _, private := range []string{"SELECT", "directory_http_works_unavailable", "postgres", "password", "private-directory-original"} {
			if strings.Contains(failed.Body.String(), private) {
				t.Fatal("目录读取故障暴露内部内容", path)
			}
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE directory_http_works_unavailable RENAME TO works`); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `UPDATE sessions SET revoked_at=clock_timestamp() WHERE admin_id=$1`, sessions["reviewer"].Admin.ID); err != nil {
		t.Fatal(err)
	}
	replica.request(t, http.MethodGet, detailPath, sessions["reviewer"].AccessToken, nil, http.StatusUnauthorized)
}
