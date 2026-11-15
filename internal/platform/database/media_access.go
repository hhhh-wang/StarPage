package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ media.AccessRepository = (*StateStore)(nil)

func (s *StateStore) readMediaAccess(ctx context.Context, principal media.AccessPrincipal, fn func(pgx.Tx) error) error {
	actor := principal.Actor
	switch principal.Kind {
	case media.AccessPublic:
		return s.readIdentity(ctx, func(tx pgx.Tx) error {
			if err := setOwnerContext(ctx, tx, "", ""); err != nil {
				return err
			}
			return fn(tx)
		})
	case media.AccessUser:
		if actor.UserID == "" {
			return apperr.Unauthorized("请先登录")
		}
		return s.readOwnedContent(ctx, actor.UserID, func(tx pgx.Tx) error {
			var organizationID string
			if err := tx.QueryRow(ctx, `SELECT COALESCE(organization_id,'') FROM users WHERE id=$1`, actor.UserID).Scan(&organizationID); err != nil {
				return err
			}
			if err := setIdentityContext(ctx, tx, identity.PrincipalUser, actor.UserID, organizationID); err != nil {
				return err
			}
			if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
				return err
			}
			return fn(tx)
		})
	case media.AccessAdmin:
		if actor.AdminID == "" || actor.OrganizationID != "" {
			return apperr.Forbidden("平台管理员身份无效")
		}
		return s.readIdentity(ctx, func(tx pgx.Tx) error {
			if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, actor.AdminID, ""); err != nil {
				return err
			}
			admin, _, _, err := readIdentityAdmin(ctx, tx, actor.AdminID)
			if err != nil {
				return err
			}
			if admin.Status != identity.StatusActive {
				return apperr.Forbidden("管理员不可用")
			}
			if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.media_principal','admin',true),set_config('app.media_permissions',$1,true)`, strings.Join(identity.AdminPermissions(admin.Role), ",")); err != nil {
				return err
			}
			return fn(tx)
		})
	case media.AccessOrg:
		return s.readSchool(ctx, actor, "", func(tx pgx.Tx, _ identity.Organization, principal identity.OrgAdmin, member *identity.OrgMember) error {
			members, err := loadSchoolSubjects(ctx, tx, actor, member)
			if err != nil {
				return err
			}
			teacherValue := "0"
			if member != nil {
				teacherValue = "1"
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.media_principal','organization',true),set_config('app.media_permissions',$1,true),set_config('app.media_teacher',$2,true),set_config('app.media_members',$3,true)`,
				strings.Join(identity.OrgPermissions(principal.Role), ","), teacherValue, strings.Join(members, ",")); err != nil {
				return err
			}
			return fn(tx)
		})
	default:
		return apperr.Forbidden("媒体访问范围无效")
	}
}

func verifyMediaSession(ctx context.Context, tx pgx.Tx, actor identity.Actor, kind string) error {
	if kind == identity.PrincipalAdmin {
		admin, _, _, err := readIdentityAdmin(ctx, tx, actor.AdminID)
		if err != nil {
			return err
		}
		if err := requireAdminMFAComplete(ctx, tx, *admin); err != nil {
			return err
		}
	}
	if actor.TokenID == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_jti',$1,true)`, actor.TokenID); err != nil {
		return err
	}
	var active bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions s WHERE s.principal_kind=$1 AND s.access_jti=$2
		AND COALESCE(s.user_id,s.admin_id,s.org_admin_id)=$3 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp()
		AND CASE s.principal_kind WHEN 'user' THEN s.auth_version=(SELECT u.auth_version FROM users u WHERE u.id=s.user_id)
		 WHEN 'admin' THEN s.auth_version=(SELECT a.auth_version FROM admin_users a WHERE a.id=s.admin_id)
		 WHEN 'org_admin' THEN s.auth_version=(SELECT a.auth_version FROM org_admins a WHERE a.id=s.org_admin_id) AND s.organization_auth_version=(SELECT o.auth_version FROM organizations o WHERE o.id=s.organization_id)
		 WHEN 'org_user' THEN s.auth_version=(SELECT u.auth_version FROM users u WHERE u.id=s.user_id) AND s.organization_auth_version=(SELECT o.auth_version FROM organizations o WHERE o.id=s.organization_id) AND s.member_auth_version=(SELECT m.auth_version FROM org_members m WHERE m.user_id=s.user_id AND m.organization_id=s.organization_id)
		 ELSE false END
		AND NOT EXISTS(SELECT 1 FROM identity_revoked_tokens r WHERE r.jti=$2 AND r.expires_at>clock_timestamp()))`, kind, actor.TokenID, firstValue(actor.UserID, actor.AdminID)).Scan(&active)
	if err != nil {
		return err
	}
	if !active {
		return apperr.Unauthorized("登录会话已失效，请重新登录")
	}
	return nil
}

func (s *StateStore) LoadMediaResource(ctx context.Context, principal media.AccessPrincipal, kind, id string) (*media.StoredResource, error) {
	var result *media.StoredResource
	err := s.readMediaAccess(ctx, principal, func(tx pgx.Tx) error {
		var value media.StoredResource
		var body []byte
		err := tx.QueryRow(ctx, `SELECT r.metadata,r.storage_key,EXISTS(SELECT 1 FROM media_access_references g WHERE g.resource_kind=r.kind AND g.resource_id=r.id AND g.scope='public' AND starpage_media_reference_visible(g))
		 FROM media_access_resources r WHERE r.kind=$1 AND r.id=$2 AND r.status NOT IN ('rejected','deleted')
		 AND EXISTS(SELECT 1 FROM media_access_references g WHERE g.resource_kind=r.kind AND g.resource_id=r.id AND starpage_media_reference_visible(g))
		 AND ($3<>'public' OR r.status='ready') AND (r.kind<>'asset' OR EXISTS(SELECT 1 FROM assets a WHERE a.id=r.id AND a.status=r.status AND a.deleted_at IS NULL))
		 AND ($3<>'organization' OR r.organization_id=$4 OR r.kind='artwork' AND r.organization_id='' OR EXISTS(SELECT 1 FROM media_access_references g WHERE g.resource_kind=r.kind AND g.resource_id=r.id AND (g.scope='public' AND r.status='ready' OR r.organization_id='' AND g.scope='organization' AND g.source_type='courses')))`,
			kind, id, principal.Kind, principal.Actor.OrganizationID).Scan(&body, &value.StorageKey, &value.Public)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("媒体不存在或当前无读取权限")
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(body, &value.Asset); err != nil {
			return err
		}
		value.Kind = kind
		result = &value
		return nil
	})
	return result, err
}

func (s *StateStore) LoadOrgMediaAssets(ctx context.Context, actor identity.Actor) ([]media.Asset, error) {
	result := []media.Asset{}
	err := s.readMediaAccess(ctx, media.AccessPrincipal{Kind: media.AccessOrg, Actor: actor}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.metadata FROM media_access_resources r WHERE r.kind='asset' AND r.organization_id=$1 AND r.status NOT IN ('rejected','deleted')
		 AND r.owner_id=ANY(string_to_array(current_setting('app.media_members',true),',')) AND EXISTS(SELECT 1 FROM media_access_references g WHERE g.resource_kind=r.kind AND g.resource_id=r.id AND g.scope='organization' AND starpage_media_reference_visible(g)) ORDER BY r.id`, actor.OrganizationID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var body []byte
			if err := rows.Scan(&body); err != nil {
				return err
			}
			var value media.Asset
			if err := json.Unmarshal(body, &value); err != nil {
				return err
			}
			result = append(result, value)
		}
		return rows.Err()
	})
	return result, err
}
