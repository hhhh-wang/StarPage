package app

import (
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var adminAssignableRoles = map[string]bool{
	"super_admin":   true,
	"admin_manager": true,
	"reviewer":      true,
	"finance":       true,
	"operator":      true,
	"auditor":       true,
}

func (s *Service) AdminAccounts() []AdminAccountRow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]AdminAccountRow, 0, len(s.admins))
	for _, account := range s.admins {
		view := copyValue(*account)
		view.Permissions = identity.AdminPermissions(view.Role)
		result = append(result, AdminAccountRow{Admin: view})
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Admin.CreatedAt.Before(result[j].Admin.CreatedAt) })
	return result
}

func (s *Service) CreateAdminAccount(actor identity.Actor, input AdminAccountInput) (*identity.Admin, error) {
	username := strings.ToLower(strings.TrimSpace(input.Username))
	displayName := strings.TrimSpace(input.DisplayName)
	role := strings.TrimSpace(input.Role)
	if len(username) < 3 || len(username) > 32 {
		return nil, apperr.BadRequest("管理员账号需为 3-32 个字符")
	}
	for _, r := range username {
		if !(r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return nil, apperr.BadRequest("管理员账号只能包含小写字母、数字、下划线和短横线")
		}
	}
	if displayName == "" || len([]rune(displayName)) > 30 {
		return nil, apperr.BadRequest("请填写 1-30 个字符的管理员姓名")
	}
	if !adminAssignableRoles[role] {
		return nil, apperr.BadRequest("不支持的管理员角色")
	}
	if role == "super_admin" && actor.Role != "super_admin" {
		return nil, apperr.Forbidden("只有超级管理员可以创建超级管理员")
	}
	if len([]rune(input.Password)) < 8 {
		return nil, apperr.BadRequest("初始密码至少需要 8 个字符")
	}
	hash, err := identity.HashPassword(input.Password)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.admins {
		if strings.EqualFold(existing.Username, username) {
			return nil, apperr.Conflict("管理员账号已存在")
		}
	}
	now := time.Now().UTC()
	account := &identity.Admin{
		ID:             idgen.New("adm"),
		Username:       username,
		DisplayName:    displayName,
		Role:           role,
		Status:         identity.StatusActive,
		TwoFactor:      input.TwoFactor,
		CreatedAt:      now,
		Permissions:    identity.AdminPermissions(role),
		AllowDataScope: firstNonEmpty(strings.TrimSpace(input.DataScope), "all"),
	}
	s.admins[account.ID] = account
	s.adminCredentials[account.ID] = credential{Hash: hash}
	s.auditLocked(actor, "admin.account.create", "admin", account.ID, "创建管理员 "+account.Username+"（"+role+"）")
	result := copyValue(*account)
	result.Permissions = identity.AdminPermissions(result.Role)
	return &result, nil
}

func (s *Service) UpdateAdminAccount(actor identity.Actor, adminID string, input AdminAccountPatch) (*identity.Admin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	account := s.admins[adminID]
	if account == nil {
		return nil, apperr.NotFound("管理员账号不存在")
	}
	if actor.AdminID == adminID {
		if input.Role != nil && strings.TrimSpace(*input.Role) != account.Role {
			return nil, apperr.Forbidden("不能修改自己的管理员角色")
		}
		if input.Status != nil && strings.TrimSpace(*input.Status) != account.Status {
			return nil, apperr.Forbidden("不能停用自己的管理员账号")
		}
	}
	if input.Role != nil {
		role := strings.TrimSpace(*input.Role)
		if !adminAssignableRoles[role] {
			return nil, apperr.BadRequest("不支持的管理员角色")
		}
		if role == "super_admin" && actor.Role != "super_admin" {
			return nil, apperr.Forbidden("只有超级管理员可以授予超级管理员角色")
		}
		if account.Role == "super_admin" && role != "super_admin" && s.activeSuperAdminCountLocked() <= 1 {
			return nil, apperr.Conflict("必须保留至少一个启用中的超级管理员")
		}
		account.Role = role
	}
	if input.DisplayName != nil {
		displayName := strings.TrimSpace(*input.DisplayName)
		if displayName == "" || len([]rune(displayName)) > 30 {
			return nil, apperr.BadRequest("管理员姓名需在 1-30 个字符之间")
		}
		account.DisplayName = displayName
	}
	if input.DataScope != nil {
		account.AllowDataScope = firstNonEmpty(strings.TrimSpace(*input.DataScope), "all")
	}
	if input.Status != nil {
		status := strings.TrimSpace(*input.Status)
		if status != identity.StatusActive && status != identity.StatusDisabled {
			return nil, apperr.BadRequest("管理员状态无效")
		}
		if status == identity.StatusDisabled && account.Role == "super_admin" && account.Status == identity.StatusActive && s.activeSuperAdminCountLocked() <= 1 {
			return nil, apperr.Conflict("必须保留至少一个启用中的超级管理员")
		}
		account.Status = status
	}
	if input.Password != nil {
		if len([]rune(*input.Password)) < 8 {
			return nil, apperr.BadRequest("新密码至少需要 8 个字符")
		}
		hash, err := identity.HashPassword(*input.Password)
		if err != nil {
			return nil, apperr.BadRequest(err.Error())
		}
		s.adminCredentials[adminID] = credential{Hash: hash}
	}
	s.auditLocked(actor, "admin.account.update", "admin", account.ID, "更新管理员 "+account.Username)
	result := copyValue(*account)
	result.Permissions = identity.AdminPermissions(result.Role)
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
