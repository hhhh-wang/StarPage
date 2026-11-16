package database

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
	"github.com/jackc/pgx/v5"
)

func authorizeContentCommandActor(ctx context.Context, tx pgx.Tx, actor identity.Actor, write bool) (identity.Actor, *identity.User, string, string, error) {
	kind, subject := "user", actor.UserID
	if actor.AdminID != "" {
		kind, subject = "admin", actor.AdminID
		if actor.UserID != "" || actor.OrganizationID != "" {
			return actor, nil, kind, subject, apperr.Forbidden("平台管理员身份无效")
		}
		account, _, _, _, err := authorizeAdminMFAActor(ctx, tx, actor, write)
		if err != nil {
			return actor, nil, kind, subject, err
		}
		actor.Role, actor.DisplayName = account.Role, account.DisplayName
		if !content.ActorCanReadCommandResults(actor) {
			return actor, nil, kind, subject, apperr.Forbidden("当前管理员无内容操作权限")
		}
	} else {
		if subject == "" {
			return actor, nil, kind, subject, apperr.Unauthorized("请先登录用户账号")
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, subject, actor.OrganizationID); err != nil {
			return actor, nil, kind, subject, err
		}
		if write {
			var id string
			if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id=$1 FOR SHARE`, subject).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
				return actor, nil, kind, subject, apperr.Unauthorized("用户不可用")
			} else if err != nil {
				return actor, nil, kind, subject, err
			}
		}
		user, _, _, err := readIdentityUser(ctx, tx, subject)
		if errors.Is(err, pgx.ErrNoRows) {
			return actor, nil, kind, subject, apperr.Unauthorized("用户不可用")
		} else if err != nil {
			return actor, nil, kind, subject, err
		}
		if user.Status != identity.StatusActive || user.DeletedAt != nil || actor.OrganizationID != "" && actor.OrganizationID != user.OrganizationID {
			return actor, nil, kind, subject, apperr.Unauthorized("账号或机构归属已失效")
		}
		principal := identity.PrincipalUser
		if actor.TokenID != "" {
			if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.identity_jti',$1,true)`, actor.TokenID); err != nil {
				return actor, nil, kind, subject, err
			}
			query := `SELECT principal_kind FROM sessions WHERE user_id=$1 AND access_jti=$2`
			if write {
				query += ` FOR SHARE`
			}
			if err := tx.QueryRow(ctx, query, user.ID, actor.TokenID).Scan(&principal); errors.Is(err, pgx.ErrNoRows) {
				return actor, nil, kind, subject, apperr.Unauthorized("登录会话未登记或已失效")
			} else if err != nil {
				return actor, nil, kind, subject, err
			}
			if principal != identity.PrincipalUser && principal != identity.PrincipalOrgUser {
				return actor, nil, kind, subject, apperr.Unauthorized("用户会话范围无效")
			}
		}
		if err := setIdentityContext(ctx, tx, principal, user.ID, user.OrganizationID); err != nil {
			return actor, nil, kind, subject, err
		}
		if principal == identity.PrincipalOrgUser {
			organization, _, err := readIdentityOrganization(ctx, tx, user.OrganizationID)
			if err != nil {
				return actor, nil, kind, subject, err
			}
			member, _, err := readIdentityMember(ctx, tx, user.ID, user.OrganizationID)
			if err != nil || organization.Status != identity.StatusActive || member == nil || member.Status != identity.StatusActive || member.Role != identity.RoleTeacher || user.Role != identity.RoleTeacher {
				return actor, nil, kind, subject, apperr.Unauthorized("机构教师身份已失效")
			}
		}
		if err := verifyMediaSession(ctx, tx, actor, principal); err != nil {
			return actor, nil, kind, subject, err
		}
		actor.Role, actor.DisplayName = user.Role, user.Nickname
		if _, err := tx.Exec(ctx, `SELECT set_config('app.content_command_kind',$1,true),set_config('app.content_command_actor',$2,true),set_config('app.repository_projection','1',true)`, kind, subject); err != nil {
			return actor, nil, kind, subject, err
		}
		return actor, user, kind, subject, nil
	}
	_, err := tx.Exec(ctx, `SELECT set_config('app.content_command_kind',$1,true),set_config('app.content_command_actor',$2,true),set_config('app.repository_projection','1',true)`, kind, subject)
	return actor, nil, kind, subject, err
}

