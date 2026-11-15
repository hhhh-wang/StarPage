package database

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func adminMFACommandDigest(runtime identity.AdminAuthenticationRuntime, operation, enrollmentID string, input any) (string, error) {
	return runtime.Cipher.RequestDigest(struct {
		Operation    string
		EnrollmentID string
		Input        any
	}{operation, enrollmentID, input})
}

func adminMFACommandResult(account identity.Admin, operation, key, digest string, factor identity.AdminMFAFactor, enrollment *identity.AdminMFAEnrollment, businessErr error, now time.Time) (identity.AdminMFACommandReceipt, error) {
	value := identity.AdminMFACommandReceipt{AdminID: account.ID, RequestKey: key, Digest: digest, Operation: operation, Result: identity.AdminMFAStatusFor(factor, enrollment, now), HTTPStatus: 200, Message: "ok", CreatedAt: now}
	if enrollment != nil {
		value.EnrollmentID = enrollment.ID
	}
	if businessErr != nil {
		var failure *apperr.Error
		if !errors.As(businessErr, &failure) || failure.Status >= 500 {
			return value, businessErr
		}
		value.HTTPStatus, value.Code, value.Message = failure.Status, failure.Code, failure.Message
	}
	return value, nil
}

func adminMFACommandPatch(ctx context.Context, tx pgx.Tx, value identity.AdminMFACommandReceipt) (compatibilityPatch, error) {
	err := writeAdminMFACommandReceipt(ctx, tx, value)
	return compatibilityPatch{Path: []string{"adminMfaCommands", value.AdminID + ":" + value.RequestKey}, Value: value, CreateParent: true}, err
}

