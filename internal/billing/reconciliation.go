package billing

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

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

type ReconciliationSummary struct {
	CheckedAt     time.Time              `json:"checkedAt"`
	Accounts      int                    `json:"accounts"`
	Discrepancies int                    `json:"discrepancies"`
	TotalGranted  int64                  `json:"totalGranted"`
	TotalSettled  int64                  `json:"totalSettled"`
	Items         []PointsReconciliation `json:"items"`
}

func reconciliationAdd(target *int64, amount int64) error {
	if amount > 0 && *target > math.MaxInt64-amount || amount < 0 && *target < math.MinInt64-amount {
		return errors.New("point reconciliation total is out of range")
	}
	*target += amount
	return nil
}

// 对账使用原追加顺序；held-only结算必须比较同一账户的前一条冻结值。
func BuildReconciliation(accounts []Account, names map[string]string, ledger []LedgerEntry, now time.Time) (*ReconciliationSummary, error) {
	result := &ReconciliationSummary{CheckedAt: now.UTC(), Items: []PointsReconciliation{}}
	byUser := map[string]*PointsReconciliation{}
	for _, account := range accounts {
		name, exists := names[account.UserID]
		if !exists {
			continue
		}
		byUser[account.UserID] = &PointsReconciliation{UserID: account.UserID, Nickname: name, Balance: account.Balance, Held: account.Held, CheckedAt: result.CheckedAt}
	}
	for _, entry := range ledger {
		row := byUser[entry.UserID]
		if row == nil {
			continue
		}
		previousHeld := row.LedgerHeld
		row.EntryCount++
		row.LedgerBalance, row.LedgerHeld = entry.BalanceAfter, entry.HeldAfter
		var target *int64
		amount := entry.Amount
		switch entry.Type {
		case LedgerGrant:
			target = &row.Granted
		case LedgerReserve:
			target = &row.Reserved
		case LedgerSettle:
			target = &row.Settled
			if entry.Amount == math.MinInt64 || entry.Amount == 0 && entry.HeldAfter < 0 && previousHeld > math.MaxInt64+entry.HeldAfter {
				return nil, errors.New("point settlement value is out of range")
			}
			amount = LedgerSettled(entry, previousHeld)
		case LedgerRelease:
			target = &row.Released
		case LedgerRefund:
			target = &row.Refunded
		case LedgerAdjust:
			target = &row.Adjusted
		case LedgerExpire:
			target = &row.Expired
		}
		if entry.Type == LedgerReserve || entry.Type == LedgerRefund || entry.Type == LedgerExpire {
			if amount == math.MinInt64 {
				return nil, errors.New("point ledger value is out of range")
			}
			amount = -amount
		}
		if target != nil {
			if err := reconciliationAdd(target, amount); err != nil {
				return nil, err
			}
		}
	}
	for _, row := range byUser {
		row.BalanceMatches, row.HeldMatches = row.Balance == row.LedgerBalance, row.Held == row.LedgerHeld
		if !row.BalanceMatches {
			row.DiscrepancyNote = fmt.Sprintf("账户余额 %d 与账本推算余额 %d 不一致", row.Balance, row.LedgerBalance)
		} else if !row.HeldMatches {
			row.DiscrepancyNote = fmt.Sprintf("冻结积分 %d 与账本推算冻结 %d 不一致", row.Held, row.LedgerHeld)
		}
		if !row.BalanceMatches || !row.HeldMatches {
			result.Discrepancies++
		}
		if err := reconciliationAdd(&result.TotalGranted, row.Granted); err != nil {
			return nil, err
		}
		if err := reconciliationAdd(&result.TotalSettled, row.Settled); err != nil {
			return nil, err
		}
		result.Items = append(result.Items, *row)
	}
	sort.Slice(result.Items, func(i, j int) bool {
		a, b := result.Items[i], result.Items[j]
		if a.BalanceMatches != b.BalanceMatches {
			return !a.BalanceMatches
		}
		return a.Nickname < b.Nickname || a.Nickname == b.Nickname && a.UserID < b.UserID
	})
	result.Accounts = len(result.Items)
	return result, nil
}
