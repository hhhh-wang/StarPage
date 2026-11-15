package app

import (
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) contentAdminActorLocked(actor identity.Actor, permission string) (identity.Actor, error) {
	account := s.admins[actor.AdminID]
	if account == nil || account.Status != identity.StatusActive || !identity.HasAdminPermission(account.Role, permission) {
		return actor, apperr.Forbidden("当前管理员无此内容操作权限")
	}
	if _, err := s.currentAdminMFALocked(actor); err != nil {
		return actor, err
	}
	actor.Role, actor.DisplayName = account.Role, account.DisplayName
	return actor, nil
}

func publicationNewer(a, b *editor.Publication) bool {
	return b == nil || a.CreatedAt.After(b.CreatedAt) || a.CreatedAt.Equal(b.CreatedAt) && a.ID > b.ID
}

func (s *Service) restorablePublicationLocked(workID string) *editor.Publication {
	var target *editor.Publication
	for _, publication := range s.publications {
		if publication.WorkID == workID && publication.Status == "unpublished" && publication.PublishedAt != nil && publicationNewer(publication, target) {
			target = publication
		}
	}
	return target
}

func (s *Service) reviewTargetLocked(review *admin.ReviewItem) (*editor.Publication, *content.Work, error) {
	publication := s.publications[review.PublicationID]
	work := s.works[review.WorkID]
	if publication == nil || work == nil || work.DeletedAt != nil {
		return nil, nil, apperr.NotFound("作品或发布快照不存在")
	}
	if publication.WorkID != work.ID || publication.AuthorID != work.OwnerID {
		return nil, nil, apperr.Conflict("审核记录与作品归属不一致")
	}
	if review.Status != "pending" || publication.Status != content.StatusPending {
		return nil, nil, apperr.Conflict("快照已处理、撤回或被替代，请重新读取审核队列")
	}
	for _, other := range s.publications {
		if other.WorkID == work.ID && publicationNewer(other, publication) {
			return nil, nil, apperr.Conflict("已有更新的发布快照，请审核最新版本")
		}
	}
	return publication, work, nil
}

func (s *Service) retireReviewsLocked(workID, status, reason string, now time.Time) {
	for _, review := range s.reviews {
		if review.WorkID == workID && review.Status == "pending" {
			review.Status = status
			review.Reason = reason
			review.ReviewedAt = &now
		}
	}
}

func (s *Service) removePublicationsLocked(workID, status, reason string) {
	for _, publication := range s.publications {
		if publication.WorkID == workID && (publication.Status == content.StatusPublished || publication.Status == content.StatusPending) {
			publication.Status = status
			publication.ReviewNote = reason
		}
	}
	s.retireReviewsLocked(workID, "canceled", reason, time.Now().UTC())
}

func (s *Service) AdminPublication(publicationID string) (*editor.Publication, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	publication := s.publications[publicationID]
	if publication == nil {
		return nil, apperr.NotFound("发布快照不存在")
	}
	result := copyValue(*publication)
	return &result, nil
}

type AdminWorkDetail struct {
	WorkDetail
	Publication             *editor.Publication `json:"publication,omitempty"`
	RestorablePublicationID string              `json:"restorablePublicationId,omitempty"`
	PublicPublicationID     string              `json:"publicPublicationId,omitempty"`
}
