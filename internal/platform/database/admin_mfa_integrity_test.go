package database

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/jackc/pgx/v5"
)

func TestAdminMFACommandsRotationAndDisableRequireCurrentPasswordAndIndependentCode(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	secret, _, _ := enrollAdminMFAFixture(t, store, password, runtime)
	login := adminMFALogin(t, store, password, adminMFACode(t, secret, 0), "rotation-login", runtime)
	actor := identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}
	input := identity.AdminMFABeginInput{Password: password, Code: adminMFACode(t, secret, 30*time.Second), RequestKey: "rotation-original-begin"}
	enrollment, claims, err := store.BeginAdminMFA(ctx, actor, input, runtime)
	if err != nil || enrollment.Purpose != "rotate" {
		t.Fatal("设备轮换未要求当前动态验证并进入独立绑定", err)
	}
	before := adminMFARows(t, connection)
	replay, replayClaims, err := store.BeginAdminMFA(ctx, actor, input, runtime)
	after := adminMFARows(t, connection)
	if err != nil || !projectionEqual(replay, enrollment) || *replayClaims != *claims || !reflect.DeepEqual(before, after) {
		changedTables, changedFields := []string{}, []string{}
		for table, value := range before {
			if after[table] != value {
				changedTables = append(changedTables, table)
			}
		}
		leftBody, _ := json.Marshal(enrollment)
		rightBody, _ := json.Marshal(replay)
		var left, right map[string]json.RawMessage
		_ = json.Unmarshal(leftBody, &left)
		_ = json.Unmarshal(rightBody, &right)
		for field, value := range left {
			if string(right[field]) != string(value) {
				changedFields = append(changedFields, field)
			}
		}
		t.Fatal("原轮换结果不一致，变更表/字段及凭据是否相同", changedTables, changedFields, replayClaims != nil && *replayClaims == *claims, enrollment.CreatedAt.Format(time.RFC3339Nano), replay.CreatedAt.Format(time.RFC3339Nano), enrollment.ExpiresAt.Format(time.RFC3339Nano), replay.ExpiresAt.Format(time.RFC3339Nano), err)
	}
	newSecret := adminMFASecret(t, *enrollment, runtime)
	if newSecret == secret {
		t.Fatal("设备轮换复用了旧独立密钥")
	}
	if _, err := store.ConfirmAdminMFA(ctx, *claims, identity.AdminMFAConfirmInput{Code: adminMFACode(t, newSecret, -30*time.Second), RequestKey: "rotation-confirm"}, runtime); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Authorize(ctx, *login.Access); err == nil {
		t.Fatal("轮换成功没有撤销旧平台会话")
	}
	oldDeviceCode := adminMFACode(t, secret, 0)
	newCodes := map[string]bool{}
	for _, shift := range []time.Duration{-30 * time.Second, 0, 30 * time.Second} {
		newCodes[adminMFACode(t, newSecret, shift)] = true
	}
	if newCodes[oldDeviceCode] {
		oldDeviceCode = adminMFACode(t, secret, 30*time.Second)
	}
	if newCodes[oldDeviceCode] {
		t.Fatal("隔离随机测试码发生跨设备窗口碰撞，无法验证旧设备拒绝")
	}
	oldCodeLogin, err := store.AuthenticateAdmin(ctx, identity.AdminAuthenticationInput{Username: "identity-admin", Password: password, TwoFactorCode: oldDeviceCode, RequestKey: "rotation-old-device-rejected"}, runtime)
	if err != nil || oldCodeLogin.Status != 401 {
		t.Fatal("设备轮换后无有效当前动态码仍能登录", err)
	}
	newLogin := adminMFALogin(t, store, password, adminMFACode(t, newSecret, 0), "rotation-new-login", runtime)
	disable := identity.AdminMFADisableInput{Password: password, Code: adminMFACode(t, newSecret, 30*time.Second), Reason: "隔离设备关闭回归", RequestKey: "disable-original"}
	status, err := store.DisableAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: newLogin.Access.JTI}, disable, runtime)
	if err != nil || status.Enabled || status.Required {
		t.Fatal("可选动态验证无法由当前身份明确关闭", err)
	}
	if _, err := store.Authorize(ctx, *newLogin.Access); err == nil {
		t.Fatal("关闭成功后旧会话仍有效")
	}
	off := adminMFALogin(t, store, password, "", "after-disable-login", runtime)
	before = adminMFARows(t, connection)
	status, err = store.DisableAdminMFA(ctx, identity.Actor{AdminID: "admin", TokenID: off.Access.JTI}, disable, runtime)
	if err != nil || status.Enabled || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
		t.Fatal("原关闭结果恢复执行了第二次关闭", err)
	}
	if _, err := store.LoadCurrentAdmin(ctx, identity.Actor{AdminID: "admin", TokenID: newLogin.Access.JTI}); err == nil {
		t.Fatal("已撤销旧会话仍能读取本人后台信息")
	}
}

