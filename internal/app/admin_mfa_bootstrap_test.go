package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

func freshAdminMFAProductionDatabase(t *testing.T) (config.Config, *pgx.Conn) {
	t.Helper()
	databaseURL := os.Getenv("STARPAGE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("STARPAGE_TEST_DATABASE_URL not set; fresh production MFA integration not executed")
	}
	ctx := context.Background()
	connection, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal("无法连接隔离生产启动测试数据库")
	}
	var version string
	if err := connection.QueryRow(ctx, `SHOW server_version`).Scan(&version); err != nil || !strings.HasPrefix(version, "16.") {
		connection.Close(ctx)
		t.Fatal("首次生产启动回归需要PostgreSQL 16")
	}
	schema := "starpage_test_admin_bootstrap_" + adminTestSecret(t)[:16]
	quoted := pgx.Identifier{schema}.Sanitize()
	t.Cleanup(func() {
		defer connection.Close(ctx)
		if !strings.HasPrefix(schema, "starpage_test_admin_bootstrap_") {
			t.Error("拒绝清理非隔离生产启动测试schema")
			return
		}
		if _, err := connection.Exec(ctx, "DROP SCHEMA IF EXISTS "+quoted+" CASCADE"); err != nil {
			t.Error("隔离生产启动测试schema清理失败")
		}
	})
	runner, err := database.Open(ctx, databaseURL, schema)
	if err != nil {
		t.Fatal("首次生产启动迁移连接失败")
	}
	defer runner.Close(ctx)
	if _, err := runner.ApplyDirectory(ctx, "../../db/migrations"); err != nil {
		t.Fatal("首次生产启动完整迁移失败")
	}
	if _, err := connection.Exec(ctx, "SET search_path TO "+quoted+",public"); err != nil {
		t.Fatal("首次生产启动测试schema选择失败")
	}
	return config.Config{Environment: "production", DatabaseURL: databaseURL, DatabaseSchema: schema, UploadDir: t.TempDir(), ExternalWorker: true,
		SessionSecret: adminTestSecret(t), AdminSessionSecret: adminTestSecret(t), OrgSessionSecret: adminTestSecret(t), AdminMFAEncryptionKey: adminTestSecret(t), BootstrapAdminPassword: adminTestSecret(t)}, connection
}

