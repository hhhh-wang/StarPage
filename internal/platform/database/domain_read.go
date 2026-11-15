package database

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

func decodeDomainRow[T any](body []byte, renames map[string]string) (T, error) {
	var result T
	var row map[string]json.RawMessage
	if err := json.Unmarshal(body, &row); err != nil {
		return result, err
	}
	if err := restoreSourceTimestamps(row); err != nil {
		return result, err
	}
	model := map[string]json.RawMessage{}
	for key, value := range row {
		name := key
		if renamed, ok := renames[key]; ok {
			name = renamed
		} else {
			parts := strings.Split(key, "_")
			for i := 1; i < len(parts); i++ {
				if parts[i] != "" {
					parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
				}
			}
			name = strings.Join(parts, "")
		}
		if name != "" {
			model[name] = value
		}
	}
	value, err := json.Marshal(model)
	if err != nil {
		return result, err
	}
	err = json.Unmarshal(value, &result)
	return result, err
}

func queryDomainRows[T any](ctx context.Context, tx pgx.Tx, query string, renames map[string]string, args ...any) ([]T, error) {
	result := make([]T, 0)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var body []byte
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		value, err := decodeDomainRow[T](body, renames)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func (s *StateStore) readPlatform(ctx context.Context, actor identity.Actor, scope, permission string, fn func(pgx.Tx, identity.Admin) error) error {
	if actor.AdminID == "" {
		return apperr.Forbidden("平台管理员身份无效")
	}
	switch scope {
	case "billing", "cms", "education", "operations", "community", "creative", "identity", "content", "jobs", "ai", "catalog":
	default:
		return errors.New("invalid platform repository scope")
	}
	return s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalAdmin, actor.AdminID, ""); err != nil {
			return err
		}
		admin, _, _, err := readIdentityAdmin(ctx, tx, actor.AdminID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Forbidden("平台管理员不可用")
		}
		if err != nil {
			return err
		}
		if admin.Status != identity.StatusActive || !identity.HasAdminPermission(admin.Role, permission) {
			return apperr.Forbidden("当前管理员无此数据权限")
		}
		if actor.OrganizationID != "" {
			return apperr.Forbidden("平台管理员身份不能携带机构租户")
		}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalAdmin); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.platform_read_scope',$1,true)`, scope); err != nil {
			return err
		}
		return fn(tx, *admin)
	})
}

func (s *StateStore) readUser(ctx context.Context, actor identity.Actor, fn func(pgx.Tx) error) error {
	if actor.UserID == "" || actor.AdminID != "" {
		return apperr.Unauthorized("请先登录")
	}
	return s.readIdentity(ctx, func(tx pgx.Tx) error {
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, actor.UserID, ""); err != nil {
			return err
		}
		user, _, _, err := readIdentityUser(ctx, tx, actor.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Unauthorized("用户不存在或登录已失效")
		}
		if err != nil {
			return err
		}
		if user.Status != identity.StatusActive || user.DeletedAt != nil {
			return apperr.Unauthorized("用户不可用")
		}
		if err := setIdentityContext(ctx, tx, identity.PrincipalUser, user.ID, user.OrganizationID); err != nil {
			return err
		}
		if err := verifyMediaSession(ctx, tx, actor, identity.PrincipalUser); err != nil {
			return err
		}
		return fn(tx)
	})
}
