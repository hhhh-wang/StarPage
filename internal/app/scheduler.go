package app

import "time"

// publishScheduledArticles promotes due CMS articles from "scheduled" to
// "published". It runs inside the persistence loop so a restart still picks up
// overdue schedules on the first tick.
func (s *Service) publishScheduledArticles(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	published := 0
	for _, article := range s.articles {
		if article.Status != "scheduled" || article.ScheduledAt == nil {
			continue
		}
		if article.ScheduledAt.After(now) {
			continue
		}
		article.Status = "published"
		article.PublishedAt = *article.ScheduledAt
		article.ScheduledAt = nil
		article.UpdatedAt = now
		published++
	}
	if published > 0 {
		s.markDirtyLocked()
	}
	return published
}

// runScheduledBroadcasts is the notification side of the same scheduler tick.
// Keeping delivery in the scheduler means a restart still sends overdue
// messages, and status transitions are persisted by the normal dirty loop.
func (s *Service) runScheduledBroadcasts(now time.Time) int {
	return s.deliverScheduledBroadcasts(now)
}
