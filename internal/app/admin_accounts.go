package app

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/platform/timestamp"
)

func (s *Service) AdminAccounts() []AdminAccountRow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]AdminAccountRow, 0, len(s.admins))
	for _, account := range s.admins {
		view := copyValue(*account)
		view.Permissions = identity.AdminPermissions(view.Role)
		result = append(result, AdminAccountRow{Admin: view})
	}
	sort.Slice(result, func(i, j int) bool {
		if !result[i].Admin.CreatedAt.Equal(result[j].Admin.CreatedAt) {
			return result[i].Admin.CreatedAt.Before(result[j].Admin.CreatedAt)
		}
		return result[i].Admin.ID < result[j].Admin.ID
	})
	return result
}

func (s *Service) adminAccountActorLocked(actor identity.Actor) (identity.Actor, error) {
	current := s.admins[actor.AdminID]
	if current == nil || current.Status != identity.StatusActive || !identity.HasAdminPermission(current.Role, "admins.write") {
		return actor, apperr.Forbidden("当前管理员无账号管理权限")
	}
	if s.adminMFAEnrollmentRequiredLocked(*current) {
		return actor, apperr.Unauthorized("请先完成管理员动态验证绑定")
	}
	actor.Role, actor.DisplayName = current.Role, current.DisplayName
	return actor, nil
}

func adminAccountAudit(account identity.Admin) map[string]any {
	return map[string]any{"username": account.Username, "displayName": account.DisplayName, "role": account.Role, "status": account.Status, "dataScope": account.AllowDataScope, "twoFactor": account.TwoFactor}
}

func (s *Service) CreateAdminAccount(actor identity.Actor, input AdminAccountInput) (*identity.Admin, error) {
	s.mu.RLock()
	actor, err := s.adminAccountActorLocked(actor)
	s.mu.RUnlock()
	if err != nil {
		return nil, err
	}
	input, err = identity.NormalizeAdminAccount(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	input.TwoFactor = input.TwoFactor || s.adminMFARequired()
	hash, err := identity.HashPassword(input.Password)
	if err != nil {
		return nil, apperr.Internal("准备管理员凭据失败")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initializeAdminMFAStateLocked()
	actor, err = s.adminAccountActorLocked(actor)
	if err != nil {
		return nil, err
	}
	if input.Role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以创建超级管理员")
	}
	for _, existing := range s.admins {
		if strings.EqualFold(existing.Username, input.Username) {
			return nil, apperr.Conflict("管理员账号已存在")
		}
	}
	now := time.Now().UTC()
	account := &identity.Admin{ID: idgen.New("adm"), Username: input.Username, DisplayName: input.DisplayName, Role: input.Role, Status: identity.StatusActive, TwoFactor: input.TwoFactor, CreatedAt: now, UpdatedAt: now, Permissions: identity.AdminPermissions(input.Role), AllowDataScope: input.DataScope}
	factor := identity.AdminMFAFactor{AdminID: account.ID, LastCounter: -1, Required: input.TwoFactor, UpdatedAt: now}
	account.TwoFactorMode = identity.AdminMFAMode(factor)
	s.adminMFAFactors[account.ID] = factor
	s.admins[account.ID] = account
	s.adminCredentials[account.ID] = credential{Hash: hash}
	s.auditChangeLocked(actor, "admin.account.create", "admin", account.ID, "创建管理员 "+account.Username+"："+input.Reason, nil, adminAccountAudit(*account))
	s.markDirtyLocked()
	result := copyValue(*account)
	return &result, nil
}

func (s *Service) UpdateAdminAccount(actor identity.Actor, adminID string, input AdminAccountPatch) (*identity.Admin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.adminAccountActorLocked(actor)
	if err != nil {
		return nil, err
	}
	account := s.admins[adminID]
	if account == nil {
		return nil, apperr.NotFound("管理员账号不存在")
	}
	if input.TwoFactor != nil && !*input.TwoFactor && (s.adminMFARequired() || account.TwoFactor || s.adminMFAFactors[adminID].Ciphertext != "") {
		return nil, apperr.Forbidden("不能通过账号编辑关闭动态验证，请由账号本人验证后在账号安全中操作")
	}
	if account.Role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以修改超级管理员账号")
	}
	if input.ExpectedUpdatedAt != nil && !timestamp.Matches(*input.ExpectedUpdatedAt, account.UpdatedAt) {
		return nil, apperr.Conflict("账号已被其他管理员修改，请重新读取后核对")
	}
	reason, err := identity.AdministrationReason(input.Reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	next, err := identity.PrepareAdminAccount(*account, input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if next.Role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以授予超级管理员角色")
	}
	if actor.AdminID == adminID && (next.Role != account.Role || next.Status != account.Status) {
		return nil, apperr.Forbidden("不能修改自己的管理员角色或启停状态")
	}
	if account.Role == "super_admin" && account.Status == identity.StatusActive && (next.Role != "super_admin" || next.Status != identity.StatusActive) && s.activeSuperAdminCountLocked() <= 1 {
		return nil, apperr.Conflict("必须保留至少一个启用中的超级管理员")
	}
	invalidate := input.Password != nil || next.Role != account.Role || next.Status != account.Status || next.TwoFactor != account.TwoFactor || next.AllowDataScope != account.AllowDataScope
	if invalidate {
		if next.SessionVersion == math.MaxInt64 {
			return nil, apperr.Conflict("账号会话版本已达到上限")
		}
		next.SessionVersion++
	}
	var passwordHash string
	if input.Password != nil {
		passwordHash, err = identity.HashPassword(*input.Password)
		if err != nil {
			return nil, apperr.Internal("准备管理员凭据失败")
		}
	}
	next.UpdatedAt = timestamp.Next(account.UpdatedAt, time.Now().UTC())
	if next.TwoFactor != account.TwoFactor {
		factor := s.adminMFAFactorLocked(*account)
		factor.Required, factor.LegacyConfig, factor.UpdatedAt = next.TwoFactor, false, next.UpdatedAt
		s.adminMFAFactors[adminID] = factor
		next.TwoFactorMode = identity.AdminMFAMode(factor)
	}
	before, after := adminAccountAudit(*account), adminAccountAudit(next)
	after["passwordReset"], after["sessionsInvalidated"] = input.Password != nil, invalidate
	s.admins[adminID] = &next
	if invalidate {
		s.cancelAdminMFAEnrollmentsLocked(adminID, "", next.UpdatedAt)
		s.revokeAdminSessionsLocked(adminID, next.UpdatedAt)
	}
	if input.Password != nil {
		s.adminCredentials[adminID] = credential{Hash: passwordHash}
		delete(s.loginFailures, "admin:"+strings.ToLower(next.Username))
	}
	s.auditChangeLocked(actor, "admin.account.update", "admin", adminID, "更新管理员 "+next.Username+"："+reason, before, after)
	s.markDirtyLocked()
	result := copyValue(next)
	return &result, nil
}

func (s *Service) activeSuperAdminCountLocked() int {
	count := 0
	for _, account := range s.admins {
		if account.Role == "super_admin" && account.Status == identity.StatusActive {
			count++
		}
	}
	return count
}
