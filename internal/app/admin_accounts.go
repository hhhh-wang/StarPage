package app

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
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
	if actor.UserID != "" || actor.OrganizationID != "" || current == nil || current.Status != identity.StatusActive || !identity.HasAdminPermission(current.Role, "admins.write") {
		return actor, apperr.Forbidden("当前管理员无账号管理权限")
	}
	if _, err := s.currentAdminMFALocked(actor); err != nil {
		return actor, err
	}
	actor.Role, actor.DisplayName = current.Role, current.DisplayName
	return actor, nil
}

func (s *Service) CreateAdminAccount(actor identity.Actor, input AdminAccountInput) (*identity.Admin, error) {
	// 旧的内部初始化调用已持有外层快照写入口，不会带登录会话和业务请求键。
	if actor.TokenID == "" && input.RequestKey == "" {
		return s.createAdminAccount(context.Background(), actor, input, nil)
	}
	return s.CreateAdminAccountContext(context.Background(), actor, input)
}

func (s *Service) CreateAdminAccountContext(ctx context.Context, actor identity.Actor, input AdminAccountInput) (*identity.Admin, error) {
	repository, _ := s.identityRepository().(identity.AdminAccountCommands)
	return s.createAdminAccount(ctx, actor, input, repository)
}

func (s *Service) createAdminAccount(ctx context.Context, actor identity.Actor, input AdminAccountInput, repository identity.AdminAccountCommands) (*identity.Admin, error) {
	if repository == nil {
		s.mu.RLock()
		_, err := s.adminAccountActorLocked(actor)
		s.mu.RUnlock()
		if err != nil {
			return nil, err
		}
	}
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	command, err := identity.NewAdminAccountCreate(actor.AdminID, input, runtime.Cipher)
	if err != nil {
		return nil, err
	}
	if repository == nil {
		return s.runAdminAccountMemory(actor, command, runtime, strings.TrimSpace(input.RequestKey) != "")
	}
	return s.runAdminAccountCommand(ctx, actor, repository, command, runtime)
}

func (s *Service) UpdateAdminAccount(actor identity.Actor, adminID string, input AdminAccountPatch) (*identity.Admin, error) {
	return s.UpdateAdminAccountContext(context.Background(), actor, adminID, input)
}

func (s *Service) UpdateAdminAccountContext(ctx context.Context, actor identity.Actor, adminID string, input AdminAccountPatch) (*identity.Admin, error) {
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	command, err := identity.NewAdminAccountUpdate(actor.AdminID, adminID, input, runtime.Cipher)
	if err != nil {
		return nil, err
	}
	repository, _ := s.identityRepository().(identity.AdminAccountCommands)
	if repository == nil {
		return s.runAdminAccountMemory(actor, command, runtime, strings.TrimSpace(input.RequestKey) != "")
	}
	return s.runAdminAccountCommand(ctx, actor, repository, command, runtime)
}

func (s *Service) runAdminAccountCommand(ctx context.Context, actor identity.Actor, repository identity.AdminAccountCommands, command identity.AdminAccountCommand, runtime identity.AdminAuthenticationRuntime) (*identity.Admin, error) {
	result, err := runDomainCommand(s, ctx, "管理员账号操作暂时无法完成，请查询原回执", func() (*identity.AdminAccountReceipt, error) {
		return repository.RunAdminAccountCommand(ctx, actor, command, runtime)
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, apperr.CommitUnconfirmed()
	}
	return &result.Admin, nil
}

func (s *Service) AdminAccountCommandContext(ctx context.Context, actor identity.Actor, key string) (*identity.AdminAccountReceipt, error) {
	if strings.TrimSpace(key) == "" {
		return nil, apperr.BadRequest("请填写原请求标识")
	}
	key, err := identity.AdminAccountRequestKey(key)
	if err != nil {
		return nil, err
	}
	runtime, err := s.adminAuthenticationRuntime()
	if err != nil {
		return nil, err
	}
	if repository, ok := s.identityRepository().(identity.AdminAccountCommands); ok {
		result, err := repository.LoadAdminAccountCommand(ctx, actor, key, runtime)
		return result, repositoryReadError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, err := s.adminAccountActorLocked(actor); err != nil {
		return nil, err
	}
	stored, ok := s.adminAccountCommands[actor.AdminID+":"+key]
	if !ok {
		return nil, nil
	}
	return runtime.Cipher.OpenAdminAccountReceipt(actor.AdminID, key, stored)
}

func (s *Service) runAdminAccountMemory(actor identity.Actor, command identity.AdminAccountCommand, runtime identity.AdminAuthenticationRuntime, remember bool) (*identity.Admin, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err := s.adminAccountActorLocked(actor)
	if err != nil {
		return nil, err
	}
	key := actor.AdminID + ":" + command.RequestKey
	if stored, ok := s.adminAccountCommands[key]; remember && ok {
		if stored.Digest != command.Digest {
			return nil, apperr.Conflict("原请求标识已用于其他管理员账号操作")
		}
		result, err := runtime.Cipher.OpenAdminAccountReceipt(actor.AdminID, command.RequestKey, stored)
		if err != nil {
			return nil, err
		}
		return &result.Admin, nil
	}
	change, err := s.prepareAdminAccountLocked(actor, command, runtime.RequireMFA)
	if err != nil {
		return nil, err
	}
	// 无键的兼容初始化只保存账号，不能在快照中伪造不存在的仓储回执。
	if remember {
		receipt, err := runtime.Cipher.SealAdminAccountReceipt(actor.AdminID, command.Digest, change.Receipt)
		if err != nil {
			return nil, apperr.ServiceUnavailable("管理员账号回执暂时无法保存")
		}
		s.adminAccountCommands[key] = receipt
	}
	s.initializeAdminMFAStateLocked()
	account := change.Receipt.Admin
	s.admins[account.ID] = &account
	s.adminMFAFactors[account.ID] = change.Factor
	if command.PasswordHash != "" {
		s.adminCredentials[account.ID] = credential{Hash: command.PasswordHash}
	}
	if change.Receipt.PasswordReset {
		delete(s.loginFailures, "admin:"+strings.ToLower(account.Username))
	}
	if change.Receipt.SessionsInvalidated {
		s.cancelAdminMFAEnrollmentsLocked(account.ID, "", account.UpdatedAt)
		s.revokeAdminSessionsLocked(account.ID, account.UpdatedAt)
	}
	s.auditChangeLocked(actor, "admin.account."+change.Receipt.Operation, "admin", account.ID, change.Summary, change.Before, change.After)
	s.markDirtyLocked()
	result := copyValue(account)
	return &result, nil
}

func (s *Service) prepareAdminAccountLocked(actor identity.Actor, command identity.AdminAccountCommand, requireMFA bool) (*identity.AdminAccountChange, error) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if command.AdminID == "" {
		change, err := command.Create(actor, requireMFA, now)
		if err != nil {
			return nil, err
		}
		for _, existing := range s.admins {
			if strings.EqualFold(existing.Username, change.Receipt.Admin.Username) {
				return nil, apperr.Conflict("管理员账号已存在")
			}
		}
		return change, nil
	}
	current := s.admins[command.AdminID]
	if current == nil {
		return nil, apperr.NotFound("管理员账号不存在")
	}
	return command.Update(actor, *current, s.adminMFAFactorLocked(*current), s.activeSuperAdminCountLocked(), requireMFA, now)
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
