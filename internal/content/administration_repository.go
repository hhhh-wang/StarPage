package content

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type AdministrationWorkState struct {
	WorkState
	Publication             *editor.Publication
	RestorablePublicationID string
	PublicPublicationID     string
}

type AdministrationSeries struct {
	Series    Series `json:"series"`
	Published int    `json:"published"`
	Drafts    int    `json:"drafts"`
}

type AdministrationRepository interface {
	LoadAdminWorks(context.Context, identity.Actor, string, string, string, bool) ([]Work, error)
	LoadAdminWorkState(context.Context, identity.Actor, string) (*AdministrationWorkState, error)
	LoadAdminSeries(context.Context, identity.Actor) ([]AdministrationSeries, error)
}