func readContentCommandWork(ctx context.Context, tx pgx.Tx, actor identity.Actor, workID string, includeDeleted, lock bool) (*identity.User, *content.Work, error) {
	query := `SELECT ` + ownedWorkColumns + ` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1`
	if !includeDeleted {
		query += ` AND w.deleted_at IS NULL`
	}
	if actor.AdminID != "" {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope','content',true)`); err != nil {
			return nil, nil, err
		}
		lookup := `SELECT owner_id FROM works WHERE id=$1`
		if !includeDeleted {
			lookup += ` AND deleted_at IS NULL`
		}
		var ownerID string
		if err := tx.QueryRow(ctx, lookup, workID).Scan(&ownerID); errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperr.NotFound("作品不存在")
		} else if err != nil {
			return nil, nil, err
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, ownerID, ""); err != nil {
			return nil, nil, err
		}
		user, _, _, err := readIdentityUser(ctx, tx, ownerID)
		if err != nil {
			return nil, nil, err
		}
		if err := setOwnerContext(ctx, tx, user.ID, user.OrganizationID); err != nil {
			return nil, nil, err
		}
		query += ` AND w.owner_id=$2`
		if lock {
			query += ` FOR UPDATE OF w`
		}
		work, err := scanOwnedWork(tx.QueryRow(ctx, query, workID, ownerID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperr.NotFound("作品归属已改变或作品不存在")
		} else if err != nil {
			return nil, nil, err
		}
		return user, &work, nil
	}
	work, err := scanOwnedWork(tx.QueryRow(ctx, query, workID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, apperr.NotFound("作品不存在")
	} else if err != nil {
		return nil, nil, err
	}
	if actor.AdminID == "" && work.OwnerID != actor.UserID {
		return nil, nil, apperr.Forbidden("无权访问该作品")
	}
	if err := setIdentityContext(ctx, tx, identity.PrincipalUser, work.OwnerID, ""); err != nil {
		return nil, nil, err
	}
	user, _, _, err := readIdentityUser(ctx, tx, work.OwnerID)
	if err != nil {
		return nil, nil, err
	}
	if err := setOwnerContext(ctx, tx, user.ID, user.OrganizationID); err != nil {
		return nil, nil, err
	}
	if lock {
		query += ` AND w.owner_id=$2 FOR UPDATE OF w`
		current, err := scanOwnedWork(tx.QueryRow(ctx, query, workID, user.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, apperr.NotFound("作品归属已改变或作品不存在")
		} else if err != nil {
			return nil, nil, err
		}
		work = current
	}
	return user, &work, nil
}

func readContentCommandSeries(ctx context.Context, tx pgx.Tx, ownerID, id string, lock bool) (*content.Series, error) {
	query := `SELECT ` + ownedSeriesColumns + ` FROM series s WHERE s.id=$1 AND s.deleted_at IS NULL`
	if lock {
		query += ` FOR UPDATE OF s`
	}
	value, err := scanOwnedSeries(tx.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.NotFound("系列不存在")
	} else if err != nil {
		return nil, err
	}
	if value.OwnerID != ownerID {
		return nil, apperr.Forbidden("无权访问该系列")
	}
	return &value, nil
}

func checkContentCommandVersion(expected *time.Time, actual time.Time, label string) error {
	if expected != nil && !timestamp.Matches(*expected, actual) {
		return apperr.Conflict(label + "已在其他窗口更新，请重新读取核对")
	}
	return nil
}

func requireContentCommandWriteAllowed(ctx context.Context, tx pgx.Tx, user *identity.User) error {
	if user == nil || user.RateLimitedUntil == nil {
		return nil
	}
	now, err := adminCommandTime(ctx, tx)
	if err != nil {
		return err
	}
	if user.RateLimitedUntil.After(now) {
		return apperr.TooManyRequests("账号创作功能已临时限流：" + user.RateLimitReason)
	}
	return nil
}

func contentCommandExpected(input content.Command) *time.Time {
	if input.ExpectedUpdatedAt != nil {
		return input.ExpectedUpdatedAt
	}
	if input.WorkPatch != nil {
		return input.WorkPatch.ExpectedUpdatedAt
	}
	if input.BookPatch != nil {
		return input.BookPatch.ExpectedUpdatedAt
	}
	if input.SeriesPatch != nil {
		return input.SeriesPatch.ExpectedUpdatedAt
	}
	if input.CurationPatch != nil {
		return input.CurationPatch.ExpectedUpdatedAt
	}
	if input.SeriesCurationPatch != nil {
		return input.SeriesCurationPatch.ExpectedUpdatedAt
	}
	return nil
}

func contentActorOperationAllowed(actor identity.Actor, operation string) bool {
	return content.ActorCanRunCommand(actor, operation)
}

func contentCommandDefault(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}
