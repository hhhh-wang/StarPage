package database

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ admin.DirectoryRepository = (*StateStore)(nil)

func loadUserDirectory(ctx context.Context, tx pgx.Tx, query, status, id string) ([]admin.UserDirectoryRow, error) {
	users, err := queryDomainRows[identity.User](ctx, tx, `SELECT `+identityUserJSON+` FROM users WHERE ($1='' OR id=$1) AND ($2='' OR $2='all' OR status=$2) AND ($3='' OR strpos(lower(nickname||' '||phone||' '||id),$3)>0)`, nil, id, status, query)
	if err != nil {
		return nil, err
	}
	result := make([]admin.UserDirectoryRow, len(users))
	ids := make([]string, len(users))
	positions := map[string]int{}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, err
	}
	for i, user := range users {
		ids[i], positions[user.ID] = user.ID, i
		result[i] = admin.UserDirectoryRow{User: user, Account: billing.Account{UserID: user.ID, Lots: []billing.PointLot{}}}
	}
	if len(ids) == 0 {
		return result, nil
	}
	accounts, err := queryDomainRows[billing.Account](ctx, tx, `SELECT to_jsonb(a) FROM point_accounts a WHERE user_id=ANY($1::text[])`, nil, ids)
	if err != nil {
		return nil, err
	}
	for _, account := range accounts {
		result[positions[account.UserID]].Account = billing.AccountView(account, now)
	}
	rows, err := tx.Query(ctx, `SELECT w.owner_id,count(*),count(*) FILTER(WHERE EXISTS(SELECT 1 FROM publications p WHERE p.work_id=w.id AND p.author_id=w.owner_id AND p.status='published' AND NOT p.work_deleted)) FROM works w WHERE w.owner_id=ANY($1::text[]) AND w.deleted_at IS NULL GROUP BY w.owner_id`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var userID string
		var workCount, published int
		if err := rows.Scan(&userID, &workCount, &published); err != nil {
			rows.Close()
			return nil, err
		}
		result[positions[userID]].WorkCount, result[positions[userID]].Published = workCount, published
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `SELECT to_jsonb(s),to_jsonb(p) FROM subscriptions s JOIN plans p ON p.id=s.plan_id WHERE s.user_id=ANY($1::text[]) AND s.is_current AND s.status='active' AND s.expires_at>now()`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var subscriptionBody, planBody []byte
		if err := rows.Scan(&subscriptionBody, &planBody); err != nil {
			rows.Close()
			return nil, err
		}
		subscription, err := decodeDomainRow[billing.Subscription](subscriptionBody, nil)
		if err != nil {
			rows.Close()
			return nil, err
		}
		plan, err := decodeDomainRow[billing.Plan](planBody, nil)
		if err != nil {
			rows.Close()
			return nil, err
		}
		index := positions[subscription.UserID]
		result[index].Subscription, result[index].Plan = &subscription, &plan
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	freePlans, err := queryDomainRows[billing.Plan](ctx, tx, `SELECT to_jsonb(p) FROM plans p WHERE id=$1`, nil, billing.PlanFree)
	if err != nil {
		return nil, err
	}
	if len(freePlans) > 0 {
		for i := range result {
			if result[i].Subscription == nil {
				plan := freePlans[0]
				plan.Benefits = append([]string(nil), plan.Benefits...)
				result[i].Plan = &plan
			}
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].User.CreatedAt.After(result[j].User.CreatedAt) || result[i].User.CreatedAt.Equal(result[j].User.CreatedAt) && result[i].User.ID < result[j].User.ID
	})
	return result, nil
}

func (s *StateStore) LoadAdminUsers(ctx context.Context, actor identity.Actor, query, status string) ([]admin.UserDirectoryRow, error) {
	var result []admin.UserDirectoryRow
	err := s.readPlatform(ctx, actor, "identity", "users.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = loadUserDirectory(ctx, tx, strings.ToLower(strings.TrimSpace(query)), status, "")
		return err
	})
	return result, err
}

func (s *StateStore) LoadAdminUser(ctx context.Context, actor identity.Actor, id string) (*admin.UserDirectoryRow, error) {
	if id == "" {
		return nil, apperr.NotFound("用户不存在")
	}
	var result *admin.UserDirectoryRow
	err := s.readPlatform(ctx, actor, "identity", "users.read", func(tx pgx.Tx, _ identity.Admin) error {
		rows, err := loadUserDirectory(ctx, tx, "", "", id)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return apperr.NotFound("用户不存在")
		}
		result = &rows[0]
		return nil
	})
	return result, err
}

func (s *StateStore) LoadAdminUserSessions(ctx context.Context, actor identity.Actor, id string) ([]identity.SessionInfo, error) {
	result := []identity.SessionInfo{}
	err := s.readPlatform(ctx, actor, "identity", "users.read", func(tx pgx.Tx, _ identity.Admin) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return apperr.NotFound("用户不存在")
		}
		rows, err := tx.Query(ctx, `SELECT s.id,s.device,CASE WHEN s.ip_text<>'' THEN s.ip_text ELSE COALESCE(host(s.ip),'') END,s.user_agent,s.last_active_at,s.created_at FROM sessions s JOIN users u ON u.id=s.user_id AND u.auth_version=s.auth_version WHERE s.principal_kind='user' AND s.user_id=$1 AND u.deleted_at IS NULL AND u.status='active' AND s.revoked_at IS NULL AND s.expires_at>now() AND NOT EXISTS(SELECT 1 FROM identity_revoked_tokens r WHERE r.jti IN (s.access_jti,s.refresh_jti)) ORDER BY s.last_active_at DESC,s.id`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			item := identity.SessionInfo{Location: "中国"}
			if err := rows.Scan(&item.ID, &item.Device, &item.IP, &item.UserAgent, &item.LastActive, &item.CreatedAt); err != nil {
				return err
			}
			result = append(result, item)
		}
		return rows.Err()
	})
	return result, err
}

func (s *StateStore) LoadAdminAccounts(ctx context.Context, actor identity.Actor) ([]identity.Admin, error) {
	var result []identity.Admin
	err := s.readPlatform(ctx, actor, "identity", "admins.read", func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[identity.Admin](ctx, tx, `SELECT `+identityAdminJSON+` FROM admin_users`, nil)
		if err != nil {
			return err
		}
		for i := range result {
			result[i].Permissions = identity.AdminPermissions(result[i].Role)
		}
		sort.Slice(result, func(i, j int) bool {
			return result[i].CreatedAt.Before(result[j].CreatedAt) || result[i].CreatedAt.Equal(result[j].CreatedAt) && result[i].ID < result[j].ID
		})
		return nil
	})
	return result, err
}

func (s *StateStore) LoadAdminOrganizations(ctx context.Context, actor identity.Actor, permission string) ([]identity.Organization, error) {
	if permission != "users.read" && permission != "courses.read" {
		return nil, apperr.Forbidden("机构目录权限无效")
	}
	var result []identity.Organization
	err := s.readPlatform(ctx, actor, "identity", permission, func(tx pgx.Tx, _ identity.Admin) error {
		var err error
		result, err = queryDomainRows[identity.Organization](ctx, tx, `SELECT `+identityOrganizationJSON+` FROM organizations`, nil)
		if err != nil {
			return err
		}
		sort.Slice(result, func(i, j int) bool {
			return result[i].CreatedAt.After(result[j].CreatedAt) || result[i].CreatedAt.Equal(result[j].CreatedAt) && result[i].ID < result[j].ID
		})
		return nil
	})
	return result, err
}
