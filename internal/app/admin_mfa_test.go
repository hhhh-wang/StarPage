package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func adminMFATestFixture(t *testing.T, required bool) (*Service, identity.Actor, identity.Admin, string) {
	t.Helper()
	cfg := config.Config{Environment: "test", UploadDir: t.TempDir(), SessionSecret: adminTestSecret(t), AdminSessionSecret: adminTestSecret(t), OrgSessionSecret: adminTestSecret(t), AdminMFAEncryptionKey: adminTestSecret(t)}
	s := newService(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(s.Close)
	root := identity.Actor{AdminID: "mfa-test-root", Role: "super_admin", RequestID: adminTestSecret(t)}
	s.admins[root.AdminID] = &identity.Admin{ID: root.AdminID, Username: "mfa-test-root", DisplayName: "动态验证测试超管", Role: "super_admin", Status: identity.StatusActive, AllowDataScope: "all"}
	password := adminTestSecret(t)
	account, err := s.CreateAdminAccount(root, AdminAccountInput{Username: "mfa-test-account", DisplayName: "动态验证测试账号", Role: "admin_manager", Password: password, TwoFactor: required, Reason: "隔离动态验证回归"})
	if err != nil {
		t.Fatal("创建动态验证测试账号失败")
	}
	return s, root, *account, password
}

func adminMFATestCode(t *testing.T, secret string, lastCounter int64) string {
	t.Helper()
	now := time.Now().UTC().Unix() / 30
	for counter := now - 1; counter <= now+1; counter++ {
		if counter <= lastCounter {
			continue
		}
		code, err := identity.TOTPCode(secret, time.Unix(counter*30, 0), 6)
		if err != nil {
			t.Fatal("无法生成测试动态验证码")
		}
		return code
	}
	t.Fatal("测试已消费当前全部时间窗口")
	return ""
}

func adminMFAMemoryCode(t *testing.T, s *Service, adminID, secret string) string {
	t.Helper()
	s.mu.RLock()
	counter := s.adminMFAFactors[adminID].LastCounter
	s.mu.RUnlock()
	return adminMFATestCode(t, secret, counter)
}

func adminMFATestActor(t *testing.T, s *Service, session *AdminSession) identity.Actor {
	t.Helper()
	if session == nil || session.AccessToken == "" || session.MFASetup != nil {
		t.Fatal("缺少普通管理员测试会话")
	}
	actor, err := s.VerifyAdminTokenContext(context.Background(), session.AccessToken)
	if err != nil {
		t.Fatal("普通管理员测试会话未生效")
	}
	return actor
}

func adminMFATestNoSecrets(t *testing.T, value any, secrets ...string) {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal("无法核对动态验证序列化结果")
	}
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		quoted, _ := json.Marshal(secret)
		if strings.Contains(string(body), string(quoted)) {
			t.Fatal("动态验证凭据泄露到持久状态或只读结果")
		}
	}
}

