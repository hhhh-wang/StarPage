package billing

import (
	"math"
	"testing"
	"time"
)

func TestSettledTotalsPreserveAppendOrderAndAvoidReserveAsCost(t *testing.T) {
	now := time.Now().UTC()
	entries := []LedgerEntry{{UserID: "owner", RefID: "first", Type: LedgerReserve, Amount: -20, HeldAfter: 20}, {UserID: "owner", RefID: "first", Type: LedgerSettle, HeldAfter: 0}, {UserID: "owner", RefID: "legacy", Type: LedgerSettle, Amount: -7}, {UserID: "owner", RefID: "failed", Type: LedgerReserve, Amount: -30, HeldAfter: 30}, {UserID: "owner", RefID: "failed", Type: LedgerRelease, Amount: 30, HeldAfter: 0}, {Type: LedgerSettle, Amount: -100, CreatedAt: now.Add(time.Hour)}}
	total, err := SumSettled(entries, now)
	if err != nil || total.Amount != 27 || total.ByRef["first"] != 20 || total.ByRef["legacy"] != 7 || total.ByRef["failed"] != 0 {
		t.Fatal("预扣释放、历史扣减或未来时间影响了结算消耗", total, err)
	}
	if _, err := SumSettled([]LedgerEntry{{Type: LedgerSettle, Amount: math.MinInt64}}, now); err == nil {
		t.Fatal("账本极值取反溢出未拒绝")
	}
}