func rejectAdminMFAEnrollmentKeyReuse(ctx context.Context, tx pgx.Tx, account identity.Admin, key string) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admin_mfa_enrollments WHERE admin_id=$1 AND request_key=$2)`, account.ID, key).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return apperr.Conflict("原请求标识已用于其他管理员绑定")
	}
	return nil
}

func (s *StateStore) BeginAdminMFA(ctx context.Context, actor identity.Actor, input identity.AdminMFABeginInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAEnrollment, *identity.Claims, error) {
	input, err := identity.NormalizeAdminMFABegin(input)
	if err != nil {
		return nil, nil, err
	}
	digest, err := adminMFACommandDigest(runtime, "begin", "", input)
	if err != nil {
		return nil, nil, apperr.ServiceUnavailable("管理员绑定服务暂时不可用")
	}
	var enrollment *identity.AdminMFAEnrollment
	var claims *identity.Claims
	var businessErr error
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		account, hash, version, factor, err := authorizeAdminMFAActor(ctx, tx, actor, true)
		if err != nil {
			return nil, err
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		if saved, err := readAdminMFACommandReceipt(ctx, tx, account.ID, input.RequestKey); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.Operation != "begin" || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他动态验证操作")
			}
			businessErr = adminMFAReceiptError(*saved)
			if businessErr != nil {
				return nil, nil
			}
			enrollment, err = readAdminMFAEnrollment(ctx, tx, saved.EnrollmentID, true)
			if err != nil {
				return nil, err
			}
			if enrollment == nil {
				return nil, apperr.Unauthorized("原绑定已经失效，请重新登录")
			}
			value := identity.AdminMFAEnrollmentClaims(*enrollment)
			if err := identity.ValidateAdminMFAEnrollment(*enrollment, value, account, version, runtime, now, true); err != nil {
				return nil, err
			}
			claims = &value
			return nil, nil
		}
		if err := rejectAdminMFAEnrollmentKeyReuse(ctx, tx, *account, input.RequestKey); err != nil {
			return nil, err
		}
		failure, err := readAdminLoginFailure(ctx, tx, account.Username)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		if failure.LockedAt.After(now) {
			businessErr = apperr.TooManyRequests("验证失败次数过多，请稍后再试")
		} else {
			factor, businessErr = identity.ReauthenticateAdminMFA(account, hash, factor, input.Password, input.Code, runtime, now)
		}
		if businessErr == nil {
			if err := writeAdminMFAFactor(ctx, tx, factor); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"adminMfaFactors", account.ID}, Value: factor, CreateParent: true})
			retired, err := cancelAdminMFAEnrollments(ctx, tx, account.ID, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, retired...)
			purpose := "enable"
			if factor.Ciphertext != "" {
				purpose = "rotate"
			}
			value, tokenClaims, err := identity.NewAdminMFAEnrollment(*account, version, purpose, input.RequestKey, digest, runtime, now)
			if err != nil {
				return nil, err
			}
			if err := writeAdminMFAEnrollment(ctx, tx, value); err != nil {
				return nil, err
			}
			enrollment, claims = &value, &tokenClaims
			patches = append(patches, compatibilityPatch{Path: []string{"adminMfaEnrollments", value.ID}, Value: value, CreateParent: true})
			failurePatch, err := writeAdminLoginFailure(ctx, tx, account.Username, adminLoginFailure{})
			if err != nil {
				return nil, err
			}
			actor.DisplayName = account.DisplayName
			audit, err := adminAuthenticationAudit(ctx, tx, actor, "admin.mfa_begin", "管理员验证当前身份并开始绑定动态验证器", now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, failurePatch, audit)
		} else {
			var failureError *apperr.Error
			if !errors.As(businessErr, &failureError) || failureError.Status >= 500 {
				return nil, businessErr
			}
			if failureError.Status != 429 {
				failurePatch, err := writeAdminLoginFailure(ctx, tx, account.Username, nextAdminLoginFailure(failure, now))
				if err != nil {
					return nil, err
				}
				patches = append(patches, failurePatch)
			}
		}
		value, err := adminMFACommandResult(*account, "begin", input.RequestKey, digest, factor, enrollment, businessErr, now)
		if err != nil {
			return nil, err
		}
		receiptPatch, err := adminMFACommandPatch(ctx, tx, value)
		if err != nil {
			return nil, err
		}
		patches = append(patches, receiptPatch)
		return patches, nil
	})
	if err != nil {
		return nil, nil, err
	}
	if businessErr != nil {
		return nil, nil, businessErr
	}
	return enrollment, claims, nil
}

func (s *StateStore) ConfirmAdminMFA(ctx context.Context, claims identity.Claims, input identity.AdminMFAConfirmInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAStatus, error) {
	input, err := identity.NormalizeAdminMFAConfirm(input)
	if err != nil {
		return nil, err
	}
	if claims.Type != identity.AdminMFAEnrollmentToken || claims.SessionID == "" {
		return nil, apperr.Unauthorized("需要原管理员绑定凭据")
	}
	digest, err := adminMFACommandDigest(runtime, "confirm", claims.SessionID, input)
	if err != nil {
		return nil, apperr.ServiceUnavailable("管理员绑定服务暂时不可用")
	}
	var result *identity.AdminMFAStatus
	var businessErr error
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		account, _, version, factor, err := readAdminMFAAccount(ctx, tx, claims.Subject, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Unauthorized("管理员绑定身份已失效")
		} else if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		enrollment, err := readAdminMFAEnrollment(ctx, tx, claims.SessionID, true)
		if err != nil {
			return nil, err
		}
		if enrollment == nil {
			return nil, apperr.Unauthorized("原管理员绑定不存在")
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		if err := identity.ValidateAdminMFAEnrollment(*enrollment, claims, account, version, runtime, now, false); err != nil {
			return nil, err
		}
		if saved, err := readAdminMFACommandReceipt(ctx, tx, account.ID, input.RequestKey); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.Operation != "confirm" || saved.EnrollmentID != enrollment.ID || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他动态验证操作")
			}
			result, businessErr = &saved.Result, adminMFAReceiptError(*saved)
			return nil, nil
		}
		if err := identity.ValidateAdminMFAEnrollment(*enrollment, claims, account, version, runtime, now, true); err != nil {
			return nil, err
		}
		nextFactor, nextEnrollment, validation := identity.PrepareAdminMFAConfirmation(*enrollment, factor, input, runtime, now)
		if validation != nil {
			var failure *apperr.Error
			if !errors.As(validation, &failure) || failure.Status >= 500 {
				return nil, validation
			}
			businessErr = validation
		}
		factor, enrollment = nextFactor, &nextEnrollment
		patches := []compatibilityPatch{}
		if err := writeAdminMFAEnrollment(ctx, tx, *enrollment); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"adminMfaEnrollments", enrollment.ID}, Value: *enrollment, CreateParent: true})
		actor := identity.Actor{AdminID: account.ID, DisplayName: account.DisplayName, RequestID: firstValue(input.RequestID, input.RequestKey)}
		if businessErr == nil {
			if account.SessionVersion == math.MaxInt64 {
				return nil, apperr.ServiceUnavailable("管理员授权版本无法更新")
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.admin_mfa_transition','enable',true)`); err != nil {
				return nil, err
			}
			if err := writeAdminMFAFactor(ctx, tx, factor); err != nil {
				return nil, err
			}
			account.TwoFactor, account.TwoFactorMode, account.SessionVersion = true, "totp", account.SessionVersion+1
			accountValue, _, err := writeAdminAuthenticationProfile(ctx, tx, *account, now)
			if err != nil {
				return nil, err
			}
			account = &accountValue
			retired, err := cancelAdminMFAEnrollments(ctx, tx, account.ID, now)
			if err != nil {
				return nil, err
			}
			revocations, err := revokeAdminMFASessions(ctx, tx, account.ID, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, retired...)
			patches = append(patches, revocations...)
			patches = append(patches, compatibilityPatch{Path: []string{"adminMfaFactors", account.ID}, Value: factor, CreateParent: true}, compatibilityPatch{Path: []string{"admins", account.ID}, Value: *account, CreateParent: true})
			failurePatch, err := writeAdminLoginFailure(ctx, tx, account.Username, adminLoginFailure{})
			if err != nil {
				return nil, err
			}
			patches = append(patches, failurePatch)
		}
		action, summary := "admin.mfa_confirm", "管理员完成动态验证绑定，旧平台会话已撤销"
		if businessErr != nil {
			action, summary = "admin.mfa_confirm_failed", "管理员绑定验证码校验失败"
		}
		audit, err := adminAuthenticationAudit(ctx, tx, actor, action, summary, now)
		if err != nil {
			return nil, err
		}
		value, err := adminMFACommandResult(*account, "confirm", input.RequestKey, digest, factor, enrollment, businessErr, now)
		if err != nil {
			return nil, err
		}
		receiptPatch, err := adminMFACommandPatch(ctx, tx, value)
		if err != nil {
			return nil, err
		}
		patches = append(patches, audit, receiptPatch)
		result = &value.Result
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	if businessErr != nil {
		return nil, businessErr
	}
	return result, nil
}