func TestAdminMFARestrictedEnrollmentOriginalResultAndReplay(t *testing.T) {
	s, _, account, password := adminMFATestFixture(t, true)
	ctx := context.Background()
	login := AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)}
	restricted, err := s.AdminLoginContext(ctx, login)
	if err != nil || restricted == nil || restricted.MFASetup == nil {
		t.Fatal("要求二次验证的账号没有进入受限绑定流程")
	}
	setup := restricted.MFASetup
	if remaining := time.Until(setup.ExpiresAt); remaining <= 9*time.Minute || remaining > 10*time.Minute {
		t.Fatal("受限绑定凭据没有使用有界十分钟有效期")
	}
	if restricted.AccessToken != "" || restricted.RefreshToken != "" || restricted.Admin.ID != "" || len(restricted.Permissions) != 0 || setup.Account != account.Username || setup.Issuer != "星页" {
		t.Fatal("绑定结果错误地开放了普通后台会话")
	}
	var fields map[string]json.RawMessage
	body, err := json.Marshal(restricted)
	if err != nil || json.Unmarshal(body, &fields) != nil || len(fields) != 1 || fields["mfaSetup"] == nil {
		t.Fatal("受限登录JSON不是独立绑定结果")
	}
	if _, err := s.VerifyAdminTokenContext(ctx, setup.Token); err == nil {
		t.Fatal("绑定凭据进入普通后台权限")
	}
	if _, err := s.RefreshAdminSessionContext(ctx, setup.Token); err == nil {
		t.Fatal("绑定凭据取得了刷新会话")
	}
	duplicate, err := s.AdminLoginContext(ctx, login)
	if err != nil || duplicate.MFASetup == nil || *duplicate.MFASetup != *setup {
		t.Fatal("原登录请求没有恢复同一绑定结果")
	}
	s.mu.RLock()
	snapshot, _, _ := s.snapshotLocked()
	s.mu.RUnlock()
	adminMFATestNoSecrets(t, snapshot, setup.Secret, setup.Token, password, s.cfg.AdminMFAEncryptionKey)
	code := adminMFATestCode(t, setup.Secret, -1)
	confirm := identity.AdminMFAConfirmInput{Code: code, RequestKey: adminTestSecret(t)}
	confirmed, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirm)
	if err != nil || confirmed == nil || !confirmed.Enabled || confirmed.EnrollmentStatus != "consumed" {
		t.Fatal("正确动态验证码未完成绑定")
	}
	queried, err := s.AdminMFAEnrollmentContext(ctx, setup.Token, setup.EnrollmentID)
	if err != nil || queried.EnrollmentStatus != "consumed" || !queried.Enabled {
		t.Fatal("确认完成后原绑定凭据无法核对终态")
	}
	adminMFATestNoSecrets(t, queried, setup.Secret, setup.Token, password, code)
	if replay, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, confirm); err != nil || !reflect.DeepEqual(replay, confirmed) {
		t.Fatal("原确认请求没有返回原结果")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: code, RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("已消费绑定被新请求再次确认")
	}
	if _, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: code, RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("确认绑定已消费的动态验证码被再次登录使用")
	}
	login.TwoFactorCode, login.RequestKey = adminMFAMemoryCode(t, s, account.ID, setup.Secret), adminTestSecret(t)
	ordinary, err := s.AdminLoginContext(ctx, login)
	if err != nil {
		t.Fatal("新的动态验证码不能登录")
	}
	adminMFATestActor(t, s, ordinary)
	if replay, err := s.AdminLoginContext(ctx, login); err != nil || replay.AccessToken != ordinary.AccessToken || replay.RefreshToken != ordinary.RefreshToken {
		t.Fatal("原动态登录请求重复创建了会话")
	}
	login.RequestKey = adminTestSecret(t)
	if _, err := s.AdminLoginContext(ctx, login); err == nil {
		t.Fatal("同一码被另一个登录请求重复消费")
	}
	s.mu.RLock()
	enrollment := s.adminMFAEnrollments[setup.EnrollmentID]
	snapshot, _, _ = s.snapshotLocked()
	s.mu.RUnlock()
	if enrollment.Ciphertext != "" {
		t.Fatal("已消费绑定仍保留临时设备密钥")
	}
	adminMFATestNoSecrets(t, snapshot, setup.Secret, setup.Token, password, code)
}