func TestPostgresAdminMFAFreshProductionBootstrapWithoutLegacyCode(t *testing.T) {
	t.Run("first binding and existing password", func(t *testing.T) {
		cfg, connection := freshAdminMFAProductionDatabase(t)
		ctx := context.Background()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		s, err := Open(ctx, cfg, logger)
		if err != nil {
			t.Fatal("空迁移码下首次生产启动失败")
		}
		t.Cleanup(s.Close)
		root := identityRepositorySuperActor(t, s)
		account := s.admins[root.AdminID]
		var required, legacy bool
		var ciphertext, originalHash string
		var sessions, projectionVersion, unprotected int
		if err := connection.QueryRow(ctx, `SELECT required,legacy_config,ciphertext FROM admin_mfa_factors WHERE admin_id=$1`, account.ID).Scan(&required, &legacy, &ciphertext); err != nil || !required || legacy || ciphertext != "" {
			t.Fatal("新生产账号被错误归类为旧共享码迁移或未强制绑定")
		}
		if err := connection.QueryRow(ctx, `SELECT (SELECT count(*) FROM sessions),(SELECT admin_mfa_projection_version FROM application_state),(SELECT count(*) FROM admin_mfa_factors WHERE NOT required OR legacy_config)`).Scan(&sessions, &projectionVersion, &unprotected); err != nil || sessions != 0 || projectionVersion != 1 || unprotected != 0 {
			t.Fatal("首次生产MFA策略没有持久化或提前创建普通会话")
		}
		if err := connection.QueryRow(ctx, `SELECT password_hash FROM admin_users WHERE id=$1`, account.ID).Scan(&originalHash); err != nil {
			t.Fatal("无法检查原生产管理员凭据")
		}
		login, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: cfg.BootstrapAdminPassword, RequestKey: adminTestSecret(t)})
		if err != nil || login == nil || login.MFASetup == nil || login.AccessToken != "" || login.RefreshToken != "" || login.Admin.ID != "" || len(login.Permissions) != 0 {
			t.Fatal("空共享码的首次生产登录没有仅进入受限绑定")
		}
		setup := login.MFASetup
		if _, err := s.VerifyAdminTokenContext(ctx, setup.Token); err == nil {
			t.Fatal("首次生产绑定凭据获得了普通后台权限")
		}
		if _, err := s.RefreshAdminSessionContext(ctx, setup.Token); err == nil {
			t.Fatal("首次生产绑定凭据获得了刷新会话")
		}
		code, err := identity.TOTPCode(setup.Secret, time.Now().UTC(), 6)
		if err != nil {
			t.Fatal("首次生产绑定测试码生成失败")
		}
		status, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: code, RequestKey: adminTestSecret(t)})
		if err != nil || status == nil || !status.Enabled || !status.Required || status.EnrollmentStatus != "consumed" {
			t.Fatal("首次生产动态验证确认失败")
		}
		if err := connection.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 0 {
			t.Fatal("首次生产确认绑定提前签发了普通会话")
		}
		var payload []byte
		if err := connection.QueryRow(ctx, `SELECT payload FROM application_state`).Scan(&payload); err != nil {
			t.Fatal("无法检查首次生产身份持久状态")
		}
		adminMFATestNoSecrets(t, json.RawMessage(payload), cfg.BootstrapAdminPassword, cfg.AdminMFAEncryptionKey, setup.Secret, setup.Token, code)
		changed := cfg
		changed.BootstrapAdminPassword = adminTestSecret(t)
		replica, err := Open(ctx, changed, logger)
		if err != nil {
			t.Fatal("已有生产管理员更改首次配置后无法启动")
		}
		t.Cleanup(replica.Close)
		var reloadedHash string
		if err := connection.QueryRow(ctx, `SELECT password_hash FROM admin_users WHERE id=$1`, account.ID).Scan(&reloadedHash); err != nil || reloadedHash != originalHash {
			t.Fatal("重新启动的首次密码配置改写了已有账号凭据")
		}
		currentCode := postgresAdminMFACode(t, connection, account.ID, setup.Secret)
		if _, err := replica.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: changed.BootstrapAdminPassword, TwoFactorCode: currentCode, RequestKey: adminTestSecret(t)}); err == nil {
			t.Fatal("重新启动的首次密码配置成为了已有账号密码")
		}
		ordinary, err := replica.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: cfg.BootstrapAdminPassword, TwoFactorCode: currentCode, RequestKey: adminTestSecret(t)})
		if err != nil || ordinary == nil || ordinary.AccessToken == "" || ordinary.MFASetup != nil {
			t.Fatal("重新启动后原生产密码和动态验证不能登录")
		}
		adminMFATestActor(t, s, ordinary)
	})
	t.Run("weak bootstrap cannot backfill", func(t *testing.T) {
		cfg, connection := freshAdminMFAProductionDatabase(t)
		cfg.BootstrapAdminPassword = adminTestSecret(t)[:4]
		service, err := Open(context.Background(), cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if service != nil {
			service.Close()
		}
		if err == nil {
			t.Fatal("弱首次管理员密码未阻止生产初始化")
		}
		var application, admins, factors, users int
		if err := connection.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM application_state),(SELECT count(*) FROM admin_users),(SELECT count(*) FROM admin_mfa_factors),(SELECT count(*) FROM users)`).Scan(&application, &admins, &factors, &users); err != nil || application != 0 || admins != 0 || factors != 0 || users != 0 {
			t.Fatal("弱首次管理员密码失败仍留下了回填业务或身份数据")
		}
	})
}
