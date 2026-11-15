package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func NormalizeAdminAuthentication(input AdminAuthenticationInput) (AdminAuthenticationInput, error) {
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	input.TwoFactorCode = strings.TrimSpace(input.TwoFactorCode)
	if input.Username == "" || len(input.Username) > 32 || len(input.Password) > 1024 || len(input.TwoFactorCode) > 32 || len(input.IP) > 100 {
		return input, apperr.BadRequest("管理员登录信息无效")
	}
	for _, c := range input.Username {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return input, apperr.BadRequest("管理员账号只能包含字母、数字、下划线和短横线")
		}
	}
	var err error
	input.RequestKey, err = NormalizeAdminMFARequestKey(input.RequestKey)
	return input, err
}

func NormalizeAdminMFARequestKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return idgen.New("admin_auth"), nil
	}
	if len(key) > 100 {
		return "", apperr.BadRequest("原请求标识不能超过100字节")
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == ':') {
			return "", apperr.BadRequest("原请求标识格式无效")
		}
	}
	return key, nil
}

func NormalizeAdminMFABegin(input AdminMFABeginInput) (AdminMFABeginInput, error) {
	input.Code = strings.TrimSpace(input.Code)
	if input.Password == "" || len(input.Password) > 1024 || len(input.Code) > 32 {
		return input, apperr.BadRequest("请填写当前管理员密码")
	}
	var err error
	input.RequestKey, err = NormalizeAdminMFARequestKey(input.RequestKey)
	return input, err
}

func NormalizeAdminMFAConfirm(input AdminMFAConfirmInput) (AdminMFAConfirmInput, error) {
	input.Code = strings.TrimSpace(input.Code)
	if len(input.Code) > 32 {
		return input, apperr.BadRequest("动态验证码格式无效")
	}
	var err error
	input.RequestKey, err = NormalizeAdminMFARequestKey(input.RequestKey)
	return input, err
}

func NormalizeAdminMFADisable(input AdminMFADisableInput) (AdminMFADisableInput, error) {
	input.Code, input.Reason = strings.TrimSpace(input.Code), strings.TrimSpace(input.Reason)
	if input.Password == "" || len(input.Password) > 1024 || len(input.Code) > 32 {
		return input, apperr.BadRequest("请填写当前管理员密码与动态验证码")
	}
	if count := utf8.RuneCountInString(input.Reason); count == 0 || count > 200 {
		return input, apperr.BadRequest("关闭原因需为1–200个字符")
	}
	var err error
	input.RequestKey, err = NormalizeAdminMFARequestKey(input.RequestKey)
	return input, err
}

func AdminMFAMode(factor AdminMFAFactor) string {
	if factor.Ciphertext != "" {
		return "totp"
	}
	if factor.Required {
		return "enrollment"
	}
	return "off"
}

func AdminMFAStatusFor(factor AdminMFAFactor, enrollment *AdminMFAEnrollment, now time.Time) AdminMFAStatus {
	status := AdminMFAStatus{Enabled: factor.Ciphertext != "", Required: factor.Required, NeedsMigration: factor.Required && factor.Ciphertext == "", EnrolledAt: factor.EnrolledAt}
	if enrollment != nil {
		status.EnrollmentID, status.EnrollmentStatus, status.ExpiresAt = enrollment.ID, enrollment.Status, &enrollment.ExpiresAt
		if status.EnrollmentStatus == "pending" && !enrollment.ExpiresAt.After(now) {
			status.EnrollmentStatus = "expired"
		}
	}
	return status
}