func TestAdminMFAEnableRotateDisableRevalidatesAndRevokesSessions(t *testing.T) {
	s, root, account, password := adminMFATestFixture(t, false)
	ctx := context.Background()
	old, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("测试首次登录失败")
	}
	actor := adminMFATestActor(t, s, old)
	if _, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: adminTestSecret(t), RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("绑定没有重新检查当前密码")
	}
	setup, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: password, RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("首次绑定失败")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}); err != nil {
		t.Fatal("首次设备确认失败")
	}
	if _, err := s.VerifyAdminTokenContext(ctx, old.AccessToken); err == nil {
		t.Fatal("绑定没有撤销旧访问会话")
	}
	if _, err := s.RefreshAdminSessionContext(ctx, old.RefreshToken); err == nil {
		t.Fatal("绑定没有撤销配对刷新会话")
	}
	next, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAMemoryCode(t, s, account.ID, setup.Secret), RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("绑定后登录失败")
	}
	actor = adminMFATestActor(t, s, next)
	disabled := false
	if _, err := s.UpdateAdminAccount(root, account.ID, AdminAccountPatch{TwoFactor: &disabled, Reason: "不应通过账号编辑关闭设备"}); err == nil {
		t.Fatal("普通账号字段关闭了已绑定的二次验证")
	}
	if _, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: password, RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("设备轮换没有检查原动态验证码")
	}
	rotated, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: password, Code: adminMFAMemoryCode(t, s, account.ID, setup.Secret), RequestKey: adminTestSecret(t)})
	if err != nil || rotated.Secret == setup.Secret || rotated.EnrollmentID == setup.EnrollmentID {
		t.Fatal("设备轮换没有产生独立密钥与绑定")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, rotated.Token, rotated.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, rotated.Secret, -1), RequestKey: adminTestSecret(t)}); err != nil {
		t.Fatal("设备轮换确认失败")
	}
	if _, err := s.VerifyAdminTokenContext(ctx, next.AccessToken); err == nil {
		t.Fatal("轮换设备后旧普通会话仍然有效")
	}
	current, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAMemoryCode(t, s, account.ID, rotated.Secret), RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("新设备登录失败")
	}
	actor = adminMFATestActor(t, s, current)
	if _, err := s.DisableAdminMFAContext(ctx, actor, identity.AdminMFADisableInput{Password: adminTestSecret(t), Code: "invalid", Reason: "关闭测试", RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("关闭设备没有检查当前密码")
	}
	status, err := s.DisableAdminMFAContext(ctx, actor, identity.AdminMFADisableInput{Password: password, Code: adminMFAMemoryCode(t, s, account.ID, rotated.Secret), Reason: "隔离关闭回归", RequestKey: adminTestSecret(t)})
	if err != nil || status.Enabled || status.Required {
		t.Fatal("可选动态验证无法通过本人复核关闭")
	}
	if _, err := s.VerifyAdminTokenContext(ctx, current.AccessToken); err == nil {
		t.Fatal("关闭设备没有撤销旧普通会话")
	}
	if _, err := s.RefreshAdminSessionContext(ctx, current.RefreshToken); err == nil {
		t.Fatal("关闭设备没有撤销旧刷新会话")
	}
	if _, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)}); err != nil {
		t.Fatal("关闭可选设备后当前密码不能登录")
	}
}

