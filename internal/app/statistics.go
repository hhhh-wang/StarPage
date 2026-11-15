package app

import (
	"context"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/database"
)

func (s *Service) statisticsInputLocked() admin.StatisticsInput {
	input := admin.StatisticsInput{Now: time.Now().UTC()}
	for id, user := range s.users {
		if user == nil {
			continue
		}
		input.Users = append(input.Users, admin.UserFact{ID: id, CreatedAt: user.CreatedAt, Deleted: user.DeletedAt != nil})
	}
	for id, work := range s.works {
		if work == nil {
			continue
		}
		published := false
		for _, publication := range s.publications {
			if publication != nil && publication.WorkID == id && publication.AuthorID == work.OwnerID && s.publicationVisibleLocked(publication) {
				published = true
				break
			}
		}
		input.Works = append(input.Works, admin.WorkFact{ID: id, OwnerID: work.OwnerID, CreatedAt: work.CreatedAt, Deleted: work.DeletedAt != nil, Published: published})
	}
	for id, job := range s.jobsByID {
		if job == nil {
			continue
		}
		input.Jobs = append(input.Jobs, admin.JobFact{ID: id, OwnerID: job.OwnerID, Capability: job.Capability, Provider: job.Provider, Status: job.Status, Cost: job.Cost, CostMicros: job.CostMicros, CreatedAt: job.CreatedAt, StartedAt: job.StartedAt, CompletedAt: job.CompletedAt})
	}
	for _, order := range s.orders {
		if order != nil {
			input.Orders = append(input.Orders, admin.OrderFact{UserID: order.UserID, Status: order.Status, AmountCents: order.AmountCents, CreatedAt: order.CreatedAt, PaidAt: order.PaidAt})
		}
	}
	for _, entry := range s.ledger {
		if entry != nil {
			input.Ledger = append(input.Ledger, billing.LedgerEntry(*entry))
		}
	}
	for _, event := range s.userEvents {
		if event != nil {
			input.Events = append(input.Events, *event)
		}
	}
	for _, audit := range s.audits {
		if audit != nil {
			input.RecentAudits = append(input.RecentAudits, *audit)
		}
	}
	for _, review := range s.reviews {
		if review != nil && review.Status == "pending" && !review.SubmittedAt.After(input.Now) {
			input.PendingReviews++
		}
	}
	for _, report := range s.reports {
		if report != nil && (report.Status == "pending" || report.Status == "processing") && !report.CreatedAt.After(input.Now) {
			input.OpenReports++
		}
	}
	return input
}

func (s *Service) AdminDashboard() (*admin.Dashboard, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return admin.BuildDashboard(s.statisticsInputLocked())
}

func (s *Service) AdminAnalytics() (*admin.AnalyticsReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return admin.BuildAnalytics(s.statisticsInputLocked())
}

func (s *Service) AdminDashboardContext(ctx context.Context, actor identity.Actor) (map[string]any, error) {
	s.mu.RLock()
	repository := s.statisticsStore
	if repository == nil {
		principal, err := s.contentAdminActorLocked(actor, "dashboard.view")
		if err != nil {
			s.mu.RUnlock()
			return nil, err
		}
		input := s.statisticsInputLocked()
		s.mu.RUnlock()
		dashboard, err := admin.BuildDashboard(input)
		if err != nil {
			return nil, repositoryReadError(err)
		}
		return admin.DashboardView(dashboard, func(permission string) bool { return identity.HasAdminPermission(principal.Role, permission) }), nil
	}
	s.mu.RUnlock()
	result, err := repository.LoadAdminDashboard(ctx, actor)
	return result, repositoryReadError(err)
}

func (s *Service) AdminAnalyticsContext(ctx context.Context, actor identity.Actor) (*admin.AnalyticsReport, error) {
	s.mu.RLock()
	repository := s.statisticsStore
	if repository == nil {
		_, err := s.contentAdminActorLocked(actor, "billing.read")
		if err != nil {
			s.mu.RUnlock()
			return nil, err
		}
		input := s.statisticsInputLocked()
		s.mu.RUnlock()
		result, err := admin.BuildAnalytics(input)
		return result, repositoryReadError(err)
	}
	s.mu.RUnlock()
	result, err := repository.LoadAdminAnalytics(ctx, actor)
	return result, repositoryReadError(err)
}

func statisticsExportError(err error) error {
	if err == nil {
		return nil
	}
	var business *apperr.Error
	if errors.As(err, &business) {
		return err
	}
	if errors.Is(err, database.ErrStateConflict) {
		return apperr.Conflict("统计来源已在其他窗口更新，请重新查询")
	}
	return apperr.WithCause(apperr.CommitUnconfirmed(), err)
}
