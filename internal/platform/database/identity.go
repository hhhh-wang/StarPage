package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ identity.Repository = (*StateStore)(nil)

const identityUserJSON = `jsonb_build_object('id',id,'phone',phone,'email',COALESCE(email,''),'nickname',nickname,'avatarUrl',avatar_url,'bio',bio,'role',role,'status',status,
 'kidMode',kid_mode,'minor',minor,'inviteCode',COALESCE(invite_code,''),'invitedBy',COALESCE(invited_by,''),'channelId',channel_id,
 'agreementVersion',agreement_version,'agreementAcceptedAt',agreement_accepted_at,'lastDailyCheckinAt',last_daily_checkin_at,'consecutiveCheckinDays',consecutive_checkin_days,
 'preferredContentLanguage',preferred_content_language,'exportWatermark',export_watermark,'rateLimitedUntil',rate_limited_until,'rateLimitReason',rate_limit_reason,
 'organizationId',COALESCE(organization_id,''),'createdAt',created_at,'updatedAt',updated_at,'lastLoginAt',last_login_at,'source_timestamps',source_timestamps)`
const identityAdminJSON = `jsonb_build_object('id',id,'username',username,'displayName',display_name,'role',role,'status',status,'twoFactor',two_factor_enabled,
 'twoFactorMode',COALESCE(to_jsonb(admin_users)->>'two_factor_mode',''),
 'dataScope',data_scope,'sessionVersion',session_version,'lastLoginAt',last_login_at,'lastLoginIp',CASE WHEN last_login_ip_text<>'' THEN last_login_ip_text ELSE COALESCE(host(last_login_ip),'') END,
 'createdAt',created_at,'updatedAt',updated_at,'source_timestamps',source_timestamps)`
const identityOrganizationJSON = `jsonb_build_object('id',id,'name',name,'code',code,'contact',contact,'phone',phone,'brandColor',brand_color,'status',status,
 'quotaPoints',quota_points,'usedPoints',used_points,'storageQuotaMb',storage_quota_mb,'planId',COALESCE(plan_id,''),'planName',plan_name,'planExpiresAt',plan_expires_at,
 'minorPolicy',minor_policy,'createdAt',created_at,'updatedAt',updated_at,'source_timestamps',source_timestamps)`
const identityOrgAdminJSON = `jsonb_build_object('id',id,'organizationId',organization_id,'username',username,'displayName',display_name,'role',role,'status',status,
 'lastLoginAt',last_login_at,'createdAt',created_at)`
const identityMemberJSON = `jsonb_build_object('id',m.id,'organizationId',m.organization_id,'userId',m.user_id,'role',m.role,'status',m.status,'title',m.title,
 'guardianName',m.guardian_name,'guardianPhone',m.guardian_phone,'guardianRelation',m.guardian_relation,'createdAt',m.created_at,'source_timestamps',COALESCE(to_jsonb(m)->'source_timestamps','{}'::jsonb),
 'classIds',COALESCE((SELECT jsonb_agg(mc.class_id ORDER BY mc.class_id) FROM org_member_classes mc WHERE mc.member_id=m.id AND mc.organization_id=m.organization_id),'[]'::jsonb))`

func setIdentityContext(ctx context.Context, tx pgx.Tx, kind, subject, organizationID string) error {
	userID := ""
	if kind == identity.PrincipalUser || kind == identity.PrincipalOrgUser {
		userID = subject
	}
	if err := setOwnerContext(ctx, tx, userID, organizationID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT set_config('app.identity_kind',$1,true),set_config('app.identity_subject',$2,true)`, kind, subject)
	return err
}

func (s *StateStore) readIdentity(ctx context.Context, fn func(pgx.Tx) error) error {
	if s == nil || s.pool == nil {
		return errors.New("identity repository unavailable")
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `SET LOCAL TIME ZONE 'UTC'`); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func lookupIdentityAlias(ctx context.Context, tx pgx.Tx, kind, organizationID, account string) (string, error) {
	if err := setIdentityContext(ctx, tx, kind, "", organizationID); err != nil {
		return "", err
	}
	key := identity.LoginAliasKey(account)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_alias',$1,true)`, key); err != nil {
		return "", err
	}
	var subject string
	err := tx.QueryRow(ctx, `SELECT principal_id FROM identity_login_aliases WHERE kind=$1 AND organization_id=$2 AND alias_key=$3`, kind, organizationID, key).Scan(&subject)
	return subject, err
}

