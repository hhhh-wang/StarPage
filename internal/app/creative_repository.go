package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/video"
)

func (s *Service) GetVideoProjectContext(ctx context.Context, userID, workID string) (*video.Project, error) {
	s.mu.RLock()
	repository := s.videoStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadVideoProject(ctx, userID, workID)
		return result, repositoryReadError(err)
	}
	return s.cachedVideoProject(userID, workID)
}

func (s *Service) GetCardSetContext(ctx context.Context, userID, workID string) (*cards.Project, error) {
	s.mu.RLock()
	repository := s.cardStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadCardProject(ctx, userID, workID)
		return result, repositoryReadError(err)
	}
	return s.cachedCardProject(userID, workID)
}

func (s *Service) CardThemesContext(ctx context.Context) ([]cards.Theme, error) {
	s.mu.RLock()
	repository := s.cardStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadCardThemes(ctx)
		return result, repositoryReadError(err)
	}
	return s.CardThemes(), nil
}

func (s *Service) AdminCardThemesContext(ctx context.Context, actor identity.Actor) ([]cards.Theme, error) {
	s.mu.RLock()
	repository := s.cardStore
	_, err := s.contentAdminActorLocked(actor, "ai.read")
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadAdminCardThemes(ctx, actor)
		return result, repositoryReadError(err)
	}
	if err != nil {
		return nil, err
	}
	return s.AdminCardThemes(), nil
}

func (s *Service) CardThemeVersionsContext(ctx context.Context, actor identity.Actor, themeID string) ([]cards.ThemeVersion, error) {
	s.mu.RLock()
	repository := s.cardStore
	_, err := s.contentAdminActorLocked(actor, "ai.read")
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadCardThemeVersions(ctx, actor, themeID)
		return result, repositoryReadError(err)
	}
	if err != nil {
		return nil, err
	}
	return s.CardThemeVersions(themeID)
}
