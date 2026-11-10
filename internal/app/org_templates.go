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

type OrgTemplateInput struct {
	Title   string   `json:"title"`
	Type    string   `json:"type"`
	Grade   string   `json:"grade"`
	Subject string   `json:"subject"`
	Summary string   `json:"summary"`
	Content string   `json:"content"`
	Tags    []string `json:"tags"`
	Status  string   `json:"status"`
}

func (s *Service) OrgTemplates(actor identity.Actor, query, status string) []education.OrgTemplate {
	query = strings.ToLower(strings.TrimSpace(query))
	status = strings.ToLower(strings.TrimSpace(status))
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]education.OrgTemplate, 0)
	for _, template := range s.orgTemplates {
		if template.OrganizationID != actor.OrganizationID {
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

func (s *Service) UpsertOrgTemplate(actor identity.Actor, templateID string, input OrgTemplateInput) (*education.OrgTemplate, error) {
	if !identity.OrgRoleCanManage(actor.Role) {
		return nil, apperr.Forbidden("当前机构角色无内容模板管理权限")
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || len([]rune(title)) > 80 {
		return nil, apperr.BadRequest("模板标题需为 1-80 个字符")
	}
	kind := strings.TrimSpace(input.Type)
	if kind == "" {
		kind = "lesson-plan"
	}
	switch kind {
	case "lesson-plan", "activity", "worksheet", "rubric":
	default:
		return nil, apperr.BadRequest("模板类型无效")
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = "draft"
	}
	if status != "draft" && status != "published" && status != "archived" {
		return nil, apperr.BadRequest("模板状态需为 draft、published 或 archived")
	}
	content := strings.TrimSpace(input.Content)
	if len([]rune(content)) > 8000 {
		return nil, apperr.BadRequest("模板内容不能超过 8000 个字符")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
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
	template.Title = title
	template.Type = kind
	template.Grade = truncateRunes(strings.TrimSpace(input.Grade), 40)
	template.Subject = truncateRunes(strings.TrimSpace(input.Subject), 40)
	template.Summary = truncateRunes(strings.TrimSpace(input.Summary), 400)
	template.Content = content
	template.Tags = normalizeOrgTemplateTags(input.Tags)
	template.Status = status
	template.UpdatedAt = now
	s.orgTemplates[template.ID] = template
	s.auditChangeLocked(actor, action, "org_template", template.ID, "保存教学内容模板《"+template.Title+"》",
		before, map[string]any{"title": template.Title, "type": template.Type, "status": template.Status})
	s.markDirtyLocked()
	result := copyValue(*template)
	return &result, nil
}

func (s *Service) UseOrgTemplate(actor identity.Actor, templateID string) (*education.OrgTemplate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	template := s.orgTemplates[templateID]
	if template == nil || template.OrganizationID != actor.OrganizationID || template.Status != "published" {
		return nil, apperr.NotFound("教学内容模板不存在或未发布")
	}
	template.UsageCount++
	template.UpdatedAt = time.Now().UTC()
	s.auditLocked(actor, "org.template.use", "org_template", template.ID, fmt.Sprintf("使用教学内容模板《%s》", template.Title))
	s.markDirtyLocked()
	result := copyValue(*template)
	return &result, nil
}

func normalizeOrgTemplateTags(tags []string) []string {
	result := make([]string, 0, len(tags))
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = truncateRunes(strings.TrimSpace(tag), 20)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		result = append(result, tag)
		if len(result) == 10 {
			break
		}
	}
	return result
}
