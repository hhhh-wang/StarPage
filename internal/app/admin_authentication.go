package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (session AdminSession) MarshalJSON() ([]byte, error) {
	if session.MFASetup != nil {
		return json.Marshal(struct {
			MFASetup *identity.AdminMFASetup `json:"mfaSetup"`
		}{session.MFASetup})
	}
	type ordinarySession AdminSession
	return json.Marshal(ordinarySession(session))
}

func (s *Service) adminAuthenticationCommands() identity.AdminAuthenticationCommands {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.identityStore.(identity.AdminAuthenticationCommands)
	return repository
}

func (s *Service) adminMFARequired() bool {
	return strings.EqualFold(strings.TrimSpace(s.cfg.Environment), "production")
}

func (s *Service) adminAuthenticationRuntime() (identity.AdminAuthenticationRuntime, error) {
	key := s.cfg.AdminMFAEncryptionKey
	if s.adminMFARequired() && (key == s.cfg.AdminSessionSecret || key == s.cfg.SessionSecret || key == s.cfg.OrgSessionSecret || strings.Contains(strings.ToLower(key), "local") || strings.Contains(strings.ToLower(key), "replace-with")) {
		return identity.AdminAuthenticationRuntime{}, apperr.ServiceUnavailable("管理员动态验证需要独立的生产加密配置")
	}
	if key == "" && !s.adminMFARequired() {
		// 本地兼容使用稳定的派生密钥；生产必须注入与签名密钥独立的配置。
		digest := sha256.Sum256([]byte("starpage.development.mfa.v1:" + s.cfg.AdminSessionSecret))
		key = hex.EncodeToString(digest[:])
	}
	cipher, err := identity.NewMFACipher(key)
	if err != nil {
		return identity.AdminAuthenticationRuntime{}, apperr.ServiceUnavailable("管理员动态验证加密配置不可用")
	}
	return identity.AdminAuthenticationRuntime{Tokens: s.adminTokens, Cipher: cipher, LegacyCode: s.cfg.AdminTwoFactorCode, RequireMFA: s.adminMFARequired()}, nil
}

func (s *Service) authenticateAdminContext(ctx context.Context, input AdminLoginInput) (*AdminSession, error) {
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	var result *identity.AdminAuthenticationResult
	if repository := s.adminAuthenticationCommands(); repository != nil {
		result, err = runDomainCommand(s, ctx, "管理员登录尚未完成，请用原请求核对后重试", func() (*identity.AdminAuthenticationResult, error) {
			return repository.AuthenticateAdmin(ctx, input, runtime)
		})
	} else {
		result, err = s.authenticateAdminMemory(input, runtime)
	}
	if err != nil {
		return nil, err
	}
	return s.adminAuthenticationSession(ctx, result, runtime)
}

func (s *Service) adminAuthenticationSession(ctx context.Context, result *identity.AdminAuthenticationResult, runtime identity.AdminAuthenticationRuntime) (*AdminSession, error) {
	if result == nil {
		return nil, apperr.ServiceUnavailable("管理员登录结果暂时无法核对")
	}
	if result.Status != 200 {
		return nil, apperr.New(result.Status, result.Code, result.Message)
	}
	if result.Enrollment != nil {
		enrollment, username, err := s.loadAdminMFAEnrollment(ctx, *result.Enrollment, runtime)
		if err != nil {
			return nil, err
		}
		setup, err := s.adminMFASetup(enrollment, *result.Enrollment, username, runtime)
		if err != nil {
			return nil, err
		}
		return &AdminSession{MFASetup: setup}, nil
	}
	if result.Admin == nil || result.Access == nil || result.Refresh == nil {
		return nil, apperr.ServiceUnavailable("管理员登录结果不完整，请重新核对")
	}
	access, err := runtime.Tokens.Sign(*result.Access)
	if err != nil {
		return nil, apperr.Internal("管理员访问会话签发失败")
	}
	refresh, err := runtime.Tokens.Sign(*result.Refresh)
	if err != nil {
		return nil, apperr.Internal("管理员刷新会话签发失败")
	}
	admin := copyValue(*result.Admin)
	admin.Permissions = identity.AdminPermissions(admin.Role)
	return &AdminSession{AccessToken: access, RefreshToken: refresh, ExpiresAt: time.Unix(result.Access.ExpiresAt, 0).UTC(), Admin: admin, Permissions: append([]string(nil), admin.Permissions...)}, nil
}

