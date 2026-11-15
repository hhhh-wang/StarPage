package database

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ identity.AdminAuthenticationCommands = (*StateStore)(nil)
var _ identity.AdminMFARequirement = (*StateStore)(nil)

func (s *StateStore) AuthenticateAdmin(ctx context.Context, input identity.AdminAuthenticationInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminAuthenticationResult, error) {
	input, err := identity.NormalizeAdminAuthentication(input)
	if err != nil {
		return nil, err
	}
	digest, err := runtime.Cipher.RequestDigest(struct {
		Operation string
		Input     identity.AdminAuthenticationInput
	}{"login", input})
	if err != nil {
		return nil, apperr.ServiceUnavailable("管理员登录服务暂时不可用")
	}
	var result *identity.AdminAuthenticationResult
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.admin_auth_username',$1,true)`, input.Username); err != nil {
			return nil, err
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		if saved, err := readAdminAuthenticationReceipt(ctx, tx, input.Username, input.RequestKey); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他登录信息")
			}
			if err := validateAdminAuthenticationReplay(ctx, tx, *saved, runtime, now); err != nil {
				return nil, err
			}
			result = &saved.AdminAuthenticationResult
			return nil, nil
		}
		failure, err := readAdminLoginFailure(ctx, tx, input.Username)
		if err != nil {
			return nil, err
		}
		value := identity.StoredAdminAuthentication{AdminAuthenticationResult: identity.AdminAuthenticationResult{Username: input.Username, RequestKey: input.RequestKey, Status: 200, Message: "ok", CreatedAt: now}, Digest: digest}
		patches := []compatibilityPatch{}
		var businessErr error
		if failure.LockedAt.After(now) {
			businessErr = apperr.TooManyRequests("登录失败次数过多，请稍后再试")
		}
		var account *identity.Admin
		var hash string
		var version int64
		var factor identity.AdminMFAFactor
		if businessErr == nil {
			id, findErr := lookupIdentityAlias(ctx, tx, identity.PrincipalAdmin, "", input.Username)
			if errors.Is(findErr, pgx.ErrNoRows) {
				businessErr = apperr.Unauthorized("管理员账号或密码不正确")
			} else if findErr != nil {
				return nil, findErr
			} else {
				account, hash, version, factor, err = readAdminMFAAccount(ctx, tx, id, true)
				if err != nil {
					return nil, err
				}
			}
		}
		needsEnrollment := false
		if businessErr == nil {
			factor, needsEnrollment, businessErr = identity.VerifyAdminAuthentication(account, hash, factor, input, runtime, now)
		}
		if businessErr != nil {
			var appError *apperr.Error
			if !errors.As(businessErr, &appError) || appError.Status >= 500 {
				return nil, businessErr
			}
			value.Status, value.Code, value.Message = appError.Status, appError.Code, appError.Message
			if appError.Status != 429 {
				failure = nextAdminLoginFailure(failure, now)
				patch, err := writeAdminLoginFailure(ctx, tx, input.Username, failure)
				if err != nil {
					return nil, err
				}
				patches = append(patches, patch)
			}
		} else {
			if err := writeAdminMFAFactor(ctx, tx, factor); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"adminMfaFactors", account.ID}, Value: factor, CreateParent: true})
			account.TwoFactor, account.TwoFactorMode = factor.Required || factor.Ciphertext != "", identity.AdminMFAMode(factor)
			if needsEnrollment {
				accountValue, currentVersion, err := writeAdminAuthenticationProfile(ctx, tx, *account, now)
				if err != nil {
					return nil, err
				}
				account, version = &accountValue, currentVersion
				retired, err := cancelAdminMFAEnrollments(ctx, tx, account.ID, now)
				if err != nil {
					return nil, err
				}
				patches = append(patches, retired...)
				enrollment, claims, err := identity.NewAdminMFAEnrollment(*account, version, "login", input.RequestKey, digest, runtime, now)
				if err != nil {
					return nil, err
				}
				if err := writeAdminMFAEnrollment(ctx, tx, enrollment); err != nil {
					return nil, err
				}
				value.Admin, value.Enrollment = account, &claims
				patches = append(patches, compatibilityPatch{Path: []string{"adminMfaEnrollments", enrollment.ID}, Value: enrollment, CreateParent: true})
			} else {
				account.LastLoginAt, account.LastLoginIP = &now, input.IP
				accountValue, currentVersion, err := writeAdminAuthenticationProfile(ctx, tx, *account, now)
				if err != nil {
					return nil, err
				}
				account, version = &accountValue, currentVersion
				access, refresh, sessionPatch, err := writeAdminAuthSession(ctx, tx, *account, version, runtime, input.IP, now)
				if err != nil {
					return nil, err
				}
				value.Admin, value.Access, value.Refresh = account, access, refresh
				patches = append(patches, sessionPatch)
			}
			failurePatch, err := writeAdminLoginFailure(ctx, tx, input.Username, adminLoginFailure{})
			if err != nil {
				return nil, err
			}
			auditAction, summary := "admin.login", "管理员使用当前身份完成登录"
			if needsEnrollment {
				auditAction, summary = "admin.mfa_login_enrollment", "管理员通过受限身份进入动态验证绑定"
			}
			audit, err := adminAuthenticationAudit(ctx, tx, identity.Actor{AdminID: account.ID, DisplayName: account.DisplayName, IP: input.IP, RequestID: firstValue(input.RequestID, input.RequestKey)}, auditAction, summary, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"admins", account.ID}, Value: *account, CreateParent: true}, failurePatch, audit)
		}
		if err := writeAdminAuthenticationReceipt(ctx, tx, value); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"adminAuthReceipts", input.Username + ":" + input.RequestKey}, Value: value, CreateParent: true})
		result = &value.AdminAuthenticationResult
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func validateAdminAuthenticationReplay(ctx context.Context, tx pgx.Tx, value identity.StoredAdminAuthentication, runtime identity.AdminAuthenticationRuntime, now time.Time) error {
	if value.Status != 200 {
		return nil
	}
	account, _, version, _, err := readAdminMFAAccount(ctx, tx, value.Admin.ID, true)
	if err != nil {
		return err
	}
	if account.Status != identity.StatusActive || !strings.EqualFold(account.Username, value.Username) {
		return apperr.Unauthorized("原登录账号已失效，请重新登录")
	}
	if value.Enrollment != nil {
		enrollment, err := readAdminMFAEnrollment(ctx, tx, value.Enrollment.SessionID, true)
		if err != nil {
			return err
		}
		if enrollment == nil {
			return apperr.Unauthorized("原绑定凭据已失效，请重新登录")
		}
		return identity.ValidateAdminMFAEnrollment(*enrollment, *value.Enrollment, account, version, runtime, now, true)
	}
	if value.Access == nil || value.Refresh == nil || value.Access.ExpiresAt <= now.Unix() || account.SessionVersion != value.Access.SessionVersion {
		return apperr.Unauthorized("原登录会话已失效，请重新登录")
	}
	return verifyMediaSession(ctx, tx, identity.Actor{AdminID: account.ID, TokenID: value.Access.JTI}, identity.PrincipalAdmin)
}
