package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func openAdminMFACommandsFixture(t *testing.T) (*StateStore, *pgx.Conn, string, identity.AdminAuthenticationRuntime) {
	t.Helper()
	store, connection, _ := openDirectoryFixture(t)
	password := identityFixturePassword(t)
	hash, err := identity.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(context.Background(), `UPDATE admin_users SET password_hash=$1 WHERE id='admin'`, hash); err != nil {
		t.Fatal(err)
	}
	cipher, err := identity.NewMFACipher(identityFixturePassword(t))
	if err != nil {
		t.Fatal(err)
	}
	runtime := identity.AdminAuthenticationRuntime{Cipher: cipher, Tokens: identity.NewTokenManager(identityFixturePassword(t), time.Hour, 24*time.Hour), LegacyCode: identityFixturePassword(t)[:16]}
	return store, connection, password, runtime
}

func adminMFARows(t *testing.T, connection *pgx.Conn) map[string]string {
	t.Helper()
	result := map[string]string{}
	for _, table := range []string{"application_state", "application_state_commits", "admin_users", "admin_mfa_factors", "admin_mfa_enrollments", "admin_mfa_command_receipts", "admin_authentication_receipts", "sessions", "identity_login_failures", "audit_logs"} {
		var value string
		if err := connection.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(r) ORDER BY to_jsonb(r)::text),'[]'::jsonb)::text FROM `+pgx.Identifier{table}.Sanitize()+` r`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		result[table] = value
	}
	return result
}

func adminMFALogin(t *testing.T, store *StateStore, password, code, key string, runtime identity.AdminAuthenticationRuntime) *identity.AdminAuthenticationResult {
	t.Helper()
	value, err := store.AuthenticateAdmin(context.Background(), identity.AdminAuthenticationInput{Username: " IDENTITY-ADMIN ", Password: password, TwoFactorCode: code, RequestKey: key, IP: "127.0.0.1"}, runtime)
	if err != nil || value == nil || value.Status != 200 {
		t.Fatal("管理员当前SQL身份登录未成功", err)
	}
	return value
}

func adminMFASecret(t *testing.T, enrollment identity.AdminMFAEnrollment, runtime identity.AdminAuthenticationRuntime) string {
	t.Helper()
	secret, err := runtime.Cipher.Open(enrollment.AdminID, enrollment.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func adminMFACode(t *testing.T, secret string, shift time.Duration) string {
	t.Helper()
	value, err := identity.TOTPCode(secret, time.Now().UTC().Add(shift), 6)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func enrollAdminMFAFixture(t *testing.T, store *StateStore, password string, runtime identity.AdminAuthenticationRuntime) (string, identity.Claims, identity.AdminMFAConfirmInput) {
	t.Helper()
	login := adminMFALogin(t, store, password, "", "fixture-off-login", runtime)
	enrollment, claims, err := store.BeginAdminMFA(context.Background(), identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}, identity.AdminMFABeginInput{Password: password, RequestKey: "fixture-enrollment"}, runtime)
	if err != nil {
		t.Fatal("管理员无法开始本人动态验证绑定", err)
	}
	secret := adminMFASecret(t, *enrollment, runtime)
	input := identity.AdminMFAConfirmInput{Code: adminMFACode(t, secret, -30*time.Second), RequestKey: "fixture-confirm"}
	status, err := store.ConfirmAdminMFA(context.Background(), *claims, input, runtime)
	if err != nil || !status.Enabled || status.EnrollmentStatus != "consumed" {
		t.Fatal("真实动态码绑定失败", err)
	}
	return secret, *claims, input
}

func TestAdminMFACommandsCurrentRowsOriginalReceiptsRefreshAndLogout(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `CREATE FUNCTION forbid_mfa_unrelated_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'MFA wrote unrelated author state';END $$;CREATE TRIGGER forbid_mfa_user_write BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION forbid_mfa_unrelated_write();CREATE TRIGGER forbid_mfa_editor_write BEFORE UPDATE ON editor_documents FOR EACH ROW EXECUTE FUNCTION forbid_mfa_unrelated_write()`); err != nil {
		t.Fatal(err)
	}
	secret, enrollmentClaims, original := enrollAdminMFAFixture(t, store, password, runtime)
	terminal, _, err := store.LoadAdminMFAEnrollment(ctx, enrollmentClaims, runtime)
	if err != nil || terminal.Status != "consumed" || terminal.Ciphertext != "" {
		t.Fatal("完成绑定后原受限凭据不能核对终态", err)
	}
	if _, err := store.Authorize(ctx, enrollmentClaims); err == nil {
		t.Fatal("绑定凭据获得了普通后台权限")
	}
	before := adminMFARows(t, connection)
	replayed, err := store.ConfirmAdminMFA(ctx, enrollmentClaims, original, runtime)
	if err != nil || !replayed.Enabled || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("原确认重放未保持原结果或重复修改身份", err)
	}
	loginInput := identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, TwoFactorCode: adminMFACode(t, secret, 0), RequestKey: "original-factor-login", IP: "127.0.0.1"}
	login, err := store.AuthenticateAdmin(ctx, loginInput, runtime)
	if err != nil || login.Status != 200 || login.Access == nil || login.Enrollment != nil || login.Admin.TwoFactorMode != "totp" {
		t.Fatal("绑定后的动态码未进入普通平台会话", err)
	}
	before = adminMFARows(t, connection)
	replay, err := store.AuthenticateAdmin(ctx, loginInput, runtime)
	if err != nil || !projectionEqual(replay, login) || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("原登录重放修改了动态码、会话或审计", err)
	}
	actor, err := store.Authorize(ctx, *login.Access)
	if err != nil {
		t.Fatal("直接SQL登录会话没有实际登记", err)
	}
	profile, err := store.LoadCurrentAdmin(ctx, actor)
	if err != nil || profile.ID != "admin" || profile.TwoFactorMode != "totp" {
		t.Fatal("本人资料未在当前权限事务读取", err)
	}
	status, err := store.LoadAdminMFAStatus(ctx, actor)
	if err != nil || !status.Enabled || status.EnrollmentStatus != "consumed" {
		t.Fatal("当前动态验证状态读取错误", err)
	}
	encoded, _ := json.Marshal(status)
	for _, hidden := range []string{secret, password, "ciphertext", "tokenHash", "digest", "requestHash"} {
		if strings.Contains(string(encoded), hidden) {
			t.Fatal("动态验证状态泄露了私有证据")
		}
	}
	rotated, err := store.RefreshAdminAuthentication(ctx, *login.Refresh, runtime)
	if err != nil || rotated.Access.JTI == login.Access.JTI || rotated.Refresh.JTI == login.Refresh.JTI {
		t.Fatal("平台刷新没有在事务中轮换凭据", err)
	}
	if _, err := store.Authorize(ctx, *login.Access); err == nil {
		t.Fatal("刷新后原访问凭据仍然有效")
	}
	if _, err := store.RefreshAdminAuthentication(ctx, *login.Refresh, runtime); err == nil {
		t.Fatal("旧刷新凭据重复发放了新会话")
	}
	rotatedActor, err := store.Authorize(ctx, *rotated.Access)
	if err != nil {
		t.Fatal("平台新会话未登记", err)
	}
	if signedOut, err := store.LogoutAdminAuthentication(ctx, rotatedActor); err != nil || !signedOut {
		t.Fatal("平台退出未成对撤销当前凭据", err)
	}
	before = adminMFARows(t, connection)
	if signedOut, err := store.LogoutAdminAuthentication(ctx, rotatedActor); err != nil || signedOut || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("重复退出改变原会话或产生审计", err)
	}
	if _, err := store.RefreshAdminAuthentication(ctx, *rotated.Refresh, runtime); err == nil {
		t.Fatal("退出后刷新凭据仍然可用")
	}
	_, err = store.AuthenticateAdmin(ctx, loginInput, runtime)
	requireCommandBusinessError(t, err, 401)
	_, payload, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, 1, payload); err != nil {
		t.Fatal("直接身份命令后的兼容状态不能往返", err)
	}
}

func TestAdminMFACommandsFiveFailuresOriginalReplayAndTokenIsolation(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	login := adminMFALogin(t, store, password, "", "failure-off-login", runtime)
	enrollment, claims, err := store.BeginAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}, identity.AdminMFABeginInput{Password: password, RequestKey: "failure-enrollment"}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 1; attempt <= 5; attempt++ {
		input := identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: fmt.Sprintf("failure-confirm-%d", attempt)}
		_, err := store.ConfirmAdminMFA(ctx, *claims, input, runtime)
		expected := 401
		if attempt == 5 {
			expected = 429
		}
		requireCommandBusinessError(t, err, expected)
		before := adminMFARows(t, connection)
		_, err = store.ConfirmAdminMFA(ctx, *claims, input, runtime)
		requireCommandBusinessError(t, err, expected)
		if !reflect.DeepEqual(before, adminMFARows(t, connection)) {
			t.Fatal("原失败验证码重复扣除绑定尝试次数")
		}
	}
	terminal, _, err := store.LoadAdminMFAEnrollment(ctx, *claims, runtime)
	if err != nil || terminal.Attempts != 5 || terminal.Status != "canceled" || terminal.Ciphertext != "" {
		t.Fatal("5次失败未取消绑定并允许原终态查询", err)
	}
	_, err = store.ConfirmAdminMFA(ctx, *claims, identity.AdminMFAConfirmInput{Code: adminMFACode(t, adminMFASecret(t, *enrollment, runtime), 0), RequestKey: "late-after-canceled"}, runtime)
	requireCommandBusinessError(t, err, 401)
	changed := *claims
	changed.Role = "super_admin"
	if _, _, err := store.LoadAdminMFAEnrollment(ctx, changed, runtime); err == nil {
		t.Fatal("绑定查询接受了附带后台角色的伪造凭据")
	}
	if _, _, err := store.LoadAdminMFAEnrollment(ctx, *login.Access, runtime); err == nil {
		t.Fatal("普通访问凭据进入独立绑定查询")
	}
	if _, err := store.ConfirmAdminMFA(ctx, *login.Access, identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: "access-cannot-confirm"}, runtime); err == nil {
		t.Fatal("普通访问凭据能确认设备绑定")
	}
}

func TestAdminMFACommandsConcurrentCodeConsumptionAcrossStores(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	secret, _, _ := enrollAdminMFAFixture(t, store, password, runtime)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	replica, err := OpenStateStore(ctx, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if _, _, err := replica.Load(ctx); err != nil {
		t.Fatal(err)
	}
	code := adminMFACode(t, secret, 0)
	results := make([]*identity.AdminAuthenticationResult, 2)
	failures := make([]error, 2)
	var wait sync.WaitGroup
	for i, target := range []*StateStore{store, replica} {
		wait.Add(1)
		go func(i int, target *StateStore) {
			defer wait.Done()
			results[i], failures[i] = target.AuthenticateAdmin(ctx, identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, TwoFactorCode: code, RequestKey: fmt.Sprintf("concurrent-code-%d", i)}, runtime)
		}(i, target)
	}
	wait.Wait()
	winners, rejected := 0, 0
	for i := range results {
		if failures[i] != nil || results[i] == nil {
			t.Fatal("并发消费没有返回持久业务结果", failures[i])
		}
		if results[i].Status == 200 {
			winners++
		} else if results[i].Status == 401 {
			rejected++
		}
	}
	if winners != 1 || rejected != 1 {
		t.Fatal("同一动态码在两个进程中被重复消费")
	}
	var active int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE principal_kind='admin' AND admin_id='admin' AND revoked_at IS NULL AND expires_at>clock_timestamp()`).Scan(&active); err != nil || active != 1 {
		t.Fatal("并发消费生成了多份普通平台会话", err)
	}
}