func readIdentityUser(ctx context.Context, tx pgx.Tx, id string) (*identity.User, string, int64, error) {
	var user identity.User
	var body []byte
	var hash string
	var version int64
	err := tx.QueryRow(ctx, `SELECT `+identityUserJSON+`,password_hash,auth_version,password_change_required,failed_login_attempts,locked_until,deleted_at FROM users WHERE id=$1`, id).
		Scan(&body, &hash, &version, &user.PasswordChangeRequired, &user.FailedLoginAttempts, &user.LockedUntil, &user.DeletedAt)
	if err != nil {
		return nil, "", 0, err
	}
	if err := decodeIdentityJSON(body, &user); err != nil {
		return nil, "", 0, err
	}
	return &user, hash, version, nil
}

func readIdentityAdmin(ctx context.Context, tx pgx.Tx, id string) (*identity.Admin, string, int64, error) {
	var admin identity.Admin
	var body []byte
	var hash string
	var version int64
	if err := tx.QueryRow(ctx, `SELECT `+identityAdminJSON+`,password_hash,auth_version FROM admin_users WHERE id=$1`, id).Scan(&body, &hash, &version); err != nil {
		return nil, "", 0, err
	}
	if err := decodeIdentityJSON(body, &admin); err != nil {
		return nil, "", 0, err
	}
	admin.Permissions = identity.AdminPermissions(admin.Role)
	return &admin, hash, version, nil
}

func readIdentityOrganization(ctx context.Context, tx pgx.Tx, id string) (*identity.Organization, int64, error) {
	var organization identity.Organization
	var body []byte
	var version int64
	if err := tx.QueryRow(ctx, `SELECT `+identityOrganizationJSON+`,auth_version FROM organizations WHERE id=$1`, id).Scan(&body, &version); err != nil {
		return nil, 0, err
	}
	if err := decodeIdentityJSON(body, &organization); err != nil {
		return nil, 0, err
	}
	return &organization, version, nil
}

func readIdentityOrgAdmin(ctx context.Context, tx pgx.Tx, id, organizationID string) (*identity.OrgAdmin, string, int64, error) {
	var admin identity.OrgAdmin
	var body []byte
	var hash string
	var version int64
	if err := tx.QueryRow(ctx, `SELECT `+identityOrgAdminJSON+`,password_hash,auth_version FROM org_admins WHERE id=$1 AND organization_id=$2`, id, organizationID).Scan(&body, &hash, &version); err != nil {
		return nil, "", 0, err
	}
	if err := json.Unmarshal(body, &admin); err != nil {
		return nil, "", 0, err
	}
	return &admin, hash, version, nil
}

func readIdentityMember(ctx context.Context, tx pgx.Tx, userID, organizationID string) (*identity.OrgMember, int64, error) {
	var member identity.OrgMember
	var body []byte
	var version int64
	if err := tx.QueryRow(ctx, `SELECT `+identityMemberJSON+`,m.auth_version FROM org_members m WHERE m.user_id=$1 AND m.organization_id=$2`, userID, organizationID).Scan(&body, &version); err != nil {
		return nil, 0, err
	}
	if err := decodeIdentityJSON(body, &member); err != nil {
		return nil, 0, err
	}
	return &member, version, nil
}

