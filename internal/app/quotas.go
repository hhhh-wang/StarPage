package app

import (
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type FreeQuota = billing.FreeQuota

func (s *Service) FreeQuota(userID string) (*FreeQuota, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	return s.freeQuotaLocked(user), nil
}

func (s *Service) ClaimDailyPoints(userID string) (*FreeQuota, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	quota := s.freeQuotaLocked(user)
	if !quota.CanClaim {
		if quota.Member {
			return nil, apperr.Conflict("会员账户无需领取每日免费积分")
		}
		return nil, apperr.Conflict("今日免费积分已领取，请明天再来")
	}
	now := time.Now().UTC()
	account := s.accountLocked(userID)
	account.Balance += quota.DailyPoints
	account.LifetimeEarned += quota.DailyPoints
	account.UpdatedAt = now
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       userID,
		Type:         billing.LedgerGrant,
		Amount:       quota.DailyPoints,
		BalanceAfter: account.Balance,
		HeldAfter:    account.Held,
		Scene:        "每日免费积分",
		RefID:        "daily:" + now.Format("2006-01-02"),
		Note:         "免费账户每日创作额度",
		ExpiresAt:    timePtr(now.AddDate(0, 0, 30)),
	})
	s.dailyGrants[userID] = now
	return s.freeQuotaLocked(user), nil
}

func (s *Service) freeQuotaLocked(user *identity.User) *FreeQuota {
	now := time.Now().UTC()
	_, plan := s.activeSubscriptionLocked(user.ID)
	member := plan != nil && plan.Level > 0
	return billing.BuildFreeQuota(member, s.dailyGrants[user.ID], now)
}

type PointsReconciliation = billing.PointsReconciliation

func (s *Service) ReconcilePoints() []PointsReconciliation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, err := s.reconcilePointsLocked()
	if err != nil {
		return nil
	}
	return result.Items
}

func (s *Service) reconcilePointsLocked() (*billing.ReconciliationSummary, error) {
	accounts := []billing.Account{}
	names := map[string]string{}
	for _, account := range s.accounts {
		user := s.users[account.UserID]
		if user == nil {
			continue
		}
		accounts = append(accounts, billing.Account{UserID: account.UserID, Balance: account.Balance, Held: account.Held})
		names[account.UserID] = user.Nickname
	}
	ledger := make([]billing.LedgerEntry, 0, len(s.ledger))
	for _, entry := range s.ledger {
		ledger = append(ledger, *entry)
	}
	return billing.BuildReconciliation(accounts, names, ledger, time.Now().UTC())
}

func (s *Service) ReconcilePointsSummary() map[string]any {
	items := s.ReconcilePoints()
	discrepancies := 0
	var granted, spent int64
	for _, item := range items {
		if !item.BalanceMatches || !item.HeldMatches {
			discrepancies++
		}
		granted += item.Granted
		spent += item.Settled
	}
	return map[string]any{
		"checkedAt":     time.Now().UTC(),
		"accounts":      len(items),
		"discrepancies": discrepancies,
		"totalGranted":  granted,
		"totalSettled":  spent,
		"items":         items,
	}
}