func (s *Service) adminMFASetup(enrollment *identity.AdminMFAEnrollment, claims identity.Claims, username string, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFASetup, error) {
	if enrollment == nil || enrollment.Status != "pending" || enrollment.Ciphertext == "" {
		return nil, apperr.Conflict("原绑定已结束，请重新登录核对当前动态验证状态")
	}
	secret, err := runtime.Cipher.Open(enrollment.AdminID, enrollment.Ciphertext)
	if err != nil {
		return nil, apperr.ServiceUnavailable("管理员绑定密钥暂时无法读取")
	}
	token, err := runtime.Tokens.Sign(claims)
	if err != nil {
		return nil, apperr.Internal("管理员绑定凭据签发失败")
	}
	return &identity.AdminMFASetup{EnrollmentID: enrollment.ID, Token: token, Secret: secret, Account: username, Issuer: "星页", ExpiresAt: enrollment.ExpiresAt}, nil
}

func (s *Service) AdminMFAStatusContext(ctx context.Context, actor identity.Actor) (*identity.AdminMFAStatus, error) {
	if repository := s.adminAuthenticationCommands(); repository != nil {
		status, err := repository.LoadAdminMFAStatus(ctx, actor)
		return status, identityRepositoryError(err)
	}
	return s.adminMFAStatusMemory(actor)
}

func (s *Service) BeginAdminMFAContext(ctx context.Context, actor identity.Actor, input identity.AdminMFABeginInput) (*identity.AdminMFASetup, error) {
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	type begun struct {
		enrollment *identity.AdminMFAEnrollment
		claims     *identity.Claims
	}
	var result *begun
	if repository := s.adminAuthenticationCommands(); repository != nil {
		result, err = runDomainCommand(s, ctx, "动态验证绑定尚未确认，请重新读取账号安全状态", func() (*begun, error) {
			enrollment, claims, err := repository.BeginAdminMFA(ctx, actor, input, runtime)
			return &begun{enrollment, claims}, err
		})
	} else {
		enrollment, claims, beginErr := s.beginAdminMFAMemory(actor, input, runtime)
		result, err = &begun{enrollment, claims}, beginErr
	}
	if err != nil {
		return nil, err
	}
	if result == nil || result.enrollment == nil || result.claims == nil {
		return nil, apperr.ServiceUnavailable("管理员绑定结果不完整")
	}
	_, username, err := s.loadAdminMFAEnrollment(ctx, *result.claims, runtime)
	if err != nil {
		return nil, err
	}
	return s.adminMFASetup(result.enrollment, *result.claims, username, runtime)
}

func (s *Service) parseAdminMFAEnrollment(token, enrollmentID string) (identity.Claims, error) {
	if token == "" || len(token) > 8192 || enrollmentID == "" || len(enrollmentID) > 200 {
		return identity.Claims{}, apperr.Unauthorized("管理员绑定凭据无效")
	}
	claims, err := s.adminTokens.Parse(strings.TrimSpace(token))
	if err != nil || claims.Type != identity.AdminMFAEnrollmentToken || claims.SessionID != enrollmentID || claims.JTI != enrollmentID || claims.Role != "" || claims.OrganizationID != "" {
		return identity.Claims{}, apperr.Unauthorized("管理员绑定凭据无效或已过期，请重新登录")
	}
	return claims, nil
}

func (s *Service) loadAdminMFAEnrollment(ctx context.Context, claims identity.Claims, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAEnrollment, string, error) {
	if repository := s.adminAuthenticationCommands(); repository != nil {
		enrollment, username, err := repository.LoadAdminMFAEnrollment(ctx, claims, runtime)
		return enrollment, username, identityRepositoryError(err)
	}
	return s.loadAdminMFAEnrollmentMemory(claims, runtime)
}

