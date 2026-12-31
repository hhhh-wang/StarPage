package billing

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxAdminAmount = int64(1_000_000_000)

func PreparePlan(input Plan) (Plan, error) {
	next := input
	next.Name = strings.TrimSpace(input.Name)
	next.Tagline = strings.TrimSpace(input.Tagline)
	next.Period = strings.TrimSpace(input.Period)
	next.Badge = strings.TrimSpace(input.Badge)
	if next.ID == "" || next.Name == "" || utf8.RuneCountInString(next.Name) > 40 {
		return input, errors.New("套餐名称需为 1–40 个字符")
	}
	if next.PriceCents < 0 || next.OriginalPriceCents < 0 || next.PriceCents > MaxAdminAmount || next.OriginalPriceCents > MaxAdminAmount {
		return input, errors.New("套餐金额需在 0–10000000 元之间")
	}
	if next.Level < 0 || next.Level > 100 || next.Period == "" || utf8.RuneCountInString(next.Period) > 20 || utf8.RuneCountInString(next.Tagline) > 200 || utf8.RuneCountInString(next.Badge) > 30 {
		return input, errors.New("套餐等级或说明字段无效")
	}
	if !ValidPlanPeriod(next.Period) && !(next.ID == PlanFree && next.Period == "永久") {
		return input, errors.New("请填写有效套餐周期，例如 7 天、月、3 个月、半年或年")
	}
	if len(input.Benefits) > 30 {
		return input, errors.New("套餐最多 30 条权益说明")
	}
	next.Benefits = []string{}
	for _, line := range input.Benefits {
		line = strings.TrimSpace(line)
		if line == "" || utf8.RuneCountInString(line) > 200 {
			return input, errors.New("每条权益说明需为 1–200 个字符")
		}
		next.Benefits = append(next.Benefits, line)
	}
	return next, nil
}

// LedgerSettled supports both historical negative settlements and held-only settlements.
func LedgerSettled(entry LedgerEntry, previousHeld int64) int64 {
	if entry.Type != LedgerSettle {
		return 0
	}
	if entry.Amount < 0 {
		return -entry.Amount
	}
	if entry.Amount == 0 && previousHeld > entry.HeldAfter {
		return previousHeld - entry.HeldAfter
	}
	return 0
}
