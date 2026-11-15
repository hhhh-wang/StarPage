package identity

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func adminPolicyFixture(t *testing.T) (Admin, string, string, AdminAuthenticationRuntime, time.Time) {
	t.Helper()
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	password := hex.EncodeToString(value)
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	cipher, err := NewMFACipher(hex.EncodeToString(value))
	if err != nil {
		t.Fatal(err)
	}
	return Admin{ID: "policy-admin", Username: "policy-account", Status: StatusActive, Role: "operator", SessionVersion: 4}, password, hash, AdminAuthenticationRuntime{Cipher: cipher, Tokens: NewTokenManager(hex.EncodeToString(value), time.Minute, time.Hour), LegacyCode: "legacy-validation-marker"}, time.Unix(2_000_000_010, 0).UTC()
}

func requireAdminPolicyError(t *testing.T, err error, status int) {
	t.Helper()
	var failure *apperr.Error
	if !errors.As(err, &failure) || failure.Status != status {
		t.Fatalf("管理员策略错误状态不准确：期望%d", status)
	}
}

func TestAdminAuthenticationMigrationOnlyReturnsEnrollmentAndConsumesIndependentFactor(t *testing.T) {
	admin, password, hash, runtime, now := adminPolicyFixture(t)
	admin.TwoFactor, admin.TwoFactorMode = true, "enrollment"
	factor := AdminMFAFactor{AdminID: admin.ID, LastCounter: -1, Required: true, LegacyConfig: true, UpdatedAt: now}
	input := AdminAuthenticationInput{Username: admin.Username, Password: password, RequestKey: "policy-original"}
	_, _, err := VerifyAdminAuthentication(&admin, hash, factor, input, runtime, now)
	requireAdminPolicyError(t, err, 401)
	input.TwoFactorCode = runtime.LegacyCode
	next, needsEnrollment, err := VerifyAdminAuthentication(&admin, hash, factor, input, runtime, now)
	if err != nil || !needsEnrollment || next.Ciphertext != "" || !next.Required {
		t.Fatal("原固定验证配置未限制为绑定流程")
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	next.Ciphertext, err = runtime.Cipher.Seal(admin.ID, secret)
	if err != nil {
		t.Fatal(err)
	}
	next.LegacyConfig = false
	_, _, err = VerifyAdminAuthentication(&admin, hash, next, input, runtime, now)
	requireAdminPolicyError(t, err, 401)
	input.TwoFactorCode, err = TOTPCode(secret, now, 6)
	if err != nil {
		t.Fatal(err)
	}
	consumed, needsEnrollment, err := VerifyAdminAuthentication(&admin, hash, next, input, runtime, now)
	if err != nil || needsEnrollment || consumed.LastCounter < now.Unix()/30-1 {
		t.Fatal("独立动态码未消费当前窗口")
	}
	_, _, err = VerifyAdminAuthentication(&admin, hash, consumed, input, runtime, now)
	requireAdminPolicyError(t, err, 401)
}

func TestAdminEnrollmentVersionScopeTerminalQueryAndFailureLimit(t *testing.T) {
	admin, _, _, runtime, now := adminPolicyFixture(t)
	digest, err := runtime.Cipher.RequestDigest(struct{ Operation string }{"binding-policy"})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, claims, err := NewAdminMFAEnrollment(admin, 3, "enable", "policy-enrollment", digest, runtime, now)
	if err != nil || claims.Role != "" || claims.OrganizationID != "" || claims.Type != AdminMFAEnrollmentToken {
		t.Fatal("绑定凭据包含普通后台权限")
	}
	if err := ValidateAdminMFAEnrollment(enrollment, claims, &admin, 3, runtime, now, true); err != nil {
		t.Fatal("原绑定凭据不能校验")
	}
	wrongClaims := claims
	wrongClaims.Role = "super_admin"
	requireAdminPolicyError(t, ValidateAdminMFAEnrollment(enrollment, wrongClaims, &admin, 3, runtime, now, true), 401)
	requireAdminPolicyError(t, ValidateAdminMFAEnrollment(enrollment, claims, &admin, 4, runtime, now, true), 401)
	factor := AdminMFAFactor{AdminID: admin.ID, LastCounter: -1, UpdatedAt: now}
	for attempt := 1; attempt <= 5; attempt++ {
		var failure error
		factor, enrollment, failure = PrepareAdminMFAConfirmation(enrollment, factor, AdminMFAConfirmInput{Code: "invalid"}, runtime, now)
		if enrollment.Attempts != attempt || factor.Ciphertext != "" {
			t.Fatal("绑定失败未保留次数或提前启用因子")
		}
		status := 401
		if attempt == 5 {
			status = 429
		}
		requireAdminPolicyError(t, failure, status)
	}
	if enrollment.Status != "canceled" || enrollment.Ciphertext != "" {
		t.Fatal("超过失败限额未关闭绑定并清除临时密钥")
	}
	if err := ValidateAdminMFAEnrollment(enrollment, claims, &admin, 9, runtime, now, false); err != nil {
		t.Fatal("原绑定终态不能只读核对")
	}
	requireAdminPolicyError(t, ValidateAdminMFAEnrollment(enrollment, claims, &admin, 3, runtime, now, true), 401)
	requireAdminPolicyError(t, ValidateAdminMFAEnrollment(enrollment, claims, &admin, 3, runtime, now.Add(11*time.Minute), false), 401)
}

func TestAdminEnrollmentSuccessfulConfirmationPreservesFactorAndWipesTemporarySecret(t *testing.T) {
	admin, _, _, runtime, now := adminPolicyFixture(t)
	digest, _ := runtime.Cipher.RequestDigest("enrollment-confirmation-policy")
	enrollment, claims, err := NewAdminMFAEnrollment(admin, 0, "enable", "successful-enrollment", digest, runtime, now)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := runtime.Cipher.Open(admin.ID, enrollment.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	code, err := TOTPCode(secret, now, 6)
	if err != nil {
		t.Fatal(err)
	}
	factor, consumed, err := PrepareAdminMFAConfirmation(enrollment, AdminMFAFactor{AdminID: admin.ID, LastCounter: -1, UpdatedAt: now}, AdminMFAConfirmInput{Code: code}, runtime, now)
	if err != nil || consumed.Status != "consumed" || consumed.Ciphertext != "" || factor.Ciphertext == "" || factor.EnrolledAt == nil || factor.LegacyConfig {
		t.Fatal("绑定成功未独立保存因子及清理临时密钥")
	}
	admin.SessionVersion++
	if err := ValidateAdminMFAEnrollment(consumed, claims, &admin, 1, runtime, now, false); err != nil {
		t.Fatal("绑定后撤销旧会话导致原终态无法核对")
	}
	requireAdminPolicyError(t, ValidateAdminMFAEnrollment(consumed, claims, &admin, 1, runtime, now, true), 401)
	status := AdminMFAStatusFor(factor, &consumed, now)
	if !status.Enabled || status.EnrollmentStatus != "consumed" || status.EnrollmentID != consumed.ID {
		t.Fatal("成功绑定的业务状态不准确")
	}
}

func TestAdminAuthenticationTransportRequestIDDoesNotChangeOriginalDigest(t *testing.T) {
	_, password, _, runtime, _ := adminPolicyFixture(t)
	login := AdminAuthenticationInput{Username: "policy-account", Password: password, RequestKey: "original-transport-login", RequestID: "first-http-request"}
	first, err := runtime.Cipher.RequestDigest(login)
	if err != nil {
		t.Fatal(err)
	}
	login.RequestID = "second-http-request"
	second, err := runtime.Cipher.RequestDigest(login)
	if err != nil || first != second {
		t.Fatal("HTTP追踪ID改变了原登录输入回执")
	}
	confirmation := AdminMFAConfirmInput{Code: "invalid", RequestKey: "original-transport-confirm", RequestID: "first-http-request"}
	first, err = runtime.Cipher.RequestDigest(confirmation)
	if err != nil {
		t.Fatal(err)
	}
	confirmation.RequestID = "second-http-request"
	second, err = runtime.Cipher.RequestDigest(confirmation)
	if err != nil || first != second {
		t.Fatal("HTTP追踪ID改变了原绑定确认回执")
	}
}
