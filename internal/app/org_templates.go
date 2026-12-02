package app

import (
	"fmt"
	"math"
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

type OrgTemplateInput = education.InstitutionTemplateInput

func (s *Service) OrgTemplates(actor identity.Actor, query, status string) []education.OrgTemplate {
	query = strings.ToLower(strings.TrimSpace(query))
	status = strings.ToLower(strings.TrimSpace(status))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.OrgTemplate, 0)
	actor, err := s.orgActorLocked(actor, "courses.read")
	if err != nil {
		return result
	}
	for _, template := range s.orgTemplates {
		if template == nil || template.OrganizationID != actor.OrganizationID || actor.Role == identity.RoleTeacher && template.Status != "published" {
			continue
		}
		if status != "" && status != "all" && template.Status != status {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(template.Title+" "+template.Subject+" "+template.Summary+" "+strings.Join(template.Tags, " ")), query) {
			continue
		}
		result = append(result, copyValue(*template))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].UpdatedAt.After(result[j].UpdatedAt) })
	return result
}

func (s *Service) upsertOrgTemplateMemory(actor identity.Actor, templateID string, input OrgTemplateInput) (*education.OrgTemplate, error) {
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
	actor, err = s.orgActorLocked(actor, "courses.write")
	if err != nil {
		return nil, err
	}
	if templateID == "" {
		if operation, operationErr := s.orgOperationLocked(actor, input.RequestKey, "template.create", digest); operationErr != nil {
			return nil, operationErr
		} else if operation != nil {
			template := s.orgTemplates[operation.ResourceID]
			if template == nil || template.OrganizationID != actor.OrganizationID {
				return nil, apperr.Conflict("原模板创建已完成，但当前记录不可读")
			}
			result := copyValue(*template)
			return &result, nil
		}
	}
	now := time.Now().UTC()
	template := s.orgTemplates[templateID]
	action := "org.template.update"
	before := map[string]any{}
	if templateID != "" && (template == nil || template.OrganizationID != actor.OrganizationID) {
		return nil, apperr.NotFound("教学内容模板不存在")
	}
	if template == nil {
		template = &education.OrgTemplate{
			ID: idgen.New("tpl"), OrganizationID: actor.OrganizationID,
			CreatedBy: firstNonEmpty(actor.DisplayName, actor.AdminID), CreatedAt: now,
		}
		action = "org.template.create"
	} else {
		before = map[string]any{"title": template.Title, "type": template.Type, "status": template.Status}
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, template.UpdatedAt) {
		return nil, apperr.Conflict("模板已被修改，请重新读取后核对")
	}
	next, err := education.PrepareInstitutionTemplate(*template, input, now)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.orgTemplates[next.ID] = &next
	s.auditChangeLocked(actor, action, "org_template", next.ID, "保存教学内容模板《"+next.Title+"》",
		before, map[string]any{"title": next.Title, "type": next.Type, "status": next.Status})
	if templateID == "" {
		s.recordOrgOperationLocked(actor, input.RequestKey, "template.create", digest, next.ID, "", 0)
	}
	s.markDirtyLocked()
	result := copyValue(next)
	return &result, nil
}

func (s *Service) UseOrgTemplate(actor identity.Actor, templateID string) (*education.OrgTemplate, error) {
	return s.UseOrgTemplateWithKey(actor, templateID, "")
}

func (s *Service) useOrgTemplateMemory(actor identity.Actor, templateID, requestKey string) (*education.OrgTemplate, error) {
	key, err := orgadmin.ValidateRequestKey(requestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	digest, err := orgInputDigest(templateID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "courses.read")
	if err != nil {
		return nil, err
	}
	template := s.orgTemplates[templateID]
	if template == nil || template.OrganizationID != actor.OrganizationID || template.Status != "published" {
		return nil, apperr.NotFound("教学内容模板不存在或未发布")
	}
	if operation, operationErr := s.orgOperationLocked(actor, key, "template.use", digest); operationErr != nil {
		return nil, operationErr
	} else if operation != nil {
		result := copyValue(*template)
		return &result, nil
	}
	if template.UsageCount == math.MaxInt {
		return nil, apperr.Conflict("模板使用次数已达到上限")
	}
	template.UsageCount++
	s.auditLocked(actor, "org.template.use", "org_template", template.ID, fmt.Sprintf("使用教学内容模板《%s》", template.Title))
	s.recordOrgOperationLocked(actor, key, "template.use", digest, template.ID, "", 0)
	s.markDirtyLocked()
	result := copyValue(*template)
	return &result, nil
}
