package app

import (
	"fmt"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) applyPointLotLocked(entry *billing.LedgerEntry) {
	if entry.Amount <= 0 || (entry.Type != billing.LedgerGrant && entry.Type != billing.LedgerAdjust) {
		return
	}
	if entry.ExpiresAt == nil && s.settings != nil && s.settings.PointsValidityDays > 0 {
		entry.ExpiresAt = timePtr(entry.CreatedAt.AddDate(0, 0, s.settings.PointsValidityDays))
	}
	account := s.accountLocked(entry.UserID)
	lot := billing.PointLot{
		ID: idgen.New("lot"), Amount: entry.Amount, Remaining: entry.Amount,
		Source: entry.Scene, CreatedAt: entry.CreatedAt,
	}
	if entry.Scene == billing.MemberGrant || entry.Scene == billing.RechargeGrant {
		lot.RefID = entry.RefID
	}
	if entry.ExpiresAt != nil {
		expiresAt := *entry.ExpiresAt
		lot.ExpiresAt = &expiresAt
	}
	account.Lots = append(account.Lots, lot)
	account.RefreshExpiry(time.Now().UTC())
}

func (s *Service) expireAccountLocked(account *billing.Account, now time.Time) int64 {
	expired := account.ExpireAvailableLots(now)
	if expired == 0 {
		return 0
	}
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID: account.UserID, Type: billing.LedgerExpire, Amount: -expired,
		BalanceAfter: account.Balance, HeldAfter: account.Held,
		Scene: "积分到期", Note: fmt.Sprintf("%d 积分超过有效期已回收", expired),
		CreatedAt: now,
	})
	s.addNotificationLocked(account.UserID, "billing", "积分已到期", fmt.Sprintf("%d 积分已超过有效期并回收。", expired), "/billing")
	s.markDirtyLocked()
	return expired
}

func (s *Service) expirePointLots(now time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var expiredTotal int64
	for _, account := range s.accounts {
		expiredTotal += s.expireAccountLocked(account, now)
	}
	if expiredTotal > 0 {
		s.auditLocked(identity.Actor{DisplayName: "积分系统"}, "billing.points.expire", "point_ledger", "batch",
			fmt.Sprintf("自动回收到期积分 %d", expiredTotal))
	}
	return expiredTotal
}