func (s *StateStore) DisableAdminMFA(ctx context.Context, actor identity.Actor, input identity.AdminMFADisableInput, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAStatus, error) {
	input, err := identity.NormalizeAdminMFADisable(input)
	if err != nil {
		return nil, err
	}
	digest, err := adminMFACommandDigest(runtime, "disable", "", input)
	if err != nil {
		return nil, apperr.ServiceUnavailable("管理员动态验证服务暂时不可用")
	}
	var result *identity.AdminMFAStatus
	var businessErr error
	err = s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		account, hash, _, factor, err := authorizeAdminMFAActor(ctx, tx, actor, true)
		if err != nil {
			return nil, err
		}
		if saved, err := readAdminMFACommandReceipt(ctx, tx, account.ID, input.RequestKey); err != nil {
			return nil, err
		} else if saved != nil {
			if saved.Operation != "disable" || saved.Digest != digest {
				return nil, apperr.Conflict("原请求标识已用于其他动态验证操作")
			}
			result, businessErr = &saved.Result, adminMFAReceiptError(*saved)
			return nil, nil
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		failure, err := readAdminLoginFailure(ctx, tx, account.Username)
		if err != nil {
			return nil, err
		}
		switch {
		case runtime.RequireMFA || factor.Required:
			businessErr = apperr.Forbidden("当前平台策略要求管理员动态验证，不能关闭")
		case factor.Ciphertext == "":
			businessErr = apperr.Conflict("当前管理员尚未绑定动态验证器")
		case failure.LockedAt.After(now):
			businessErr = apperr.TooManyRequests("验证失败次数过多，请稍后再试")
		default:
			factor, businessErr = identity.ReauthenticateAdminMFA(account, hash, factor, input.Password, input.Code, runtime, now)
		}
		patches := []compatibilityPatch{}
		if businessErr == nil {
			if account.SessionVersion == math.MaxInt64 {
				return nil, apperr.ServiceUnavailable("管理员授权版本无法更新")
			}
			factor.Ciphertext, factor.LastCounter, factor.LegacyConfig, factor.EnrolledAt, factor.UpdatedAt = "", -1, false, nil, now
			if _, err := tx.Exec(ctx, `SELECT set_config('app.admin_mfa_transition','disable',true)`); err != nil {
				return nil, err
			}
			if err := writeAdminMFAFactor(ctx, tx, factor); err != nil {
				return nil, err
			}
			account.TwoFactor, account.TwoFactorMode, account.SessionVersion = false, "off", account.SessionVersion+1
			accountValue, _, err := writeAdminAuthenticationProfile(ctx, tx, *account, now)
			if err != nil {
				return nil, err
			}
			account = &accountValue
			retired, err := cancelAdminMFAEnrollments(ctx, tx, account.ID, now)
			if err != nil {
				return nil, err
			}
			revocations, err := revokeAdminMFASessions(ctx, tx, account.ID, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, retired...)
			patches = append(patches, revocations...)
			patches = append(patches, compatibilityPatch{Path: []string{"adminMfaFactors", account.ID}, Value: factor, CreateParent: true}, compatibilityPatch{Path: []string{"admins", account.ID}, Value: *account, CreateParent: true})
			failurePatch, err := writeAdminLoginFailure(ctx, tx, account.Username, adminLoginFailure{})
			if err != nil {
				return nil, err
			}
			actor.DisplayName = account.DisplayName
			audit, err := adminAuthenticationAudit(ctx, tx, actor, "admin.mfa_disable", input.Reason, now)
			if err != nil {
				return nil, err
			}
			patches = append(patches, failurePatch, audit)
		} else {
			var failureError *apperr.Error
			if !errors.As(businessErr, &failureError) || failureError.Status >= 500 {
				return nil, businessErr
			}
			if failureError.Status == 401 {
				failurePatch, err := writeAdminLoginFailure(ctx, tx, account.Username, nextAdminLoginFailure(failure, now))
				if err != nil {
					return nil, err
				}
				patches = append(patches, failurePatch)
			}
		}
		value, err := adminMFACommandResult(*account, "disable", input.RequestKey, digest, factor, nil, businessErr, now)
		if err != nil {
			return nil, err
		}
		receiptPatch, err := adminMFACommandPatch(ctx, tx, value)
		if err != nil {
			return nil, err
		}
		patches = append(patches, receiptPatch)
		result = &value.Result
		return patches, nil
	})
	if err != nil {
		return nil, err
	}
	if businessErr != nil {
		return nil, businessErr
	}
	return result, nil
}

