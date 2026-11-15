package app

import (
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) orgVisibleMembersLocked(actor identity.Actor) map[string]bool {
	visible := s.orgVisibleUserIDsLocked(actor)
	users := map[string]bool{}
	for _, member := range s.orgMembers {
		if member == nil || member.OrganizationID != actor.OrganizationID || member.Status != identity.StatusActive || visible != nil && (!visible[member.UserID] || member.Role == identity.RoleTeacher && member.UserID != actor.UserID) {
			continue
		}
		user := s.users[member.UserID]
		if user == nil || user.Status != identity.StatusActive || user.DeletedAt != nil || user.OrganizationID != actor.OrganizationID || user.Role != member.Role || user.Role != identity.RoleStudent && user.Role != identity.RoleTeacher {
			continue
		}
		users[user.ID] = true
	}
	return users
}

func (s *Service) orgWorkVisibleLocked(actor identity.Actor, work *content.Work) bool {
	return work != nil && work.DeletedAt == nil && s.orgVisibleMembersLocked(actor)[work.OwnerID]
}

func (s *Service) OrgWorkPreview(actor identity.Actor, workID string) (*WorkDetail, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	actor, err := s.orgActorLocked(actor, "works.read")
	if err != nil {
		return nil, err
	}
	work := s.works[workID]
	if !s.orgWorkVisibleLocked(actor, work) {
		return nil, apperr.NotFound("校内作品不存在或当前账号无预览权限")
	}
	result := &WorkDetail{Work: copyValue(*work)}
	if book := s.books[workID]; book != nil {
		value := copyValue(*book)
		result.Book = &value
	}
	if document := s.documents[workID]; document != nil && document.WorkID == workID {
		value := copyValue(*document)
		result.Document = &value
	}
	if video := s.videos[workID]; video != nil && video.OwnerID == work.OwnerID {
		value := copyValue(*video)
		result.Video = &value
	}
	if cardSet := s.cardProjectLocked(workID); cardSet != nil && cardSet.Set.OwnerID == work.OwnerID {
		value := cardProjectCopy(*cardSet)
		result.CardSet = &value
	}
	return result, nil
}
