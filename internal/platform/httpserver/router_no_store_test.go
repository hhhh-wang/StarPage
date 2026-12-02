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
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func TestUserAPIRoutesArePrivateNoStore(t *testing.T) {
	secret := func() string {
		value := make([]byte, 32)
		if _, err := rand.Read(value); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(value)
	}
	cfg := config.Config{
		Environment:            "test",
		UploadDir:              t.TempDir(),
		ExternalWorker:         true,
		SessionSecret:          secret(),
		AdminSessionSecret:     secret(),
		OrgSessionSecret:       secret(),
		AdminMFAEncryptionKey:  secret(),
		BootstrapAdminPassword: secret(),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service := app.New(cfg, logger)
	t.Cleanup(service.Close)
	handler := NewRouterWithService(cfg, logger, service)

	request := func(method, path, token string, body []byte) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	assertPrivateNoStore := func(response *httptest.ResponseRecorder, path string) {
		t.Helper()
		if response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("Pragma") != "no-cache" {
			t.Fatalf("%s 缺少私有禁用缓存响应头", path)
		}
	}

	password := secret()
	registerBody, err := json.Marshal(app.RegisterInput{
		Phone:        "10000000031",
		Password:     password,
		Nickname:     "缓存边界测试",
		AgreeTerms:   true,
		AgreePrivacy: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	registered := request(http.MethodPost, "/api/v1/auth/register", "", registerBody)
	if registered.Code != http.StatusCreated {
		t.Fatalf("注册失败：%d %s", registered.Code, registered.Body.String())
	}
	assertPrivateNoStore(registered, "/api/v1/auth/register")
	session := cmsHTTPData[app.AuthSession](t, registered)

	loginBody, err := json.Marshal(app.LoginInput{Account: "10000000031", Password: password})
	if err != nil {
		t.Fatal(err)
	}
	loggedIn := request(http.MethodPost, "/api/v1/auth/login", "", loginBody)
	if loggedIn.Code != http.StatusOK {
		t.Fatalf("登录失败：%d %s", loggedIn.Code, loggedIn.Body.String())
	}
	assertPrivateNoStore(loggedIn, "/api/v1/auth/login")

	profile := request(http.MethodGet, "/api/v1/me", session.AccessToken, nil)
	if profile.Code != http.StatusOK {
		t.Fatalf("读取本人资料失败：%d %s", profile.Code, profile.Body.String())
	}
	assertPrivateNoStore(profile, "/api/v1/me")

	unauthorized := request(http.MethodGet, "/api/v1/me", "", nil)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("未认证访问返回状态 %d", unauthorized.Code)
	}
	assertPrivateNoStore(unauthorized, "/api/v1/me")

	health := request(http.MethodGet, "/api/v1/healthz", "", nil)
	if health.Code != http.StatusOK {
		t.Fatalf("用户 API 健康检查失败：%d", health.Code)
	}
	assertPrivateNoStore(health, "/api/v1/healthz")

	publicHome := request(http.MethodGet, "/api/public/v1/home", "", nil)
	if publicHome.Code != http.StatusOK {
		t.Fatalf("公共 API 路由被误伤：%d %s", publicHome.Code, publicHome.Body.String())
	}
}
