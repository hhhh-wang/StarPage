package app

import (
	"context"
	"sort"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
)

func (s *Service) OrgWorksContext(ctx context.Context, actor identity.Actor) ([]content.Work, error) {
	s.mu.RLock()
	repository := s.orgLibraryStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadOrgWorks(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireOrgPermission(actor, "works.read"); err != nil {
		return nil, err
	}
	return s.OrgWorks(actor), nil
}

func (s *Service) OrgFeaturedWorksContext(ctx context.Context, actor identity.Actor) ([]OrgFeaturedWorkView, error) {
	s.mu.RLock()
	repository := s.orgLibraryStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadOrgFeaturedWorks(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireOrgPermission(actor, "works.read"); err != nil {
		return nil, err
	}
	return s.OrgFeaturedWorks(actor), nil
}

func (s *Service) OrgWorkPreviewContext(ctx context.Context, actor identity.Actor, id string) (*WorkDetail, error) {
	s.mu.RLock()
	repository := s.orgLibraryStore
	s.mu.RUnlock()
	if repository != nil {
		state, err := repository.LoadOrgWorkState(ctx, actor, id)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return &WorkDetail{Work: state.Work, Book: state.Book, Document: state.Document, Video: state.Video, CardSet: state.CardSet}, nil
	}
	return s.OrgWorkPreview(actor, id)
}

func (s *Service) OrgQuotaContext(ctx context.Context, actor identity.Actor) (*orgadmin.Quota, error) {
	s.mu.RLock()
	repository := s.orgLibraryStore
	s.mu.RUnlock()
	if repository != nil {
		quota, err := repository.LoadOrgQuota(ctx, actor)
		return quota, repositoryReadError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err := s.orgActorLocked(actor, "quota.read")
	if err != nil {
		return nil, err
	}
	organization := s.organizations[actor.OrganizationID]
	result := &orgadmin.Quota{OrganizationID: organization.ID, Scope: "organization", QuotaPoints: organization.QuotaPoints, UsedPoints: organization.UsedPoints, Remaining: organization.QuotaPoints - organization.UsedPoints, StorageQuotaMB: organization.StorageQuota, Allocations: []orgadmin.Allocation{}}
	if actor.Role == identity.RoleTeacher {
		balance := int64(0)
		if account := s.accounts[actor.UserID]; account != nil {
			balance = account.Balance
		}
		result.Scope, result.QuotaPoints, result.UsedPoints, result.Remaining = "teacher", balance, 0, balance
	}
	for id := range s.orgVisibleMembersLocked(actor) {
		user := s.users[id]
		if actor.Role == identity.RoleTeacher && (id == actor.UserID || user.Role != identity.RoleStudent) {
			continue
		}
		allocation := orgadmin.Allocation{UserID: id, Name: user.Nickname, Role: user.Role}
		if account := s.accounts[id]; account != nil {
			allocation.Balance, allocation.Lifetime = account.Balance, account.LifetimeSpent
		}
		result.Allocations = append(result.Allocations, allocation)
	}
	sort.Slice(result.Allocations, func(i, j int) bool { return result.Allocations[i].UserID < result.Allocations[j].UserID })
	return result, nil
}

type OrgFeaturedWorkView = orgadmin.FeaturedWork
