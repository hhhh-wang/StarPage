package httpserver

import (
	"bytes"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

type cmsHTTPFixture struct {
	service *app.Service
	handler http.Handler
	tokens  map[string]string
	root    identity.Actor
	user    identity.User
	userJWT string
}

func newCMSHTTPFixture(t *testing.T) *cmsHTTPFixture {
	t.Helper()
	secret := func() string {
		value := make([]byte, 32)
		if _, err := rand.Read(value); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(value)
	}
	cfg := config.Config{Environment: "test", UploadDir: t.TempDir(), ExternalWorker: true, SessionSecret: secret(), AdminSessionSecret: secret(), OrgSessionSecret: secret()}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := app.New(cfg, logger)
	t.Cleanup(service.Close)
	fixture := &cmsHTTPFixture{service: service, handler: NewRouterWithService(cfg, logger, service), tokens: map[string]string{}, root: identity.Actor{Role: "super_admin"}}
	for _, row := range service.AdminAccounts() {
		if row.Admin.Role == "super_admin" {
			fixture.root.AdminID = row.Admin.ID
			break
		}
	}
	for _, role := range []string{"operator", "reviewer", "auditor", "super_admin"} {
		password := secret()
		_, err := service.CreateAdminAccount(fixture.root, app.AdminAccountInput{Username: "cms-http-" + role, DisplayName: "测试管理员", Role: role, Password: password, Reason: "创建隔离 CMS 测试账号"})
		if err != nil {
			t.Fatal("无法创建隔离测试账号")
		}
		session, err := service.AdminLogin(app.AdminLoginInput{Username: "cms-http-" + role, Password: password})
		if err != nil {
			t.Fatal("无法登录隔离测试账号")
		}
		fixture.tokens[role] = session.AccessToken
	}
	user, err := service.Register(app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: secret(), Nickname: "测试提交人", AgreeTerms: true, AgreePrivacy: true})
	if err != nil {
		t.Fatal("无法创建隔离测试用户")
	}
	fixture.user, fixture.userJWT = user.User, user.AccessToken
	return fixture
}