func TestAdminMFACommandsReauthenticationSharesPersistentFailureLockAcrossEndpoints(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	ctx := context.Background()
	secret, _, _ := enrollAdminMFAFixture(t, store, password, runtime)
	login := adminMFALogin(t, store, password, adminMFACode(t, secret, 0), "reauth-lock-login", runtime)
	actor := identity.Actor{AdminID: "admin", TokenID: login.Access.JTI}
	for attempt := 1; attempt <= 5; attempt++ {
		if attempt%2 == 0 {
			_, err := store.DisableAdminMFA(ctx, actor, identity.AdminMFADisableInput{Password: password, Code: "invalid", Reason: "隔离错误码验证", RequestKey: fmt.Sprintf("reauth-disable-%d", attempt)}, runtime)
			requireCommandBusinessError(t, err, 401)
		} else {
			_, _, err := store.BeginAdminMFA(ctx, actor, identity.AdminMFABeginInput{Password: password, Code: "invalid", RequestKey: fmt.Sprintf("reauth-begin-%d", attempt)}, runtime)
			requireCommandBusinessError(t, err, 401)
		}
	}
	_, _, err := store.BeginAdminMFA(ctx, actor, identity.AdminMFABeginInput{Password: password, Code: adminMFACode(t, secret, 30*time.Second), RequestKey: "reauth-locked-valid-code"}, runtime)
	requireCommandBusinessError(t, err, 429)
	result, err := store.AuthenticateAdmin(ctx, identity.AdminAuthenticationInput{Username: "IDENTITY-ADMIN", Password: password, TwoFactorCode: adminMFACode(t, secret, 30*time.Second), RequestKey: "reauth-locked-login"}, runtime)
	if err != nil || result.Status != 429 {
		t.Fatal("登录入口绕过了轮换/关闭共用的持久锁定", err)
	}
	var failures int
	if err := connection.QueryRow(ctx, `SELECT failure_count FROM identity_login_failures WHERE key_hash=$1`, identity.LoginAliasKey("admin:identity-admin")).Scan(&failures); err != nil || failures != 5 {
		t.Fatal("验证失败计数未共享或锁定请求重复计数", err)
	}
}

func TestAdminMFACommandsRLSIsolatesFactorsEnrollmentsAndOriginalEvidence(t *testing.T) {
	store, connection, password, runtime := openAdminMFACommandsFixture(t)
	_, _, _ = enrollAdminMFAFixture(t, store, password, runtime)
	ctx := context.Background()
	var schema string
	if err := connection.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	roleName := schema + "_mfa"
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := connection.Exec(ctx, `CREATE ROLE `+role+` NOLOGIN NOSUPERUSER NOBYPASSRLS;GRANT USAGE ON SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role+`;GRANT SELECT ON ALL TABLES IN SCHEMA `+pgx.Identifier{schema}.Sanitize()+` TO `+role); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := connection.Exec(context.Background(), `DROP OWNED BY `+role+`;DROP ROLE `+role); err != nil {
			t.Error("隔离MFA角色清理失败")
		}
	})
	tx, err := connection.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+role); err != nil {
		t.Fatal(err)
	}
	tables := []string{"admin_mfa_factors", "admin_mfa_enrollments", "admin_mfa_command_receipts", "admin_authentication_receipts"}
	for _, table := range tables {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil || count != 0 {
			t.Fatal("无身份上下文能够读取管理员动态验证证据", err)
		}
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, "admin", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.admin_auth_username','identity-admin',true)`); err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil || count == 0 {
			t.Fatal("本人原动态验证证据没有保留准确归属", err)
		}
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, "owner", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.admin_auth_username','',true)`); err != nil {
		t.Fatal(err)
	}
	for _, table := range tables {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+pgx.Identifier{table}.Sanitize()).Scan(&count); err != nil || count != 0 {
			t.Fatal("普通用户上下文越过管理员动态验证边界", err)
		}
	}
}

