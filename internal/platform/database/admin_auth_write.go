package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/jackc/pgx/v5"
)

type adminLoginFailure struct {
	Count    int
	LockedAt time.Time
}

func adminCommandTime(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC().Truncate(time.Microsecond), err
}

func readAdminLoginFailure(ctx context.Context, tx pgx.Tx, username string) (adminLoginFailure, error) {
	key := identity.LoginAliasKey("admin:" + username)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_failure',$1,true)`, key); err != nil {
		return adminLoginFailure{}, err
	}
	var failure adminLoginFailure
	if err := tx.QueryRow(ctx, `SELECT failure_count,locked_until FROM identity_login_failures WHERE key_hash=$1 FOR UPDATE`, key).Scan(&failure.Count, &failure.LockedAt); !errors.Is(err, pgx.ErrNoRows) {
		failure.LockedAt = failure.LockedAt.UTC()
		return failure, err
	}
	return failure, nil
}

func writeAdminLoginFailure(ctx context.Context, tx pgx.Tx, username string, failure adminLoginFailure) (compatibilityPatch, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	_, err := tx.Exec(ctx, `INSERT INTO identity_login_failures(key_hash,failure_count,locked_until) VALUES($1,$2,$3) ON CONFLICT(key_hash) DO UPDATE SET failure_count=EXCLUDED.failure_count,locked_until=EXCLUDED.locked_until`, identity.LoginAliasKey("admin:"+username), failure.Count, failure.LockedAt)
	return compatibilityPatch{Path: []string{"loginFailures", "admin:" + username}, Value: failure, CreateParent: true}, err
}

func nextAdminLoginFailure(failure adminLoginFailure, now time.Time) adminLoginFailure {
	if failure.Count >= 5 && !failure.LockedAt.After(now) {
		failure = adminLoginFailure{}
	}
	failure.Count++
	if failure.Count >= 5 {
		failure.Count, failure.LockedAt = 5, now.Add(15*time.Minute)
	}
	return failure
}

func writeAdminAuthenticationProfile(ctx context.Context, tx pgx.Tx, value identity.Admin, now time.Time) (identity.Admin, int64, error) {
	value.UpdatedAt = timestamp.Next(value.UpdatedAt, now)
	times, err := json.Marshal(timestampsFromFields(map[string]any{"updated_at": value.UpdatedAt, "last_login_at": value.LastLoginAt}))
	if err != nil {
		return value, 0, err
	}
	var body []byte
	var version int64
	if err := tx.QueryRow(ctx, `UPDATE admin_users SET two_factor_enabled=$2,two_factor_mode=$3,session_version=$4,last_login_at=$5,last_login_ip=$6::inet,last_login_ip_text=$7,updated_at=$8,
 source_timestamps=jsonb_build_object('schemaVersion',1,'values',COALESCE(source_timestamps->'values','{}'::jsonb)||($9::jsonb->'values')) WHERE id=$1 RETURNING `+identityAdminJSON+`,auth_version`, value.ID, value.TwoFactor, value.TwoFactorMode, value.SessionVersion, value.LastLoginAt, identityInet(value.LastLoginIP), value.LastLoginIP, value.UpdatedAt, string(times)).Scan(&body, &version); err != nil {
		return value, 0, err
	}
	if err := decodeIdentityJSON(body, &value); err != nil {
		return value, 0, err
	}
	value.Permissions = identity.AdminPermissions(value.Role)
	return value, version, nil
}

