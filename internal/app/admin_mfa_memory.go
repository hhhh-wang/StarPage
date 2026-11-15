package app

import (
	"errors"
	"math"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func (s *Service) initializeAdminMFAStateLocked() {
	s.adminMFAFactors = ensureMap(s.adminMFAFactors)
	s.adminMFAEnrollments = ensureMap(s.adminMFAEnrollments)
	s.adminMFACommands = ensureMap(s.adminMFACommands)
	s.adminAuthReceipts = ensureMap(s.adminAuthReceipts)
	s.loginFailures = ensureMap(s.loginFailures)
}

func (s *Service) adminMFAEnrollmentRequiredLocked(admin identity.Admin) bool {
	factor := s.adminMFAFactors[admin.ID]
	return factor.Ciphertext == "" && (s.adminMFARequired() || admin.TwoFactor || factor.Required)
}

func (s *Service) currentAdminMFALocked(actor identity.Actor) (*identity.Admin, error) {
	admin := s.admins[actor.AdminID]
	if actor.AdminID == "" || actor.OrganizationID != "" || admin == nil || admin.Status != identity.StatusActive {
		return nil, apperr.Unauthorized("当前管理员账号不可用")
	}
	if s.adminMFAEnrollmentRequiredLocked(*admin) {
		return nil, apperr.Unauthorized("请先登录并完成管理员动态验证绑定")
	}
	if actor.TokenID != "" {
		valid := false
		for _, record := range s.sessionsByID {
			if record.AdminID == admin.ID && record.Kind == identity.PrincipalAdmin && record.AccessJTI == actor.TokenID && record.RevokedAt == nil && record.ExpiresAt.After(time.Now().UTC()) {
				valid = true
				break
			}
		}
		if !valid {
			return nil, apperr.Unauthorized("当前管理员会话已失效")
		}
	}
	return admin, nil
}

func (s *Service) adminMFAFactorLocked(admin identity.Admin) identity.AdminMFAFactor {
	factor, exists := s.adminMFAFactors[admin.ID]
	if !exists {
		factor = identity.AdminMFAFactor{AdminID: admin.ID, LastCounter: -1, Required: admin.TwoFactor, LegacyConfig: admin.TwoFactor && admin.TwoFactorMode == "", UpdatedAt: admin.UpdatedAt}
	}
	return factor
}

func (s *Service) revokeAdminSessionsLocked(adminID string, now time.Time) {
	for _, record := range s.sessionsByID {
		if record.AdminID == adminID && record.RevokedAt == nil {
			record.RevokedAt = timePtr(now)
			s.revokedTokens[record.AccessJTI] = record.ExpiresAt
			s.revokedTokens[record.RefreshJTI] = record.ExpiresAt
		}
	}
}

func (s *Service) cancelAdminMFAEnrollmentsLocked(adminID, keepID string, now time.Time) {
	for id, enrollment := range s.adminMFAEnrollments {
		if enrollment.AdminID == adminID && enrollment.Status == "pending" && id != keepID {
			enrollment.Status, enrollment.Ciphertext, enrollment.CompletedAt = "canceled", "", timePtr(now)
			s.adminMFAEnrollments[id] = enrollment
		}
	}
}

func adminMFAFailure(err error) (int, int, string) {
	var problem *apperr.Error
	if errors.As(err, &problem) {
		return problem.Status, problem.Code, problem.Message
	}
	return 503, 1506, "管理员动态验证暂时无法完成"
}

func adminAuthenticationRequestID(requestID, requestKey string) string {
	if requestID != "" {
		return requestID
	}
	return requestKey
}

func adminMFAInputDigest(runtime identity.AdminAuthenticationRuntime, operation, enrollmentID string, input any) (string, error) {
	return runtime.Cipher.RequestDigest(struct {
		Operation    string
		EnrollmentID string
		Input        any
	}{operation, enrollmentID, input})
}

func (s *Service) authenticateAdminMemory(input identity.AdminAuthenticationInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminAuthenticationResult, error) {
	input, err := identity.NormalizeAdminAuthentication(input)
	if err != nil {
		return nil, err
	}
	digest, err := runtime.Cipher.RequestDigest(struct {
		Operation string
		Input     identity.AdminAuthenticationInput
	}{"login", input})
	if err != nil {
		return nil, apperr.ServiceUnavailable("管理员登录请求暂时无法核对")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initializeAdminMFAStateLocked()
	now := time.Now().UTC().Truncate(time.Microsecond)
	key := input.Username + ":" + input.RequestKey
	if previous, exists := s.adminAuthReceipts[key]; exists {
		if previous.Username != input.Username || previous.RequestKey != input.RequestKey || previous.Digest != digest {
			return nil, apperr.Conflict("原登录请求标识已用于其他输入")
		}
		if previous.Status == 200 {
			if previous.Admin == nil {
				return nil, apperr.ServiceUnavailable("原管理员登录记录不完整")
			}
			admin := s.admins[previous.Admin.ID]
			if admin == nil || admin.Status != identity.StatusActive || admin.SessionVersion != previous.Admin.SessionVersion {
				return nil, apperr.Unauthorized("原登录账号或会话已失效，请重新登录")
			}
			if previous.Enrollment != nil {
				enrollment := s.adminMFAEnrollments[previous.Enrollment.SessionID]
				if err := identity.ValidateAdminMFAEnrollment(enrollment, *previous.Enrollment, admin, admin.SessionVersion, runtime, now, true); err != nil {
					return nil, err
				}
			} else if previous.Access == nil || previous.Refresh == nil || previous.Access.ExpiresAt <= now.Unix() || previous.Refresh.ExpiresAt <= now.Unix() || s.adminMFAEnrollmentRequiredLocked(*admin) || !s.recordedSessionValidLocked(*previous.Access) || !s.recordedSessionValidLocked(*previous.Refresh) {
				return nil, apperr.Unauthorized("原登录会话已失效，请重新登录")
			}
		}
		result := copyValue(previous.AdminAuthenticationResult)
		return &result, nil
	}
	result := identity.AdminAuthenticationResult{RequestKey: input.RequestKey, Username: input.Username, CreatedAt: now}
	var admin *identity.Admin
	for _, candidate := range s.admins {
		if strings.EqualFold(candidate.Username, input.Username) {
			admin = candidate
			break
		}
	}
	failure := s.loginFailures["admin:"+input.Username]
	if failure.LockedAt.After(now) {
		err = apperr.Forbidden("登录失败次数过多，请15分钟后再试")
	} else {
		var factor identity.AdminMFAFactor
		passwordHash := ""
		if admin != nil {
			factor = s.adminMFAFactorLocked(*admin)
			passwordHash = s.adminCredentials[admin.ID].Hash
		}
		var needsEnrollment bool
		factor, needsEnrollment, err = identity.VerifyAdminAuthentication(admin, passwordHash, factor, input, runtime, now)
		if err == nil {
			if needsEnrollment {
				enrollment, claims, beginErr := identity.NewAdminMFAEnrollment(*admin, admin.SessionVersion, "login", input.RequestKey, digest, runtime, now)
				if beginErr != nil {
					return nil, beginErr
				}
				s.cancelAdminMFAEnrollmentsLocked(admin.ID, enrollment.ID, now)
				s.adminMFAEnrollments[enrollment.ID] = enrollment
				result.Enrollment = &claims
				s.auditLocked(identity.Actor{AdminID: admin.ID, Role: admin.Role, DisplayName: admin.DisplayName, IP: input.IP, RequestID: adminAuthenticationRequestID(input.RequestID, input.RequestKey)}, "admin.mfa.begin", "admin", admin.ID, "管理员登录进入动态验证绑定")
			} else {
				tokens, issueErr := s.issuePrincipalSessionLocked(identity.PrincipalAdmin, admin.ID, admin.Role, "", admin.SessionVersion, sessionMeta{IP: input.IP})
				if issueErr != nil {
					return nil, issueErr
				}
				access, _ := runtime.Tokens.Parse(tokens.AccessToken)
				refresh, _ := runtime.Tokens.Parse(tokens.RefreshToken)
				result.Access, result.Refresh = &access, &refresh
				admin.LastLoginAt, admin.LastLoginIP = timePtr(now), input.IP
				admin.UpdatedAt = timestamp.Next(admin.UpdatedAt, now)
				s.auditLocked(identity.Actor{AdminID: admin.ID, Role: admin.Role, DisplayName: admin.DisplayName, IP: input.IP, RequestID: adminAuthenticationRequestID(input.RequestID, input.RequestKey)}, "admin.login", "admin", admin.ID, "管理员登录")
			}
			s.adminMFAFactors[admin.ID] = factor
			admin.TwoFactor, admin.TwoFactorMode = factor.Required || factor.Ciphertext != "", identity.AdminMFAMode(factor)
			copyAdmin := copyValue(*admin)
			copyAdmin.Permissions = identity.AdminPermissions(admin.Role)
			result.Admin, result.Status, result.Message = &copyAdmin, 200, "ok"
			delete(s.loginFailures, "admin:"+input.Username)
		} else {
			status, _, _ := adminMFAFailure(err)
			if status >= 500 {
				return nil, err
			}
			s.recordAdminFailureLocked(input.Username, now)
		}
	}
	if err != nil {
		result.Status, result.Code, result.Message = adminMFAFailure(err)
	}
	s.adminAuthReceipts[key] = identity.StoredAdminAuthentication{AdminAuthenticationResult: result, Digest: digest}
	s.markDirtyLocked()
	return &result, nil
}

func (s *Service) adminMFAStatusMemory(actor identity.Actor) (*identity.AdminMFAStatus, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	admin, err := s.currentAdminMFALocked(actor)
	if err != nil {
		return nil, err
	}
	factor := s.adminMFAFactorLocked(*admin)
	var latest *identity.AdminMFAEnrollment
	for _, enrollment := range s.adminMFAEnrollments {
		if enrollment.AdminID == admin.ID && (latest == nil || enrollment.CreatedAt.After(latest.CreatedAt)) {
			value := enrollment
			latest = &value
		}
	}
	status := identity.AdminMFAStatusFor(factor, latest, time.Now().UTC())
	return &status, nil
}

func (s *Service) loadAdminMFAEnrollmentMemory(claims identity.Claims, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAEnrollment, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	enrollment, exists := s.adminMFAEnrollments[claims.SessionID]
	if !exists {
		return nil, "", apperr.Unauthorized("管理员绑定凭据无效")
	}
	admin := s.admins[enrollment.AdminID]
	version := int64(0)
	if admin != nil {
		version = admin.SessionVersion
	}
	if err := identity.ValidateAdminMFAEnrollment(enrollment, claims, admin, version, runtime, time.Now().UTC(), enrollment.Status == "pending"); err != nil {
		return nil, "", err
	}
	return &enrollment, admin.Username, nil
}

func (s *Service) beginAdminMFAMemory(actor identity.Actor, input identity.AdminMFABeginInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAEnrollment, *identity.Claims, error) {
	input, err := identity.NormalizeAdminMFABegin(input)
	if err != nil {
		return nil, nil, err
	}
	digest, err := adminMFAInputDigest(runtime, "begin", "", input)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initializeAdminMFAStateLocked()
	admin, err := s.currentAdminMFALocked(actor)
	if err != nil {
		return nil, nil, err
	}
	key, now := admin.ID+":"+input.RequestKey, time.Now().UTC().Truncate(time.Microsecond)
	if original, exists := s.adminMFACommands[key]; exists {
		if original.Operation != "begin" || original.Digest != digest {
			return nil, nil, apperr.Conflict("原验证请求已用于其他操作或输入")
		}
		if original.HTTPStatus != 200 {
			return nil, nil, apperr.New(original.HTTPStatus, original.Code, original.Message)
		}
		enrollment := s.adminMFAEnrollments[original.EnrollmentID]
		claims := identity.AdminMFAEnrollmentClaims(enrollment)
		if err := identity.ValidateAdminMFAEnrollment(enrollment, claims, admin, admin.SessionVersion, runtime, now, true); err != nil {
			return nil, nil, err
		}
		return &enrollment, &claims, nil
	}
	if s.loginFailures["admin:"+strings.ToLower(admin.Username)].LockedAt.After(now) {
		return nil, nil, apperr.Forbidden("验证失败次数过多，请15分钟后再试")
	}
	factor, err := identity.ReauthenticateAdminMFA(admin, s.adminCredentials[admin.ID].Hash, s.adminMFAFactorLocked(*admin), input.Password, input.Code, runtime, now)
	if err != nil {
		if status, code, message := adminMFAFailure(err); status == 401 {
			s.recordAdminFailureLocked(strings.ToLower(admin.Username), now)
			s.adminMFACommands[key] = identity.AdminMFACommandReceipt{AdminID: admin.ID, RequestKey: input.RequestKey, Digest: digest, Operation: "begin", Result: identity.AdminMFAStatusFor(factor, nil, now), HTTPStatus: status, Code: code, Message: message, CreatedAt: now}
		}
		return nil, nil, err
	}
	purpose := "enable"
	if factor.Ciphertext != "" {
		purpose = "rotate"
	}
	enrollment, claims, err := identity.NewAdminMFAEnrollment(*admin, admin.SessionVersion, purpose, input.RequestKey, digest, runtime, now)
	if err != nil {
		return nil, nil, err
	}
	s.cancelAdminMFAEnrollmentsLocked(admin.ID, enrollment.ID, now)
	s.adminMFAFactors[admin.ID], s.adminMFAEnrollments[enrollment.ID] = factor, enrollment
	delete(s.loginFailures, "admin:"+strings.ToLower(admin.Username))
	status := identity.AdminMFAStatusFor(factor, &enrollment, now)
	s.adminMFACommands[key] = identity.AdminMFACommandReceipt{AdminID: admin.ID, RequestKey: input.RequestKey, Digest: digest, Operation: "begin", EnrollmentID: enrollment.ID, Result: status, HTTPStatus: 200, CreatedAt: now}
	s.auditLocked(actor, "admin.mfa.begin", "admin", admin.ID, "管理员开始验证器绑定")
	s.markDirtyLocked()
	return &enrollment, &claims, nil
}

func mfaCommandResult(original identity.AdminMFACommandReceipt) (*identity.AdminMFAStatus, error) {
	if original.HTTPStatus >= 400 {
		return nil, apperr.New(original.HTTPStatus, original.Code, original.Message)
	}
	result := copyValue(original.Result)
	return &result, nil
}

func (s *Service) confirmAdminMFAMemory(claims identity.Claims, input identity.AdminMFAConfirmInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAStatus, error) {
	input, err := identity.NormalizeAdminMFAConfirm(input)
	if err != nil {
		return nil, err
	}
	digest, err := adminMFAInputDigest(runtime, "confirm", claims.SessionID, input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initializeAdminMFAStateLocked()
	enrollment, exists := s.adminMFAEnrollments[claims.SessionID]
	if !exists {
		return nil, apperr.Unauthorized("管理员绑定凭据无效")
	}
	admin, now := s.admins[enrollment.AdminID], time.Now().UTC().Truncate(time.Microsecond)
	version := int64(0)
	if admin != nil {
		version = admin.SessionVersion
	}
	if err := identity.ValidateAdminMFAEnrollment(enrollment, claims, admin, version, runtime, now, false); err != nil {
		return nil, err
	}
	key := enrollment.AdminID + ":" + input.RequestKey
	if original, exists := s.adminMFACommands[key]; exists {
		if original.Operation != "confirm" || original.EnrollmentID != enrollment.ID || original.Digest != digest {
			return nil, apperr.Conflict("原验证请求已用于其他绑定或输入")
		}
		return mfaCommandResult(original)
	}
	if err := identity.ValidateAdminMFAEnrollment(enrollment, claims, admin, version, runtime, now, true); err != nil {
		return nil, err
	}
	if admin.SessionVersion == math.MaxInt64 {
		return nil, apperr.Conflict("管理员会话版本已达到上限")
	}
	factor, next, err := identity.PrepareAdminMFAConfirmation(enrollment, s.adminMFAFactorLocked(*admin), input, runtime, now)
	if err != nil {
		status, code, message := adminMFAFailure(err)
		if status >= 500 {
			return nil, err
		}
		s.adminMFAEnrollments[enrollment.ID] = next
		s.adminMFACommands[key] = identity.AdminMFACommandReceipt{AdminID: admin.ID, RequestKey: input.RequestKey, Digest: digest, Operation: "confirm", EnrollmentID: enrollment.ID, Result: identity.AdminMFAStatusFor(factor, &next, now), HTTPStatus: status, Code: code, Message: message, CreatedAt: now}
		s.markDirtyLocked()
		return nil, err
	}
	admin.SessionVersion++
	admin.TwoFactor, admin.TwoFactorMode, admin.UpdatedAt = true, "totp", timestamp.Next(admin.UpdatedAt, now)
	s.adminMFAFactors[admin.ID], s.adminMFAEnrollments[enrollment.ID] = factor, next
	s.cancelAdminMFAEnrollmentsLocked(admin.ID, enrollment.ID, now)
	s.revokeAdminSessionsLocked(admin.ID, now)
	result := identity.AdminMFAStatusFor(factor, &next, now)
	s.adminMFACommands[key] = identity.AdminMFACommandReceipt{AdminID: admin.ID, RequestKey: input.RequestKey, Digest: digest, Operation: "confirm", EnrollmentID: enrollment.ID, Result: result, HTTPStatus: 200, CreatedAt: now}
	s.auditLocked(identity.Actor{AdminID: admin.ID, Role: admin.Role, DisplayName: admin.DisplayName, RequestID: adminAuthenticationRequestID(input.RequestID, input.RequestKey)}, "admin.mfa.confirm", "admin", admin.ID, "管理员完成验证器绑定，旧会话已撤销")
	s.markDirtyLocked()
	return &result, nil
}

func (s *Service) disableAdminMFAMemory(actor identity.Actor, input identity.AdminMFADisableInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAStatus, error) {
	input, err := identity.NormalizeAdminMFADisable(input)
	if err != nil {
		return nil, err
	}
	digest, err := adminMFAInputDigest(runtime, "disable", "", input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initializeAdminMFAStateLocked()
	admin, err := s.currentAdminMFALocked(actor)
	if err != nil {
		return nil, err
	}
	key, now := admin.ID+":"+input.RequestKey, time.Now().UTC().Truncate(time.Microsecond)
	if original, exists := s.adminMFACommands[key]; exists {
		if original.Operation != "disable" || original.Digest != digest {
			return nil, apperr.Conflict("原验证请求已用于其他操作或输入")
		}
		return mfaCommandResult(original)
	}
	factor := s.adminMFAFactorLocked(*admin)
	if runtime.RequireMFA || factor.Required {
		return nil, apperr.Forbidden("平台要求启用管理员动态验证，不能关闭")
	}
	if factor.Ciphertext == "" {
		return nil, apperr.Conflict("当前管理员尚未启用验证器")
	}
	if admin.SessionVersion == math.MaxInt64 {
		return nil, apperr.Conflict("管理员会话版本已达到上限")
	}
	if s.loginFailures["admin:"+strings.ToLower(admin.Username)].LockedAt.After(now) {
		return nil, apperr.Forbidden("验证失败次数过多，请15分钟后再试")
	}
	factor, err = identity.ReauthenticateAdminMFA(admin, s.adminCredentials[admin.ID].Hash, factor, input.Password, input.Code, runtime, now)
	if err != nil {
		if status, code, message := adminMFAFailure(err); status == 401 {
			s.recordAdminFailureLocked(strings.ToLower(admin.Username), now)
			s.adminMFACommands[key] = identity.AdminMFACommandReceipt{AdminID: admin.ID, RequestKey: input.RequestKey, Digest: digest, Operation: "disable", Result: identity.AdminMFAStatusFor(factor, nil, now), HTTPStatus: status, Code: code, Message: message, CreatedAt: now}
		}
		return nil, err
	}
	factor.Ciphertext, factor.LastCounter, factor.EnrolledAt, factor.UpdatedAt = "", -1, nil, now
	factor.Required, factor.LegacyConfig = false, false
	admin.SessionVersion++
	admin.TwoFactor, admin.TwoFactorMode, admin.UpdatedAt = false, "off", timestamp.Next(admin.UpdatedAt, now)
	s.adminMFAFactors[admin.ID] = factor
	delete(s.loginFailures, "admin:"+strings.ToLower(admin.Username))
	s.cancelAdminMFAEnrollmentsLocked(admin.ID, "", now)
	s.revokeAdminSessionsLocked(admin.ID, now)
	result := identity.AdminMFAStatusFor(factor, nil, now)
	s.adminMFACommands[key] = identity.AdminMFACommandReceipt{AdminID: admin.ID, RequestKey: input.RequestKey, Digest: digest, Operation: "disable", Result: result, HTTPStatus: 200, CreatedAt: now}
	s.auditLocked(actor, "admin.mfa.disable", "admin", admin.ID, "管理员关闭验证器："+input.Reason)
	s.markDirtyLocked()
	return &result, nil
}
