package cards

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type Repository interface {
	LoadCardProject(context.Context, string, string) (*Project, error)
	LoadCardThemes(context.Context) ([]Theme, error)
	LoadAdminCardThemes(context.Context, identity.Actor) ([]Theme, error)
	LoadCardThemeVersions(context.Context, identity.Actor, string) ([]ThemeVersion, error)
}
