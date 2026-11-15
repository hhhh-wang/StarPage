package httpserver

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func TestOrgEntryHTTPIndependentTokensScopeExportAndLogout(t *testing.T) {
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
	handler := NewRouterWithService(cfg, logger, service)
	super := identity.Actor{Role: "super_admin"}
	for _, account := range service.AdminAccounts() {
		if account.Admin.Role == "super_admin" {
			super.AdminID = account.Admin.ID
			break
		}
	}
	createOrganization := func(code string) (*identity.Organization, *app.OrgSession) {
		t.Helper()
		password := secret()
		username := "owner_" + strings.ToLower(code)
		organization, err := service.CreateAdminOrganization(super, app.AdminOrganizationInput{Name: "HTTP 测试学校 " + code, Code: code, AdminUsername: username, AdminPassword: password, QuotaPoints: 1000, StorageQuotaMB: 100})
		if err != nil {
			t.Fatal("无法创建隔离测试机构")
		}
		session, err := service.OrgLogin(app.OrgLoginInput{OrganizationCode: organization.Code, Username: username, Password: password})
		if err != nil {
			t.Fatal("测试机构登录失败")
		}
		return organization, session
	}
	organization, session := createOrganization("ORG_HTTP_A")
	foreignOrganization, foreignSession := createOrganization("ORG_HTTP_B")
	actor, err := service.VerifyOrgToken(session.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	foreignActor, err := service.VerifyOrgToken(foreignSession.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	teacherPassword := secret()
	teacherPhone := "1" + strings.Repeat("0", 9) + "1"
	teacher, err := service.CreateOrgMember(actor, app.CreateOrgMemberInput{Role: identity.RoleTeacher, Name: "HTTP 测试教师", Phone: teacherPhone, Password: teacherPassword})
	if err != nil {
		t.Fatal("测试教师创建失败")
	}
	class, err := service.CreateOrgClass(actor, app.CreateClassInput{Name: "HTTP 测试班", Grade: "三年级", TeacherID: teacher.User.ID})
	if err != nil {
		t.Fatal("测试班级创建失败")
	}
	if _, err := service.CreateOrgMember(actor, app.CreateOrgMemberInput{Role: identity.RoleStudent, Name: "HTTP 测试学生", Phone: "1" + strings.Repeat("0", 9) + "2", Password: secret(), ClassIDs: []string{class.ID}}); err != nil {
		t.Fatal("测试学生创建失败")
	}
	if _, err := service.CreateOrgMember(foreignActor, app.CreateOrgMemberInput{Role: identity.RoleStudent, Name: "其他机构学生", Phone: "1" + strings.Repeat("0", 9) + "3", Password: secret()}); err != nil {
		t.Fatal("其他测试机构学生创建失败")
	}
	teacherSession, err := service.OrgLogin(app.OrgLoginInput{OrganizationCode: organization.Code, Username: teacherPhone, Password: teacherPassword})
	if err != nil {
		t.Fatal("测试教师登录失败")
	}
	request := func(method, path, token string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(payload))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Request-ID", "org-entry-http-test")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s 状态 %d，预期 %d", method, path, w.Code, status)
		}
		if strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			var envelope struct {
				Code      int    `json:"code"`
				RequestID string `json:"requestId"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.RequestID == "" || status >= 400 && envelope.Code == 0 {
				t.Fatal("JSON 响应缺少合法错误码或请求追踪标识")
			}
		}
		return w
	}
	request(http.MethodGet, "/api/org/v1/dashboard", "", nil, http.StatusUnauthorized)
	request(http.MethodGet, "/api/org/v1/dashboard", session.RefreshToken, nil, http.StatusForbidden)
	userSession, err := service.Register(app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: secret(), Nickname: "HTTP 普通测试账号", AgreeTerms: true, AgreePrivacy: true})
	if err != nil {
		t.Fatal("普通测试账号创建失败")
	}
	request(http.MethodGet, "/api/org/v1/dashboard", userSession.AccessToken, nil, http.StatusUnauthorized)
	request(http.MethodGet, "/api/admin/v1/auth/me", session.AccessToken, nil, http.StatusUnauthorized)
	request(http.MethodGet, "/api/v1/me", session.AccessToken, nil, http.StatusUnauthorized)
	view := request(http.MethodGet, "/api/org/v1/dashboard?organizationId="+foreignOrganization.ID, session.AccessToken, nil, http.StatusOK)
	var envelope struct {
		Data app.OrgDashboard `json:"data"`
	}
	if err := json.Unmarshal(view.Body.Bytes(), &envelope); err != nil || envelope.Data.Organization.ID != organization.ID || envelope.Data.StudentCount != 1 || envelope.Data.TeacherCount != 1 || envelope.Data.Scope != "organization" {
		t.Fatal("URL 参数绕过令牌机构范围，或概览成员计数错误")
	}
	if strings.Contains(view.Body.String(), "其他机构学生") || strings.Contains(view.Body.String(), foreignOrganization.ID) {
		t.Fatal("机构概览泄漏其他机构数据")
	}
	teacherView := request(http.MethodGet, "/api/org/v1/dashboard", teacherSession.AccessToken, nil, http.StatusOK)
	if err := json.Unmarshal(teacherView.Body.Bytes(), &envelope); err != nil || envelope.Data.Scope != "classes" || envelope.Data.ClassCount != 1 || envelope.Data.StudentCount != 1 {
		t.Fatal("教师令牌没有限定负责班级")
	}
	request(http.MethodGet, "/api/org/v1/learning/export", teacherSession.AccessToken, nil, http.StatusForbidden)
	export := request(http.MethodGet, "/api/org/v1/learning/export", session.AccessToken, nil, http.StatusOK)
	if !strings.HasPrefix(export.Header().Get("Content-Type"), "text/csv") || export.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(export.Body.String(), "其他机构学生") || !strings.Contains(export.Body.String(), "完成课时") {
		t.Fatal("学情下载头部、字段或机构范围错误")
	}
	traced := false
	auditData, err := json.Marshal(service.OrgAudit(actor))
	var audits []struct {
		Action    string `json:"action"`
		RequestID string `json:"requestId"`
		IP        string `json:"ip"`
	}
	if err != nil || json.Unmarshal(auditData, &audits) != nil {
		t.Fatal("机构审计不是可读取的 JSON 记录")
	}
	for _, audit := range audits {
		if audit.Action == "org.learning.export" && audit.RequestID == "org-entry-http-test" && audit.IP != "" {
			traced = true
		}
	}
	if !traced {
		t.Fatal("机构导出审计未携带 HTTP 请求追踪标识")
	}
	if _, err := service.UpdateOrgMemberStatus(actor, teacher.Member.ID, identity.StatusDisabled); err != nil {
		t.Fatal("测试教师停用失败")
	}
	request(http.MethodGet, "/api/org/v1/dashboard", teacherSession.AccessToken, nil, http.StatusUnauthorized)
	request(http.MethodPost, "/api/org/v1/auth/logout", session.AccessToken, map[string]string{"refreshToken": session.RefreshToken}, http.StatusOK)
	request(http.MethodGet, "/api/org/v1/auth/me", session.AccessToken, nil, http.StatusUnauthorized)
	request(http.MethodPost, "/api/org/v1/auth/refresh", "", map[string]string{"refreshToken": session.RefreshToken}, http.StatusUnauthorized)
	request(http.MethodGet, "/api/org/v1/dashboard", foreignSession.AccessToken, nil, http.StatusOK)
}
