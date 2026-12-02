package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/orgadmin"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) orgQuotaCommands() billing.OrgQuotaCommandRepository {
	s.mu.RLock()
	defer s.mu.RUnlock()
	repository, _ := s.billingStore.(billing.OrgQuotaCommandRepository)
	return repository
}

func (s *Service) OrgAllocatePointsContext(ctx context.Context, actor identity.Actor, input billing.OrgAllocatePointsInput) (*billing.OrgQuotaCommandResult, error) {
	if s.currentStateMutation(ctx) == nil {
		mutation, release, err := s.BeginStateMutationContext(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		return s.OrgAllocatePointsContext(mutation, actor, input)
	}
	var err error
	input, err = billing.NormalizeOrgAllocatePoints(input)
	if err != nil {
		return nil, err
	}
	input.RequestKey, err = orgadmin.ValidateRequestKey(input.RequestKey)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if repository := s.orgQuotaCommands(); repository != nil {
		return runDomainCommand(s, ctx, "积分分配尚未确认，请先查询原请求", func() (*billing.OrgQuotaCommandResult, error) {
			return repository.AllocateOrgPoints(ctx, actor, input)
		})
	}
	return s.orgAllocatePointsMemory(ctx, actor, input)
}

func orgQuotaLegacyMap(quota *orgadmin.Quota) map[string]any {
	if quota == nil {
		return map[string]any{}
	}
	allocations := make([]map[string]any, 0, len(quota.Allocations))
	for _, row := range quota.Allocations {
		allocations = append(allocations, map[string]any{"userId": row.UserID, "name": row.Name, "role": row.Role, "balance": row.Balance, "lifetime": row.Lifetime})
	}
	return map[string]any{"organizationId": quota.OrganizationID, "scope": quota.Scope, "quotaPoints": quota.QuotaPoints, "usedPoints": quota.UsedPoints, "remaining": quota.Remaining, "storageQuotaMb": quota.StorageQuotaMB, "allocations": allocations}
}

func (s *Service) orgQuotaMemoryViewLocked(actor identity.Actor) *billing.OrgQuota {
	value := s.orgQuotaLocked(actor)
	quota := &billing.OrgQuota{Allocations: []billing.OrgQuotaAllocation{}}
	quota.OrganizationID, _ = value["organizationId"].(string)
	quota.Scope, _ = value["scope"].(string)
	quota.QuotaPoints, _ = value["quotaPoints"].(int64)
	quota.UsedPoints, _ = value["usedPoints"].(int64)
	quota.Remaining, _ = value["remaining"].(int64)
	quota.StorageQuotaMB, _ = value["storageQuotaMb"].(int64)
	for _, row := range value["allocations"].([]map[string]any) {
		quota.Allocations = append(quota.Allocations, billing.OrgQuotaAllocation{UserID: row["userId"].(string), Name: row["name"].(string), Role: row["role"].(string), Balance: row["balance"].(int64), Lifetime: row["lifetime"].(int64)})
	}
	return quota
}

func (s *Service) requireOrgQuotaTargetLocked(actor identity.Actor, userID string) (*identity.OrgMember, error) {
	member := s.orgMemberLocked(actor.OrganizationID, userID)
	if member == nil || !s.orgVisibleMembersLocked(actor)[userID] {
		return nil, apperr.Forbidden("目标成员不属于当前机构或已停用")
	}
	if actor.Role == identity.RoleTeacher {
		if member.Role != identity.RoleStudent || member.UserID == actor.UserID {
			return nil, apperr.Forbidden("教师只能向自己班级的学生分配积分")
		}
		classes := s.teacherClassIDsLocked(actor)
		allowed := false
		for _, id := range member.ClassIDs {
			if classes[id] {
				allowed = true
			}
		}
		if !allowed {
			return nil, apperr.Forbidden("目标学生不属于教师负责的班级")
		}
	}
	return member, nil
}

func (s *Service) orgAllocatePointsMemory(ctx context.Context, actor identity.Actor, input billing.OrgAllocatePointsInput) (*billing.OrgQuotaCommandResult, error) {
	if s.currentStateMutation(ctx) == nil {
		mutation, release, err := s.BeginStateMutationContext(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		return s.orgAllocatePointsMemory(mutation, actor, input)
	}
	input, err := billing.NormalizeOrgAllocatePoints(input)
	if err != nil {
		return nil, err
	}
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
	actor, err = s.orgActorLocked(actor, "quota.write")
	if err != nil {
		return nil, err
	}
	if original, err := s.orgOperationLocked(actor, input.RequestKey, "quota.allocate", digest); err != nil {
		return nil, err
	} else if original != nil {
		receipt, err := orgQuotaMemoryReceipt(original)
		if err != nil {
			return nil, err
		}
		return &billing.OrgQuotaCommandResult{Quota: *s.orgQuotaMemoryViewLocked(actor), Receipt: *receipt}, nil
	}
	// Current target relationships gate a new allocation, while the original
	// receipt above remains readable after later lifecycle changes.
	member, err := s.requireOrgQuotaTargetLocked(actor, input.UserID)
	if err != nil {
		return nil, err
	}
	organization := s.organizations[actor.OrganizationID]
	if organization == nil {
		return nil, apperr.NotFound("机构不存在")
	}
	account := billing.Account{UserID: input.UserID, Lots: []billing.PointLot{}}
	if value := s.accounts[input.UserID]; value != nil {
		account = copyValue(*value)
	}
	state := billing.OrgAllocationState{OrganizationID: actor.OrganizationID, QuotaPoints: organization.QuotaPoints, UsedPoints: organization.UsedPoints, MemberAccount: account}
	if actor.Role == identity.RoleTeacher {
		teacher := billing.Account{UserID: actor.UserID, Lots: []billing.PointLot{}}
		if value := s.accounts[actor.UserID]; value != nil {
			teacher = copyValue(*value)
		}
		state.TeacherAccount = &teacher
	}
	if s.settings != nil {
		state.ValidityDays = s.settings.PointsValidityDays
	}
	now := time.Now().UTC()
	change, err := billing.PrepareOrgAllocation(state, input, billing.OrgAllocationRuntime{Now: now, GrantLedgerID: idgen.New("led"), DebitLedgerID: idgen.New("led"), LotID: idgen.New("lot")})
	if err != nil {
		return nil, err
	}
	memberBalance := change.Member.Balance
	remaining := organization.QuotaPoints - change.UsedPoints
	receipt := billing.OrgQuotaCommandReceipt{SchemaVersion: 1, RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID, ActorID: firstNonEmpty(actor.AdminID, actor.UserID), Kind: "quota.allocate", ResourceID: input.UserID, UserID: input.UserID, Points: input.Points, Scope: "organization", Status: "succeeded", CreatedAt: now, MemberBalanceAfter: &memberBalance, RemainingAfter: &remaining}
	if change.Teacher != nil {
		balance := change.Teacher.Balance
		receipt.Scope, receipt.TeacherBalanceAfter, receipt.RemainingAfter = "teacher", &balance, &balance
	} else {
		used := change.UsedPoints
		receipt.UsedPointsAfter = &used
	}
	if err := billing.ValidateOrgQuotaCommandReceipt(receipt); err != nil {
		return nil, err
	}
	resultBody, err := json.Marshal(receipt)
	if err != nil {
		return nil, err
	}
	if change.Teacher != nil {
		teacher := copyValue(*change.Teacher)
		s.accounts[actor.UserID] = &teacher
	} else {
		organization.UsedPoints = change.UsedPoints
	}
	updated := copyValue(change.Member)
	s.accounts[input.UserID] = &updated
	for _, row := range change.Ledger {
		entry := copyValue(row)
		s.ledger = append(s.ledger, &entry)
	}
	if change.Teacher != nil {
		s.addNotificationLocked(input.UserID, "billing", "教师发放课堂积分", fmt.Sprintf("老师为你分配了 %d 积分：%s", input.Points, input.Reason), "/billing")
		s.auditChangeLocked(actor, "org.quota.teacher_allocate", "member", input.UserID, fmt.Sprintf("向 %s 分配 %d 积分：%s", member.UserID, input.Points, input.Reason), map[string]any{"teacherBalance": *change.TeacherBalanceBefore}, map[string]any{"teacherBalance": change.Teacher.Balance, "studentBalance": updated.Balance, "userId": input.UserID})
	} else {
		s.addNotificationLocked(input.UserID, "billing", "机构积分已到账", fmt.Sprintf("学校为你分配了 %d 积分：%s", input.Points, input.Reason), "/billing")
		s.auditChangeLocked(actor, "org.quota.allocate", "organization", organization.ID, fmt.Sprintf("向 %s 分配 %d 积分：%s", s.users[input.UserID].Nickname, input.Points, input.Reason), map[string]any{"usedPoints": state.UsedPoints, "memberBalance": change.MemberBalanceBefore}, map[string]any{"usedPoints": organization.UsedPoints, "memberBalance": updated.Balance, "userId": input.UserID})
	}
	if input.RequestKey != "" {
		s.orgOperations = ensureMap(s.orgOperations)
		s.orgOperations[orgOperationKey(actor, input.RequestKey)] = &orgadmin.StoredOperation{Operation: orgadmin.Operation{RequestKey: input.RequestKey, OrganizationID: actor.OrganizationID, ActorID: receipt.ActorID, Kind: "quota.allocate", ResourceID: input.UserID, UserID: input.UserID, Points: input.Points, Status: "succeeded", CreatedAt: now}, Digest: digest, Result: resultBody}
	}
	s.markDirtyLocked()
	return &billing.OrgQuotaCommandResult{Quota: *s.orgQuotaMemoryViewLocked(actor), Receipt: receipt}, nil
}

func orgQuotaMemoryReceipt(stored *orgadmin.StoredOperation) (*billing.OrgQuotaCommandReceipt, error) {
	if stored == nil || stored.Kind != "quota.allocate" || stored.Status != "succeeded" || stored.UserID == "" || stored.ResourceID != stored.UserID || stored.Points <= 0 {
		return nil, apperr.Conflict("原操作记录与积分分配不一致")
	}
	if len(bytes.TrimSpace(stored.Result)) == 0 || bytes.Equal(bytes.TrimSpace(stored.Result), []byte("null")) {
		receipt := &billing.OrgQuotaCommandReceipt{SchemaVersion: 1, RequestKey: stored.RequestKey, OrganizationID: stored.OrganizationID, ActorID: stored.ActorID, Kind: stored.Kind, ResourceID: stored.ResourceID, UserID: stored.UserID, Points: stored.Points, Status: stored.Status, CreatedAt: stored.CreatedAt, Legacy: true}
		if err := billing.ValidateOrgQuotaCommandReceipt(*receipt); err != nil {
			return nil, apperr.Conflict("原操作记录与积分分配不一致")
		}
		return receipt, nil
	}
	var receipt billing.OrgQuotaCommandReceipt
	if err := json.Unmarshal(stored.Result, &receipt); err != nil {
		return nil, err
	}
	if receipt.SchemaVersion != 1 || receipt.RequestKey != stored.RequestKey || receipt.OrganizationID != stored.OrganizationID || receipt.ActorID != stored.ActorID || receipt.Kind != stored.Kind || receipt.ResourceID != stored.ResourceID || receipt.UserID != stored.UserID || receipt.Points != stored.Points || receipt.Status != stored.Status || !receipt.CreatedAt.Equal(stored.CreatedAt) {
		return nil, apperr.Conflict("原操作记录与积分分配不一致")
	}
	if err := billing.ValidateOrgQuotaCommandReceipt(receipt); err != nil {
		return nil, apperr.Conflict("原操作记录与积分分配不一致")
	}
	return &receipt, nil
}

func (s *Service) OrgQuotaCommandContext(ctx context.Context, actor identity.Actor, key string) (*billing.OrgQuotaCommandReceipt, error) {
	if repository := s.orgQuotaCommands(); repository != nil {
		result, err := repository.LoadOrgQuotaCommand(ctx, actor, key)
		return result, repositoryReadError(err)
	}
	key, err := orgadmin.ValidateRequestKey(key)
	if err != nil || key == "" {
		return nil, apperr.BadRequest("请求标识无效")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, err = s.orgActorLocked(actor, "quota.write")
	if err != nil {
		return nil, err
	}
	stored := s.orgOperations[orgOperationKey(actor, key)]
	if stored == nil {
		return nil, nil
	}
	if stored.Kind != "quota.allocate" {
		return nil, apperr.Conflict("原请求用于其他机构操作，请通过对应入口核对")
	}
	result, err := orgQuotaMemoryReceipt(stored)
	return result, repositoryReadError(err)
}
