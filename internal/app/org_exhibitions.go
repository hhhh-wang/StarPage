package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type OrgExhibitionInput = education.InstitutionExhibitionInput

func (s *Service) OrgExhibitions(actor identity.Actor) []education.OrgExhibition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.OrgExhibition, 0)
	actor, err := s.orgActorLocked(actor, "works.read")
	if err != nil {
		return result
	}
	visible := s.orgVisibleMembersLocked(actor)
	for _, exhibition := range s.orgExhibitions {
		if exhibition != nil && exhibition.OrganizationID == actor.OrganizationID {
			view := copyValue(*exhibition)
			if actor.Role == identity.RoleTeacher {
				view.WorkIDs = []string{}
				for _, id := range exhibition.WorkIDs {
					work := s.works[id]
					if work != nil && work.DeletedAt == nil && visible[work.OwnerID] {
						view.WorkIDs = append(view.WorkIDs, id)
					}
				}
				if len(view.WorkIDs) == 0 {
					continue
				}
				view.CoverURL = s.works[view.WorkIDs[0]].CoverURL
			}
			result = append(result, view)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Sort != result[j].Sort {
			return result[i].Sort < result[j].Sort
		}
		return result[i].StartAt.After(result[j].StartAt)
	})
	return result
}

func (s *Service) upsertOrgExhibitionMemory(actor identity.Actor, exhibitionID string, input OrgExhibitionInput) (*education.OrgExhibition, error) {
	var err error
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgInputDigest(input)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "works.write")
	if err != nil {
		return nil, err
	}
	if exhibitionID == "" {
		if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "exhibition.create", digest); operationErr != nil {
			return nil, operationErr
		} else if operation != nil {
			exhibition := s.orgExhibitions[operation.ResourceID]
			if exhibition == nil || exhibition.OrganizationID != actor.OrganizationID {
				return nil, apperr.Conflict("原展映创建已完成，但当前记录不可读")
			}
			result := copyValue(*exhibition)
			return &result, nil
		}
	}
	now := time.Now().UTC()
	exhibition := s.orgExhibitions[exhibitionID]
	if exhibitionID != "" && (exhibition == nil || exhibition.OrganizationID != actor.OrganizationID) {
		return nil, apperr.NotFound("校内展映不存在")
	}
	workIDs, usageErr := s.normalizeExhibitionWorksLocked(actor.OrganizationID, input.WorkIDs)
	if usageErr != nil {
		return nil, usageErr
	}
	action := "org.exhibition.update"
	before := map[string]any{}
	if exhibition == nil {
		exhibition = &education.OrgExhibition{
			ID: idgen.New("exh"), OrganizationID: actor.OrganizationID,
			CreatedBy: firstNonEmpty(actor.DisplayName, actor.AdminID), CreatedAt: now,
		}
		action = "org.exhibition.create"
	} else {
		before = map[string]any{"title": exhibition.Title, "status": exhibition.Status, "workCount": len(exhibition.WorkIDs)}
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, exhibition.UpdatedAt) {
		return nil, apperr.Conflict("展映已被修改，请重新读取后核对")
	}
	input.WorkIDs = workIDs
	next, err := education.PrepareInstitutionExhibition(*exhibition, input, now)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if next.CoverURL == "" && len(workIDs) > 0 {
		if work := s.works[workIDs[0]]; work != nil {
			next.CoverURL = work.CoverURL
		}
	}
	s.orgExhibitions[next.ID] = &next
	s.auditChangeLocked(actor, action, "org_exhibition", next.ID, "保存校内展映《"+next.Title+"》",
		before, map[string]any{"title": next.Title, "status": next.Status, "workCount": len(next.WorkIDs)})
	if exhibitionID == "" {
		s.recordOrgOperationLocked(actor, input.RequestKey, "exhibition.create", digest, next.ID, "", 0)
	}
	s.markDirtyLocked()
	result := copyValue(next)
	return &result, nil
}

func (s *Service) deleteOrgExhibitionMemory(actor identity.Actor, exhibitionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.orgActorLocked(actor, "works.write")
	if err != nil {
		return err
	}
	exhibition := s.orgExhibitions[exhibitionID]
	if exhibition == nil || exhibition.OrganizationID != actor.OrganizationID {
		return apperr.NotFound("校内展映不存在")
	}
	delete(s.orgExhibitions, exhibitionID)
	s.auditLocked(actor, "org.exhibition.delete", "org_exhibition", exhibitionID, "删除校内展映《"+exhibition.Title+"》")
	s.markDirtyLocked()
	return nil
}

func (s *Service) normalizeExhibitionWorksLocked(organizationID string, values []string) ([]string, error) {
	memberUsers := map[string]bool{}
	for _, member := range s.orgMembers {
		if member != nil && member.OrganizationID == organizationID && member.Status == identity.StatusActive && s.users[member.UserID] != nil && s.users[member.UserID].OrganizationID == organizationID && s.users[member.UserID].Role == member.Role && s.users[member.UserID].Status == identity.StatusActive {
			memberUsers[member.UserID] = true
		}
	}
	result := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		workID := strings.TrimSpace(value)
		if workID == "" || seen[workID] {
			continue
		}
		work := s.works[workID]
		if work == nil || work.DeletedAt != nil || !memberUsers[work.OwnerID] {
			return nil, apperr.BadRequest(fmt.Sprintf("作品 %s 不属于当前机构或已删除", workID))
		}
		seen[workID] = true
		result = append(result, workID)
	}
	if len(result) == 0 {
		return nil, apperr.BadRequest("展映至少选择一部校内作品")
	}
	if len(result) > 50 {
		return nil, apperr.BadRequest("单次展映最多选择 50 部作品")
	}
	return result, nil
}
