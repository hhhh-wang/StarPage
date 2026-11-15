package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func (s *Service) aiConfigurationRepository() ai.ConfigurationRepository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.aiConfigurationStore
}

func (s *Service) AdminProviderCatalogContext(ctx context.Context, actor identity.Actor) (*ai.ProviderCatalog, error) {
	if repository := s.aiConfigurationRepository(); repository != nil {
		catalog, err := repository.LoadAdminProviderCatalog(ctx, actor)
		return catalog, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "ai.read"); err != nil {
		return nil, err
	}
	providers, models := s.AdminProviders()
	return &ai.ProviderCatalog{Providers: providers, Models: models}, nil
}

func (s *Service) AdminCreativeCatalogContext(ctx context.Context, actor identity.Actor) (*ai.CreativeCatalog, error) {
	if repository := s.aiConfigurationRepository(); repository != nil {
		catalog, err := repository.LoadAdminCreativeCatalog(ctx, actor)
		return catalog, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "ai.read"); err != nil {
		return nil, err
	}
	return s.AdminCreativeCatalog(), nil
}

func (s *Service) CreativeCatalogContext(ctx context.Context, actor identity.Actor) (*ai.CreativeCatalog, error) {
	if repository := s.aiConfigurationRepository(); repository != nil {
		catalog, err := repository.LoadCreativeCatalog(ctx, actor)
		return catalog, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return &ai.CreativeCatalog{Voices: s.Voices(), Music: s.MusicLibrary(), Styles: s.Styles()}, nil
}

func (s *Service) AdminOfficialPresetsContext(ctx context.Context, actor identity.Actor) ([]ai.Preset, error) {
	if repository := s.aiConfigurationRepository(); repository != nil {
		rows, err := repository.LoadAdminOfficialPresets(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.RequireAdminPermission(actor, "ai.read"); err != nil {
		return nil, err
	}
	return s.AdminOfficialPresets(), nil
}

func (s *Service) PresetsContext(ctx context.Context, actor identity.Actor) ([]ai.Preset, error) {
	if repository := s.aiConfigurationRepository(); repository != nil {
		rows, err := repository.LoadPresets(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return s.Presets(actor.UserID), nil
}
