package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ identity.AdminMFAEnrollmentStatusRepository = (*StateStore)(nil)

func (s *StateStore) LoadAdminMFAStatus(ctx context.Context, actor identity.Actor) (*identity.AdminMFAStatus, error) {
	var result *identity.AdminMFAStatus
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		account, _, _, factor, err := authorizeAdminMFAActor(ctx, tx, actor, false)
		if err != nil {
			return err
		}
		var enrollment *identity.AdminMFAEnrollment
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM admin_mfa_enrollments WHERE admin_id=$1 ORDER BY created_at DESC,id DESC LIMIT 1`, account.ID).Scan(&id); !errors.Is(err, pgx.ErrNoRows) {
			if err != nil {
				return err
			}
			enrollment, err = readAdminMFAEnrollment(ctx, tx, id, false)
			if err != nil {
				return err
			}
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return err
		}
		value := identity.AdminMFAStatusFor(factor, enrollment, now)
		result = &value
		return nil
	})
	return result, err
}

// 原绑定凭据只能读取本次状态。成功后允许核对终态，不能据此重新绑定或取得平台会话。
func (s *StateStore) LoadAdminMFAEnrollment(ctx context.Context, claims identity.Claims, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAEnrollment, string, error) {
	if claims.Type != identity.AdminMFAEnrollmentToken || claims.SessionID == "" {
		return nil, "", apperr.Unauthorized("需要原管理员绑定凭据")
	}
	var result *identity.AdminMFAEnrollment
	var username string
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		enrollment, account, _, _, err := readAdminMFAEnrollmentScope(ctx, tx, claims, runtime)
		if err != nil {
			return err
		}
		result, username = enrollment, account.Username
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return result, username, nil
}

func readAdminMFAEnrollmentScope(ctx context.Context, tx pgx.Tx, claims identity.Claims, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAEnrollment, *identity.Admin, identity.AdminMFAFactor, time.Time, error) {
	if claims.Type != identity.AdminMFAEnrollmentToken || claims.SessionID == "" {
		return nil, nil, identity.AdminMFAFactor{}, time.Time{}, apperr.Unauthorized("需要原管理员绑定凭据")
	}
	account, _, version, factor, err := readAdminMFAAccount(ctx, tx, claims.Subject, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, factor, time.Time{}, apperr.Unauthorized("管理员绑定账号已失效")
	} else if err != nil {
		return nil, nil, factor, time.Time{}, err
	}
	enrollment, err := readAdminMFAEnrollment(ctx, tx, claims.SessionID, false)
	if err != nil {
		return nil, nil, factor, time.Time{}, err
	}
	now, err := adminCommandTime(ctx, tx)
	if err != nil {
		return nil, nil, factor, time.Time{}, err
	}
	if enrollment == nil {
		return nil, nil, factor, now, apperr.Unauthorized("管理员绑定凭据已失效，请重新登录")
	}
	if err := identity.ValidateAdminMFAEnrollment(*enrollment, claims, account, version, runtime, now, enrollment.Status == "pending"); err != nil {
		return nil, nil, factor, now, err
	}
	return enrollment, account, factor, now, nil
}

func (s *StateStore) LoadAdminMFAEnrollmentStatus(ctx context.Context, claims identity.Claims, runtime identity.AdminAuthenticationRuntime) (*identity.AdminMFAStatus, error) {
	var result *identity.AdminMFAStatus
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		enrollment, _, factor, now, err := readAdminMFAEnrollmentScope(ctx, tx, claims, runtime)
		if err != nil {
			return err
		}
		value := identity.AdminMFAStatusFor(factor, enrollment, now)
		value.Enabled, value.EnrolledAt = enrollment.Status == "consumed", nil
		if value.Enabled {
			value.EnrolledAt = enrollment.CompletedAt
		}
		result = &value
		return nil
	})
	return result, err
}

func (s *StateStore) LoadCurrentAdmin(ctx context.Context, actor identity.Actor) (*identity.Admin, error) {
	var result *identity.Admin
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		value, _, _, _, err := authorizeAdminMFAActor(ctx, tx, actor, false)
		result = value
		return err
	})
	return result, err
}
