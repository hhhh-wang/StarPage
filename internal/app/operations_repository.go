package app

import (
	"context"
	"strings"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) operationsRepository() admin.OperationsRepository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.operationsStore
}

func (s *Service) RequireAdminPermission(actor identity.Actor, permission string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, err := s.contentAdminActorLocked(actor, permission)
	return err
}

func (s *Service) SettingsContext(ctx context.Context) (SiteSettings, error) {
	if repository := s.operationsRepository(); repository != nil {
		value, err := repository.LoadSettings(ctx)
		if err != nil {
			return SiteSettings{}, repositoryReadError(err)
		}
		return *value, nil
	}
	return s.Settings(), nil
}

func (s *Service) PublicSettingsContext(ctx context.Context) (map[string]any, error) {
	settings, err := s.SettingsContext(ctx)
	if err != nil {
		return nil, err
	}
	return publicSettingsView(settings), nil
}

func (s *Service) AuditsContext(ctx context.Context, actor identity.Actor, prefix string) ([]admin.AuditLog, error) {
	if repository := s.operationsRepository(); repository != nil {
		values, err := repository.LoadAuditLogs(ctx, actor, prefix)
		return values, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "audit.read"); err != nil {
		return nil, err
	}
	return s.Audits(prefix), nil
}

func (s *Service) FeatureFlagsContext(ctx context.Context, actor identity.Actor) ([]admin.FeatureFlag, error) {
	if repository := s.operationsRepository(); repository != nil {
		values, err := repository.LoadFeatureFlags(ctx, actor)
		return values, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "audit.read"); err != nil {
		return nil, err
	}
	return s.FeatureFlags(), nil
}

func (s *Service) OrgAuditContext(ctx context.Context, actor identity.Actor) ([]any, error) {
	if repository := s.operationsRepository(); repository != nil {
		values, err := repository.LoadOrgAuditLogs(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]any, 0, len(values))
		for _, value := range values {
			result = append(result, value)
		}
		return result, nil
	}
	if err := s.RequireOrgPermission(actor, "audit.read"); err != nil {
		return nil, err
	}
	return s.OrgAudit(actor), nil
}

func (s *Service) NotificationsContext(ctx context.Context, userID string) ([]identity.Notification, error) {
	s.mu.RLock()
	repository := s.notificationStore
	s.mu.RUnlock()
	if repository != nil {
		values, err := repository.LoadNotifications(ctx, userID)
		return values, repositoryReadError(err)
	}
	s.mu.RLock()
	_, err := s.currentUserLocked(userID)
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	return s.Notifications(userID), nil
}

func (s *Service) AdminNotificationTemplatesContext(ctx context.Context, actor identity.Actor) ([]NotificationTemplate, error) {
	s.mu.RLock()
	repository := s.notificationStore
	s.mu.RUnlock()
	if repository != nil {
		values, err := repository.LoadNotificationTemplates(ctx, actor)
		return values, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "cms.read"); err != nil {
		return nil, err
	}
	return s.AdminNotificationTemplates(), nil
}

func (s *Service) AdminBroadcastsContext(ctx context.Context, actor identity.Actor) ([]NotificationBroadcast, error) {
	s.mu.RLock()
	repository := s.notificationStore
	s.mu.RUnlock()
	if repository != nil {
		values, err := repository.LoadNotificationBroadcasts(ctx, actor)
		return values, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "cms.read"); err != nil {
		return nil, err
	}
	return s.AdminBroadcasts(), nil
}

func (s *Service) AdminExportJobsContext(ctx context.Context, actor identity.Actor, status string) ([]admin.ExportJob, error) {
	if repository := s.operationsRepository(); repository != nil {
		values, err := repository.LoadExportJobs(ctx, actor, strings.ToLower(strings.TrimSpace(status)))
		return values, repositoryReadError(err)
	}
	return s.AdminExportJobs(actor, status)
}

func (s *Service) AdminExportJobContext(ctx context.Context, actor identity.Actor, id string) (*admin.ExportJob, error) {
	if repository := s.operationsRepository(); repository != nil {
		value, err := repository.LoadExportJob(ctx, actor, id)
		return value, repositoryReadError(err)
	}
	return s.AdminExportJob(actor, id)
}

func (s *Service) OrgOperationContext(ctx context.Context, actor identity.Actor, key string) (*orgadmin.Operation, error) {
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	s.mu.RLock()
	repository := s.orgOperationStore
	s.mu.RUnlock()
	if repository != nil {
		value, err := repository.LoadOperation(ctx, actor, key)
		return value, repositoryReadError(err)
	}
	return s.OrgOperation(actor, key)
}

func (s *Service) ModerationItemsContext(ctx context.Context, actor identity.Actor, status string) ([]admin.ModerationItem, error) {
	if repository := s.operationsRepository(); repository != nil {
		rows, err := repository.LoadModerationItems(ctx, actor, status)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "reviews.read"); err != nil {
		return nil, err
	}
	return s.ModerationItems(status), nil
}

func (s *Service) AdminTagsContext(ctx context.Context, actor identity.Actor) ([]admin.TagDefinition, error) {
	if repository := s.operationsRepository(); repository != nil {
		rows, err := repository.LoadTags(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "cms.read"); err != nil {
		return nil, err
	}
	return s.AdminTags(), nil
}

func (s *Service) AdminTagSuggestedWorksContext(ctx context.Context, actor identity.Actor, tagID string, limit int) ([]content.Work, error) {
	if repository := s.operationsRepository(); repository != nil {
		rows, err := repository.LoadTagSuggestedWorks(ctx, actor, tagID, limit)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "cms.read"); err != nil {
		return nil, err
	}
	return s.AdminTagSuggestedWorks(tagID, limit)
}
