package billing

import (
	"math"
	"sort"
	"time"
)

func AccountView(account Account, now time.Time) Account {
	result := copyAccount(account)
	result.ExpireAvailableLots(now)
	result.RefreshExpiry(now)
	return result
}

func (lot PointLot) available() int64 {
	amount := lot.Remaining
	for _, reserved := range lot.Reservations {
		amount -= reserved
	}
	return max(0, amount)
}

// 充值退款先扣对应的充值批次。旧账本可能没有来源标识，回收时保留仍在生效的会员批次。
func (account *Account) RefundRecharge(orderID string, points int64, now time.Time) (int64, bool) {
	if account == nil || points <= 0 {
		return 0, false
	}
	candidate := copyAccount(*account)
	expired := candidate.ExpireAvailableLots(now)
	if candidate.Balance < points {
		return 0, false
	}
	var sourceRemaining int64
	foundSource := false
	for _, lot := range candidate.Lots {
		if lot.RefID != orderID || lot.Source != RechargeGrant {
			continue
		}
		foundSource = true
		if lot.Remaining < 0 || len(lot.Reservations) > 0 || lot.Remaining > math.MaxInt64-sourceRemaining {
			return 0, false
		}
		sourceRemaining += lot.Remaining
	}
	if !foundSource || sourceRemaining < points {
		return 0, false
	}
	remaining := points
	for i := range candidate.Lots {
		lot := &candidate.Lots[i]
		if lot.RefID == orderID && lot.Source == RechargeGrant {
			take := min(lot.Remaining, remaining)
			lot.Remaining -= take
			remaining -= take
		}
	}
	if remaining != 0 {
		return 0, false
	}
	candidate.Balance -= points
	candidate.UpdatedAt = now.UTC()
	candidate.RefreshExpiry(now)
	*account = candidate
	return expired, true
}

func (account *Account) ConsumeLots(amount int64) {
	account.consumeLots(amount, false)
}

func (account *Account) sortLots() {
	sort.SliceStable(account.Lots, func(i, j int) bool {
		left, right := account.Lots[i], account.Lots[j]
		if left.ExpiresAt != nil && right.ExpiresAt == nil {
			return true
		}
		if left.ExpiresAt == nil && right.ExpiresAt != nil {
			return false
		}
		if left.ExpiresAt != nil && right.ExpiresAt != nil && !left.ExpiresAt.Equal(*right.ExpiresAt) {
			return left.ExpiresAt.Before(*right.ExpiresAt)
		}
		return left.CreatedAt.Before(right.CreatedAt)
	})
}

func (account *Account) consumeLots(amount int64, preserveMembership bool) {
	account.sortLots()
	for index := range account.Lots {
		if preserveMembership && account.Lots[index].Source == MemberGrant {
			continue
		}
		take := min(account.Lots[index].available(), amount)
		if take > 0 {
			account.Lots[index].Remaining -= take
			amount -= take
		}
		if amount == 0 {
			break
		}
	}
}

func (account *Account) RefreshExpiry(now time.Time) {
	soon := int64(0)
	kept := account.Lots[:0]
	for _, lot := range account.Lots {
		if lot.Remaining <= 0 {
			continue
		}
		kept = append(kept, lot)
		if lot.ExpiresAt != nil && !lot.ExpiresAt.After(now.AddDate(0, 0, 7)) {
			remaining := max(0, account.Balance-soon)
			soon += min(lot.available(), remaining)
		}
	}
	account.Lots, account.ExpiringSoon = kept, soon
}

// ExpireAvailableLots reclaims only available points. Held points settle or expire on release.
func (account *Account) ExpireAvailableLots(now time.Time) int64 {
	remaining := account.Balance
	for index := range account.Lots {
		lot := &account.Lots[index]
		if remaining == 0 {
			break
		}
		if lot.Remaining <= 0 || lot.ExpiresAt == nil || lot.ExpiresAt.After(now) {
			continue
		}
		take := min(lot.available(), remaining)
		lot.Remaining -= take
		remaining -= take
	}
	expired := account.Balance - remaining
	if expired > 0 {
		account.Balance = remaining
		account.UpdatedAt = now
	}
	account.RefreshExpiry(now)
	return expired
}