func (s *StateStore) RequireAdminMFA(ctx context.Context) error {
	return s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, `SELECT id FROM admin_users ORDER BY id FOR UPDATE`)
		if err != nil {
			return nil, err
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		patches := []compatibilityPatch{}
		for _, id := range ids {
			account, _, _, factor, err := readAdminMFAAccount(ctx, tx, id, true)
			if err != nil {
				return nil, err
			}
			if factor.Required {
				continue
			}
			factor.Required, factor.UpdatedAt = true, now
			if err := writeAdminMFAFactor(ctx, tx, factor); err != nil {
				return nil, err
			}
			patches = append(patches, compatibilityPatch{Path: []string{"adminMfaFactors", id}, Value: factor, CreateParent: true})
			if factor.Ciphertext == "" {
				if account.SessionVersion == math.MaxInt64 {
					return nil, apperr.ServiceUnavailable("管理员授权版本无法更新")
				}
				account.TwoFactor, account.TwoFactorMode, account.SessionVersion = true, "enrollment", account.SessionVersion+1
				accountValue, _, err := writeAdminAuthenticationProfile(ctx, tx, *account, now)
				if err != nil {
					return nil, err
				}
				account = &accountValue
				retired, err := cancelAdminMFAEnrollments(ctx, tx, id, now)
				if err != nil {
					return nil, err
				}
				revocations, err := revokeAdminMFASessions(ctx, tx, id, now)
				if err != nil {
					return nil, err
				}
				patches = append(patches, retired...)
				patches = append(patches, revocations...)
				patches = append(patches, compatibilityPatch{Path: []string{"admins", id}, Value: *account, CreateParent: true})
			}
		}
		return patches, nil
	})
}
