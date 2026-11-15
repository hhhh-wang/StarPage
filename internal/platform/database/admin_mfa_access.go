package database

import (
	"context"
	"errors"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func requireAdminMFAComplete(ctx context.Context, tx pgx.Tx, admin identity.Admin) error {
	if admin.TwoFactorMode == "" {
		if admin.TwoFactor {
			return apperr.Unauthorized("管理员需先绑定动态验证器，请重新登录")
		}
		return nil
	}
	factor, err := readAdminMFAFactor(ctx, tx, admin.ID, false)
	if err != nil {
		return err
	}
	if factor == nil || admin.TwoFactorMode != identity.AdminMFAMode(*factor) || admin.TwoFactor != (factor.Required || factor.Ciphertext != "") || factor.Required && factor.Ciphertext == "" {
		return apperr.Unauthorized("管理员动态验证尚未完成，请重新登录")
	}
	return nil
}

func readAdminMFAAccount(ctx context.Context, tx pgx.Tx, id string, lock bool) (*identity.Admin, string, int64, identity.AdminMFAFactor, error) {
	if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, id, ""); err != nil {
		return nil, "", 0, identity.AdminMFAFactor{}, err
	}
	if lock {
		var saved string
		if err := tx.QueryRow(ctx, `SELECT id FROM admin_users WHERE id=$1 FOR UPDATE`, id).Scan(&saved); err != nil {
			return nil, "", 0, identity.AdminMFAFactor{}, err
		}
	}
	admin, hash, version, err := readIdentityAdmin(ctx, tx, id)
	if err != nil {
		return nil, "", 0, identity.AdminMFAFactor{}, err
	}
	factor, err := readAdminMFAFactor(ctx, tx, id, lock)
	if err != nil {
		return nil, "", 0, identity.AdminMFAFactor{}, err
	}
	if factor == nil {
		return nil, "", 0, identity.AdminMFAFactor{}, errors.New("administrator MFA projection is not initialized")
	}
	return admin, hash, version, *factor, nil
}

func authorizeAdminMFAActor(ctx context.Context, tx pgx.Tx, actor identity.Actor, lock bool) (*identity.Admin, string, int64, identity.AdminMFAFactor, error) {
	if actor.AdminID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return nil, "", 0, identity.AdminMFAFactor{}, apperr.Forbidden("平台管理员身份无效")
	}
	admin, hash, version, factor, err := readAdminMFAAccount(ctx, tx, actor.AdminID, lock)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", 0, factor, apperr.Unauthorized("管理员账号不存在或已失效")
	} else if err != nil {
		return nil, "", 0, factor, err
	}
	if admin.Status != identity.StatusActive {
		return nil, "", 0, factor, apperr.Forbidden("管理员账号不可用")
	}
	if lock && actor.TokenID != "" {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM sessions WHERE principal_kind='admin' AND admin_id=$1 AND access_jti=$2 FOR SHARE`, actor.AdminID, actor.TokenID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, "", 0, factor, apperr.Unauthorized("管理员会话未登记或已失效")
		} else if err != nil {
			return nil, "", 0, factor, err
		}
	}
	if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
		return nil, "", 0, factor, err
	}
	if lock {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, "", 0, factor, err
		}
	}
	return admin, hash, version, factor, nil
}
