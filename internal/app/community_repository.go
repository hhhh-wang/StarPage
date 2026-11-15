package app

import (
	"context"
	"sort"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func (s *Service) communityRepository() community.Repository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.communityStore
}

func (s *Service) ListPublicationsContext(ctx context.Context, viewerID string, filter PublicationFilter) (*PublicationList, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadPublications(ctx, viewerID, filter)
		return result, repositoryReadError(err)
	}
	return s.ListPublications(viewerID, filter), nil
}

func (s *Service) GetPublicationContext(ctx context.Context, viewerID, id string) (*PublicationDetail, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadPublication(ctx, viewerID, id)
		return result, repositoryReadError(err)
	}
	return s.GetPublication(viewerID, id)
}

func (s *Service) SeriesPageContext(ctx context.Context, id string) (map[string]any, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadPublicSeries(ctx, id)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return map[string]any{"series": result.Series, "items": result.Items, "total": result.Total}, nil
	}
	return s.SeriesPage(id)
}

func (s *Service) FavoritePublicationsContext(ctx context.Context, userID string) ([]PublicationCard, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadFavoritePublications(ctx, userID)
		return result, repositoryReadError(err)
	}
	return s.FavoritePublications(userID), nil
}

func (s *Service) ReadingProgressContext(ctx context.Context, userID, id string) (*ReadingProgress, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadReadingProgress(ctx, userID, id)
		return result, repositoryReadError(err)
	}
	return s.GetReadingProgress(userID, id)
}

func (s *Service) MyReportsContext(ctx context.Context, userID, id string) ([]community.Report, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadMyReports(ctx, userID, id)
		return result, repositoryReadError(err)
	}
	return s.MyReports(userID, id), nil
}

func (s *Service) PublicTopicsContext(ctx context.Context) ([]cms.Topic, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadPublicTopics(ctx)
		return result, repositoryReadError(err)
	}
	return s.PublicTopics(), nil
}

func (s *Service) PublicTopicContext(ctx context.Context, id string) (*cms.Topic, []PublicationCard, error) {
	if repository := s.communityRepository(); repository != nil {
		result, cards, err := repository.LoadPublicTopic(ctx, id)
		return result, cards, repositoryReadError(err)
	}
	return s.PublicTopic(id)
}

func (s *Service) AdminPublicationContext(ctx context.Context, actor identity.Actor, id string) (*editor.Publication, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadAdminPublication(ctx, actor, id)
		return result, repositoryReadError(err)
	}
	if err := s.checkCommunityAdmin(actor, "works.preview"); err != nil {
		return nil, err
	}
	return s.AdminPublication(id)
}

func (s *Service) AdminReviewsContext(ctx context.Context, actor identity.Actor, status string) ([]admin.ReviewItem, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadAdminReviews(ctx, actor, status)
		return result, repositoryReadError(err)
	}
	if err := s.checkCommunityAdmin(actor, "reviews.read"); err != nil {
		return nil, err
	}
	return s.AdminReviews(status), nil
}

func (s *Service) AdminReportsContext(ctx context.Context, actor identity.Actor, status string) ([]community.Report, error) {
	if repository := s.communityRepository(); repository != nil {
		result, err := repository.LoadAdminReports(ctx, actor, status)
		return result, repositoryReadError(err)
	}
	if err := s.checkCommunityAdmin(actor, "reports.read"); err != nil {
		return nil, err
	}
	return s.AdminReports(status), nil
}

func (s *Service) checkCommunityAdmin(actor identity.Actor, permission string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, err := s.contentAdminActorLocked(actor, permission)
	return err
}

func (s *Service) KidsHomeContext(ctx context.Context) (map[string]any, error) {
	result := s.KidsHome()
	if repository := s.communityRepository(); repository != nil {
		values, err := repository.LoadKidsPublicationCandidates(ctx)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		cards := []PublicationCard{}
		for _, publication := range values {
			risk, _ := assessRiskForUser(&identity.User{KidMode: true}, publication.Title+" "+publication.Summary+" "+pageText(publication.Pages))
			if risk == "low" {
				cards = append(cards, PublicationCard{PublicationSummary: publicationSummary(&publication)})
			}
		}
		sort.Slice(cards, func(i, j int) bool { return newerPublication(cards[i], cards[j]) })
		if len(cards) > 6 {
			cards = cards[:6]
		}
		result["works"] = cards
	}
	if repository := s.educationRepository(); repository != nil {
		courses, err := repository.LoadPublicCourses(ctx, education.CourseQuery{})
		if err != nil {
			return nil, repositoryReadError(err)
		}
		if len(courses) > 4 {
			courses = courses[:4]
		}
		result["courses"] = courses
	}
	return result, nil
}
