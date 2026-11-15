package community

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
)

type Repository interface {
	LoadPublications(context.Context, string, PublicationFilter) (*PublicationList, error)
	LoadPublicOverview(context.Context) (*PublicOverview, error)
	LoadKidsPublicationCandidates(context.Context) ([]editor.Publication, error)
	LoadPublication(context.Context, string, string) (*PublicationDetail, error)
	LoadPublicSeries(context.Context, string) (*SeriesPage, error)
	LoadFavoritePublications(context.Context, string) ([]PublicationCard, error)
	LoadReadingProgress(context.Context, string, string) (*ReadingProgress, error)
	LoadMyReports(context.Context, string, string) ([]Report, error)
	LoadPublicTopics(context.Context) ([]cms.Topic, error)
	LoadPublicTopic(context.Context, string) (*cms.Topic, []PublicationCard, error)
	LoadAdminPublication(context.Context, identity.Actor, string) (*editor.Publication, error)
	LoadAdminReviews(context.Context, identity.Actor, string) ([]admin.ReviewItem, error)
	LoadAdminReports(context.Context, identity.Actor, string) ([]Report, error)
}