func (s *Service) AdminMFAEnrollmentContext(ctx context.Context, token, enrollmentID string) (*identity.AdminMFAStatus, error) {
	claims, err := s.parseAdminMFAEnrollment(token, enrollmentID)
	if err != nil {
		return nil, err
	}
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	if repository, ok := s.identityRepository().(identity.AdminMFAEnrollmentStatusRepository); ok {
		status, err := repository.LoadAdminMFAEnrollmentStatus(ctx, claims, runtime)
		return status, identityRepositoryError(err)
	}
	enrollment, _, err := s.loadAdminMFAEnrollment(ctx, claims, runtime)
	if err != nil {
		return nil, err
	}
	if enrollment == nil {
		return nil, apperr.NotFound("管理员绑定记录不存在")
	}
	s.mu.RLock()
	factor := s.adminMFAFactors[enrollment.AdminID]
	s.mu.RUnlock()
	required := runtime.RequireMFA || factor.Required || enrollment.Purpose == "login"
	var enrolledAt *time.Time
	if enrollment.Status == "consumed" {
		enrolledAt = enrollment.CompletedAt
	}
	// 终态查询仅证明本次绑定原结果，绑定凭据不能读取当前后台账号或再次签发会话。
	return &identity.AdminMFAStatus{Enabled: enrollment.Status == "consumed", Required: required, NeedsMigration: required && factor.Ciphertext == "", EnrolledAt: enrolledAt, EnrollmentID: enrollment.ID, EnrollmentStatus: enrollment.Status, ExpiresAt: &enrollment.ExpiresAt}, nil
}

func (s *Service) ConfirmAdminMFAContext(ctx context.Context, token, enrollmentID string, input identity.AdminMFAConfirmInput) (*identity.AdminMFAStatus, error) {
	claims, err := s.parseAdminMFAEnrollment(token, enrollmentID)
	if err != nil {
		return nil, err
	}
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	if repository := s.adminAuthenticationCommands(); repository != nil {
		return runDomainCommand(s, ctx, "管理员绑定结果尚未确认，请先查询原绑定记录", func() (*identity.AdminMFAStatus, error) {
			return repository.ConfirmAdminMFA(ctx, claims, input, runtime)
		})
	}
	return s.confirmAdminMFAMemory(claims, input, runtime)
}

func (s *Service) DisableAdminMFAContext(ctx context.Context, actor identity.Actor, input identity.AdminMFADisableInput) (*identity.AdminMFAStatus, error) {
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	if repository := s.adminAuthenticationCommands(); repository != nil {
		return runDomainCommand(s, ctx, "动态验证关闭结果尚未确认，请重新登录核对账号安全状态", func() (*identity.AdminMFAStatus, error) {
			return repository.DisableAdminMFA(ctx, actor, input, runtime)
		})
	}
	return s.disableAdminMFAMemory(actor, input, runtime)
}

func (s *Service) LogoutAdminContext(ctx context.Context, actor identity.Actor) error {
	if repository := s.adminAuthenticationCommands(); repository != nil {
		_, err := runDomainCommand(s, ctx, "管理员退出暂未确认，请重新登录核对会话", func() (*bool, error) {
			ok, err := repository.LogoutAdminAuthentication(ctx, actor)
			return &ok, err
		})
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.currentAdminMFALocked(actor); err != nil {
		return err
	}
	s.revokeRecordedSessionLocked(actor.TokenID)
	s.markDirtyLocked()
	s.auditLocked(actor, "admin.logout", "admin", actor.AdminID, "管理员退出当前设备")
	return nil
}

func (s *Service) AdminProfileContext(ctx context.Context, actor identity.Actor) (*identity.Admin, error) {
	if repository, ok := s.identityRepository().(interface {
		LoadCurrentAdmin(context.Context, identity.Actor) (*identity.Admin, error)
	}); ok {
		admin, err := repository.LoadCurrentAdmin(ctx, actor)
		return admin, identityRepositoryError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	admin, err := s.currentAdminMFALocked(actor)
	if err != nil {
		return nil, err
	}
	result := copyValue(*admin)
	result.Permissions = identity.AdminPermissions(admin.Role)
	return &result, nil
}

func (s *Service) prepareAdminAuthentication(ctx context.Context) error {
	if _, err := s.adminAuthenticationRuntime(); err != nil {
		return err
	}
	if !s.adminMFARequired() {
		return nil
	}
	if repository, ok := s.identityRepository().(interface{ RequireAdminMFA(context.Context) error }); ok {
		_, err := runDomainCommand(s, ctx, "管理员动态验证要求暂时无法保存", func() (*bool, error) {
			err := repository.RequireAdminMFA(ctx)
			ok := err == nil
			return &ok, err
		})
		return err
	}
	return apperr.ServiceUnavailable("生产管理员动态验证需要持久身份仓储")
}
