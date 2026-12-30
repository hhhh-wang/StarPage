package database

import (
	"context"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func insertAdminAccount(ctx context.Context, tx pgx.Tx, account identity.Admin, hash string) error {
	times := timestampsFromFields(map[string]any{"created_at": account.CreatedAt, "updated_at": account.UpdatedAt, "last_login_at": account.LastLoginAt})
	tag, err := tx.Exec(ctx, `INSERT INTO admin_users
		(id,username,password_hash,display_name,role,status,two_factor_enabled,two_factor_mode,data_scope,created_at,updated_at,source_timestamps)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb) ON CONFLICT (username) DO NOTHING`,
		account.ID, account.Username, hash, account.DisplayName, account.Role, account.Status, account.TwoFactor,
		account.TwoFactorMode, account.AllowDataScope, account.CreatedAt, account.UpdatedAt, times)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("管理员账号已存在")
	}
	tag, err = tx.Exec(ctx, `INSERT INTO identity_login_aliases(kind,organization_id,alias_key,principal_id)
		VALUES ('admin','',$1,$2) ON CONFLICT DO NOTHING`, identity.LoginAliasKey(account.Username), account.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("管理员账号已存在")
	}
	return nil
}

func updateAdminAccount(ctx context.Context, tx pgx.Tx, account identity.Admin, hash string) error {
	times := timestampsFromFields(map[string]any{"updated_at": account.UpdatedAt})
	tag, err := tx.Exec(ctx, `UPDATE admin_users
		SET display_name=$2,role=$3,status=$4,two_factor_enabled=$5,two_factor_mode=$6,data_scope=$7,
		    password_hash=COALESCE(NULLIF($8::text,''),password_hash),session_version=$9,updated_at=$10,
		    source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($11::jsonb->'values'))
		WHERE id=$1`, account.ID, account.DisplayName, account.Role, account.Status, account.TwoFactor,
		account.TwoFactorMode, account.AllowDataScope, hash, account.SessionVersion, account.UpdatedAt, times)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("管理员账号已变化，请重新读取后核对")
	}
	return nil
}

func writeAdminAccountChange(ctx context.Context, tx pgx.Tx, actor identity.Actor, change *identity.AdminAccountChange, hash string) ([]compatibilityPatch, error) {
	result := change.Receipt
	account := result.Admin
	if result.Operation == "create" {
		if err := insertAdminAccount(ctx, tx, account, hash); err != nil {
			return nil, err
		}
	} else if err := updateAdminAccount(ctx, tx, account, hash); err != nil {
		return nil, err
	}
	if err := writeAdminMFAFactor(ctx, tx, change.Factor); err != nil {
		return nil, err
	}
	patches := []compatibilityPatch{
		{Path: []string{"admins", account.ID}, Value: account, CreateParent: true},
		{Path: []string{"adminMfaFactors", account.ID}, Value: change.Factor, CreateParent: true},
	}
	if hash != "" {
		patches = append(patches, compatibilityPatch{Path: []string{"adminCredentials", account.ID}, Value: struct{ Hash string }{hash}, CreateParent: true})
	}
	if result.PasswordReset {
		key := "admin:" + strings.ToLower(account.Username)
		if _, err := tx.Exec(ctx, `DELETE FROM identity_login_failures WHERE key_hash=$1`, identity.LoginAliasKey(key)); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"loginFailures", key}, Delete: true})
	}
	if result.SessionsInvalidated {
		canceled, err := cancelAdminMFAEnrollments(ctx, tx, account.ID, account.UpdatedAt)
		if err != nil {
			return nil, err
		}
		revoked, err := revokeAdminAccountSessions(ctx, tx, account.ID, account.UpdatedAt)
		if err != nil {
			return nil, err
		}
		patches = append(patches, canceled...)
		patches = append(patches, revoked...)
	}
	audit, err := moderationAudit(ctx, tx, actor, "admin.account."+result.Operation, "admin", account.ID,
		change.Summary, change.Before, change.After, result.CreatedAt)
	if err != nil {
		return nil, err
	}
	return append(patches, audit), nil
}

func revokeAdminAccountSessions(ctx context.Context, tx pgx.Tx, adminID string, now time.Time) ([]compatibilityPatch, error) {
	// 兼容旧令牌查询的撤销表与会话行同步失效，已轮换的历史会话保持原撤销时间。
	rows, err := tx.Query(ctx, `WITH active AS (
		SELECT access_jti,refresh_jti,expires_at FROM sessions
		WHERE principal_kind='admin' AND admin_id=$1 AND revoked_at IS NULL FOR UPDATE
	)
	INSERT INTO identity_revoked_tokens(jti,expires_at)
	SELECT unnest(ARRAY[access_jti,refresh_jti]),expires_at FROM active
	ON CONFLICT (jti) DO UPDATE SET expires_at=GREATEST(identity_revoked_tokens.expires_at,EXCLUDED.expires_at)
	RETURNING jti,expires_at`, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var patches []compatibilityPatch
	for rows.Next() {
		var jti string
		var expires time.Time
		if err := rows.Scan(&jti, &expires); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"revokedTokens", jti}, Value: expires.UTC(), CreateParent: true})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sessions, err := revokeAdminMFASessions(ctx, tx, adminID, now)
	if err != nil {
		return nil, err
	}
	return append(patches, sessions...), nil
}
