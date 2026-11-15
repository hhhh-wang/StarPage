package ai

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type ProviderCatalog struct {
	Providers []Provider  `json:"providers"`
	Models    []ModelInfo `json:"models"`
}

type ConfigurationRepository interface {
	LoadAdminProviderCatalog(context.Context, identity.Actor) (*ProviderCatalog, error)
	LoadAdminCreativeCatalog(context.Context, identity.Actor) (*CreativeCatalog, error)
	LoadCreativeCatalog(context.Context, identity.Actor) (*CreativeCatalog, error)
	LoadAdminOfficialPresets(context.Context, identity.Actor) ([]Preset, error)
	LoadPresets(context.Context, identity.Actor) ([]Preset, error)
}
