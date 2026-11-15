package app

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) AdminInvites(status string) []billing.Invite {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Invite, 0)
	for _, invite := range s.invites {
		if status != "" && status != "all" && invite.Status != status {
			continue
		}
		result = append(result, copyValue(*invite))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) ReviewInvite(actor identity.Actor, inviteID string, input InviteReviewInput) (*billing.Invite, error) {
	action := strings.ToLower(strings.TrimSpace(input.Action))
	reason := strings.TrimSpace(input.Reason)
	if action != "approve" && action != "freeze" {
		return nil, apperr.BadRequest("审核动作需为 approve 或 freeze")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "users.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	reason, err := identity.AdministrationReason(reason)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	invite, err := legacyRecord(s.invites, inviteID, func(value *billing.Invite) string { return value.ID })
	if err != nil {
		return nil, err
	}
	if invite == nil {
		return nil, apperr.NotFound("邀请记录不存在")
	}
	now := time.Now().UTC()
	switch action {
	case "approve":
		if invite.Status == "accepted" {
			return nil, apperr.Conflict("该邀请奖励已发放")
		}
		if invite.Status == "frozen" {
			return nil, apperr.Conflict("请先解冻邀请记录再通过")
		}
		reward := int64(50)
		if invite.Reward > 0 {
			reward = invite.Reward
		}
		if invite.InviteeID == invite.InviterID {
			return nil, apperr.Conflict("邀请人与受邀人不能相同")
		}
		for _, id := range []string{invite.InviterID, invite.InviteeID} {
			if _, err := s.currentUserLocked(id); err != nil {
				return nil, err
			}
			if account := s.accounts[id]; account != nil && (account.Balance > math.MaxInt64-reward || account.LifetimeEarned > math.MaxInt64-reward) {
				return nil, apperr.Conflict("奖励超出账户数值范围")
			}
		}
		inviterAccount := s.accountLocked(invite.InviterID)
		inviterAccount.Balance += reward
		inviterAccount.LifetimeEarned += reward
		inviterAccount.UpdatedAt = now
		s.appendLedgerLocked(billing.LedgerEntry{
			UserID: invite.InviterID, Type: billing.LedgerGrant, Amount: reward,
			BalanceAfter: inviterAccount.Balance, HeldAfter: inviterAccount.Held,
			Scene: "邀请奖励补发", RefID: invite.InviteeID, Note: "人工审核通过",
		})
		inviteeAccount := s.accountLocked(invite.InviteeID)
		inviteeAccount.Balance += reward
		inviteeAccount.LifetimeEarned += reward
		inviteeAccount.UpdatedAt = now
		s.appendLedgerLocked(billing.LedgerEntry{
			UserID: invite.InviteeID, Type: billing.LedgerGrant, Amount: reward,
			BalanceAfter: inviteeAccount.Balance, HeldAfter: inviteeAccount.Held,
			Scene: "受邀注册奖励补发", RefID: invite.InviterID, Note: "人工审核通过",
		})
		invite.Status = "accepted"
		invite.Reward = reward
		invite.Risk = "low"
		invite.Reason = firstNonEmpty(reason, "人工审核通过")
		s.addNotificationLocked(invite.InviterID, "invite", "邀请奖励已补发", "人工核验通过，邀请奖励已到账。", "/billing")
		s.addNotificationLocked(invite.InviteeID, "invite", "邀请奖励已补发", "人工核验通过，受邀注册奖励已到账。", "/billing")
	case "freeze":
		if reason == "" {
			return nil, apperr.BadRequest("请填写冻结原因")
		}
		invite.Status = "frozen"
		invite.Reason = reason
	}
	invite.ReviewedBy = actor.DisplayName
	invite.ReviewedAt = &now
	s.auditLocked(actor, "admin.invite."+action, "invite", invite.ID, "邀请审核："+firstNonEmpty(reason, action))
	s.markDirtyLocked()
	result := copyValue(*invite)
	return &result, nil
}