func TestAdminMFACommandsOriginalEvidenceCannotBeDiscardedAndDowngradeIsExplicit(t *testing.T) {
	for _, field := range []string{"adminMfaFactors", "adminAuthReceipts", "adminMfaCommands"} {
		t.Run(field, func(t *testing.T) {
			store, connection, password, runtime := openAdminMFACommandsFixture(t)
			if field == "adminAuthReceipts" {
				adminMFALogin(t, store, password, "", "integrity-login", runtime)
			} else {
				_, _, _ = enrollAdminMFAFixture(t, store, password, runtime)
			}
			ctx := context.Background()
			_, payload, err := store.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var current map[string]json.RawMessage
			if err := json.Unmarshal(payload, &current); err != nil {
				t.Fatal(err)
			}
			delete(current, field)
			damaged, _ := json.Marshal(current)
			before := adminMFARows(t, connection)
			if err := store.Save(ctx, 1, damaged); err == nil || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("普通兼容提交丢弃原动态验证保护或证据", err)
			}
			if _, err := connection.Exec(ctx, `UPDATE application_state SET payload=$1::jsonb,admin_mfa_projection_version=0`, string(damaged)); err != nil {
				t.Fatal(err)
			}
			version, damaged, err := store.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			before = adminMFARows(t, connection)
			if err := store.InitializeEditorProjection(ctx, version, damaged); err == nil || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
				t.Fatal("启动回填覆盖了SQL中的原动态验证证据", err)
			}
			migration, err := os.ReadFile("../../../db/migrations/000070_admin_mfa_commands.sql")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := connection.Exec(ctx, strings.Split(string(migration), "-- +goose Down")[1]); err == nil {
				t.Fatal("有保护或原证据时的降级移除了动态验证")
			}
		})
	}
}

func TestAdminMFACommandsEmptyMigrationRoundTripAndExistingSQLCiphertextRequiresExplicitMigration(t *testing.T) {
	_, _, connection := identityDatabaseFixture(t)
	ctx := context.Background()
	migration, err := os.ReadFile("../../../db/migrations/000070_admin_mfa_commands.sql")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(migration), "-- +goose Down")
	if _, err := connection.Exec(ctx, parts[1]); err != nil {
		t.Fatal("空动态验证迁移不能安全降级", err)
	}
	if _, err := connection.Exec(ctx, parts[0]); err != nil {
		t.Fatal("动态验证迁移不能重新升级", err)
	}
	t.Run("existing_ciphertext", func(t *testing.T) {
		store, connection, _, _ := openAdminMFACommandsFixture(t)
		if _, err := connection.Exec(ctx, `UPDATE admin_users SET two_factor_secret_ciphertext='isolated-protected-sql-factor';UPDATE application_state SET admin_mfa_projection_version=0`); err != nil {
			t.Fatal(err)
		}
		version, payload, err := store.Load(ctx)
		if err != nil {
			t.Fatal(err)
		}
		before := adminMFARows(t, connection)
		if err := store.InitializeEditorProjection(ctx, version, payload); err == nil || !strings.Contains(err.Error(), "requires an explicit migration") || !reflect.DeepEqual(before, adminMFARows(t, connection)) {
			t.Fatal("旧SQL密钥被当作固定码配置并无声覆盖", err)
		}
	})
}