func TestAdminMFACommandsProductionRequirementAndLegacyMigrationCannotUseOldSessions(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	oldLogin := adminMFALogin(t, store, password, "", "pre-policy-login", runtime)
	oldActor := identity.Actor{AdminID: "admin", TokenID: oldLogin.Access.JTI}
	if err := store.RequireAdminMFA(ctx); err != nil {
		t.Fatal("生产动态验证策略未持久更新", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE admin_mfa_factors SET required=false WHERE admin_id='admin'`); err == nil {
		t.Fatal("持久策略可通过普通SQL更新降级以跳过绑定")
	}
	if _, err := store.Authorize(ctx, *oldLogin.Access); err == nil {
		t.Fatal("强制绑定策略生效后旧普通会话仍然可用")
	}
	if _, err := store.LoadAdminUsers(ctx, oldActor, "", ""); err == nil {
		t.Fatal("当前读取事务未拒绝旧会话")
	}
	if _, err := store.LoadAdminUsers(ctx, identity.Actor{AdminID: "admin"}, "", ""); err == nil {
		t.Fatal("没有token的内部actor绕过动态验证绑定要求")
	}
	if _, err := store.RefreshAdminAuthentication(ctx, *oldLogin.Refresh, runtime); err == nil {
		t.Fatal("强制绑定前旧刷新凭据仍能续期")
	}
	runtime.RequireMFA = true
	limited := adminMFALogin(t, store, password, "", "required-enrollment-login", runtime)
	if limited.Access != nil || limited.Refresh != nil || limited.Enrollment == nil {
		t.Fatal("未绑定的强制验证账号获得了普通平台凭据")
	}
	enrollment, _, err := store.LoadAdminMFAEnrollment(ctx, *limited.Enrollment, runtime)
	if err != nil {
		t.Fatal(err)
	}
	secret := adminMFASecret(t, *enrollment, runtime)
	if _, err := store.ConfirmAdminMFA(ctx, *limited.Enrollment, identity.AdminMFAConfirmInput{Code: adminMFACode(t, secret, -30*time.Second), RequestKey: "required-confirm"}, runtime); err != nil {
		t.Fatal(err)
	}
	bound := adminMFALogin(t, store, password, adminMFACode(t, secret, 0), "required-factor-login", runtime)
	_, err = store.DisableAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: bound.Access.JTI}, identity.AdminMFADisableInput{Password: password, Code: adminMFACode(t, secret, 30*time.Second), Reason: "隔离策略回归", RequestKey: "required-cannot-disable"}, runtime)
	requireCommandBusinessError(t, err, 403)
	if _, err := connection.Exec(ctx, `SELECT set_config('app.admin_mfa_transition','enable',false);UPDATE admin_mfa_factors SET ciphertext='',last_counter=-1,required=true,legacy_config=true,enrolled_at=NULL WHERE admin_id='admin';UPDATE admin_users SET two_factor_enabled=true,two_factor_mode='enrollment',session_version=session_version+1 WHERE id='admin';SELECT set_config('app.admin_mfa_transition','',false)`); err != nil {
		t.Fatal(err)
	}
	runtime.RequireMFA = false
	legacy := adminMFALogin(t, store, password, runtime.LegacyCode, "legacy-limited-login", runtime)
	if legacy.Enrollment == nil || legacy.Access != nil {
		t.Fatal("原配置验证码未限定为迁移绑定凭据")
	}
	if _, err := store.Authorize(ctx, *bound.Access); err == nil {
		t.Fatal("尚未迁移的原固定码账号仍有普通权限")
	}
}

func TestAdminMFACommandsRollbackEveryLoginAndConfirmationSideEffect(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	for _, target := range []struct{ table, operation string }{{"admin_mfa_factors", "UPDATE"}, {"admin_users", "UPDATE"}, {"sessions", "INSERT"}, {"identity_login_failures", "INSERT"}, {"audit_logs", "INSERT"}, {"admin_authentication_receipts", "INSERT"}, {"application_state", "UPDATE"}, {"application_state_commits", "INSERT"}} {
		t.Run("login_"+target.table, func(t *testing.T) {
			installAdminMFAFailure(t, connection, target.table, target.operation)
			before := adminMFARows(t, connection)
			_, err := store.AuthenticateAdmin(ctx, identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, RequestKey: "rollback-login"}, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated MFA rollback") || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("登录失败留下因子、会话、失败计数、审计或原回执", err)
			}
		})
	}
	login := adminMFALogin(t, store, password, "", "rollback-login", runtime)
	enrollment, claims, err := store.BeginAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}, identity.AdminMFABeginInput{Password: password, RequestKey: "rollback-enrollment"}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	input := identity.AdminMFAConfirmInput{Code: adminMFACode(t, adminMFASecret(t, *enrollment, runtime), -30*time.Second), RequestKey: "rollback-confirm"}
	for _, target := range []struct{ table, operation string }{{"admin_mfa_enrollments", "UPDATE"}, {"admin_mfa_factors", "UPDATE"}, {"admin_users", "UPDATE"}, {"sessions", "UPDATE"}, {"audit_logs", "INSERT"}, {"admin_mfa_command_receipts", "INSERT"}, {"application_state", "UPDATE"}, {"application_state_commits", "INSERT"}} {
		t.Run("confirm_"+target.table, func(t *testing.T) {
			installAdminMFAFailure(t, connection, target.table, target.operation)
			before := adminMFARows(t, connection)
			_, err := store.ConfirmAdminMFA(ctx, *claims, input, runtime)
			if err == nil || !strings.Contains(err.Error(), "isolated MFA rollback") || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("确认失败留下部分因子、会话撤销、审计或原回执", err)
			}
		})
	}
	if _, err := store.ConfirmAdminMFA(ctx, *claims, input, runtime); err != nil {
		t.Fatal("确认回滚后的原请求不能显式重试", err)
	}
}

func installAdminMFAFailure(t *testing.T, connection *pgx.Conn, table, operation string) {
	t.Helper()
	ctx := context.Background()
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_admin_mfa_command() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated MFA rollback';END $$;CREATE TRIGGER fail_admin_mfa_command BEFORE `+operation+` ON `+pgx.Identifier{table}.Sanitize()+` FOR EACH ROW EXECUTE FUNCTION fail_admin_mfa_command()`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(ctx, `DROP TRIGGER fail_admin_mfa_command ON `+pgx.Identifier{table}.Sanitize()+`;DROP FUNCTION fail_admin_mfa_command()`); err != nil {
			t.Error(err)
		}
	})
}

