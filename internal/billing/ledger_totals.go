package billing

import (
	"errors"
	"math"
	"time"
)

type SettledTotals struct {
	Amount int64
	ByRef  map[string]int64
}

// 输入保持账本追加顺序；预扣不算消耗，历史负数结算与仅减少冻结额的结算使用同一口径。
func SumSettled(entries []LedgerEntry, now time.Time) (SettledTotals, error) {
	result := SettledTotals{ByRef: map[string]int64{}}
	held := map[string]int64{}
	for _, entry := range entries {
		if entry.CreatedAt.After(now) {
			continue
		}
		if entry.HeldAfter < 0 || entry.Amount == math.MinInt64 {
			return result, errors.New("积分结算账本数值无效")
		}
		amount := LedgerSettled(entry, held[entry.UserID])
		held[entry.UserID] = entry.HeldAfter
		if amount < 0 || result.Amount > math.MaxInt64-amount || result.ByRef[entry.RefID] > math.MaxInt64-amount {
			return result, errors.New("累计积分消耗超出范围")
		}
		result.Amount += amount
		if entry.RefID != "" {
			result.ByRef[entry.RefID] += amount
		}
	}
	return result, nil
}