func VerifyAdminAuthentication(admin *Admin, hash string, factor AdminMFAFactor, input AdminAuthenticationInput, runtime AdminAuthenticationRuntime, now time.Time) (AdminMFAFactor, bool, error) {
	now = now.UTC().Truncate(time.Microsecond)
	if admin == nil || !VerifyPassword(hash, input.Password) {
		return factor, false, apperr.Unauthorized("管理员账号或密码不正确")
	}
	if admin.Status != StatusActive {
		return factor, false, apperr.Forbidden("管理员账号已停用")
	}
	if runtime.Cipher == nil || runtime.Tokens == nil {
		return factor, false, apperr.ServiceUnavailable("管理员动态验证服务暂时不可用")
	}
	if factor.AdminID == "" {
		factor = AdminMFAFactor{AdminID: admin.ID, LastCounter: -1, Required: admin.TwoFactor, LegacyConfig: admin.TwoFactorMode == "" && admin.TwoFactor, UpdatedAt: now}
	}
	if factor.AdminID != admin.ID {
		return factor, false, apperr.ServiceUnavailable("管理员动态验证记录不一致")
	}
	if runtime.RequireMFA {
		factor.Required = true
	}
	if factor.Ciphertext != "" {
		next, err := consumeAdminFactor(admin.ID, factor, input.TwoFactorCode, runtime, now)
		return next, false, err
	}
	if factor.LegacyConfig && (runtime.LegacyCode == "" || !hmac.Equal([]byte(input.TwoFactorCode), []byte(runtime.LegacyCode))) {
		return factor, false, apperr.Unauthorized("请使用原二次验证码完成动态验证迁移")
	}
	if runtime.RequireMFA || factor.Required || admin.TwoFactor {
		factor.Required, factor.UpdatedAt = true, now
		return factor, true, nil
	}
	return factor, false, nil
}

func ReauthenticateAdminMFA(admin *Admin, hash string, factor AdminMFAFactor, password, code string, runtime AdminAuthenticationRuntime, now time.Time) (AdminMFAFactor, error) {
	if admin == nil || admin.Status != StatusActive || !VerifyPassword(hash, password) {
		return factor, apperr.Unauthorized("当前管理员密码不正确或账号不可用")
	}
	if factor.AdminID != admin.ID || runtime.Cipher == nil || runtime.Tokens == nil {
		return factor, apperr.ServiceUnavailable("管理员动态验证记录暂时不可用")
	}
	if factor.Ciphertext != "" {
		return consumeAdminFactor(admin.ID, factor, code, runtime, now)
	}
	if factor.LegacyConfig && (runtime.LegacyCode == "" || !hmac.Equal([]byte(code), []byte(runtime.LegacyCode))) {
		return factor, apperr.Unauthorized("请先完成原二次验证迁移")
	}
	return factor, nil
}

func consumeAdminFactor(adminID string, factor AdminMFAFactor, code string, runtime AdminAuthenticationRuntime, now time.Time) (AdminMFAFactor, error) {
	now = now.UTC().Truncate(time.Microsecond)
	secret, err := runtime.Cipher.Open(adminID, factor.Ciphertext)
	if err != nil {
		return factor, apperr.ServiceUnavailable("管理员动态验证密钥暂时不可用")
	}
	counter, err := ConsumeTOTP(secret, code, now, factor.LastCounter)
	if errors.Is(err, ErrTOTPCode) {
		return factor, apperr.Unauthorized(ErrTOTPCode.Error())
	} else if err != nil {
		return factor, apperr.ServiceUnavailable("管理员动态验证密钥暂时不可用")
	}
	factor.LastCounter, factor.UpdatedAt = counter, now
	return factor, nil
}

func AdminMFAEnrollmentClaims(enrollment AdminMFAEnrollment) Claims {
	return Claims{Subject: enrollment.AdminID, Type: AdminMFAEnrollmentToken, JTI: enrollment.ID, SessionID: enrollment.ID, SessionVersion: enrollment.SessionVersion, IssuedAt: enrollment.CreatedAt.Unix(), ExpiresAt: enrollment.ExpiresAt.Unix()}
}

