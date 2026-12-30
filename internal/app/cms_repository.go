package app

import (
	"context"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) MyActivitySignupsContext(ctx context.Context, actor identity.Actor) ([]cms.ActivitySignup, error) {
	if repository := s.cmsRepository(); repository != nil {
		rows, err := repository.LoadUserActivitySignups(ctx, actor)
		return rows, repositoryReadError(err)
	}
	if err := s.requireReadUser(actor); err != nil {
		return nil, err
	}
	return s.MyActivitySignups(actor.UserID), nil
}

func (s *Service) ActivityCompetitionContext(ctx context.Context, actor identity.Actor, activityID string) (*cms.CompetitionView, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadCompetition(ctx, actor, activityID)
		return result, repositoryReadError(err)
	}
	if actor.UserID != "" {
		if err := s.requireReadUser(actor); err != nil {
			return nil, err
		}
	}
	return s.ActivityCompetition(activityID, actor.UserID)
}

func (s *Service) cmsRepository() cms.Repository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cmsStore
}

func (s *Service) HomePageContext(ctx context.Context) (*HomePage, error) {
	result := s.HomePage()
	if repository := s.communityRepository(); repository != nil {
		overview, err := repository.LoadPublicOverview(ctx)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result.FeaturedWorks, result.Topics, result.Stats = overview.Publications.Items, overview.Publications.Topics, overview.Stats
		result.HeroImageURL = ""
		if len(result.FeaturedWorks) > 0 {
			result.HeroImageURL = result.FeaturedWorks[0].CoverURL
		}
	}
	if repository := s.cmsRepository(); repository != nil {
		var err error
		result.Banners, err = repository.LoadBanners(ctx)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		articles, err := s.ArticlesContext(ctx, "", "", 1, 3)
		if err != nil {
			return nil, err
		}
		result.LatestArticles = articles.Items
		result.Activities, err = repository.LoadActivities(ctx)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		featured := result.Activities[:0]
		for _, activity := range result.Activities {
			if activity.Featured {
				featured = append(featured, activity)
			}
		}
		result.Activities = featured
		if len(result.Activities) > 3 {
			result.Activities = result.Activities[:3]
		}
	}
	plans, err := s.PlansContext(ctx)
	if err != nil {
		return nil, err
	}
	result.Plans = plans
	return result, nil
}

func (s *Service) ArticlesContext(ctx context.Context, kind, query string, page, pageSize int) (*ArticleList, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadArticles(ctx, cms.ArticleQuery{Type: kind, Query: query, Page: page, PageSize: pageSize})
		if err != nil {
			return nil, repositoryReadError(err)
		}
		for i := range result.Items {
			sanitizePublicArticle(&result.Items[i], false)
		}
		return &ArticleList{Items: result.Items, Total: result.Total, Page: result.Page, PageSize: result.PageSize}, nil
	}
	return s.Articles(kind, query, page, pageSize), nil
}

func (s *Service) ArticleContext(ctx context.Context, slug string) (*cms.Article, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadArticle(ctx, slug)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		sanitizePublicArticle(result, true)
		return result, nil
	}
	return s.Article(slug)
}

func (s *Service) ActivitiesContext(ctx context.Context) ([]cms.Activity, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadActivities(ctx)
		return result, repositoryReadError(err)
	}
	return s.Activities(), nil
}

func (s *Service) ActivityContext(ctx context.Context, id string) (*cms.Activity, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadActivity(ctx, id)
		return result, repositoryReadError(err)
	}
	return s.Activity(id)
}

func (s *Service) FAQsContext(ctx context.Context) ([]cms.FAQ, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadFAQs(ctx)
		return result, repositoryReadError(err)
	}
	return s.FAQs(), nil
}

func (s *Service) NoticesContext(ctx context.Context) ([]cms.Notice, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadNotices(ctx)
		return result, repositoryReadError(err)
	}
	return s.Notices(), nil
}

func (s *Service) AdminCMSCatalogContext(ctx context.Context, actor identity.Actor) (*cms.AdminCatalog, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadAdminCatalog(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		for i := range result.Articles {
			sanitizeAdminArticle(&result.Articles[i])
		}
		return result, nil
	}
	return &cms.AdminCatalog{Articles: s.AdminArticles(actor), Banners: s.AdminBanners(actor), Activities: s.AdminActivities(actor), FAQs: s.AdminFAQs(actor), Notices: s.AdminNotices(actor), Topics: s.AdminTopics(actor)}, nil
}

func (s *Service) AdminArticleContext(ctx context.Context, actor identity.Actor, articleID string) (*cms.Article, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadAdminArticle(ctx, actor, articleID)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		sanitizeAdminArticle(result)
		return result, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.contentAdminActorLocked(actor, "cms.read"); err != nil {
		return nil, err
	}
	article := s.articles[articleID]
	if article == nil {
		return nil, apperr.NotFound("文章不存在")
	}
	return adminArticleView(article), nil
}

func (s *Service) AdminActivitiesContext(ctx context.Context, actor identity.Actor) ([]cms.Activity, error) {
	if repository := s.cmsRepository(); repository != nil {
		result, err := repository.LoadAdminActivities(ctx, actor)
		return result, repositoryReadError(err)
	}
	return s.AdminActivities(actor), nil
}

func (s *Service) AdminFeedbacksContext(ctx context.Context, actor identity.Actor, status string) ([]cms.Feedback, error) {
	if repository := s.cmsRepository(); repository != nil {
		rows, err := repository.LoadFeedback(ctx, actor)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]cms.Feedback, 0, len(rows))
		for _, value := range rows {
			if status == "" || status == "all" || value.Status == status {
				result = append(result, value)
			}
		}
		return result, nil
	}
	return s.AdminFeedbacks(status), nil
}

func (s *Service) AdminActivitySignupsContext(ctx context.Context, actor identity.Actor, activityID, status string) ([]cms.ActivitySignup, error) {
	if repository := s.cmsRepository(); repository != nil {
		rows, err := repository.LoadActivitySignups(ctx, actor, activityID)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]cms.ActivitySignup, 0, len(rows))
		for _, value := range rows {
			if status == "" || status == "all" || value.Status == status {
				result = append(result, value)
			}
		}
		return result, nil
	}
	return s.AdminActivitySignups(activityID, status), nil
}

func (s *Service) AdminActivitySubmissionsContext(ctx context.Context, actor identity.Actor, activityID, status string) ([]cms.ActivitySubmission, error) {
	if repository := s.cmsRepository(); repository != nil {
		rows, err := repository.LoadActivitySubmissions(ctx, actor, activityID)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		result := make([]cms.ActivitySubmission, 0, len(rows))
		for _, value := range rows {
			if status == "" || status == "all" || value.Status == status {
				result = append(result, value)
			}
		}
		return result, nil
	}
	return s.AdminActivitySubmissions(activityID, status), nil
}
