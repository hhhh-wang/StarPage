package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type OrgExhibitionInput struct {
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CoverURL    string    `json:"coverUrl"`
	WorkIDs     []string  `json:"workIds"`
	StartAt     time.Time `json:"startAt"`
	EndAt       time.Time `json:"endAt"`
	Status      string    `json:"status"`
	Sort        int       `json:"sort"`
}

func (s *Service) OrgExhibitions(actor identity.Actor) []education.OrgExhibition {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.OrgExhibition, 0)
	for _, exhibition := range s.orgExhibitions {
		if exhibition.OrganizationID == actor.OrganizationID {
			result = append(result, copyValue(*exhibition))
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

func (s *Service) UpsertOrgExhibition(actor identity.Actor, exhibitionID string, input OrgExhibitionInput) (*education.OrgExhibition, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无展映编排权限")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 80 {
		return nil, apperr.BadRequest("展映标题需为 1-80 个字符")
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "draft"
	}
	if status != "draft" && status != "published" && status != "archived" {
		return nil, apperr.BadRequest("展映状态需为 draft、published 或 archived")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	exhibition := s.orgExhibitions[exhibitionID]
	if exhibitionID != "" && (exhibition == nil || exhibition.OrganizationID != actor.OrganizationID) {
		return nil, apperr.NotFound("校内展映不存在")
	}
	workIDs, usageErr := s.normalizeExhibitionWorksLocked(actor.OrganizationID, input.WorkIDs)
	if usageErr != nil {
		return nil, usageErr
	}
	startAt, endAt := input.StartAt, input.EndAt
	if startAt.IsZero() {
		startAt = now
	}
	if endAt.IsZero() {
		endAt = startAt.AddDate(0, 0, 7)
	}
	if !endAt.After(startAt) {
		return nil, apperr.BadRequest("展映结束时间必须晚于开始时间")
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
	exhibition.Title = title
	exhibition.Description = truncateRunes(strings.TrimSpace(input.Description), 500)
	exhibition.WorkIDs = workIDs
	exhibition.CoverURL = strings.TrimSpace(input.CoverURL)
	if exhibition.CoverURL == "" && len(workIDs) > 0 {
		if work := s.works[workIDs[0]]; work != nil {
			exhibition.CoverURL = work.CoverURL
		}
	}
	exhibition.StartAt = startAt
	exhibition.EndAt = endAt
	exhibition.Status = status
	exhibition.Sort = input.Sort
	exhibition.UpdatedAt = now
	s.orgExhibitions[exhibition.ID] = exhibition
	s.auditChangeLocked(actor, action, "org_exhibition", exhibition.ID, "保存校内展映《"+exhibition.Title+"》",
		before, map[string]any{"title": exhibition.Title, "status": exhibition.Status, "workCount": len(exhibition.WorkIDs)})
	s.markDirtyLocked()
	result := copyValue(*exhibition)
	return &result, nil
}

func (s *Service) DeleteOrgExhibition(actor identity.Actor, exhibitionID string) error {
	if !identity.OrgRoleCanManage(actor.Role) {
		return apperr.Forbidden("当前机构角色无展映编排权限")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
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
		if member.OrganizationID == organizationID && member.Status == identity.StatusActive {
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