func NewAdminMFAEnrollment(admin Admin, authVersion int64, purpose, key, digest string, runtime AdminAuthenticationRuntime, now time.Time) (AdminMFAEnrollment, Claims, error) {
	if runtime.Cipher == nil || runtime.Tokens == nil || admin.ID == "" || authVersion < 0 || len(digest) != 64 || (purpose != "login" && purpose != "enable" && purpose != "rotate") {
		return AdminMFAEnrollment{}, Claims{}, apperr.ServiceUnavailable("管理员绑定服务暂时不可用")
	}
	secret, err := NewTOTPSecret()
	if err != nil {
		return AdminMFAEnrollment{}, Claims{}, err
	}
	sealed, err := runtime.Cipher.Seal(admin.ID, secret)
	if err != nil {
		return AdminMFAEnrollment{}, Claims{}, err
	}
	now = now.UTC().Truncate(time.Microsecond)
	enrollment := AdminMFAEnrollment{ID: idgen.New("mfa"), AdminID: admin.ID, Ciphertext: sealed, AuthVersion: authVersion, SessionVersion: admin.SessionVersion, Purpose: purpose, RequestKey: key, RequestHash: digest, Status: "pending", CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute)}
	claims := AdminMFAEnrollmentClaims(enrollment)
	token, err := runtime.Tokens.Sign(claims)
	if err != nil {
		return AdminMFAEnrollment{}, Claims{}, err
	}
	hash := sha256.Sum256([]byte(token))
	enrollment.TokenHash = hex.EncodeToString(hash[:])
	return enrollment, claims, nil
}

func ValidateAdminMFAEnrollment(enrollment AdminMFAEnrollment, claims Claims, admin *Admin, authVersion int64, runtime AdminAuthenticationRuntime, now time.Time, pending bool) error {
	if admin == nil || admin.Status != StatusActive || admin.ID != enrollment.AdminID || claims.Type != AdminMFAEnrollmentToken || claims.Subject != enrollment.AdminID || claims.Role != "" || claims.OrganizationID != "" || !enrollment.ExpiresAt.After(now) || claims.ExpiresAt <= now.Unix() || claims != AdminMFAEnrollmentClaims(enrollment) || runtime.Tokens == nil {
		return apperr.Unauthorized("管理员绑定凭据已失效，请重新登录")
	}
	token, err := runtime.Tokens.Sign(claims)
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(token))
	if !hmac.Equal([]byte(enrollment.TokenHash), []byte(hex.EncodeToString(hash[:]))) {
		return apperr.Unauthorized("管理员绑定凭据无效")
	}
	if pending && (enrollment.Status != "pending" || enrollment.Attempts >= 5 || enrollment.AuthVersion != authVersion || enrollment.SessionVersion != admin.SessionVersion) {
		return apperr.Unauthorized("管理员绑定已结束或账号授权已改变，请重新登录")
	}
	return nil
}

// 错误验证码也返回更新后的绑定记录，仓储应提交失败次数后再向调用方报告错误。
func PrepareAdminMFAConfirmation(enrollment AdminMFAEnrollment, factor AdminMFAFactor, input AdminMFAConfirmInput, runtime AdminAuthenticationRuntime, now time.Time) (AdminMFAFactor, AdminMFAEnrollment, error) {
	now = now.UTC().Truncate(time.Microsecond)
	if enrollment.Status != "pending" || !enrollment.ExpiresAt.After(now) || enrollment.Attempts >= 5 || runtime.Cipher == nil {
		return factor, enrollment, apperr.Unauthorized("管理员绑定已结束，请重新登录")
	}
	secret, err := runtime.Cipher.Open(enrollment.AdminID, enrollment.Ciphertext)
	if err != nil {
		return factor, enrollment, apperr.ServiceUnavailable("管理员绑定密钥暂时不可用")
	}
	counter, err := ConsumeTOTP(secret, input.Code, now, -1)
	if err != nil {
		if !errors.Is(err, ErrTOTPCode) {
			return factor, enrollment, err
		}
		enrollment.Attempts++
		if enrollment.Attempts >= 5 {
			enrollment.Status, enrollment.Ciphertext, enrollment.CompletedAt = "canceled", "", &now
			return factor, enrollment, apperr.TooManyRequests("验证失败次数过多，绑定已取消，请重新登录")
		}
		return factor, enrollment, apperr.Unauthorized(ErrTOTPCode.Error())
	}
	factor.AdminID, factor.Ciphertext, factor.LastCounter = enrollment.AdminID, enrollment.Ciphertext, counter
	factor.Required, factor.LegacyConfig, factor.EnrolledAt, factor.UpdatedAt = factor.Required || runtime.RequireMFA, false, &now, now
	enrollment.Status, enrollment.Ciphertext, enrollment.CompletedAt = "consumed", "", &now
	return factor, enrollment, nil
}
