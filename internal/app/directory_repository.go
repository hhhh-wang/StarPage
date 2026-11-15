package app

import (
	"context"
	"sort"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) workHasPublicSnapshotLocked(work *content.Work) bool {
	if work == nil || work.DeletedAt != nil {
		return false
	}
	for _, publication := range s.publications {
		if publication != nil && publication.WorkID == work.ID && publication.AuthorID == work.OwnerID && s.publicationVisibleLocked(publication) {
			return true
		}
	}
	return false
}

func (s *Service) AdminUsersContext(ctx context.Context, actor identity.Actor, query, status string) ([]AdminUserRow, error) {
	s.mu.RLock()
	repository := s.adminDirectoryStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadAdminUsers(ctx, actor, query, status)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "users.read"); err != nil {
		return nil, err
	}
	return s.AdminUsers(query, status), nil
}

func (s *Service) AdminUserContext(ctx context.Context, actor identity.Actor, id string) (*AdminUserRow, error) {
	s.mu.RLock()
	repository := s.adminDirectoryStore
	s.mu.RUnlock()
	if repository != nil {
		row, err := repository.LoadAdminUser(ctx, actor, id)
		return row, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "users.read"); err != nil {
		return nil, err
	}
	return s.AdminUser(id)
}

func (s *Service) AdminUserSessionsContext(ctx context.Context, actor identity.Actor, id string) (*AdminUserSessions, error) {
	s.mu.RLock()
	repository := s.adminDirectoryStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadAdminUserSessions(ctx, actor, id)
		return &AdminUserSessions{Sessions: rows}, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "users.read"); err != nil {
		return nil, err
	}
	return s.AdminUserSessions(id)
}

func (s *Service) AdminAccountsContext(ctx context.Context, actor identity.Actor) ([]AdminAccountRow, error) {
	s.mu.RLock()
	repository := s.adminDirectoryStore
	s.mu.RUnlock()
	if repository != nil {
		accounts, err := repository.LoadAdminAccounts(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]AdminAccountRow, len(accounts))
		for i, account := range accounts {
			result[i] = AdminAccountRow{Admin: account}
		}
		return result, nil
	}
	if err := s.RequireAdminPermission(actor, "admins.read"); err != nil {
		return nil, err
	}
	return s.AdminAccounts(), nil
}

func (s *Service) AdminOrganizationsContext(ctx context.Context, actor identity.Actor, permission string) ([]identity.Organization, error) {
	if permission != "users.read" && permission != "courses.read" {
		return nil, apperr.Forbidden("机构目录权限无效")
	}
	s.mu.RLock()
	repository := s.adminDirectoryStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadAdminOrganizations(ctx, actor, permission)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, permission); err != nil {
		return nil, err
	}
	return s.AdminOrganizations(), nil
}

func (s *Service) AdminCourseSchoolsContext(ctx context.Context, actor identity.Actor) ([]map[string]string, error) {
	organizations, err := s.AdminOrganizationsContext(ctx, actor, "courses.read")
	if err != nil {
		return nil, err
	}
	result := make([]map[string]string, len(organizations))
	for i, organization := range organizations {
		result[i] = map[string]string{"id": organization.ID, "name": organization.Name, "code": organization.Code}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i]["name"] < result[j]["name"] || result[i]["name"] == result[j]["name"] && result[i]["id"] < result[j]["id"]
	})
	return result, nil
}

func (s *Service) AdminWorksContext(ctx context.Context, actor identity.Actor, query, status, kind string, deleted bool) ([]content.Work, error) {
	s.mu.RLock()
	repository := s.adminContentStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadAdminWorks(ctx, actor, query, status, kind, deleted)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "works.read"); err != nil {
		return nil, err
	}
	if deleted {
		return s.AdminDeletedWorks(query), nil
	}
	return s.AdminWorks(query, status, kind), nil
}

func (s *Service) AdminWorkContext(ctx context.Context, actor identity.Actor, id string) (*AdminWorkDetail, error) {
	s.mu.RLock()
	repository := s.adminContentStore
	if repository == nil {
		defer s.mu.RUnlock()
		principal, err := s.contentAdminActorLocked(actor, "works.read")
		if err != nil {
			return nil, err
		}
		return s.adminWorkLocked(id, identity.HasAdminPermission(principal.Role, "works.preview"))
	}
	s.mu.RUnlock()
	state, err := repository.LoadAdminWorkState(ctx, actor, id)
	if err != nil {
		return nil, repositoryReadError(err)
	}
	return &AdminWorkDetail{WorkDetail: WorkDetail{Work: state.Work, Book: state.Book, Document: state.Document, Video: state.Video, CardSet: state.CardSet, Series: state.Series}, Publication: state.Publication, RestorablePublicationID: state.RestorablePublicationID, PublicPublicationID: state.PublicPublicationID}, nil
}

func (s *Service) AdminSeriesContext(ctx context.Context, actor identity.Actor) ([]AdminSeriesRow, error) {
	s.mu.RLock()
	repository := s.adminContentStore
	s.mu.RUnlock()
	if repository != nil {
		rows, err := repository.LoadAdminSeries(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "works.read"); err != nil {
		return nil, err
	}
	return s.AdminSeries(), nil
}
