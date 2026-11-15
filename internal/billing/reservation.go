package billing

import (
	"math"
	"sort"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type reservation struct {
	amount   int64
	reserved bool
	terminal string
}

func readReservation(account Account, cost int64, refID string, entries []LedgerEntry) (reservation, error) {
	if cost < 0 || account.Balance < 0 || account.Held < 0 || account.LifetimeSpent < 0 || account.UserID == "" || refID == "" {
		return reservation{}, apperr.Conflict("积分账户或预扣信息无效")
	}
	var state reservation
	for _, entry := range entries {
		if entry.UserID != account.UserID || entry.RefID != refID {
			continue
		}
		switch entry.Type {
		case LedgerReserve:
			if state.reserved || entry.Amount >= 0 || entry.Amount == math.MinInt64 {
				return reservation{}, apperr.Conflict("任务预扣账本不一致")
			}
			state.reserved, state.amount = true, -entry.Amount
		case LedgerSettle, LedgerRelease:
			if state.terminal != "" || entry.Type == LedgerSettle && entry.Amount != 0 || entry.Type == LedgerRelease && entry.Amount != cost {
				return reservation{}, apperr.Conflict("任务结算账本不一致")
			}
			state.terminal = entry.Type
		}
	}
	if state.reserved && state.amount != cost || state.terminal != "" && !state.reserved {
		return reservation{}, apperr.Conflict("任务预扣金额与账本不一致")
	}
	return state, nil
}

func PrepareReservation(account Account, cost int64, refID, scene string, entries []LedgerEntry, now time.Time) (Account, *LedgerEntry, error) {
	state, err := readReservation(account, cost, refID, entries)
	if err != nil {
		return Account{}, nil, err
	}
	if cost == 0 {
		return account, nil, nil
	}
	if state.terminal != "" {
		return Account{}, nil, apperr.Conflict("任务预扣已结束，不能重新扣费")
	}
	if state.reserved {
		return account, nil, nil
	}
	if account.Balance < cost {
		return Account{}, nil, apperr.InsufficientPoints("积分不足，请重新确认本次预估")
	}
	if account.Held > math.MaxInt64-cost {
		return Account{}, nil, apperr.Conflict("积分冻结额度超出范围")
	}
	account = copyAccount(account)
	account.Balance -= cost
	account.Held += cost
	account.UpdatedAt = now.UTC()
	refreshExpiry(&account, now)
	return account, &LedgerEntry{UserID: account.UserID, Type: LedgerReserve, Amount: -cost, BalanceAfter: account.Balance, HeldAfter: account.Held, Scene: scene, RefID: refID, Note: "生成任务预扣", CreatedAt: account.UpdatedAt}, nil
}

func PrepareSettlement(account Account, cost int64, refID string, entries []LedgerEntry, now time.Time) (Account, *LedgerEntry, error) {
	state, err := readReservation(account, cost, refID, entries)
	if err != nil {
		return Account{}, nil, err
	}
	if cost == 0 || state.terminal == LedgerSettle {
		return account, nil, nil
	}
	if !state.reserved || state.terminal != "" || account.Held < cost || account.LifetimeSpent > math.MaxInt64-cost {
		return Account{}, nil, apperr.Conflict("任务预扣不能结算，请先核对积分账本")
	}
	account = copyAccount(account)
	consumeLots(&account, cost)
	account.Held -= cost
	account.LifetimeSpent += cost
	account.UpdatedAt = now.UTC()
	refreshExpiry(&account, now)
	return account, &LedgerEntry{UserID: account.UserID, Type: LedgerSettle, BalanceAfter: account.Balance, HeldAfter: account.Held, Scene: "生成任务结算", RefID: refID, Note: "预扣积分已结算", CreatedAt: account.UpdatedAt}, nil
}

func PrepareRelease(account Account, cost int64, refID, scene string, entries []LedgerEntry, now time.Time) (Account, *LedgerEntry, error) {
	state, err := readReservation(account, cost, refID, entries)
	if err != nil {
		return Account{}, nil, err
	}
	if cost == 0 || state.terminal == LedgerRelease {
		return account, nil, nil
	}
	if !state.reserved || state.terminal != "" || account.Held < cost || account.Balance > math.MaxInt64-cost {
		return Account{}, nil, apperr.Conflict("任务预扣不能退回，请先核对积分账本")
	}
	account = copyAccount(account)
	account.Held -= cost
	account.Balance += cost
	account.UpdatedAt = now.UTC()
	refreshExpiry(&account, now)
	return account, &LedgerEntry{UserID: account.UserID, Type: LedgerRelease, Amount: cost, BalanceAfter: account.Balance, HeldAfter: account.Held, Scene: scene, RefID: refID, Note: "预扣积分退回", CreatedAt: account.UpdatedAt}, nil
}

func copyAccount(account Account) Account {
	if account.Lots == nil {
		return account
	}
	account.Lots = append([]PointLot(nil), account.Lots...)
	for index := range account.Lots {
		if value := account.Lots[index].ExpiresAt; value != nil {
			expires := *value
			account.Lots[index].ExpiresAt = &expires
		}
	}
	return account
}

func consumeLots(account *Account, amount int64) {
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
	for index := range account.Lots {
		take := account.Lots[index].Remaining
		if take > amount {
			take = amount
		}
		if take > 0 {
			account.Lots[index].Remaining -= take
			amount -= take
		}
		if amount == 0 {
			break
		}
	}
}

func refreshExpiry(account *Account, now time.Time) {
	soon := int64(0)
	kept := account.Lots[:0]
	for _, lot := range account.Lots {
		if lot.Remaining <= 0 {
			continue
		}
		kept = append(kept, lot)
		if lot.ExpiresAt != nil && !lot.ExpiresAt.After(now.AddDate(0, 0, 7)) {
			if lot.Remaining >= account.Balance-soon {
				soon = account.Balance
			} else {
				soon += lot.Remaining
			}
		}
	}
	account.Lots, account.ExpiringSoon = kept, soon
}
