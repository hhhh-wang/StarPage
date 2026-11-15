package app

import (
	"context"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
)

type RuntimeMetrics = admin.RuntimeMetrics

func (s *Service) RuntimeMetrics() RuntimeMetrics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	metrics := RuntimeMetrics{GeneratedAt: now, JobsByStatus: map[string]int{}, JobsByCapability: map[string]int{}, JobsByProvider: map[string]int{}, AuditEntries: len(s.audits)}
	for _, user := range s.users {
		if user == nil || user.DeletedAt != nil || user.CreatedAt.After(now) {
			continue
		}
		metrics.Users++
		if user.Status == "active" {
			metrics.ActiveUsers++
		}
	}
	for _, work := range s.works {
		if work != nil && work.DeletedAt == nil && !work.CreatedAt.After(now) {
			metrics.Works++
		}
	}
	for _, publication := range s.publications {
		if publication != nil && s.publicationVisibleLocked(publication) {
			metrics.Publications++
		}
	}
	for _, asset := range s.assets {
		if asset != nil && asset.Status != "deleted" {
			metrics.Assets++
		}
	}
	for _, review := range s.reviews {
		if review != nil && review.Status == "pending" {
			metrics.PendingReviews++
		}
	}
	for _, item := range s.moderation {
		if item != nil && item.Status == "pending" {
			metrics.PendingModerations++
		}
	}
	for _, job := range s.jobsByID {
		if job == nil || job.CreatedAt.After(now) {
			continue
		}
		metrics.JobsByStatus[job.Status]++
		metrics.JobsByCapability[job.Capability]++
		metrics.JobsByProvider[firstNonEmpty(job.Provider, "unknown")]++
		if job.Status == ai.JobFailed {
			metrics.FailedJobs++
		}
		if job.DeadLetter {
			metrics.DeadLetterJobs++
		}
		if job.Attempts > 1 {
			metrics.RetriedJobs++
		}
		if job.Status == ai.JobQueued {
			metrics.QueueDepth++
		}
		if (job.Status == ai.JobQueued || job.Status == ai.JobRunning) && !job.CreatedAt.IsZero() && job.CreatedAt.Before(now.Add(-10*time.Minute)) {
			metrics.StuckJobs++
		}
	}
	for _, account := range s.accounts {
		if account != nil {
			metrics.PointsBalance += account.Balance
			metrics.PointsHeld += account.Held
		}
	}
	for _, provider := range s.providers {
		if provider != nil && provider.CircuitState == "open" {
			metrics.OpenCircuits++
		}
	}
	return metrics
}

func (s *Service) RuntimeMetricsContext(ctx context.Context) (*RuntimeMetrics, error) {
	s.mu.RLock()
	repository := s.statisticsStore
	s.mu.RUnlock()
	if repository != nil {
		result, err := repository.LoadRuntimeMetrics(ctx)
		return result, repositoryReadError(err)
	}
	result := s.RuntimeMetrics()
	return &result, nil
}