func TestAdminMFAEnrollmentOwnershipAttemptsAndExpiry(t *testing.T) {
	t.Run("ownership and five failures", func(t *testing.T) {
		s, root, account, password := adminMFATestFixture(t, true)
		ctx := context.Background()
		first, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
		if err != nil || first.MFASetup == nil {
			t.Fatal("初始绑定失败")
		}
		otherPassword := adminTestSecret(t)
		other, err := s.CreateAdminAccount(root, AdminAccountInput{Username: "mfa-other-account", DisplayName: "另一动态验证账号", Role: "reviewer", Password: otherPassword, TwoFactor: true, Reason: "归属边界回归"})
		if err != nil {
			t.Fatal("第二账号创建失败")
		}
		second, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: other.Username, Password: otherPassword, RequestKey: adminTestSecret(t)})
		if err != nil || second.MFASetup == nil {
			t.Fatal("第二账号绑定失败")
		}
		if _, err := s.AdminMFAEnrollmentContext(ctx, first.MFASetup.Token, second.MFASetup.EnrollmentID); err == nil {
			t.Fatal("一个账号查询了另一账号绑定")
		}
		if _, err := s.ConfirmAdminMFAContext(ctx, first.MFASetup.Token, second.MFASetup.EnrollmentID, identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: adminTestSecret(t)}); err == nil {
			t.Fatal("一个账号确认了另一账号绑定")
		}
		for attempt := 1; attempt <= 5; attempt++ {
			_, err := s.ConfirmAdminMFAContext(ctx, first.MFASetup.Token, first.MFASetup.EnrollmentID, identity.AdminMFAConfirmInput{Code: "invalid", RequestKey: adminTestSecret(t)})
			expected := http.StatusUnauthorized
			if attempt == 5 {
				expected = http.StatusTooManyRequests
			}
			adminStatus(t, err, expected)
		}
		status, err := s.AdminMFAEnrollmentContext(ctx, first.MFASetup.Token, first.MFASetup.EnrollmentID)
		if err != nil || status.EnrollmentStatus != "canceled" || status.Enabled {
			t.Fatal("第五次错误没有终止绑定")
		}
		if _, err := s.ConfirmAdminMFAContext(ctx, first.MFASetup.Token, first.MFASetup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, first.MFASetup.Secret, -1), RequestKey: adminTestSecret(t)}); err == nil {
			t.Fatal("失败达到上限后仍能确认绑定")
		}
		s.mu.RLock()
		firstEnrollment, secondEnrollment := s.adminMFAEnrollments[first.MFASetup.EnrollmentID], s.adminMFAEnrollments[second.MFASetup.EnrollmentID]
		s.mu.RUnlock()
		if firstEnrollment.Attempts != 5 || firstEnrollment.Ciphertext != "" || secondEnrollment.Attempts != 0 || secondEnrollment.Status != "pending" {
			t.Fatal("错误次数、临时密钥清理或账号隔离不正确")
		}
	})
	t.Run("expired enrollment", func(t *testing.T) {
		s, _, account, password := adminMFATestFixture(t, true)
		ctx := context.Background()
		session, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
		if err != nil || session.MFASetup == nil {
			t.Fatal("过期回归绑定失败")
		}
		setup := session.MFASetup
		claims, err := s.adminTokens.Parse(setup.Token)
		if err != nil {
			t.Fatal("无法准备过期测试原凭据")
		}
		claims.IssuedAt, claims.ExpiresAt = claims.IssuedAt-1200, claims.ExpiresAt-1200
		expiredToken, err := s.adminTokens.Sign(claims)
		if err != nil {
			t.Fatal("无法准备签名有效但已过期的绑定凭据")
		}
		tokenHash := sha256.Sum256([]byte(expiredToken))
		s.mu.Lock()
		enrollment := s.adminMFAEnrollments[setup.EnrollmentID]
		enrollment.CreatedAt, enrollment.ExpiresAt = enrollment.CreatedAt.Add(-20*time.Minute), enrollment.ExpiresAt.Add(-20*time.Minute)
		enrollment.TokenHash = hex.EncodeToString(tokenHash[:])
		s.adminMFAEnrollments[setup.EnrollmentID] = enrollment
		s.mu.Unlock()
		if _, err := s.AdminMFAEnrollmentContext(ctx, expiredToken, setup.EnrollmentID); err == nil {
			t.Fatal("过期绑定仍可查询")
		}
		if _, err := s.ConfirmAdminMFAContext(ctx, expiredToken, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}); err == nil {
			t.Fatal("过期绑定仍可启用设备")
		}
	})
}

func TestAdminMFAAccountSecurityChangeRejectsPreviouslyVerifiedActor(t *testing.T) {
	s, root, account, password := adminMFATestFixture(t, false)
	ctx := context.Background()
	old, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("安全变更前测试登录失败")
	}
	actor := adminMFATestActor(t, s, old)
	pending, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: password, RequestKey: adminTestSecret(t)})
	if err != nil {
		t.Fatal("安全变更前待确认绑定准备失败")
	}
	newPassword := adminTestSecret(t)
	if _, err := s.UpdateAdminAccount(root, account.ID, AdminAccountPatch{Password: &newPassword, Reason: "旧已验证身份失效回归"}); err != nil {
		t.Fatal("测试密码变更失败")
	}
	if _, err := s.VerifyAdminTokenContext(ctx, old.AccessToken); err == nil {
		t.Fatal("密码变更后旧访问凭据仍有效")
	}
	if _, err := s.AdminMFAStatusContext(ctx, actor); err == nil {
		t.Fatal("密码变更后旧已验证Actor仍能读取安全状态")
	}
	if _, err := s.BeginAdminMFAContext(ctx, actor, identity.AdminMFABeginInput{Password: newPassword, RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("密码变更后旧已验证Actor仍能绑定设备")
	}
	status, err := s.AdminMFAEnrollmentContext(ctx, pending.Token, pending.EnrollmentID)
	if err != nil || status.EnrollmentStatus != "canceled" || status.Enabled {
		t.Fatal("密码变更没有取消原待确认绑定")
	}
	if _, err := s.ConfirmAdminMFAContext(ctx, pending.Token, pending.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, pending.Secret, -1), RequestKey: adminTestSecret(t)}); err == nil {
		t.Fatal("密码变更后原待确认绑定仍可启用设备")
	}
}

