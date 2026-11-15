package billing

import (
	"reflect"
	"strings"
	"testing"
)

func TestPlanPreservesFullBenefitsAndRejectsInvalidMoney(t *testing.T) {
	input := Plan{ID: "plan", Name: "测试套餐", Period: "月", Level: 1, PriceCents: 1299, Benefits: []string{strings.Repeat("权益说明", 30)}}
	next, err := PreparePlan(input)
	if err != nil || !reflect.DeepEqual(next.Benefits, input.Benefits) {
		t.Fatal("权益被截断")
	}
	next.Benefits[0] = "变化"
	if input.Benefits[0] == "变化" {
		t.Fatal("权益共享可变切片")
	}
	input.PriceCents = -1
	if _, err = PreparePlan(input); err == nil {
		t.Fatal("负价通过")
	}
	input.PriceCents = MaxAdminAmount + 1
	if _, err = PreparePlan(input); err == nil {
		t.Fatal("超限金额通过")
	}
}

func TestSettlementSupportsBothLedgerFormats(t *testing.T) {
	for _, tc := range []struct{ amount, previous, held, want int64 }{{-20, 0, 0, 20}, {0, 50, 30, 20}, {0, 20, 30, 0}, {0, 0, 0, 0}} {
		got := LedgerSettled(LedgerEntry{Type: LedgerSettle, Amount: tc.amount, HeldAfter: tc.held}, tc.previous)
		if got != tc.want {
			t.Fatalf("结算 %d，预期 %d", got, tc.want)
		}
	}
}
