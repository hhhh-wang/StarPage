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

func TestAdminConsoleHTTPPermissionsAndUserActions(t *testing.T) {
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
	operator := identity.Actor{Role: "super_admin"}
	for _, row := range service.AdminAccounts() {
		if row.Admin.Role == "super_admin" {
			operator.AdminID = row.Admin.ID
			break
		}
	}
	login := func(role string) string {
		password := secret()
		_, err := service.CreateAdminAccount(operator, app.AdminAccountInput{Username: "console-" + role, DisplayName: "测试管理员", Role: role, Password: password, Reason: "初始化隔离测试账号"})
		if err != nil {
			t.Fatal("创建测试管理员失败")
		}
		session, err := service.AdminLogin(app.AdminLoginInput{Username: "console-" + role, Password: password})
		if err != nil {
			t.Fatal("测试管理员登录失败")
		}
		return session.AccessToken
	}
	operatorToken, reviewerToken := login("operator"), login("reviewer")
	user, err := service.Register(app.RegisterInput{Phone: "1" + strings.Repeat("0", 10), Password: secret(), Nickname: "测试用户", AgreeTerms: true, AgreePrivacy: true})
	if err != nil {
		t.Fatal("创建测试用户失败")
	}
	request := func(method, path, token string, body any, expected int) map[string]json.RawMessage {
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
		handler.ServeHTTP(w, r)
		if w.Code != expected {
			t.Fatalf("%s %s: 状态 %d，预期 %d", method, path, w.Code, expected)
		}
		var envelope struct {
			Code      int                        `json:"code"`
			Data      map[string]json.RawMessage `json:"data"`
			RequestID string                     `json:"requestId"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
			t.Fatal("响应不是合法 JSON")
		}
		if envelope.RequestID == "" || (expected >= 400 && envelope.Code == 0) {
			t.Fatal("响应缺少追踪标识或错误码")
		}
		return envelope.Data
	}
	request(http.MethodGet, "/api/admin/v1/dashboard", "", nil, http.StatusUnauthorized)
	request(http.MethodGet, "/api/admin/v1/courses", reviewerToken, nil, http.StatusForbidden)
	request(http.MethodGet, "/api/admin/v1/learning-analytics/export", reviewerToken, nil, http.StatusForbidden)
	request(http.MethodPost, "/api/admin/v1/courses", operatorToken, map[string]any{"title": "空课程", "status": "published", "lessons": []any{}}, http.StatusBadRequest)
	createdCourse := request(http.MethodPost, "/api/admin/v1/courses", operatorToken, map[string]any{"title": "HTTP 测试课程", "status": "draft", "lessons": []map[string]any{{"title": "测试课时", "content": "教学内容", "durationMinutes": 20}}}, http.StatusOK)
	var courseID string
	if err := json.Unmarshal(createdCourse["id"], &courseID); err != nil || courseID == "" {
		t.Fatal("课程创建未返回标识")
	}
	request(http.MethodPatch, "/api/admin/v1/courses/"+courseID+"/status", operatorToken, map[string]any{"status": "published"}, http.StatusOK)
	request(http.MethodPatch, "/api/admin/v1/courses/"+courseID+"/status", reviewerToken, map[string]any{"status": "archived"}, http.StatusForbidden)
	request(http.MethodGet, "/api/admin/v1/jobs?page=1&pageSize=20", reviewerToken, nil, http.StatusOK)
	request(http.MethodPost, "/api/admin/v1/jobs/missing/retry", reviewerToken, map[string]any{}, http.StatusForbidden)
	request(http.MethodPost, "/api/admin/v1/jobs/missing/cancel", reviewerToken, map[string]any{"reason": "测试"}, http.StatusForbidden)
	request(http.MethodGet, "/api/admin/v1/jobs/missing/retry-estimate", reviewerToken, nil, http.StatusForbidden)
	request(http.MethodPost, "/api/admin/v1/jobs/missing/retry", operatorToken, map[string]any{"reason": "测试"}, http.StatusBadRequest)
	request(http.MethodGet, "/api/admin/v1/dashboard", user.AccessToken, nil, http.StatusUnauthorized)
	view := request(http.MethodGet, "/api/admin/v1/dashboard", operatorToken, nil, http.StatusOK)
	for _, field := range []string{"revenueCents", "orders", "pointsSpent"} {
		if _, exists := view[field]; exists {
			t.Fatalf("运营角色读取到财务字段 %s", field)
		}
	}
	for _, field := range []string{"succeededJobs", "failedJobs", "queuedJobs", "runningJobs", "canceledJobs", "recentJobs", "recentAudits"} {
		if _, exists := view[field]; !exists {
			t.Fatalf("概览缺少允许的字段 %s", field)
		}
	}
	path := "/api/admin/v1/users/" + user.User.ID
	request(http.MethodPost, path+"/points", reviewerToken, map[string]any{"amount": 5, "reason": "测试"}, http.StatusForbidden)
	request(http.MethodPost, path+"/points", operatorToken, map[string]any{"amount": 5, "reason": " "}, http.StatusBadRequest)
	request(http.MethodPost, path+"/points", operatorToken, map[string]any{"amount": 5, "reason": "测试调整"}, http.StatusOK)
	request(http.MethodPost, path+"/sessions/revoke", operatorToken, nil, http.StatusBadRequest)
	request(http.MethodPatch, path+"/status", operatorToken, map[string]any{"status": "disabled", "reason": "测试停用"}, http.StatusOK)
	request(http.MethodPatch, path+"/status", operatorToken, map[string]any{"status": "active", "reason": "测试恢复"}, http.StatusOK)
	if _, err := service.VerifyUserToken(user.AccessToken); err == nil {
		t.Fatal("恢复账号后旧会话仍可使用")
	}
	request(http.MethodPost, path+"/sessions/revoke", operatorToken, map[string]any{"reason": "复核会话"}, http.StatusOK)

	managerToken := login("admin_manager")
	auditorToken := login("auditor")
	financeToken := login("finance")
	request(http.MethodPost, "/api/admin/v1/orders/missing/refund", auditorToken, map[string]any{"reason": "测试"}, http.StatusForbidden)
	request(http.MethodPatch, "/api/admin/v1/plans/enjoy", financeToken, map[string]any{"name": "测试套餐", "period": "月", "priceCents": -1}, http.StatusBadRequest)
	request(http.MethodPost, "/api/admin/v1/orders/missing/refund-review", financeToken, map[string]any{"action": "approve", "note": ""}, http.StatusBadRequest)
	request(http.MethodGet, "/api/admin/v1/points/users/"+user.User.ID+"/ledger", financeToken, nil, http.StatusOK)
	previewVerified := false
	for _, work := range service.AdminWorks("", "all", "all") {
		detail, err := service.AdminWork(work.ID)
		if err != nil || detail.Publication == nil {
			continue
		}
		previewPath := "/api/admin/v1/publications/" + detail.Publication.ID
		request(http.MethodGet, previewPath, reviewerToken, nil, http.StatusOK)
		request(http.MethodGet, previewPath, auditorToken, nil, http.StatusForbidden)
		metadata := request(http.MethodGet, "/api/admin/v1/works/"+work.ID, auditorToken, nil, http.StatusOK)
		for _, field := range []string{"book", "document", "video", "cardSet"} {
			if _, exists := metadata[field]; exists {
				t.Fatalf("无预览权限返回了 %s", field)
			}
		}
		request(http.MethodPost, "/api/admin/v1/reviews/missing/approve", reviewerToken, map[string]any{"note": " "}, http.StatusBadRequest)
		request(http.MethodPost, "/api/admin/v1/reports/missing/resolve", operatorToken, map[string]any{"action": "unknown", "resolution": "测试"}, http.StatusBadRequest)
		request(http.MethodPost, "/api/admin/v1/works/"+work.ID+"/restore", reviewerToken, map[string]any{"note": " "}, http.StatusBadRequest)
		previewVerified = true
		break
	}
	if !previewVerified {
		t.Fatal("缺少用于验证预览权限的发布快照")
	}
	var target identity.Admin
	for _, row := range service.AdminAccounts() {
		if row.Admin.Username == "console-operator" {
			target = row.Admin
			break
		}
	}
	adminPath := "/api/admin/v1/admins/" + target.ID
	request(http.MethodPost, "/api/admin/v1/admins", operatorToken, map[string]any{}, http.StatusForbidden)
	request(http.MethodPatch, "/api/admin/v1/admins/"+operator.AdminID, managerToken, map[string]any{"password": secret(), "reason": "越权测试"}, http.StatusForbidden)
	request(http.MethodPatch, adminPath, managerToken, map[string]any{"displayName": "不可部分写入", "status": "invalid", "reason": "校验测试"}, http.StatusBadRequest)
	request(http.MethodPatch, adminPath, managerToken, map[string]any{"displayName": "版本测试", "expectedUpdatedAt": "2000-01-01T00:00:00Z", "reason": "过期版本"}, http.StatusConflict)
	request(http.MethodPatch, adminPath, managerToken, map[string]any{"password": secret(), "expectedUpdatedAt": target.UpdatedAt, "reason": "测试重置"}, http.StatusOK)
	request(http.MethodGet, "/api/admin/v1/dashboard", operatorToken, nil, http.StatusUnauthorized)
}
