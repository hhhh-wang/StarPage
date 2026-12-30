package cms

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/identity"
)

type ArticleQuery struct {
	Type, Query    string
	Page, PageSize int
}
type ArticlePage struct {
	Items    []Article `json:"items"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"pageSize"`
}
type AdminCatalog struct {
	Articles   []Article
	Banners    []Banner
	Activities []Activity
	FAQs       []FAQ
	Notices    []Notice
	Topics     []Topic
}

type Repository interface {
	LoadArticles(context.Context, ArticleQuery) (*ArticlePage, error)
	LoadArticle(context.Context, string) (*Article, error)
	LoadActivities(context.Context) ([]Activity, error)
	LoadActivity(context.Context, string) (*Activity, error)
	LoadFAQs(context.Context) ([]FAQ, error)
	LoadBanners(context.Context) ([]Banner, error)
	LoadNotices(context.Context) ([]Notice, error)
	LoadTopics(context.Context) ([]Topic, error)
	LoadTopic(context.Context, string) (*Topic, error)
	LoadAdminCatalog(context.Context, identity.Actor) (*AdminCatalog, error)
	LoadAdminArticle(context.Context, identity.Actor, string) (*Article, error)
	LoadAdminActivities(context.Context, identity.Actor) ([]Activity, error)
	LoadFeedback(context.Context, identity.Actor) ([]Feedback, error)
	LoadActivitySignups(context.Context, identity.Actor, string) ([]ActivitySignup, error)
	LoadActivitySubmissions(context.Context, identity.Actor, string) ([]ActivitySubmission, error)
	LoadUserActivitySignups(context.Context, identity.Actor) ([]ActivitySignup, error)
	LoadCompetition(context.Context, identity.Actor, string) (*CompetitionView, error)
}
