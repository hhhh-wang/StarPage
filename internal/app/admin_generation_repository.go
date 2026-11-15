package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func (s *Service) AdminJobsContext(ctx context.Context, actor identity.Actor, status, capability string) ([]ai.Job, error) {
	s.mu.RLock()
	repository := s.adminGenerationStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadAdminJobs(ctx, actor, status, capability)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "jobs.read"); err != nil {
		return nil, err
	}
	return s.AdminJobs(status, capability), nil
}

func (s *Service) AdminJobPageContext(ctx context.Context, actor identity.Actor, filter AdminJobFilter) (*JobList, error) {
	s.mu.RLock()
	repository := s.adminGenerationStore
	if repository == nil {
		defer s.mu.RUnlock()
		if _, err := s.contentAdminActorLocked(actor, "jobs.read"); err != nil {
			return nil, err
		}
		result := s.adminJobPageLocked(filter, actor.AdminID)
		return &result, nil
	}
	s.mu.RUnlock()
	page, err := repository.LoadAdminJobPage(ctx, actor, filter)
	if err != nil {
		return nil, repositoryReadError(err)
	}
	return &JobList{Items: page.Items, Total: page.Total, Page: page.Page, PageSize: page.PageSize}, nil
}

func (s *Service) AdminJobContext(ctx context.Context, actor identity.Actor, id string) (*ai.Job, error) {
	s.mu.RLock()
	repository := s.adminGenerationStore
	s.mu.RUnlock()
	if repository != nil {
		job, err := repository.LoadAdminJob(ctx, actor, id)
		return job, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "jobs.read"); err != nil {
		return nil, err
	}
	return s.AdminJob(id)
}
