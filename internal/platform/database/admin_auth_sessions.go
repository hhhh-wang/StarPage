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

func readAdminAuthenticationSession(ctx context.Context, tx pgx.Tx, adminID, jti string) (*identity.SessionRecord, int64, error) {
	var value identity.SessionRecord
	var version int64
	if err := tx.QueryRow(ctx, `SELECT id,principal_kind,admin_id,access_jti,refresh_jti,device,CASE WHEN ip_text<>'' THEN ip_text ELSE COALESCE(host(ip),'') END,user_agent,created_at,last_active_at,expires_at,revoked_at,auth_version
 FROM sessions WHERE principal_kind='admin' AND admin_id=$1 AND (access_jti=$2 OR refresh_jti=$2) FOR UPDATE`, adminID, jti).Scan(&value.ID, &value.Kind, &value.AdminID, &value.AccessJTI, &value.RefreshJTI, &value.Device, &value.IP, &value.UserAgent, &value.CreatedAt, &value.LastActive, &value.ExpiresAt, &value.RevokedAt, &version); errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, apperr.Unauthorized("管理员会话未登记或已失效")
	} else if err != nil {
		return nil, 0, err
	}
	value = adminSessionTimesUTC(value)
	value, err := preserveAdminSessionSourceTimes(ctx, tx, value)
	if err != nil {
		return nil, 0, err
	}
	return &value, version, nil
}

func revokeAdminAuthenticationSession(ctx context.Context, tx pgx.Tx, value identity.SessionRecord, now time.Time) (compatibilityPatch, error) {
	value.RevokedAt = &now
	command, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=$3 WHERE id=$1 AND principal_kind='admin' AND admin_id=$2 AND revoked_at IS NULL`, value.ID, value.AdminID, now)
	if err != nil {
		return compatibilityPatch{}, err
	}
	if command.RowsAffected() != 1 {
		return compatibilityPatch{}, apperr.Unauthorized("管理员会话已失效")
	}
	return compatibilityPatch{Path: []string{"sessionsById", value.ID}, Value: value, CreateParent: true}, nil
}

func (s *StateStore) RefreshAdminAuthentication(ctx context.Context, claims identity.Claims, runtime identity.AdminAuthenticationRuntime) (*identity.AdminAuthenticationResult, error) {
	if claims.Type != "admin-refresh" || claims.Subject == "" || claims.JTI == "" || claims.OrganizationID != "" {
		return nil, apperr.Unauthorized("管理员刷新凭据无效")
	}
	var result *identity.AdminAuthenticationResult
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		account, _, version, _, err := readAdminMFAAccount(ctx, tx, claims.Subject, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Unauthorized("管理员登录账号已失效")
		} else if err != nil {
			return nil, err
		}
		if account.Status != identity.StatusActive || claims.SessionVersion != account.SessionVersion {
			return nil, apperr.Unauthorized("管理员会话已失效，请重新登录")
		}
		if err := requireAdminMFAComplete(ctx, tx, *account); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.identity_jti',$1,true)`, claims.JTI); err != nil {
			return nil, err
		}
		record, recordedVersion, err := readAdminAuthenticationSession(ctx, tx, claims.Subject, claims.JTI)
		if err != nil {
			return nil, err
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		var revoked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity_revoked_tokens WHERE jti=$1 AND expires_at>clock_timestamp())`, claims.JTI).Scan(&revoked); err != nil {
			return nil, err
		}
		if !record.Matches(claims, now) || recordedVersion != version || claims.ExpiresAt <= now.Unix() || revoked {
			return nil, apperr.Unauthorized("管理员刷新凭据已失效，请重新登录")
		}
		revocationPatch, err := revokeAdminAuthenticationSession(ctx, tx, *record, now)
		if err != nil {
			return nil, err
		}
		access, refresh, sessionPatch, err := writeAdminAuthSession(ctx, tx, *account, version, runtime, record.IP, now)
		if err != nil {
			return nil, err
		}
		audit, err := adminAuthenticationAudit(ctx, tx, identity.Actor{AdminID: account.ID, DisplayName: account.DisplayName, IP: record.IP}, "admin.session_refresh", "管理员平台会话轮换，原访问与刷新凭据均已撤销", now)
		if err != nil {
			return nil, err
		}
		result = &identity.AdminAuthenticationResult{Username: strings.ToLower(account.Username), RequestKey: "refresh:" + claims.JTI, Admin: account, Access: access, Refresh: refresh, Status: 200, Message: "ok", CreatedAt: now}
		return []compatibilityPatch{revocationPatch, sessionPatch, audit}, nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *StateStore) LogoutAdminAuthentication(ctx context.Context, actor identity.Actor) (bool, error) {
	if actor.AdminID == "" || actor.TokenID == "" || actor.UserID != "" || actor.OrganizationID != "" {
		return false, apperr.Unauthorized("管理员退出凭据无效")
	}
	revoked := false
	err := s.runDomainCommand(ctx, func(tx pgx.Tx) ([]compatibilityPatch, error) {
		account, _, version, _, err := readAdminMFAAccount(ctx, tx, actor.AdminID, true)
		if err != nil {
			return nil, err
		}
		if account.Status != identity.StatusActive {
			return nil, apperr.Unauthorized("管理员账号已失效")
		}
		if err := requireAdminMFAComplete(ctx, tx, *account); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
			return nil, err
		}
		record, recordedVersion, err := readAdminAuthenticationSession(ctx, tx, actor.AdminID, actor.TokenID)
		if err != nil {
			return nil, err
		}
		if actor.TokenID != record.AccessJTI {
			return nil, apperr.Unauthorized("需要当前管理员访问凭据")
		}
		if record.RevokedAt != nil {
			return nil, nil
		}
		now, err := adminCommandTime(ctx, tx)
		if err != nil {
			return nil, err
		}
		if recordedVersion != version || !record.ExpiresAt.After(now) {
			return nil, apperr.Unauthorized("管理员会话已失效")
		}
		patch, err := revokeAdminAuthenticationSession(ctx, tx, *record, now)
		if err != nil {
			return nil, err
		}
		actor.DisplayName = account.DisplayName
		audit, err := adminAuthenticationAudit(ctx, tx, actor, "admin.logout", "管理员退出当前平台会话", now)
		if err != nil {
			return nil, err
		}
		revoked = true
		return []compatibilityPatch{patch, audit}, nil
	})
	return revoked, err
}
