package database

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

type orgCommandPrincipal struct {
	Actor        identity.Actor
	Organization identity.Organization
	Principal    identity.OrgAdmin
	Member       *identity.OrgMember
}

// 租户、当次身份、权限和登记会话在调用方事务中核对；写入不得借用读取事务或旧进程角色。
func authorizeOrgCommand(ctx context.Context, tx pgx.Tx, actor identity.Actor, permission string, lock bool) (*orgCommandPrincipal, error) {
	if actor.OrganizationID == "" || actor.AdminID == "" && actor.UserID == "" || actor.AdminID != "" && actor.UserID != "" {
		return nil, apperr.Forbidden("机构身份无效")
	}
	kind, subject := identity.PrincipalOrgAdmin, actor.AdminID
	if subject == "" {
		kind, subject = identity.PrincipalOrgUser, actor.UserID
	}
	if err := setIdentityContext(ctx, tx, kind, subject, actor.OrganizationID); err != nil {
		return nil, err
	}
	if lock {
		var id string
		if err := tx.QueryRow(ctx, `SELECT id FROM organizations WHERE id=$1 FOR SHARE`, actor.OrganizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Forbidden("机构身份不可用")
		} else if err != nil {
			return nil, err
		}
	}
	organization, _, err := readIdentityOrganization(ctx, tx, actor.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.Forbidden("机构身份不可用")
	} else if err != nil {
		return nil, err
	}
	if organization.Status != identity.StatusActive {
		return nil, apperr.Forbidden("机构不可用")
	}
	result := &orgCommandPrincipal{Actor: actor, Organization: *organization}
	if kind == identity.PrincipalOrgAdmin {
		if lock {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM org_admins WHERE id=$1 AND organization_id=$2 FOR SHARE`, subject, actor.OrganizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.Forbidden("机构账号不可用")
			} else if err != nil {
				return nil, err
			}
		}
		principal, _, _, err := readIdentityOrgAdmin(ctx, tx, subject, actor.OrganizationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Forbidden("机构账号不可用")
		} else if err != nil {
			return nil, err
		}
		if principal.Status != identity.StatusActive || !identity.OrgRoleCanManage(principal.Role) {
			return nil, apperr.Forbidden("机构账号不可用")
		}
		result.Principal = *principal
	} else {
		if lock {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 AND organization_id=$2 FOR SHARE`, subject, actor.OrganizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.Forbidden("教师身份不可用")
			} else if err != nil {
				return nil, err
			}
			if err := tx.QueryRow(ctx, `SELECT id FROM org_members WHERE user_id=$1 AND organization_id=$2 FOR SHARE`, subject, actor.OrganizationID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return nil, apperr.Forbidden("教师身份不可用")
			} else if err != nil {
				return nil, err
			}
		}
		user, _, _, err := readIdentityUser(ctx, tx, subject)
		if err != nil {
			return nil, err
		}
		member, _, err := readIdentityMember(ctx, tx, subject, actor.OrganizationID)
		if err != nil {
			return nil, err
		}
		if user.Status != identity.StatusActive || user.DeletedAt != nil || user.Role != identity.RoleTeacher || user.OrganizationID != actor.OrganizationID || member.Role != identity.RoleTeacher || member.Status != identity.StatusActive {
			return nil, apperr.Forbidden("教师身份不可用")
		}
		result.Member = member
		result.Principal = identity.OrgAdmin{ID: user.ID, OrganizationID: actor.OrganizationID, Role: member.Role, DisplayName: user.Nickname, Username: user.Phone, Status: user.Status, CreatedAt: user.CreatedAt}
	}
	if permission != "" && !identity.HasOrgPermission(result.Principal.Role, permission) {
		return nil, apperr.Forbidden("当前机构角色无此操作权限")
	}
	if lock && actor.TokenID != "" {
		var id string
		if _, err := tx.Exec(ctx, `SELECT set_config('app.identity_jti',$1,true)`, actor.TokenID); err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM sessions WHERE principal_kind=$1 AND COALESCE(user_id,org_admin_id)=$2 AND organization_id=$3 AND access_jti=$4 FOR SHARE`, kind, subject, actor.OrganizationID, actor.TokenID).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.Unauthorized("机构会话未登记或已失效")
		} else if err != nil {
			return nil, err
		}
	}
	if err := verifyMediaSession(ctx, tx, actor, kind); err != nil {
		return nil, err
	}
	result.Actor.Role, result.Actor.DisplayName = result.Principal.Role, result.Principal.DisplayName
	if result.Member == nil {
		result.Actor.AdminID, result.Actor.UserID = result.Principal.ID, ""
	} else {
		result.Actor.AdminID, result.Actor.UserID = "", result.Principal.ID
	}
	if lock {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.org_command','1',true),set_config('app.org_command_subject',$1,true),set_config('app.org_command_permission',$2,true),set_config('app.repository_projection','1',true)`, subject, permission); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func orgTeacherClassIDs(ctx context.Context, tx pgx.Tx, organizationID string, member *identity.OrgMember) ([]string, error) {
	return loadTeacherClassIDs(ctx, tx, organizationID, member)
}

func orgClassStudentCount(ctx context.Context, tx pgx.Tx, organizationID, classID string) (int, error) {
	var count int
	err := tx.QueryRow(ctx, `SELECT count(DISTINCT m.user_id) FROM org_members m JOIN users u ON u.id=m.user_id JOIN org_member_classes mc ON mc.member_id=m.id AND mc.organization_id=m.organization_id JOIN classes c ON c.id=mc.class_id AND c.organization_id=m.organization_id WHERE m.organization_id=$1 AND c.id=$2 AND m.role='student' AND m.status='active' AND u.role='student' AND u.organization_id=$1 AND u.status='active' AND u.deleted_at IS NULL`, organizationID, classID).Scan(&count)
	return count, err
}

func orgCommandTime(ctx context.Context, tx pgx.Tx) (time.Time, error) {
	var now time.Time
	err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC().Truncate(time.Microsecond), err
}

func verifyOrgReceiptTarget(ctx context.Context, tx pgx.Tx, principal *orgCommandPrincipal, kind, resourceID string) error {
	if principal.Member == nil {
		return nil
	}
	if kind == "assignment.create" {
		assignment, err := loadOrgCommandAssignment(ctx, tx, principal.Actor.OrganizationID, resourceID, false)
		if err != nil {
			return err
		}
		class, err := loadOrgCommandClass(ctx, tx, principal.Actor.OrganizationID, assignment.ClassID, false)
		if err != nil {
			return err
		}
		return orgClassCanTeach(ctx, tx, principal, class)
	}
	if kind == "assignment.review" {
		submission, err := loadOrgCommandSubmission(ctx, tx, principal.Actor.OrganizationID, resourceID, false)
		if err != nil {
			return err
		}
		class, err := loadOrgCommandClass(ctx, tx, principal.Actor.OrganizationID, submission.ClassID, false)
		if err != nil {
			return err
		}
		return orgClassCanTeach(ctx, tx, principal, class)
	}
	return nil
}
