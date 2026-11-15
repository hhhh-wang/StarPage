package httpserver

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresHTTPIdentityRefreshLogoutAndFailedLoginCommit(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	ctx := context.Background()
	password := postgresHTTPSecret(t)
	initial := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "5", Password: password, Nickname: "HTTP会话测试", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	rotated := cmsHTTPData[app.AuthSession](t, replica.request(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{"refreshToken": initial.RefreshToken}, http.StatusOK))
	first.request(t, http.MethodGet, "/api/v1/me", initial.AccessToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{"refreshToken": initial.RefreshToken}, http.StatusUnauthorized)
	first.request(t, http.MethodGet, "/api/v1/me", rotated.AccessToken, nil, http.StatusOK)
	second := cmsHTTPData[app.AuthSession](t, first.request(t, http.MethodPost, "/api/v1/auth/login", "", app.LoginInput{Account: initial.User.Phone, Password: password, Device: "第二HTTP设备"}, http.StatusOK))
	items := cmsHTTPData[[]identity.SessionInfo](t, replica.request(t, http.MethodGet, "/api/v1/me/sessions", rotated.AccessToken, nil, http.StatusOK))
	if len(items) != 2 || !items[0].Current {
		t.Fatal("设备列表没有使用已提交会话")
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION reject_identity_http_login() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'test login commit rollback'; END $$;
 CREATE TRIGGER reject_identity_http_login BEFORE INSERT ON sessions FOR EACH ROW EXECUTE FUNCTION reject_identity_http_login()`); err != nil {
		t.Fatal(err)
	}
	failed := replica.request(t, http.MethodPost, "/api/v1/auth/login", "", app.LoginInput{Account: initial.User.Phone, Password: password}, http.StatusServiceUnavailable)
	if strings.Contains(failed.Body.String(), "accessToken") || strings.Contains(failed.Body.String(), "refreshToken") || strings.Contains(failed.Body.String(), "sessions") {
		t.Fatal("失败提交仍返回令牌或内部存储信息")
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER reject_identity_http_login ON sessions`); err != nil {
		t.Fatal(err)
	}
	items = cmsHTTPData[[]identity.SessionInfo](t, first.request(t, http.MethodGet, "/api/v1/me/sessions", rotated.AccessToken, nil, http.StatusOK))
	if len(items) != 2 {
		t.Fatal("回滚仍留下未确认登录设备")
	}
	first.request(t, http.MethodPost, "/api/v1/me/sessions/revoke-others", rotated.AccessToken, nil, http.StatusOK)
	replica.request(t, http.MethodGet, "/api/v1/me", second.AccessToken, nil, http.StatusUnauthorized)
	replica.request(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{"refreshToken": second.RefreshToken}, http.StatusUnauthorized)
	replica.request(t, http.MethodPost, "/api/v1/auth/logout", rotated.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodPost, "/api/v1/auth/refresh", "", map[string]any{"refreshToken": rotated.RefreshToken}, http.StatusUnauthorized)
}

func TestPostgresHTTPIdentityDatabaseFailureIsRetryableAndSanitized(t *testing.T) {
	fixture, _, connection := postgresHTTPService(t)
	ctx := context.Background()
	session := cmsHTTPData[app.AuthSession](t, fixture.request(t, http.MethodPost, "/api/v1/auth/register", "", app.RegisterInput{Phone: "1" + strings.Repeat("0", 9) + "6", Password: postgresHTTPSecret(t), Nickname: "HTTP核验失败测试", AgreeTerms: true, AgreePrivacy: true}, http.StatusCreated))
	if _, err := connection.Exec(ctx, `ALTER TABLE identity_revoked_tokens RENAME TO identity_revoked_tokens_unavailable`); err != nil {
		t.Fatal(err)
	}
	failed := fixture.request(t, http.MethodGet, "/api/v1/me", session.AccessToken, nil, http.StatusServiceUnavailable)
	for _, fragment := range []string{"identity_revoked", "SELECT ", "postgres", "accessToken", "password"} {
		if strings.Contains(failed.Body.String(), fragment) {
			t.Fatal("身份核验失败泄露内部信息")
		}
	}
	if _, err := connection.Exec(ctx, `ALTER TABLE identity_revoked_tokens_unavailable RENAME TO identity_revoked_tokens`); err != nil {
		t.Fatal(err)
	}
	fixture.request(t, http.MethodGet, "/api/v1/me", session.AccessToken, nil, http.StatusOK)
}

func TestPostgresHTTPIndependentAdminSessionRotation(t *testing.T) {
	first, cfg, _ := postgresHTTPService(t)
	ctx := context.Background()
	var root identity.Actor
	for _, entry := range first.service.AdminAccounts() {
		if entry.Admin.Role == "super_admin" {
			root = identity.Actor{AdminID: entry.Admin.ID, Role: entry.Admin.Role}
			break
		}
	}
	password := postgresHTTPSecret(t)
	release, err := first.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := first.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "http-identity-admin", DisplayName: "HTTP身份操作员", Role: "operator", Password: password, TwoFactor: false, Reason: "隔离会话验证"})
	if err != nil {
		release()
		t.Fatal(err)
	}
	if err := first.service.Persist(ctx); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	session := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: admin.Username, Password: password}, http.StatusOK))
	replicaService, err := app.Open(ctx, cfg, commitTestLogger())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replicaService.Close)
	replica := &cmsHTTPFixture{service: replicaService, handler: NewRouterWithService(cfg, commitTestLogger(), replicaService)}
	rotated := cmsHTTPData[app.AdminSession](t, replica.request(t, http.MethodPost, "/api/admin/v1/auth/refresh", "", map[string]any{"refreshToken": session.RefreshToken}, http.StatusOK))
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", session.AccessToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodPost, "/api/admin/v1/auth/refresh", "", map[string]any{"refreshToken": session.RefreshToken}, http.StatusUnauthorized)
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", rotated.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodGet, "/api/v1/me", rotated.AccessToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodGet, "/api/org/v1/auth/me", rotated.AccessToken, nil, http.StatusUnauthorized)
}
