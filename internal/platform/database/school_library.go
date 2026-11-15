package database

import (
	"context"
	"errors"
	"sort"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/jackc/pgx/v5"
)

var _ orgadmin.LibraryRepository = (*StateStore)(nil)

func loadSchoolWorks(ctx context.Context, tx pgx.Tx, organizationID string, subjects []string) ([]content.Work, error) {
	rows, err := tx.Query(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.deleted_at IS NULL AND u.deleted_at IS NULL AND u.status='active' AND u.organization_id=$1 AND w.owner_id=ANY($2::text[])`, organizationID, subjects)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []content.Work{}
	for rows.Next() {
		work, err := scanOwnedWork(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, work)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt) || result[i].UpdatedAt.Equal(result[j].UpdatedAt) && result[i].ID < result[j].ID
	})
	return result, nil
}

func (s *StateStore) LoadOrgWorks(ctx context.Context, actor identity.Actor) ([]content.Work, error) {
	var result []content.Work
	err := s.readSchool(ctx, actor, "works.read", func(tx pgx.Tx, _ identity.Organization, _ identity.OrgAdmin, member *identity.OrgMember) error {
		subjects, err := loadSchoolSubjects(ctx, tx, actor, member)
		if err != nil {
			return err
		}
		if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
			return err
		}
		result, err = loadSchoolWorks(ctx, tx, actor.OrganizationID, subjects)
		return err
	})
	return result, err
}

func (s *StateStore) LoadOrgFeaturedWorks(ctx context.Context, actor identity.Actor) ([]orgadmin.FeaturedWork, error) {
	result := []orgadmin.FeaturedWork{}
	err := s.readSchool(ctx, actor, "works.read", func(tx pgx.Tx, _ identity.Organization, _ identity.OrgAdmin, member *identity.OrgMember) error {
		subjects, err := loadSchoolSubjects(ctx, tx, actor, member)
		if err != nil {
			return err
		}
		if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
			return err
		}
		works, err := loadSchoolWorks(ctx, tx, actor.OrganizationID, subjects)
		if err != nil {
			return err
		}
		byID := map[string]content.Work{}
		for _, work := range works {
			byID[work.ID] = work
		}
		featured, err := queryDomainRows[education.OrgFeaturedWork](ctx, tx, `SELECT to_jsonb(f) FROM org_featured_works f WHERE organization_id=$1`, nil, actor.OrganizationID)
		if err != nil {
			return err
		}
		for _, item := range featured {
			if work, exists := byID[item.WorkID]; exists {
				result = append(result, orgadmin.FeaturedWork{Work: work, Featured: item})
			}
		}
		sort.Slice(result, func(i, j int) bool {
			a, b := result[i].Featured, result[j].Featured
			if a.Sort != b.Sort {
				return a.Sort < b.Sort
			}
			return a.FeaturedAt.After(b.FeaturedAt) || a.FeaturedAt.Equal(b.FeaturedAt) && a.WorkID < b.WorkID
		})
		return nil
	})
	return result, err
}

func (s *StateStore) LoadOrgWorkState(ctx context.Context, actor identity.Actor, id string) (*content.WorkState, error) {
	result := &content.WorkState{}
	err := s.readSchool(ctx, actor, "works.read", func(tx pgx.Tx, _ identity.Organization, _ identity.OrgAdmin, member *identity.OrgMember) error {
		subjects, err := loadSchoolSubjects(ctx, tx, actor, member)
		if err != nil {
			return err
		}
		if err := schoolLibraryScope(ctx, tx, subjects, true); err != nil {
			return err
		}
		result.Work, err = scanOwnedWork(tx.QueryRow(ctx, `SELECT `+ownedWorkColumns+` FROM works w JOIN users u ON u.id=w.owner_id WHERE w.id=$1 AND w.deleted_at IS NULL AND u.deleted_at IS NULL AND u.status='active' AND u.organization_id=$2 AND w.owner_id=ANY($3::text[])`, id, actor.OrganizationID, subjects))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("校内作品不存在或当前账号无预览权限")
		}
		if err != nil {
			return err
		}
		return loadWorkDraft(ctx, tx, result, false)
	})
	return result, err
}

func (s *StateStore) LoadOrgQuota(ctx context.Context, actor identity.Actor) (*orgadmin.Quota, error) {
	result := &orgadmin.Quota{Allocations: []orgadmin.Allocation{}}
	err := s.readSchool(ctx, actor, "quota.read", func(tx pgx.Tx, organization identity.Organization, _ identity.OrgAdmin, member *identity.OrgMember) error {
		subjects, err := loadSchoolSubjects(ctx, tx, actor, member)
		if err != nil {
			return err
		}
		if err := schoolLibraryScope(ctx, tx, subjects, false); err != nil {
			return err
		}
		result.OrganizationID, result.Scope, result.QuotaPoints, result.UsedPoints, result.Remaining, result.StorageQuotaMB = organization.ID, "organization", organization.QuotaPoints, organization.UsedPoints, organization.QuotaPoints-organization.UsedPoints, organization.StorageQuota
		accounts, err := queryDomainRows[billing.Account](ctx, tx, `SELECT to_jsonb(a) FROM point_accounts a WHERE user_id=ANY($1::text[])`, nil, subjects)
		if err != nil {
			return err
		}
		byID := map[string]billing.Account{}
		for _, account := range accounts {
			byID[account.UserID] = account
		}
		if member != nil {
			result.Scope, result.QuotaPoints, result.UsedPoints, result.Remaining = "teacher", byID[member.UserID].Balance, 0, byID[member.UserID].Balance
		}
		users, err := queryDomainRows[identity.User](ctx, tx, `SELECT jsonb_build_object('id',id,'nickname',nickname,'role',role) FROM users WHERE id=ANY($1::text[]) AND organization_id=$2`, nil, subjects, actor.OrganizationID)
		if err != nil {
			return err
		}
		for _, user := range users {
			if member != nil && (user.ID == member.UserID || user.Role != identity.RoleStudent) {
				continue
			}
			account := byID[user.ID]
			result.Allocations = append(result.Allocations, orgadmin.Allocation{UserID: user.ID, Name: user.Nickname, Role: user.Role, Balance: account.Balance, Lifetime: account.LifetimeSpent})
		}
		sort.Slice(result.Allocations, func(i, j int) bool { return result.Allocations[i].UserID < result.Allocations[j].UserID })
		return nil
	})
	return result, err
}