func (s *StateStore) FindLogin(ctx context.Context, kind, account, organizationCode string) (*identity.LoginPrincipal, error) {
	var result *identity.LoginPrincipal
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		organizationID := ""
		var organization *identity.Organization
		if kind == "org" {
			var err error
			organizationID, err = lookupIdentityAlias(ctx, tx, "organization", "", organizationCode)
			if err != nil {
				return err
			}
			if err := setIdentityContext(ctx, tx, identity.PrincipalOrgAdmin, "", organizationID); err != nil {
				return err
			}
			organization, _, err = readIdentityOrganization(ctx, tx, organizationID)
			if err != nil {
				return err
			}
			kind = identity.PrincipalOrgAdmin
		}
		subject, err := lookupIdentityAlias(ctx, tx, kind, organizationID, account)
		if errors.Is(err, pgx.ErrNoRows) && kind == identity.PrincipalOrgAdmin {
			kind = identity.PrincipalOrgUser
			subject, err = lookupIdentityAlias(ctx, tx, kind, organizationID, account)
		}
		if err != nil {
			return err
		}
		if err := setIdentityContext(ctx, tx, kind, subject, organizationID); err != nil {
			return err
		}
		principal := &identity.LoginPrincipal{Kind: kind, Organization: organization}
		switch kind {
		case identity.PrincipalUser:
			principal.User, principal.PasswordHash, _, err = readIdentityUser(ctx, tx, subject)
		case identity.PrincipalAdmin:
			principal.Admin, principal.PasswordHash, _, err = readIdentityAdmin(ctx, tx, subject)
		case identity.PrincipalOrgAdmin:
			principal.OrgAdmin, principal.PasswordHash, _, err = readIdentityOrgAdmin(ctx, tx, subject, organizationID)
		case identity.PrincipalOrgUser:
			principal.User, principal.PasswordHash, _, err = readIdentityUser(ctx, tx, subject)
			if err == nil {
				principal.Member, _, err = readIdentityMember(ctx, tx, subject, organizationID)
			}
		default:
			return apperr.BadRequest("登录类型无效")
		}
		if err != nil {
			return err
		}
		result = principal
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return result, err
}

