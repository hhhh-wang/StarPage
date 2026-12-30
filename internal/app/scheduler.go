package app

import (
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
)

// publishScheduledArticles promotes due CMS articles from "scheduled" to
// "published". The scheduler applies it inside the shared state commit boundary.
func (s *Service) publishScheduledArticles(now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	published := 0
	for _, article := range s.articles {
		if !article.Due(now) || s.articleSlugTakenLocked(article.ID, article.Slug) {
			continue
		}
		next := *article
		next.Publish(*article.ScheduledAt, now)
		s.recordArticleLocked(identity.Actor{DisplayName: "文章发布调度"}, article, &next, "admin.cms.article.publish", "定时发布文章")
		s.audits[0].ActorType = "system"
		published++
	}
	return published
}

// runScheduledBroadcasts is the notification side of the same scheduler tick.
// Keeping delivery in the scheduler means a restart still sends overdue
// messages, and commits status transitions before the next scheduler tick.
func (s *Service) runScheduledBroadcasts(now time.Time) int {
	return s.deliverScheduledBroadcasts(now)
}
