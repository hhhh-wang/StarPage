package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type AdminOrganizationInput struct {
	Name           string `json:"name"`
	Code           string `json:"code"`
	Contact        string `json:"contact"`
	Phone          string `json:"phone"`
	QuotaPoints    int64  `json:"quotaPoints"`
	StorageQuotaMB int64  `json:"storageQuotaMb"`
	PlanID         string `json:"planId"`
	Status         string `json:"status"`
	AdminUsername  string `json:"adminUsername"`
	AdminPassword  string `json:"adminPassword"`
}

type AdminOrganizationPatch struct {
	QuotaPoints    *int64  `json:"quotaPoints"`
	StorageQuotaMB *int64  `json:"storageQuotaMb"`
	PlanID         *string `json:"planId"`
	Status         *string `json:"status"`
}

func (s *Service) CreateAdminOrganization(actor identity.Actor, input AdminOrganizationInput) (*identity.Organization, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 80 {
		return nil, apperr.BadRequest("机构名称需为 1-80 个字符")
	}
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	if len(code) < 2 || len(code) > 20 {
		return nil, apperr.BadRequest("机构编码需为 2-20 个字符")
	}
	for _, r := range code {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return nil, apperr.BadRequest("机构编码只能包含大写字母、数字、下划线和短横线")
		}
	}
	username := strings.ToLower(strings.TrimSpace(input.AdminUsername))
	if len(username) < 3 || len(username) > 32 {
		return nil, apperr.BadRequest("机构管理员账号需为 3-32 个字符")
	}
	for _, r := range username {
		if !(r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return nil, apperr.BadRequest("机构管理员账号只能包含小写字母、数字、下划线和短横线")
		}
	}
	if len([]rune(input.AdminPassword)) < 8 {
		return nil, apperr.BadRequest("机构管理员初始密码至少需要 8 个字符")
	}
	hash, err := identity.HashPassword(input.AdminPassword)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	status := strings.TrimSpace(input.Status)
	if status == "" {
		status = identity.StatusActive
	}
	if status != identity.StatusActive && status != identity.StatusDisabled {
		return nil, apperr.BadRequest("机构状态无效")
	}
	if input.QuotaPoints < 0 {
		return nil, apperr.BadRequest("机构积分额度不能为负数")
	}
	storageQuota := input.StorageQuotaMB
	if storageQuota <= 0 {
		storageQuota = 10240
	}
	if storageQuota > 1024*1024 {
		return nil, apperr.BadRequest("机构存储额度不能超过 1TB")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, organization := range s.organizations {
		if strings.EqualFold(organization.Code, code) {
			return nil, apperr.Conflict("机构编码已存在")
		}
	}
	for _, admin := range s.orgAdmins {
		if strings.EqualFold(admin.Username, username) {
			return nil, apperr.Conflict("机构管理员账号已存在")
		}
	}
	plan, appErr := s.adminOrganizationPlanLocked(strings.TrimSpace(input.PlanID))
	if appErr != nil {
		return nil, appErr
	}
	now := time.Now().UTC()
	organization := &identity.Organization{
		ID: idgen.New("org"), Name: name, Code: code,
		Contact: truncateRunes(strings.TrimSpace(input.Contact), 30),
		Phone:   strings.TrimSpace(input.Phone), BrandColor: "#2D6A4F",
		Status: status, QuotaPoints: input.QuotaPoints, StorageQuota: storageQuota,
		CreatedAt: now,
	}
	if plan != nil {
		organization.PlanID = plan.ID
		organization.PlanName = plan.Name
		expiresAt := planExpiry(plan, now)
		organization.PlanExpiresAt = &expiresAt
	}
	s.organizations[organization.ID] = organization
	orgAdmin := &identity.OrgAdmin{
		ID: idgen.New("oadm"), OrganizationID: organization.ID,
		Username: username, DisplayName: firstNonEmpty(strings.TrimSpace(input.Contact), name+" 管理员"),
		Role: "owner", Status: identity.StatusActive, CreatedAt: now,
	}
	s.orgAdmins[orgAdmin.ID] = orgAdmin
	s.orgCredentials[orgAdmin.ID] = credential{Hash: hash}
	s.auditLocked(actor, "admin.organization.create", "organization", organization.ID,
		fmt.Sprintf("开通机构 %s（%s），套餐 %s", organization.Name, organization.Code, organization.PlanName))
	result := copyValue(*organization)
	return &result, nil
}

func (s *Service) BulkCreateAdminOrganizations(actor identity.Actor, inputs []AdminOrganizationInput) ([]identity.Organization, []string) {
	created := make([]identity.Organization, 0)
	failures := make([]string, 0)
	for index, input := range inputs {
		organization, err := s.CreateAdminOrganization(actor, input)
		if err != nil {
			failures = append(failures, fmt.Sprintf("第 %d 行：%s", index+1, err.Error()))
			continue
		}
		created = append(created, *organization)
	}
	return created, failures
}

func (s *Service) UpdateAdminOrganization(actor identity.Actor, organizationID string, input AdminOrganizationPatch) (*identity.Organization, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	organization := s.organizations[organizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	before := map[string]any{
		"quotaPoints": organization.QuotaPoints, "storageQuotaMb": organization.StorageQuota,
		"planId": organization.PlanID, "status": organization.Status,
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != identity.StatusActive && status != identity.StatusDisabled {
			return nil, apperr.BadRequest("机构状态无效")
		}
		organization.Status = status
	}
	if input.QuotaPoints != nil {
		if *input.QuotaPoints < organization.UsedPoints {
			return nil, apperr.Conflict("机构积分额度不能低于已使用积分")
		}
		organization.QuotaPoints = *input.QuotaPoints
	}
	if input.StorageQuotaMB != nil {
		if *input.StorageQuotaMB <= 0 || *input.StorageQuotaMB > 1024*1024 {
			return nil, apperr.BadRequest("机构存储额度需在 1MB-1TB 之间")
		}
		organization.StorageQuota = *input.StorageQuotaMB
	}
	if input.PlanID != nil {
		plan, appErr := s.adminOrganizationPlanLocked(strings.TrimSpace(*input.PlanID))
		if appErr != nil {
			return nil, appErr
		}
		if plan == nil {
			organization.PlanID = ""
			organization.PlanName = ""
			organization.PlanExpiresAt = nil
		} else {
			organization.PlanID = plan.ID
			organization.PlanName = plan.Name
			expiresAt := planExpiry(plan, time.Now().UTC())
			organization.PlanExpiresAt = &expiresAt
		}
	}
	s.auditChangeLocked(actor, "admin.organization.update", "organization", organization.ID,
		"更新机构套餐、额度与状态", before, map[string]any{
			"quotaPoints": organization.QuotaPoints, "storageQuotaMb": organization.StorageQuota,
			"planId": organization.PlanID, "status": organization.Status,
		})
	s.markDirtyLocked()
	result := copyValue(*organization)
	return &result, nil
}

func (s *Service) adminOrganizationPlanLocked(planID string) (*billing.Plan, *apperr.Error) {
	if planID == "" {
		planID = billing.PlanEducation
	}
	plan := s.plans[planID]
	if plan == nil {
		return nil, apperr.BadRequest("机构套餐不存在")
	}
	if !plan.Enabled {
		return nil, apperr.BadRequest("机构套餐当前未启用")
	}
	return plan, nil
}
