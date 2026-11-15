package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/jackc/pgx/v5"
)

func preparePostgresHTTPAdminMFAFixture(t *testing.T, fixture *cmsHTTPFixture, cfg config.Config, connection *pgx.Conn) {
	t.Helper()
	ctx := context.Background()
	var account identity.Admin
	for _, row := range fixture.service.AdminAccounts() {
		if row.Admin.Role == "super_admin" && row.Admin.Status == identity.StatusActive {
			account = row.Admin
			break
		}
	}
	if account.ID == "" {
		t.Fatal("缺少隔离HTTP超管预置")
	}
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_http_") {
		t.Fatal("拒绝在非隔离schema准备测试超管凭据")
	}
	password := postgresHTTPSecret(t)
	hash, err := identity.HashPassword(password)
	if err != nil {
		t.Fatal("无法准备随机HTTP超管凭据")
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal("无法准备随机HTTP超管凭据事务")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE admin_users SET password_hash=$2 WHERE id=$1`, account.ID, hash); err != nil {
		t.Fatal("无法准备隔离SQL超管凭据")
	}
	if _, err := tx.Exec(ctx, `UPDATE application_state SET payload=jsonb_set(payload,ARRAY['adminCredentials',$1],jsonb_build_object('Hash',$2::text),true),state_revision=state_revision+1`, account.ID, hash); err != nil {
		t.Fatal("无法同步隔离超管兼容凭据")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("随机HTTP超管凭据事务提交失败")
	}
	if err := fixture.service.RefreshCommittedState(ctx); err != nil {
		t.Fatal("随机HTTP超管凭据无法恢复到测试实例")
	}
	login, err := fixture.service.AdminLoginContext(ctx, app.AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: cfg.AdminTwoFactorCode, RequestKey: postgresHTTPSecret(t)})
	if err != nil || login == nil || login.MFASetup == nil || login.AccessToken != "" || login.RefreshToken != "" {
		t.Fatal("HTTP超管没有进入真实受限绑定预置")
	}
	setup := login.MFASetup
	confirmed, err := fixture.service.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", setup.Secret), RequestKey: postgresHTTPSecret(t)})
	if err != nil || confirmed == nil || !confirmed.Enabled {
		t.Fatal("HTTP超管动态验证预置失败")
	}
	var sessions int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatal("受限绑定预置产生了初始普通会话")
	}
	profile, err := fixture.service.AdminProfileContext(ctx, identity.Actor{AdminID: account.ID, Role: account.Role})
	if err != nil || profile == nil || (profile.LastLoginAt == nil) != (account.LastLoginAt == nil) || profile.LastLoginAt != nil && !profile.LastLoginAt.Equal(*account.LastLoginAt) {
		t.Fatal("受限绑定预置改变了最后登录口径")
	}
}

func adminMFAHTTPAccount(t *testing.T, fixture *cmsHTTPFixture, required bool) (identity.Admin, string) {
	t.Helper()
	var root identity.Actor
	for _, row := range fixture.service.AdminAccounts() {
		if row.Admin.Role == "super_admin" && row.Admin.Status == identity.StatusActive {
			root = identity.Actor{AdminID: row.Admin.ID, Role: row.Admin.Role}
			break
		}
	}
	password := postgresHTTPSecret(t)
	ctx := context.Background()
	release, err := fixture.service.BeginStateMutation(ctx)
	if err != nil {
		t.Fatal("无法准备HTTP动态验证账号")
	}
	defer release()
	account, err := fixture.service.CreateAdminAccount(root, app.AdminAccountInput{Username: "http-mfa-" + postgresHTTPSecret(t)[:12], DisplayName: "HTTP动态验证账号", Role: "admin_manager", Password: password, TwoFactor: required, Reason: "隔离HTTP动态验证回归"})
	if err != nil {
		t.Fatal("HTTP动态验证账号创建失败")
	}
	if err := fixture.service.Persist(ctx); err != nil {
		t.Fatal("HTTP动态验证账号提交失败")
	}
	return *account, password
}

func adminMFAHTTPReplica(t *testing.T, cfg config.Config) *cmsHTTPFixture {
	t.Helper()
	service, err := app.Open(context.Background(), cfg, commitTestLogger())
	if err != nil {
		t.Fatal("HTTP动态验证第二实例启动失败")
	}
	t.Cleanup(service.Close)
	return &cmsHTTPFixture{service: service, handler: NewRouterWithService(cfg, commitTestLogger(), service)}
}

func adminMFAHTTPCode(t *testing.T, connection *pgx.Conn, adminID, secret string) string {
	t.Helper()
	counter := int64(-1)
	if adminID != "" {
		if err := connection.QueryRow(context.Background(), `SELECT last_counter FROM admin_mfa_factors WHERE admin_id=$1`, adminID).Scan(&counter); err != nil {
			t.Fatal("无法核对HTTP已消费时间窗口")
		}
	}
	now := time.Now().UTC().Unix() / 30
	for candidate := now - 1; candidate <= now+1; candidate++ {
		if candidate <= counter {
			continue
		}
		code, err := identity.TOTPCode(secret, time.Unix(candidate*30, 0), 6)
		if err != nil {
			t.Fatal("HTTP测试动态验证码生成失败")
		}
		return code
	}
	t.Fatal("HTTP测试已消费当前全部窗口")
	return ""
}

func adminMFAHTTPInjectEnrollment(t *testing.T, connection *pgx.Conn, statement string, args ...any) {
	t.Helper()
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil || !strings.HasPrefix(schema, "starpage_test_http_") {
		t.Fatal("拒绝在非隔离schema注入HTTP身份记录损坏")
	}
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal("无法准备HTTP身份记录故障事务")
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `ALTER TABLE admin_mfa_enrollments DISABLE TRIGGER admin_mfa_enrollment_guard`); err != nil {
		t.Fatal("无法隔离HTTP不可变保护故障注入")
	}
	if _, err := tx.Exec(ctx, statement, args...); err != nil {
		t.Fatal("HTTP身份记录故障注入失败")
	}
	if _, err := tx.Exec(ctx, `ALTER TABLE admin_mfa_enrollments ENABLE TRIGGER admin_mfa_enrollment_guard`); err != nil {
		t.Fatal("HTTP身份不可变保护恢复失败")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("HTTP身份故障事务提交失败")
	}
}

func adminMFAHTTPExpireEnrollment(t *testing.T, connection *pgx.Conn, cfg config.Config, setup identity.AdminMFASetup) string {
	t.Helper()
	tokens := identity.NewTokenManager(cfg.AdminSessionSecret, time.Hour, time.Hour)
	claims, err := tokens.Parse(setup.Token)
	if err != nil {
		t.Fatal("无法准备HTTP过期原绑定凭据")
	}
	var created, expires time.Time
	if err := connection.QueryRow(context.Background(), `SELECT created_at,expires_at FROM admin_mfa_enrollments WHERE id=$1`, setup.EnrollmentID).Scan(&created, &expires); err != nil {
		t.Fatal("无法读取HTTP原绑定有效区间")
	}
	created, expires = created.Add(-20*time.Minute), expires.Add(-20*time.Minute)
	claims.IssuedAt, claims.ExpiresAt = created.Unix(), expires.Unix()
	token, err := tokens.Sign(claims)
	if err != nil {
		t.Fatal("无法准备签名有效的HTTP过期绑定凭据")
	}
	hash := sha256.Sum256([]byte(token))
	adminMFAHTTPInjectEnrollment(t, connection, `UPDATE admin_mfa_enrollments SET created_at=$2,expires_at=$3,token_hash=$4 WHERE id=$1`, setup.EnrollmentID, created, expires, hex.EncodeToString(hash[:]))
	return token
}

func adminMFAHTTPNoSecrets(t *testing.T, body []byte, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		quoted, _ := json.Marshal(secret)
		if strings.Contains(string(body), string(quoted)) {
			t.Fatal("HTTP只读或持久状态泄露动态验证凭据")
		}
	}
}

func adminMFAHTTPSetup(t *testing.T, response *httptest.ResponseRecorder) identity.AdminMFASetup {
	t.Helper()
	var envelope struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || len(envelope.Data) != 1 || envelope.Data["mfaSetup"] == nil {
		t.Fatal("受限HTTP绑定结果包含普通会话字段")
	}
	var setup identity.AdminMFASetup
	if err := json.Unmarshal(envelope.Data["mfaSetup"], &setup); err != nil || setup.EnrollmentID == "" || setup.Token == "" || setup.Secret == "" || setup.Issuer != "星页" {
		t.Fatal("HTTP绑定结果不完整")
	}
	if !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("绑定密钥响应未禁止缓存")
	}
	return setup
}

type adminMFAHTTPWriteFailure struct {
	header http.Header
	status int
	failed bool
}

func (w *adminMFAHTTPWriteFailure) Header() http.Header    { return w.header }
func (w *adminMFAHTTPWriteFailure) WriteHeader(status int) { w.status = status }
func (w *adminMFAHTTPWriteFailure) Write([]byte) (int, error) {
	w.failed = true
	return 0, io.ErrClosedPipe
}

func TestPostgresHTTPAdminMFARestrictedLoginAndLostConfirmationResponse(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	account, password := adminMFAHTTPAccount(t, first, true)
	setup := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	for _, path := range []string{"/api/admin/v1/auth/me", "/api/admin/v1/admins", "/api/admin/v1/auth/mfa/status"} {
		first.request(t, http.MethodGet, path, setup.Token, nil, http.StatusForbidden)
	}
	first.request(t, http.MethodPost, "/api/admin/v1/auth/refresh", "", map[string]any{"refreshToken": setup.Token}, http.StatusUnauthorized)
	first.request(t, http.MethodGet, "/api/v1/me", setup.Token, nil, http.StatusUnauthorized)
	first.request(t, http.MethodGet, "/api/org/v1/auth/me", setup.Token, nil, http.StatusUnauthorized)
	other, otherPassword := adminMFAHTTPAccount(t, first, true)
	otherSetup := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: other.Username, Password: otherPassword, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	first.request(t, http.MethodGet, "/api/admin/v1/auth/mfa/enrollments/"+otherSetup.EnrollmentID, setup.Token, nil, http.StatusUnauthorized)
	path := "/api/admin/v1/auth/mfa/enrollments/" + setup.EnrollmentID
	confirm := identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", setup.Secret), RequestKey: postgresHTTPSecret(t)}
	body, err := json.Marshal(confirm)
	if err != nil {
		t.Fatal("无法准备HTTP确认请求")
	}
	request := httptest.NewRequest(http.MethodPost, path+"/confirm", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+setup.Token)
	failed := &adminMFAHTTPWriteFailure{header: make(http.Header)}
	first.handler.ServeHTTP(failed, request)
	if failed.status != http.StatusOK || !failed.failed {
		t.Fatal("未在真实已提交确认之后模拟响应写出丢失")
	}
	replica := adminMFAHTTPReplica(t, cfg)
	queriedResponse := replica.request(t, http.MethodGet, path, setup.Token, nil, http.StatusOK)
	queried := cmsHTTPData[identity.AdminMFAStatus](t, queriedResponse)
	if !queried.Enabled || queried.EnrollmentStatus != "consumed" || queried.EnrolledAt == nil {
		t.Fatal("原HTTP绑定凭据无法跨实例核对丢失的确认响应")
	}
	adminMFAHTTPNoSecrets(t, queriedResponse.Body.Bytes(), setup.Secret, setup.Token, password, confirm.Code)
	if !strings.Contains(queriedResponse.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("绑定状态响应未禁止缓存")
	}
	replayed := cmsHTTPData[identity.AdminMFAStatus](t, first.request(t, http.MethodPost, path+"/confirm", setup.Token, confirm, http.StatusOK))
	if !replayed.Enabled || replayed.EnrollmentStatus != "consumed" || replayed.EnrolledAt == nil || !replayed.EnrolledAt.Equal(*queried.EnrolledAt) {
		t.Fatal("原HTTP确认请求没有返回原终态")
	}
	first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: confirm.Code, RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	loginInput := app.AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAHTTPCode(t, connection, account.ID, setup.Secret), RequestKey: postgresHTTPSecret(t)}
	ordinary := cmsHTTPData[app.AdminSession](t, replica.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", loginInput, http.StatusOK))
	if ordinary.AccessToken == "" || ordinary.RefreshToken == "" || ordinary.MFASetup != nil || ordinary.Admin.ID != account.ID || !ordinary.Admin.TwoFactor || ordinary.Admin.TwoFactorMode != "totp" {
		t.Fatal("HTTP动态登录没有返回当前普通会话")
	}
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", ordinary.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodGet, path, ordinary.AccessToken, nil, http.StatusUnauthorized)
	replay := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", loginInput, http.StatusOK))
	if replay.AccessToken != ordinary.AccessToken || replay.RefreshToken != ordinary.RefreshToken {
		t.Fatal("HTTP原登录重放签发了额外会话")
	}
	var payload []byte
	var sessions int
	if err := connection.QueryRow(context.Background(), `SELECT payload FROM application_state`).Scan(&payload); err != nil {
		t.Fatal("无法读取HTTP已提交身份状态")
	}
	adminMFAHTTPNoSecrets(t, payload, setup.Secret, setup.Token, password, confirm.Code)
	if err := connection.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE principal_kind='admin' AND admin_id=$1`, account.ID).Scan(&sessions); err != nil || sessions != 1 {
		t.Fatal("受限绑定或原请求重放创建了额外普通设备")
	}
}