func TestAdminMFACommandsLostCommitReplyConfirmsOriginalWithoutReplaying(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	fault, armed := commitFaultStore(t, os.Getenv("STARPAGE_TEST_DATABASE_URL"), schema, false)
	input := identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, RequestKey: "lost-login-commit"}
	armed.Store(true)
	_, err := fault.AuthenticateAdmin(ctx, input, runtime)
	var unknown *StateCommitUnconfirmedError
	if !errors.As(err, &unknown) || armed.Load() {
		t.Fatal("实际登录COMMIT响应丢失没有保持未确认状态", err)
	}
	resolution, err := fault.ResolvePendingCommit(ctx)
	if err != nil || !resolution.Known || !resolution.Committed {
		t.Fatal("登录丢失回复无法按真实提交回执确认", err)
	}
	before := adminMFARows(t, connection)
	replayed, err := fault.AuthenticateAdmin(ctx, input, runtime)
	if err != nil || replayed.Access == nil || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("确认后的原登录生成了重复会话", err)
	}
	enrollment, claims, err := store.BeginAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: replayed.Access.JTI}, identity.AdminMFABeginInput{Password: password, RequestKey: "lost-confirm-enrollment"}, runtime)
	if err != nil {
		t.Fatal(err)
	}
	confirmation := identity.AdminMFAConfirmInput{Code: adminMFACode(t, adminMFASecret(t, *enrollment, runtime), -30*time.Second), RequestKey: "lost-confirm-commit"}
	armed.Store(true)
	_, err = fault.ConfirmAdminMFA(ctx, *claims, confirmation, runtime)
	if !errors.As(err, &unknown) || armed.Load() {
		t.Fatal("实际确认COMMIT回复丢失没有保持未确认状态", err)
	}
	terminal, _, err := store.LoadAdminMFAEnrollment(ctx, *claims, runtime)
	if err != nil || terminal.Status != "consumed" {
		t.Fatal("未确认的绑定结果不能只读核对原终态", err)
	}
	resolution, err = fault.ResolvePendingCommit(ctx)
	if err != nil || !resolution.Known || !resolution.Committed {
		t.Fatal("绑定确认缺少持久提交证据", err)
	}
	before = adminMFARows(t, connection)
	status, err := fault.ConfirmAdminMFA(ctx, *claims, confirmation, runtime)
	if err != nil || !status.Enabled || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("绑定原结果恢复又消费验证码或撤销会话", err)
	}
}
