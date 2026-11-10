package app

import (
	"fmt"
	"sort"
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
	if entry.ExpiresAt != nil {
		expiresAt := *entry.ExpiresAt
		lot.ExpiresAt = &expiresAt
	}
	account.Lots = append(account.Lots, lot)
	s.refreshAccountExpiryLocked(account)
}

func (s *Service) refreshAccountExpiryLocked(account *billing.Account) {
	if account == nil {
		return
	}
	kept := account.Lots[:0]
	for _, lot := range account.Lots {
		if lot.Remaining > 0 {
			kept = append(kept, lot)
		}
	}
	account.Lots = kept
	soon := int64(0)
	deadline := time.Now().UTC().AddDate(0, 0, 7)
	for _, lot := range account.Lots {
		if lot.ExpiresAt != nil && !lot.ExpiresAt.After(deadline) {
			soon += lot.Remaining
		}
	}
	if soon > account.Balance {
		soon = account.Balance
	}
	account.ExpiringSoon = soon
}

func (s *Service) consumePointLotsLocked(account *billing.Account, amount int64) {
	if amount <= 0 || account == nil {
		return
	}
	sort.SliceStable(account.Lots, func(i, j int) bool {
		left, right := account.Lots[i], account.Lots[j]
		switch {
		case left.ExpiresAt == nil && right.ExpiresAt != nil:
			return false
		case left.ExpiresAt != nil && right.ExpiresAt == nil:
			return true
		case left.ExpiresAt != nil && right.ExpiresAt != nil && !left.ExpiresAt.Equal(*right.ExpiresAt):
			return left.ExpiresAt.Before(*right.ExpiresAt)
		default:
			return left.CreatedAt.Before(right.CreatedAt)
		}
	})
	remaining := amount
	for index := range account.Lots {
		if remaining == 0 {
			break
		}
		take := account.Lots[index].Remaining
		if take > remaining {
			take = remaining
		}
		account.Lots[index].Remaining -= take
		remaining -= take
	}
	s.refreshAccountExpiryLocked(account)
}

func (s *Service) expirePointLots(now time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	expiredTotal := int64(0)
	for userID, account := range s.accounts {
		if account.Balance <= 0 || len(account.Lots) == 0 {
			continue
		}
		expired := int64(0)
		for _, lot := range account.Lots {
			if lot.Remaining > 0 && lot.ExpiresAt != nil && !lot.ExpiresAt.After(now) {
				expired += lot.Remaining
			}
		}
		if expired > account.Balance {
			expired = account.Balance
		}
		if expired == 0 {
			s.refreshAccountExpiryLocked(account)
			continue
		}
		s.consumeExpiredLotsLocked(account, expired)
		account.Balance -= expired
		account.UpdatedAt = now
		s.refreshAccountExpiryLocked(account)
		s.appendLedgerLocked(billing.LedgerEntry{
			UserID: userID, Type: billing.LedgerExpire, Amount: -expired,
			BalanceAfter: account.Balance, HeldAfter: account.Held,
			Scene: "积分到期", Note: fmt.Sprintf("%d 积分超过有效期已回收", expired),
			CreatedAt: now,
		})
		s.addNotificationLocked(userID, "billing", "积分已到期", fmt.Sprintf("%d 积分已超过有效期并回收。", expired), "/billing")
		expiredTotal += expired
	}
	if expiredTotal > 0 {
		s.auditLocked(identity.Actor{DisplayName: "积分系统"}, "billing.points.expire", "point_ledger", "batch",
			fmt.Sprintf("自动回收到期积分 %d", expiredTotal))
		s.markDirtyLocked()
	}
	return expiredTotal
}

func (s *Service) consumeExpiredLotsLocked(account *billing.Account, amount int64) {
	now := time.Now().UTC()
	remaining := amount
	for index := range account.Lots {
		lot := &account.Lots[index]
		if remaining == 0 {
			break
		}
		if lot.Remaining <= 0 || lot.ExpiresAt == nil || lot.ExpiresAt.After(now) {
			continue
		}
		take := lot.Remaining
		if take > remaining {
			take = remaining
		}
		lot.Remaining -= take
		remaining -= take
	}
}