func adminAuthenticationAudit(ctx context.Context, tx pgx.Tx, actor identity.Actor, action, summary string, now time.Time) (compatibilityPatch, error) {
	value := admin.AuditLog{ID: idgen.New("aud"), ActorID: actor.AdminID, ActorName: actor.DisplayName, ActorType: "admin", Action: action, ResourceType: "admin", ResourceID: actor.AdminID, Summary: summary, IP: actor.IP, RequestID: actor.RequestID, CreatedAt: now}
	times, err := json.Marshal(timestampsFromFields(map[string]any{"created_at": now}))
	if err != nil {
		return compatibilityPatch{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs(id,actor_id,actor_type,actor_name,action,resource_type,resource_id,summary,before_value,after_value,ip,ip_text,request_id,created_at,source_timestamps) VALUES($1,$2,'admin',$3,$4,'admin',$2,$5,'null'::jsonb,'null'::jsonb,$6::inet,$7,$8,$9,$10::jsonb)`, value.ID, value.ActorID, value.ActorName, value.Action, value.Summary, identityInet(value.IP), value.IP, value.RequestID, now, string(times))
	return compatibilityPatch{Path: []string{"audits"}, Value: []admin.AuditLog{value}, Prepend: true}, err
}

func cancelAdminMFAEnrollments(ctx context.Context, tx pgx.Tx, adminID string, now time.Time) ([]compatibilityPatch, error) {
	rows, err := tx.Query(ctx, `SELECT id FROM admin_mfa_enrollments WHERE admin_id=$1 AND status='pending' ORDER BY id FOR UPDATE`, adminID)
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
	patches := []compatibilityPatch{}
	for _, id := range ids {
		value, err := readAdminMFAEnrollment(ctx, tx, id, true)
		if err != nil {
			return nil, err
		}
		value.Status, value.Ciphertext, value.CompletedAt = "canceled", "", &now
		if !value.ExpiresAt.After(now) {
			value.Status = "expired"
		}
		if err := writeAdminMFAEnrollment(ctx, tx, *value); err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"adminMfaEnrollments", id}, Value: *value, CreateParent: true})
	}
	return patches, nil
}

func revokeAdminMFASessions(ctx context.Context, tx pgx.Tx, adminID string, now time.Time) ([]compatibilityPatch, error) {
	rows, err := tx.Query(ctx, `UPDATE sessions SET revoked_at=$2 WHERE principal_kind='admin' AND admin_id=$1 AND revoked_at IS NULL RETURNING id,principal_kind,admin_id,access_jti,refresh_jti,device,CASE WHEN ip_text<>'' THEN ip_text ELSE COALESCE(host(ip),'') END,user_agent,created_at,last_active_at,expires_at,revoked_at`, adminID, now)
	if err != nil {
		return nil, err
	}
	values := []identity.SessionRecord{}
	for rows.Next() {
		var value identity.SessionRecord
		if err := rows.Scan(&value.ID, &value.Kind, &value.AdminID, &value.AccessJTI, &value.RefreshJTI, &value.Device, &value.IP, &value.UserAgent, &value.CreatedAt, &value.LastActive, &value.ExpiresAt, &value.RevokedAt); err != nil {
			rows.Close()
			return nil, err
		}
		values = append(values, adminSessionTimesUTC(value))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	patches := []compatibilityPatch{}
	for _, value := range values {
		value, err := preserveAdminSessionSourceTimes(ctx, tx, value)
		if err != nil {
			return nil, err
		}
		patches = append(patches, compatibilityPatch{Path: []string{"sessionsById", value.ID}, Value: value, CreateParent: true})
	}
	return patches, nil
}

func adminSessionTimesUTC(value identity.SessionRecord) identity.SessionRecord {
	value.CreatedAt, value.LastActive, value.ExpiresAt = value.CreatedAt.UTC(), value.LastActive.UTC(), value.ExpiresAt.UTC()
	if value.RevokedAt != nil {
		at := value.RevokedAt.UTC()
		value.RevokedAt = &at
	}
	return value
}

// 兼容字段保留旧会话的原精度，只有与当前SQL微秒值一致时才采用对应原时间。
func preserveAdminSessionSourceTimes(ctx context.Context, tx pgx.Tx, value identity.SessionRecord) (identity.SessionRecord, error) {
	var body []byte
	if err := tx.QueryRow(ctx, `SELECT payload #> $2::text[] FROM application_state WHERE id=$1`, applicationStateID, []string{"sessionsById", value.ID}).Scan(&body); err != nil {
		return value, err
	}
	if len(body) == 0 || string(body) == "null" {
		return value, nil
	}
	var original identity.SessionRecord
	if err := json.Unmarshal(body, &original); err != nil {
		return value, err
	}
	if original.ID != value.ID || original.Kind != "" && original.PrincipalKind() != identity.PrincipalAdmin || original.AdminID != value.AdminID || original.UserID != "" || original.OrgAdminID != "" || original.OrganizationID != "" || original.AccessJTI != value.AccessJTI || original.RefreshJTI != value.RefreshJTI {
		return value, nil
	}
	if !original.CreatedAt.IsZero() && original.CreatedAt.Truncate(time.Microsecond).Equal(value.CreatedAt) {
		value.CreatedAt = original.CreatedAt.UTC()
	}
	if !original.LastActive.IsZero() && original.LastActive.Truncate(time.Microsecond).Equal(value.LastActive) {
		value.LastActive = original.LastActive.UTC()
	}
	if !original.ExpiresAt.IsZero() && original.ExpiresAt.Truncate(time.Microsecond).Equal(value.ExpiresAt) {
		value.ExpiresAt = original.ExpiresAt.UTC()
	}
	return value, nil
}

func writeAdminAuthSession(ctx context.Context, tx pgx.Tx, value identity.Admin, version int64, runtime identity.AdminAuthenticationRuntime, ip string, now time.Time) (*identity.Claims, *identity.Claims, compatibilityPatch, error) {
	if runtime.Tokens == nil {
		return nil, nil, compatibilityPatch{}, apperr.ServiceUnavailable("管理员登录服务暂时不可用")
	}
	id := idgen.New("device")
	pair, access, err := runtime.Tokens.IssueSessionPairAt(value.ID, "admin", value.Role, "", id, value.SessionVersion, now)
	if err != nil {
		return nil, nil, compatibilityPatch{}, err
	}
	refresh, err := runtime.Tokens.Parse(pair.RefreshToken)
	if err != nil {
		return nil, nil, compatibilityPatch{}, err
	}
	record := identity.SessionRecord{ID: id, Kind: identity.PrincipalAdmin, AdminID: value.ID, AccessJTI: access.JTI, RefreshJTI: refresh.JTI, Device: "平台管理端", IP: ip, CreatedAt: now, LastActive: now, ExpiresAt: time.Unix(refresh.ExpiresAt, 0).UTC()}
	if _, err := tx.Exec(ctx, `INSERT INTO sessions(id,principal_kind,admin_id,token_type,access_jti,refresh_jti,device,ip,ip_text,user_agent,created_at,last_active_at,expires_at,auth_version,organization_auth_version,member_auth_version) VALUES($1,'admin',$2,'admin',$3,$4,$5,$6::inet,$7,'',$8,$8,$9,$10,0,0)`, record.ID, record.AdminID, record.AccessJTI, record.RefreshJTI, record.Device, identityInet(record.IP), record.IP, now, record.ExpiresAt, version); err != nil {
		return nil, nil, compatibilityPatch{}, err
	}
	return &access, &refresh, compatibilityPatch{Path: []string{"sessionsById", record.ID}, Value: record, CreateParent: true}, nil
}