func TestPostgresHTTPAdminMFAOptionalRotationDisableAndProfileGuard(t *testing.T) {
	first, _, connection := postgresHTTPService(t)
	account, password := adminMFAHTTPAccount(t, first, false)
	old := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/begin", old.AccessToken, identity.AdminMFABeginInput{Password: postgresHTTPSecret(t), RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	setup := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/begin", old.AccessToken, identity.AdminMFABeginInput{Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/enrollments/"+setup.EnrollmentID+"/confirm", setup.Token, identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", setup.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusOK)
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", old.AccessToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodPost, "/api/admin/v1/auth/refresh", "", map[string]any{"refreshToken": old.RefreshToken}, http.StatusUnauthorized)
	current := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAHTTPCode(t, connection, account.ID, setup.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	first.request(t, http.MethodPatch, "/api/admin/v1/admins/"+account.ID, current.AccessToken, map[string]any{"twoFactor": false, "reason": "不能使用账号资料关闭设备"}, http.StatusForbidden)
	first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/begin", current.AccessToken, identity.AdminMFABeginInput{Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	rotated := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/begin", current.AccessToken, identity.AdminMFABeginInput{Password: password, Code: adminMFAHTTPCode(t, connection, account.ID, setup.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	if rotated.Secret == setup.Secret || rotated.EnrollmentID == setup.EnrollmentID {
		t.Fatal("HTTP设备轮换没有分配独立设备")
	}
	first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/enrollments/"+rotated.EnrollmentID+"/confirm", rotated.Token, identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", rotated.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusOK)
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", current.AccessToken, nil, http.StatusUnauthorized)
	next := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAHTTPCode(t, connection, account.ID, rotated.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/disable", next.AccessToken, identity.AdminMFADisableInput{Password: postgresHTTPSecret(t), Code: "invalid", Reason: "本人密码复核", RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	status := cmsHTTPData[identity.AdminMFAStatus](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/disable", next.AccessToken, identity.AdminMFADisableInput{Password: password, Code: adminMFAHTTPCode(t, connection, account.ID, rotated.Secret), Reason: "可选设备关闭回归", RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	if status.Enabled || status.Required {
		t.Fatal("HTTP本人复核未关闭可选设备")
	}
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", next.AccessToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodPost, "/api/admin/v1/auth/refresh", "", map[string]any{"refreshToken": next.RefreshToken}, http.StatusUnauthorized)
	plain := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	if plain.AccessToken == "" || plain.Admin.TwoFactor {
		t.Fatal("关闭可选设备后没有使用当前密码正常登录")
	}
	first.request(t, http.MethodPost, "/api/admin/v1/auth/logout", plain.AccessToken, nil, http.StatusOK)
	first.request(t, http.MethodGet, "/api/admin/v1/auth/me", plain.AccessToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodPost, "/api/admin/v1/auth/refresh", "", map[string]any{"refreshToken": plain.RefreshToken}, http.StatusUnauthorized)
}

func TestPostgresHTTPAdminMFAAttemptsExpiryAndSanitizedReadFailure(t *testing.T) {
	first, cfg, connection := postgresHTTPService(t)
	account, password := adminMFAHTTPAccount(t, first, false)
	ordinary := cmsHTTPData[app.AdminSession](t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	setup := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/begin", ordinary.AccessToken, identity.AdminMFABeginInput{Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	path := "/api/admin/v1/auth/mfa/enrollments/" + setup.EnrollmentID
	for attempt := 1; attempt <= 5; attempt++ {
		expected := http.StatusUnauthorized
		if attempt == 5 {
			expected = http.StatusTooManyRequests
		}
		response := first.request(t, http.MethodPost, path+"/confirm", setup.Token, identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: postgresHTTPSecret(t)}, expected)
		adminMFAHTTPNoSecrets(t, response.Body.Bytes(), setup.Secret, setup.Token, password)
	}
	canceled := cmsHTTPData[identity.AdminMFAStatus](t, first.request(t, http.MethodGet, path, setup.Token, nil, http.StatusOK))
	if canceled.Enabled || canceled.EnrollmentStatus != "canceled" {
		t.Fatal("HTTP第五次错误没有取消绑定")
	}
	first.request(t, http.MethodPost, path+"/confirm", setup.Token, identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", setup.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	expiring := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/begin", ordinary.AccessToken, identity.AdminMFABeginInput{Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	expiredToken := adminMFAHTTPExpireEnrollment(t, connection, cfg, expiring)
	first.request(t, http.MethodGet, "/api/admin/v1/auth/mfa/enrollments/"+expiring.EnrollmentID, expiredToken, nil, http.StatusUnauthorized)
	first.request(t, http.MethodPost, "/api/admin/v1/auth/mfa/enrollments/"+expiring.EnrollmentID+"/confirm", expiredToken, identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", expiring.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	if _, err := connection.Exec(context.Background(), `ALTER TABLE admin_mfa_factors RENAME TO http_mfa_factors_unavailable`); err != nil {
		t.Fatal("无法注入HTTP因子读取故障")
	}
	failed := first.request(t, http.MethodGet, "/api/admin/v1/auth/mfa/status", ordinary.AccessToken, nil, http.StatusServiceUnavailable)
	for _, fragment := range []string{"admin_mfa_factors", "SELECT ", "postgres", "ciphertext", "tokenHash"} {
		if strings.Contains(failed.Body.String(), fragment) {
			t.Fatal("HTTP身份存储故障泄露内部信息")
		}
	}
	adminMFAHTTPNoSecrets(t, failed.Body.Bytes(), setup.Secret, setup.Token, expiring.Secret, expiring.Token, password)
	if _, err := connection.Exec(context.Background(), `ALTER TABLE http_mfa_factors_unavailable RENAME TO admin_mfa_factors`); err != nil {
		t.Fatal("无法恢复HTTP因子读取")
	}
	status := cmsHTTPData[identity.AdminMFAStatus](t, first.request(t, http.MethodGet, "/api/admin/v1/auth/mfa/status", ordinary.AccessToken, nil, http.StatusOK))
	if status.Enabled {
		t.Fatal("失败或过期绑定仍然启用了设备")
	}
}

func TestPostgresHTTPAdminMFARejectsCorruptedOriginalTokenEvidence(t *testing.T) {
	first, _, connection := postgresHTTPService(t)
	account, password := adminMFAHTTPAccount(t, first, true)
	setup := adminMFAHTTPSetup(t, first.request(t, http.MethodPost, "/api/admin/v1/auth/login", "", app.AdminLoginInput{Username: account.Username, Password: password, RequestKey: postgresHTTPSecret(t)}, http.StatusOK))
	adminMFAHTTPInjectEnrollment(t, connection, `UPDATE admin_mfa_enrollments SET token_hash=$2 WHERE id=$1`, setup.EnrollmentID, postgresHTTPSecret(t))
	path := "/api/admin/v1/auth/mfa/enrollments/" + setup.EnrollmentID
	response := first.request(t, http.MethodGet, path, setup.Token, nil, http.StatusUnauthorized)
	adminMFAHTTPNoSecrets(t, response.Body.Bytes(), setup.Secret, setup.Token, password)
	response = first.request(t, http.MethodPost, path+"/confirm", setup.Token, identity.AdminMFAConfirmInput{Code: adminMFAHTTPCode(t, connection, "", setup.Secret), RequestKey: postgresHTTPSecret(t)}, http.StatusUnauthorized)
	adminMFAHTTPNoSecrets(t, response.Body.Bytes(), setup.Secret, setup.Token, password)
	var status string
	var attempts int
	if err := connection.QueryRow(context.Background(), `SELECT status,attempts FROM admin_mfa_enrollments WHERE id=$1`, setup.EnrollmentID).Scan(&status, &attempts); err != nil || status != "pending" || attempts != 0 {
		t.Fatal("损坏原凭据拒绝仍推进了绑定或错误次数")
	}
}