func (s *StateStore) Authorize(ctx context.Context, claims identity.Claims) (identity.Actor, error) {
	var actor identity.Actor
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		kind := identity.PrincipalUser
		switch claims.Type {
		case "access", "refresh":
		case "admin", "admin-refresh":
			kind = identity.PrincipalAdmin
		case "org", "org-refresh":
			if claims.OrganizationID == "" {
				return apperr.Unauthorized("机构登录已失效")
			}
			kind = identity.PrincipalOrgAdmin
		default:
			return apperr.Unauthorized("令牌类型无效")
		}
		if err := setIdentityContext(ctx, tx, kind, claims.Subject, claims.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_jti',$1,true)`, claims.JTI); err != nil {
			return err
		}
		var revoked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM identity_revoked_tokens WHERE jti=$1 AND expires_at>now())`, claims.JTI).Scan(&revoked); err != nil {
			return err
		}
		if revoked {
			return apperr.Unauthorized("登录会话已失效，请重新登录")
		}
		var principalVersion, organizationVersion, memberVersion int64
		switch kind {
		case identity.PrincipalUser:
			user, _, version, err := readIdentityUser(ctx, tx, claims.Subject)
			if err != nil {
				return err
			}
			if user.Status != identity.StatusActive || user.DeletedAt != nil {
				return apperr.Forbidden("账号不可用")
			}
			if user.OrganizationID != claims.OrganizationID {
				return apperr.Unauthorized("账号机构已改变，请重新登录")
			}
			principalVersion = version
			actor = identity.Actor{UserID: user.ID, Role: user.Role, DisplayName: user.Nickname, TokenID: claims.JTI}
		case identity.PrincipalAdmin:
			admin, _, version, err := readIdentityAdmin(ctx, tx, claims.Subject)
			if err != nil {
				return err
			}
			if admin.Status != identity.StatusActive {
				return apperr.Forbidden("管理员账号不可用")
			}
			if err := requireAdminMFAComplete(ctx, tx, *admin); err != nil {
				return err
			}
			if admin.SessionVersion != claims.SessionVersion {
				return apperr.Unauthorized("管理员会话已失效，请重新登录")
			}
			principalVersion = version
			actor = identity.Actor{AdminID: admin.ID, Role: admin.Role, DisplayName: admin.DisplayName, TokenID: claims.JTI}
		case identity.PrincipalOrgAdmin:
			organization, version, err := readIdentityOrganization(ctx, tx, claims.OrganizationID)
			if err != nil {
				return err
			}
			if organization.Status != identity.StatusActive {
				return apperr.Unauthorized("机构不可用")
			}
			organizationVersion = version
			admin, _, version, err := readIdentityOrgAdmin(ctx, tx, claims.Subject, claims.OrganizationID)
			if err == nil {
				if admin.Status != identity.StatusActive || !identity.OrgRoleCanManage(admin.Role) {
					return apperr.Unauthorized("机构账号不可用")
				}
				principalVersion = version
				actor = identity.Actor{AdminID: admin.ID, OrganizationID: admin.OrganizationID, Role: admin.Role, DisplayName: admin.DisplayName, TokenID: claims.JTI}
			} else if errors.Is(err, pgx.ErrNoRows) {
				kind = identity.PrincipalOrgUser
				if err := setIdentityContext(ctx, tx, kind, claims.Subject, claims.OrganizationID); err != nil {
					return err
				}
				user, _, version, err := readIdentityUser(ctx, tx, claims.Subject)
				if err != nil {
					return err
				}
				member, mVersion, err := readIdentityMember(ctx, tx, claims.Subject, claims.OrganizationID)
				if err != nil {
					return err
				}
				if user.Status != identity.StatusActive || user.DeletedAt != nil || user.OrganizationID != claims.OrganizationID || user.Role != identity.RoleTeacher || member.Status != identity.StatusActive || member.Role != identity.RoleTeacher {
					return apperr.Unauthorized("机构成员账号不可用")
				}
				principalVersion, memberVersion = version, mVersion
				actor = identity.Actor{UserID: user.ID, OrganizationID: claims.OrganizationID, Role: member.Role, DisplayName: user.Nickname, TokenID: claims.JTI}
			} else {
				return err
			}
		}
		var record identity.SessionRecord
		var recordedVersion, recordedOrganization, recordedMember int64
		query := `SELECT id,principal_kind,COALESCE(user_id,''),COALESCE(admin_id,''),COALESCE(org_admin_id,''),COALESCE(organization_id,''),access_jti,refresh_jti,expires_at,revoked_at,auth_version,organization_auth_version,member_auth_version
 FROM sessions WHERE principal_kind=$1 AND COALESCE(user_id,admin_id,org_admin_id)=$2 AND `
		args := []any{kind, claims.Subject}
		if claims.SessionID != "" {
			query += `id=$3`
			args = append(args, claims.SessionID)
		} else {
			query += `(access_jti=$3 OR refresh_jti=$3)`
			args = append(args, claims.JTI)
		}
		if err := tx.QueryRow(ctx, query, args...).Scan(&record.ID, &record.Kind, &record.UserID, &record.AdminID, &record.OrgAdminID, &record.OrganizationID, &record.AccessJTI, &record.RefreshJTI, &record.ExpiresAt, &record.RevokedAt, &recordedVersion, &recordedOrganization, &recordedMember); err != nil {
			return err
		}
		if !record.Matches(claims, time.Now().UTC()) || recordedVersion != principalVersion || kind != identity.PrincipalUser && kind != identity.PrincipalAdmin && (recordedOrganization != organizationVersion || recordedMember != memberVersion) {
			return apperr.Unauthorized("登录会话已失效，请重新登录")
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.Unauthorized("登录会话未登记或已失效，请重新登录")
	}
	return actor, err
}

func (s *StateStore) LoadUser(ctx context.Context, id string) (*identity.User, error) {
	var user *identity.User
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, id, ""); err != nil {
			return err
		}
		var err error
		user, _, _, err = readIdentityUser(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("用户不存在")
	}
	return user, err
}

func (s *StateStore) LoadAdmin(ctx context.Context, id string) (*identity.Admin, error) {
	var admin *identity.Admin
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, id, ""); err != nil {
			return err
		}
		var err error
		admin, _, _, err = readIdentityAdmin(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("管理员不存在")
	}
	return admin, err
}

func (s *StateStore) LoadOrganization(ctx context.Context, id string) (*identity.Organization, error) {
	var organization *identity.Organization
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalOrgAdmin, "", id); err != nil {
			return err
		}
		var err error
		organization, _, err = readIdentityOrganization(ctx, tx, id)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("机构不存在")
	}
	return organization, err
}

func (s *StateStore) ListUserSessions(ctx context.Context, userID, currentJTI string) ([]identity.SessionInfo, error) {
	result := make([]identity.SessionInfo, 0)
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, userID, ""); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id,device,CASE WHEN ip_text<>'' THEN ip_text ELSE COALESCE(host(ip),'') END,user_agent,last_active_at,created_at,access_jti=$2
 FROM sessions WHERE principal_kind='user' AND user_id=$1 AND revoked_at IS NULL AND expires_at>now() ORDER BY (access_jti=$2) DESC,last_active_at DESC,id`, userID, currentJTI)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var item identity.SessionInfo
			item.Location = "中国"
			if err := rows.Scan(&item.ID, &item.Device, &item.IP, &item.UserAgent, &item.LastActive, &item.CreatedAt, &item.Current); err != nil {
				return err
			}
			result = append(result, item)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) ListOrganizationMembers(ctx context.Context, actor identity.Actor, role, query string) ([]identity.MemberProfile, error) {
	result := make([]identity.MemberProfile, 0)
	err := s.readIdentity(ctx, func(tx pgx.Tx) error {
		kind, subject := identity.PrincipalOrgAdmin, actor.AdminID
		if subject == "" {
			kind, subject = identity.PrincipalOrgUser, actor.UserID
		}
		if subject == "" || actor.OrganizationID == "" {
			return apperr.Forbidden("机构身份无效")
		}
		if err := setIdentityContext(ctx, tx, kind, subject, actor.OrganizationID); err != nil {
			return err
		}
		organization, _, err := readIdentityOrganization(ctx, tx, actor.OrganizationID)
		if err != nil {
			return err
		}
		if organization.Status != identity.StatusActive {
			return apperr.Forbidden("机构不可用")
		}
		teacherClasses := []string{}
		teacher := false
		if kind == identity.PrincipalOrgAdmin {
			admin, _, _, err := readIdentityOrgAdmin(ctx, tx, subject, actor.OrganizationID)
			if err != nil {
				return err
			}
			if admin.Status != identity.StatusActive || !identity.HasOrgPermission(admin.Role, "members.read") {
				return apperr.Forbidden("无权读取机构成员")
			}
		} else {
			user, _, _, err := readIdentityUser(ctx, tx, subject)
			if err != nil {
				return err
			}
			member, _, err := readIdentityMember(ctx, tx, subject, actor.OrganizationID)
			if err != nil {
				return err
			}
			if user.Status != identity.StatusActive || user.DeletedAt != nil || user.Role != identity.RoleTeacher || user.OrganizationID != actor.OrganizationID || member.Status != identity.StatusActive || member.Role != identity.RoleTeacher {
				return apperr.Forbidden("教师身份不可用")
			}
			teacher = true
			teacherClasses, err = loadTeacherClassIDs(ctx, tx, actor.OrganizationID, member)
			if err != nil {
				return err
			}
		}
		if err := verifyMediaSession(ctx, tx, actor, kind); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+identityMemberJSON+` FROM org_members m WHERE m.organization_id=$1 AND ($2='' OR m.role=$2)
 AND (NOT $3 OR m.user_id=$4 OR (m.role='student' AND m.status='active' AND EXISTS(SELECT 1 FROM org_member_classes mc WHERE mc.member_id=m.id AND mc.organization_id=$1 AND mc.class_id=ANY($5::text[])))) ORDER BY m.created_at,m.id`, actor.OrganizationID, role, teacher, subject, teacherClasses)
		if err != nil {
			return err
		}
		members := make([]identity.OrgMember, 0)
		for rows.Next() {
			var body []byte
			var member identity.OrgMember
			if err := rows.Scan(&body); err != nil {
				rows.Close()
				return err
			}
			if err := decodeIdentityJSON(body, &member); err != nil {
				rows.Close()
				return err
			}
			members = append(members, member)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		query = strings.ToLower(strings.TrimSpace(query))
		for _, member := range members {
			user, _, _, err := readIdentityUser(ctx, tx, member.UserID)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if user.OrganizationID != actor.OrganizationID || user.DeletedAt != nil || teacher && (user.Status != identity.StatusActive || user.Role != member.Role) {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(user.Nickname+" "+user.Phone), query) {
				continue
			}
			result = append(result, identity.MemberProfile{Member: member, User: *user})
		}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.Forbidden("机构身份不可用")
	}
	return result, err
}
