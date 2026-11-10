package app

import (
	"fmt"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type FreeQuota struct {
	DailyPoints     int64      `json:"dailyPoints"`
	GrantedToday    int64      `json:"grantedToday"`
	RemainingPoints int64      `json:"remainingPoints"`
	LastGrantedAt   *time.Time `json:"lastGrantedAt,omitempty"`
	NextGrantAt     time.Time  `json:"nextGrantAt"`
	Member          bool       `json:"member"`
	CanClaim        bool       `json:"canClaim"`
}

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
	const dailyPoints int64 = 20
	last := s.dailyGrants[user.ID]
	sameDay := !last.IsZero() && last.Format("2006-01-02") == now.Format("2006-01-02")
	grantedToday := int64(0)
	if sameDay {
		grantedToday = dailyPoints
	}
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	quota := &FreeQuota{
		DailyPoints:     dailyPoints,
		GrantedToday:    grantedToday,
		RemainingPoints: dailyPoints - grantedToday,
		NextGrantAt:     next,
		Member:          member,
		CanClaim:        !member && !sameDay,
	}
	if !last.IsZero() {
		quota.LastGrantedAt = &last
	}
	return quota
}

type PointsReconciliation struct {
	UserID          string    `json:"userId"`
	Nickname        string    `json:"nickname"`
	Balance         int64     `json:"balance"`
	Held            int64     `json:"held"`
	LedgerBalance   int64     `json:"ledgerBalance"`
	LedgerHeld      int64     `json:"ledgerHeld"`
	Granted         int64     `json:"granted"`
	Reserved        int64     `json:"reserved"`
	Settled         int64     `json:"settled"`
	Released        int64     `json:"released"`
	Refunded        int64     `json:"refunded"`
	Adjusted        int64     `json:"adjusted"`
	Expired         int64     `json:"expired"`
	EntryCount      int       `json:"entryCount"`
	BalanceMatches  bool      `json:"balanceMatches"`
	HeldMatches     bool      `json:"heldMatches"`
	CheckedAt       time.Time `json:"checkedAt"`
	DiscrepancyNote string    `json:"discrepancyNote,omitempty"`
}

func (s *Service) ReconcilePoints() []PointsReconciliation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now().UTC()
	byUser := map[string]*PointsReconciliation{}
	for _, account := range s.accounts {
		user := s.users[account.UserID]
		if user == nil {
			continue
		}
		byUser[account.UserID] = &PointsReconciliation{
			UserID: account.UserID, Nickname: user.Nickname,
			Balance: account.Balance, Held: account.Held, CheckedAt: now,
		}
	}
	for _, entry := range s.ledger {
		item := byUser[entry.UserID]
		if item == nil {
			continue
		}
		item.EntryCount++
		item.LedgerBalance = entry.BalanceAfter
		item.LedgerHeld = entry.HeldAfter
		switch entry.Type {
		case billing.LedgerGrant:
			item.Granted += entry.Amount
		case billing.LedgerReserve:
			item.Reserved += -entry.Amount
		case billing.LedgerSettle:
			item.Settled += -entry.Amount
		case billing.LedgerRelease:
			item.Released += entry.Amount
		case billing.LedgerRefund:
			item.Refunded += entry.Amount
		case billing.LedgerAdjust:
			item.Adjusted += entry.Amount
		case billing.LedgerExpire:
			item.Expired += -entry.Amount
		}
	}
	result := make([]PointsReconciliation, 0, len(byUser))
	for _, item := range byUser {
		item.BalanceMatches = item.Balance == item.LedgerBalance
		item.HeldMatches = item.Held == item.LedgerHeld
		if !item.BalanceMatches {
			item.DiscrepancyNote = fmt.Sprintf("账户余额 %d 与账本推算余额 %d 不一致", item.Balance, item.LedgerBalance)
		} else if !item.HeldMatches {
			item.DiscrepancyNote = fmt.Sprintf("冻结积分 %d 与账本推算冻结 %d 不一致", item.Held, item.LedgerHeld)
		}
		result = append(result, *item)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].BalanceMatches != result[j].BalanceMatches {
			return !result[i].BalanceMatches
		}
		return result[i].Nickname < result[j].Nickname
	})
	return result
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
