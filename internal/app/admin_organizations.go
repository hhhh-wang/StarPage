package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

type AdminOrganizationInput = identity.OrganizationInput
type AdminOrganizationPatch = identity.OrganizationPatch

func (s *Service) CreateAdminOrganization(actor identity.Actor, input AdminOrganizationInput) (*identity.Organization, error) {
	s.mu.RLock()
	_, permissionErr := s.contentAdminActorLocked(actor, "users.write")
	s.mu.RUnlock()
	if permissionErr != nil {
		return nil, permissionErr
	}
	var err error
	input, err = identity.NormalizeOrganizationInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	name, code, username, status := input.Name, input.Code, input.AdminUsername, input.Status
	hash, err := identity.HashPassword(input.AdminPassword)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	storageQuota := input.StorageQuotaMB
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr = s.contentAdminActorLocked(actor, "users.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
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
		Contact: input.Contact,
		Phone:   strings.TrimSpace(input.Phone), BrandColor: "#2D6A4F",
		Status: status, QuotaPoints: input.QuotaPoints, StorageQuota: storageQuota,
		CreatedAt: now, UpdatedAt: now,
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
	s.markDirtyLocked()
	result := copyValue(*organization)
	return &result, nil
}

func (s *Service) BulkCreateAdminOrganizations(actor identity.Actor, inputs []AdminOrganizationInput) ([]identity.Organization, []string) {
	created := make([]identity.Organization, 0)
	failures := make([]string, 0)
	if len(inputs) > 100 {
		return created, []string{"每次最多开通 100 个机构"}
	}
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
	actor, permissionErr := s.contentAdminActorLocked(actor, "users.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	organization := s.organizations[organizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, organization.UpdatedAt) {
		return nil, apperr.Conflict("机构已变化，请重新读取核对")
	}
	prepared := copyValue(*organization)
	organization = &prepared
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
		if *input.QuotaPoints < 0 || *input.QuotaPoints > 1_000_000_000 {
			return nil, apperr.BadRequest("机构积分额度需在 0–1000000000 之间")
		}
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
	if input.PlanID != nil && strings.TrimSpace(*input.PlanID) != organization.PlanID {
		planID := strings.TrimSpace(*input.PlanID)
		plan, appErr := s.adminOrganizationPlanLocked(planID)
		if appErr != nil {
			return nil, appErr
		}
		if plan == nil {
			organization.PlanID = ""
			organization.PlanName = ""
			organization.PlanExpiresAt = nil
		} else if plan.ID != organization.PlanID {
			organization.PlanID = plan.ID
			organization.PlanName = plan.Name
			expiresAt := planExpiry(plan, time.Now().UTC())
			organization.PlanExpiresAt = &expiresAt
		}
	}
	organization.UpdatedAt = cms.NextSubmissionTime(organization.UpdatedAt, time.Now().UTC())
	s.organizations[organizationID] = organization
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
		return nil, nil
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