func (f *cmsHTTPFixture) request(t *testing.T, method, path, token string, body any, expected int) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(payload))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != expected {
		t.Fatalf("%s %s 状态 %d，预期 %d", method, path, w.Code, expected)
	}
	if strings.Contains(w.Header().Get("Content-Type"), "application/json") {
		var envelope struct {
			Code      int    `json:"code"`
			RequestID string `json:"requestId"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.RequestID == "" || expected >= 400 && envelope.Code == 0 {
			t.Fatal("CMS 响应缺少合法 JSON、追踪标识或机器可读错误码")
		}
	}
	return w
}

func cmsHTTPData[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var value struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal("无法读取 CMS 响应数据")
	}
	return value.Data
}

func TestCMSHTTPArticleValidationReviewAndVersion(t *testing.T) {
	f := newCMSHTTPFixture(t)
	path := "/api/admin/v1/cms/articles"
	f.request(t, http.MethodGet, path, f.userJWT, nil, http.StatusUnauthorized)
	f.request(t, http.MethodPost, path, f.tokens["reviewer"], map[string]any{"title": "不允许的写入"}, http.StatusForbidden)
	created := cmsHTTPData[cms.Article](t, f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"title": "HTTP 文章", "slug": "cms-http-article", "status": "review", "content": `<h2>正文</h2><video src="/media/example.mp4" onerror="alert(1)"></video><script>alert(1)</script>`, "tags": []string{"科普"}}, http.StatusOK))
	if created.ID == "" || strings.Contains(created.Content, "<script") || strings.Contains(created.Content, "onerror") || !strings.Contains(created.Content, "<video") {
		t.Fatal("文章标识或视频净化结果无效")
	}
	f.request(t, http.MethodPatch, path+"/missing", f.tokens["operator"], map[string]any{"title": "不存在文章"}, http.StatusNotFound)
	f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"title": "重复短链接", "slug": "CMS-HTTP-ARTICLE"}, http.StatusConflict)
	f.request(t, http.MethodPatch, path+"/"+created.ID, f.tokens["operator"], map[string]any{"title": "错误封面", "coverUrl": "//external.invalid/image.png"}, http.StatusBadRequest)
	f.request(t, http.MethodPatch, path+"/"+created.ID, f.tokens["operator"], map[string]any{"title": "旧版本", "expectedUpdatedAt": created.UpdatedAt.Add(time.Nanosecond)}, http.StatusConflict)
	reviewPath := path + "/" + created.ID + "/review"
	f.request(t, http.MethodPost, reviewPath, f.tokens["operator"], map[string]any{"action": "approve", "note": "已核对"}, http.StatusForbidden)
	f.request(t, http.MethodPost, reviewPath, f.tokens["reviewer"], map[string]any{"action": "approve"}, http.StatusBadRequest)
	f.request(t, http.MethodPost, reviewPath, f.tokens["reviewer"], map[string]any{"action": "approve", "note": "已核对", "expectedUpdatedAt": created.UpdatedAt.Add(time.Nanosecond)}, http.StatusConflict)
	approved := cmsHTTPData[cms.Article](t, f.request(t, http.MethodPost, reviewPath, f.tokens["reviewer"], map[string]any{"action": "approve", "note": "已核对文章正文", "expectedUpdatedAt": created.UpdatedAt}, http.StatusOK))
	if approved.Status != "published" || approved.ReviewNote != "已核对文章正文" || !approved.UpdatedAt.After(created.UpdatedAt) {
		t.Fatal("文章审核未保存真实结果与新版本")
	}
}

func TestCMSHTTPRosterNotesExportAndZeroScore(t *testing.T) {
	f := newCMSHTTPFixture(t)
	activity := cmsHTTPData[cms.Activity](t, f.request(t, http.MethodPost, "/api/admin/v1/activities", f.tokens["operator"], map[string]any{"title": "HTTP 测试赛事", "status": "published", "allowSubmissions": true, "startAt": time.Now().Add(-time.Hour), "endAt": time.Now().Add(time.Hour), "capacity": 10}, http.StatusOK))
	signup, err := f.service.SignupActivity(f.user.ID, activity.ID, app.ActivitySignupInput{Name: "测试报名人", Phone: "1" + strings.Repeat("0", 10), Note: "报名者原说明"})
	if err != nil {
		t.Fatal("无法创建隔离报名记录")
	}
	reviewPath := "/api/admin/v1/activity-signups/" + signup.ID + "/review"
	f.request(t, http.MethodPost, reviewPath, f.tokens["reviewer"], map[string]any{"status": "approved", "note": "已核对"}, http.StatusForbidden)
	f.request(t, http.MethodPost, reviewPath, f.tokens["operator"], map[string]any{"status": "approved"}, http.StatusBadRequest)
	f.request(t, http.MethodPost, reviewPath, f.tokens["operator"], map[string]any{"status": "approved", "note": "已核对", "expectedUpdatedAt": signup.UpdatedAt.Add(time.Nanosecond)}, http.StatusConflict)
	approved := cmsHTTPData[cms.ActivitySignup](t, f.request(t, http.MethodPost, reviewPath, f.tokens["operator"], map[string]any{"status": "approved", "note": "管理员审核说明", "expectedUpdatedAt": signup.UpdatedAt}, http.StatusOK))
	if approved.Note != "报名者原说明" || approved.ReviewNote != "管理员审核说明" {
		t.Fatal("报名说明与审核说明未独立保存")
	}
	export := f.request(t, http.MethodGet, "/api/admin/v1/activities/"+activity.ID+"/signups/export", f.tokens["operator"], nil, http.StatusOK)
	if !strings.Contains(export.Body.String(), "审核备注") || !strings.Contains(export.Body.String(), "报名者原说明") || !strings.Contains(export.Body.String(), "管理员审核说明") || export.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("报名导出缺少分离的说明或缓存边界")
	}
	var submission *cms.ActivitySubmission
	for _, work := range f.service.AdminWorks("", "all", "all") {
		detail, err := f.service.AdminWork(work.ID)
		if err == nil && detail.Publication != nil && detail.Publication.Status == "published" {
			submission, err = f.service.SubmitActivityWork(detail.Publication.AuthorID, activity.ID, app.ActivitySubmissionInput{PublicationID: detail.Publication.ID, WorkID: work.ID, Note: "作者创作说明"})
			if err == nil {
				break
			}
		}
	}
	if submission == nil {
		t.Fatal("隔离数据中没有有效可投稿快照")
	}
	submissionPath := "/api/admin/v1/activity-submissions/" + submission.ID
	f.request(t, http.MethodPost, submissionPath+"/review", f.tokens["reviewer"], map[string]any{"status": "approved"}, http.StatusBadRequest)
	reviewed := cmsHTTPData[cms.ActivitySubmission](t, f.request(t, http.MethodPost, submissionPath+"/review", f.tokens["reviewer"], map[string]any{"status": "approved", "note": "已核对参赛快照", "expectedUpdatedAt": submission.UpdatedAt}, http.StatusOK))
	f.request(t, http.MethodPost, submissionPath+"/score", f.tokens["reviewer"], map[string]any{"comment": "缺少评分"}, http.StatusBadRequest)
	f.request(t, http.MethodPost, submissionPath+"/score", f.tokens["reviewer"], map[string]any{"score": nil}, http.StatusBadRequest)
	f.request(t, http.MethodPost, submissionPath+"/score", f.tokens["reviewer"], map[string]any{"score": 0, "expectedUpdatedAt": reviewed.UpdatedAt.Add(time.Nanosecond)}, http.StatusConflict)
	scored := cmsHTTPData[cms.ActivitySubmission](t, f.request(t, http.MethodPost, submissionPath+"/score", f.tokens["reviewer"], map[string]any{"score": 0, "comment": "明确零分", "expectedUpdatedAt": reviewed.UpdatedAt}, http.StatusOK))
	if scored.JudgeCount != 1 || scored.AverageScore != 0 || len(scored.Scores) != 1 || scored.Scores[0].Score != 0 || scored.Note != "作者创作说明" {
		t.Fatal("零分、评委数量或原创作说明错误")
	}
}

func TestCMSHTTPFeedbackRouteHistoryAndArchivePermissions(t *testing.T) {
	f := newCMSHTTPFixture(t)
	feedback := cmsHTTPData[cms.Feedback](t, f.request(t, http.MethodPost, "/api/v1/me/feedback", f.userJWT, map[string]any{"content": "HTTP 测试反馈"}, http.StatusCreated))
	path := "/api/admin/v1/feedback/" + feedback.ID + "/reply"
	f.request(t, http.MethodPost, path, f.tokens["reviewer"], map[string]any{"reply": "越权回复"}, http.StatusForbidden)
	f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"reply": "首次处理回复"}, http.StatusOK)
	updated := cmsHTTPData[cms.Feedback](t, f.request(t, http.MethodPost, path, f.tokens["operator"], map[string]any{"reply": "后续处理回复"}, http.StatusOK))
	if updated.Reply != "后续处理回复" || len(updated.Replies) != 2 || updated.Replies[0].Body != "首次处理回复" || updated.Replies[1].Body != "后续处理回复" || updated.Replies[1].ActorName != "测试管理员" {
		t.Fatal("反馈未保留首次与当前处理人历史")
	}
	f.request(t, http.MethodGet, "/api/admin/v1/export.csv?table=feedback", f.tokens["operator"], nil, http.StatusForbidden)
	response := f.request(t, http.MethodGet, "/api/admin/v1/export.csv?table=feedback", f.tokens["auditor"], nil, http.StatusOK)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(response.Body.String(), "\ufeff"))).ReadAll()
	if err != nil || len(rows) < 2 || !strings.Contains(response.Body.String(), "首次处理回复") || !strings.Contains(response.Body.String(), "后续处理回复") {
		t.Fatal("实际 CSV 路由未包含完整回复信息")
	}
	f.request(t, http.MethodGet, "/api/admin/v1/feedback/archive.zip", f.tokens["auditor"], nil, http.StatusForbidden)
	f.request(t, http.MethodGet, "/api/admin/v1/feedback/archive.zip?status=invalid", f.tokens["operator"], nil, http.StatusBadRequest)
	archive := f.request(t, http.MethodGet, "/api/admin/v1/feedback/archive.zip?status=resolved", f.tokens["operator"], nil, http.StatusOK)
	if archive.Header().Get("Content-Type") != "application/zip" || archive.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("反馈归档缺少文件类型或私有缓存边界")
	}
}
