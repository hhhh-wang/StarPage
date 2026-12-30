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

var _ identity.AdminAccountCommands = (*StateStore)(nil)

func authorizeAdminAccountActor(ctx context.Context, tx pgx.Tx, actor identity.Actor, lock, requireMFA bool) (identity.Actor, error) {
	if actor.TokenID == "" {
		return actor, apperr.Unauthorized("请使用当前管理员登录会话")
	}
	account, _, _, factor, err := authorizeAdminMFAActor(ctx, tx, actor, lock)
	if err != nil {
		return actor, err
	}
	if !identity.HasAdminPermission(account.Role, "admins.write") {
		return actor, apperr.Forbidden("当前管理员无账号管理权限")
	}
	if requireMFA && factor.Ciphertext == "" {
		return actor, apperr.Unauthorized("请先完成管理员动态验证绑定")
	}
	actor.Role, actor.DisplayName = account.Role, account.DisplayName
	return actor, nil
}

func readAdminAccountReceipt(ctx context.Context, tx pgx.Tx, actorID, key string) (*identity.StoredAdminAccountCommand, error) {
	var stored identity.StoredAdminAccountCommand
	err := tx.QueryRow(ctx, `SELECT actor_id,request_key,admin_id,operation,input_hash,result,created_at
		FROM admin_account_command_receipts WHERE actor_id=$1 AND request_key=$2`, actorID, key).
		Scan(&stored.ActorID, &stored.RequestKey, &stored.AdminID, &stored.Operation, &stored.Digest, &stored.Result, &stored.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	stored.CreatedAt = stored.CreatedAt.UTC()
	return &stored, nil
}

func (s *StateStore) LoadAdminAccountCommand(ctx context.Context, actor identity.Actor, key string, runtime identity.AdminAuthenticationRuntime) (*identity.AdminAccountReceipt, error) {
	var result *identity.AdminAccountReceipt
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if _, err := authorizeAdminAccountActor(ctx, tx, actor, false, runtime.RequireMFA); err != nil {
			return err
		}
		stored, err := readAdminAccountReceipt(ctx, tx, actor.AdminID, key)
		if err != nil || stored == nil {
			return err
		}
		result, err = runtime.Cipher.OpenAdminAccountReceipt(actor.AdminID, key, *stored)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) RunAdminAccountCommand(ctx context.Context, actor identity.Actor, command identity.AdminAccountCommand, runtime identity.AdminAuthenticationRuntime) (*identity.AdminAccountReceipt, error) {
	var result *identity.AdminAccountReceipt
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		current, err := authorizeAdminAccountActor(ctx, tx, actor, true, runtime.RequireMFA)
		if err != nil {
			return nil, err
		}
		stored, err := readAdminAccountReceipt(ctx, tx, current.AdminID, command.RequestKey)
		if err != nil {
			return nil, err
		}
		if stored != nil {
			if stored.Digest != command.Digest {
				return nil, apperr.Conflict("原请求标识已用于其他管理员账号操作")
			}
			result, err = runtime.Cipher.OpenAdminAccountReceipt(current.AdminID, command.RequestKey, *stored)
			return nil, err
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		change, err := prepareAdminAccountChange(ctx, tx, current, command, runtime.RequireMFA, now)
		if err != nil {
			return nil, err
		}
		patches, err := writeAdminAccountChange(ctx, tx, current, change, command.PasswordHash)
		if err != nil {
			return nil, err
		}
		// 读取目标因子会切换身份作用域。回执只能由本次已验证的操作者写入。
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, current.AdminID, ""); err != nil {
			return nil, err
		}
		receipt, err := runtime.Cipher.SealAdminAccountReceipt(current.AdminID, command.Digest, change.Receipt)
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO admin_account_command_receipts
			(actor_id,request_key,admin_id,operation,input_hash,result,created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`, receipt.ActorID, receipt.RequestKey, receipt.AdminID, receipt.Operation, receipt.Digest, receipt.Result, receipt.CreatedAt); err != nil {
			return nil, err
		}
		result = &change.Receipt
		return append(patches, compatibilityPatch{
			Path:  []string{"adminAccountCommands", current.AdminID + ":" + command.RequestKey},
			Value: receipt, CreateParent: true,
		}), nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func prepareAdminAccountChange(ctx context.Context, tx pgx.Tx, actor identity.Actor, command identity.AdminAccountCommand, requireMFA bool, now time.Time) (*identity.AdminAccountChange, error) {
	if command.AdminID == "" {
		return command.Create(actor, requireMFA, now)
	}
	account, _, version, factor, err := readAdminMFAAccount(ctx, tx, command.AdminID, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("管理员账号不存在")
	}
	if err != nil {
		return nil, err
	}
	var activeSupers int
	if account.Role == "super_admin" && account.Status == identity.StatusActive {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM (
			SELECT id FROM admin_users WHERE role='super_admin' AND status='active' ORDER BY id FOR UPDATE
		) AS active`).Scan(&activeSupers); err != nil {
			return nil, err
		}
	}
	change, err := command.Update(actor, *account, factor, activeSupers, requireMFA, now)
	if err != nil {
		return nil, err
	}
	if change.Receipt.SessionsInvalidated && version == math.MaxInt64 {
		return nil, apperr.Conflict("账号授权版本已达到上限")
	}
	return change, nil
}