func TestAdminMFALegacyMigrationAndProductionRequirement(t *testing.T) {
	t.Run("legacy fixed code has no ordinary privilege", func(t *testing.T) {
		s, _, account, password := adminMFATestFixture(t, false)
		ctx := context.Background()
		old, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
		if err != nil {
			t.Fatal("旧账号测试登录失败")
		}
		s.mu.Lock()
		s.cfg.AdminTwoFactorCode = adminTestSecret(t)[:6]
		s.admins[account.ID].TwoFactor, s.admins[account.ID].TwoFactorMode = true, ""
		delete(s.adminMFAFactors, account.ID)
		s.mu.Unlock()
		if _, err := s.VerifyAdminTokenContext(ctx, old.AccessToken); err == nil {
			t.Fatal("需要迁移的旧账号继续使用普通后台会话")
		}
		if _, err := s.RefreshAdminSessionContext(ctx, old.RefreshToken); err == nil {
			t.Fatal("需要迁移的旧账号通过刷新绕过绑定")
		}
		if _, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)}); err == nil {
			t.Fatal("旧配置验证要求被跳过")
		}
		migrating, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: s.cfg.AdminTwoFactorCode, RequestKey: adminTestSecret(t)})
		if err != nil || migrating.MFASetup == nil || migrating.AccessToken != "" || migrating.RefreshToken != "" {
			t.Fatal("旧配置码没有仅进入受限迁移流程")
		}
	})
	t.Run("production forces enrollment and refuses disable", func(t *testing.T) {
		s, _, account, password := adminMFATestFixture(t, false)
		ctx := context.Background()
		old, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
		if err != nil {
			t.Fatal("策略切换前登录失败")
		}
		s.cfg.Environment = "production"
		if _, err := s.VerifyAdminTokenContext(ctx, old.AccessToken); err == nil {
			t.Fatal("生产策略未阻止未绑定设备的旧会话")
		}
		restricted, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, RequestKey: adminTestSecret(t)})
		if err != nil || restricted.MFASetup == nil {
			t.Fatal("生产账号未被要求绑定设备")
		}
		setup := restricted.MFASetup
		if _, err := s.ConfirmAdminMFAContext(ctx, setup.Token, setup.EnrollmentID, identity.AdminMFAConfirmInput{Code: adminMFATestCode(t, setup.Secret, -1), RequestKey: adminTestSecret(t)}); err != nil {
			t.Fatal("生产动态验证确认失败")
		}
		ordinary, err := s.AdminLoginContext(ctx, AdminLoginInput{Username: account.Username, Password: password, TwoFactorCode: adminMFAMemoryCode(t, s, account.ID, setup.Secret), RequestKey: adminTestSecret(t)})
		if err != nil {
			t.Fatal("生产动态验证登录失败")
		}
		actor := adminMFATestActor(t, s, ordinary)
		_, err = s.DisableAdminMFAContext(ctx, actor, identity.AdminMFADisableInput{Password: password, Code: adminMFAMemoryCode(t, s, account.ID, setup.Secret), Reason: "不应关闭生产设备", RequestKey: adminTestSecret(t)})
		adminStatus(t, err, http.StatusForbidden)
	})
}

func TestAdminMFAProductionEncryptionConfiguration(t *testing.T) {
	cfg := config.Config{Environment: "production", DatabaseURL: "postgresql://localhost/test", SessionSecret: adminTestSecret(t), AdminSessionSecret: adminTestSecret(t), OrgSessionSecret: adminTestSecret(t), NotarySigningKey: adminTestSecret(t), PaymentWebhookKey: adminTestSecret(t), AdminMFAEncryptionKey: adminTestSecret(t)}
	if err := cfg.Validate(); err != nil {
		t.Fatal("独立随机生产密钥被拒绝")
	}
	for _, key := range []string{"", adminTestSecret(t)[:16], cfg.AdminSessionSecret, cfg.SessionSecret, cfg.OrgSessionSecret} {
		next := cfg
		next.AdminMFAEncryptionKey = key
		if err := next.Validate(); err == nil || !strings.Contains(err.Error(), "ADMIN_MFA_ENCRYPTION_KEY") {
			t.Fatal("缺失、过短或复用签名密钥的生产加密配置未被拒绝")
		}
	}
}
