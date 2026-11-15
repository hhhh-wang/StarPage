package billing

import (
	"math"
	"reflect"
	"testing"
	"time"
)

func TestReconciliationUsesAppendOrderAndLegacySettlement(t *testing.T) {
	now := time.Date(2026, 4, 5, 6, 7, 8, 900, time.UTC)
	accounts := []Account{{UserID: "current", Balance: 72}, {UserID: "legacy", Balance: 50}}
	ledger := []LedgerEntry{
		{UserID: "current", Type: LedgerGrant, Amount: 100, BalanceAfter: 100, CreatedAt: now},
		{UserID: "current", Type: LedgerReserve, Amount: -40, BalanceAfter: 60, HeldAfter: 40, CreatedAt: now.Add(-time.Hour)},
		{UserID: "current", Type: LedgerSettle, Amount: 0, BalanceAfter: 60, HeldAfter: 20, CreatedAt: now.Add(-2 * time.Hour)},
		{UserID: "current", Type: LedgerRelease, Amount: 20, BalanceAfter: 80},
		{UserID: "current", Type: LedgerRefund, Amount: -10, BalanceAfter: 70},
		{UserID: "current", Type: LedgerAdjust, Amount: 5, BalanceAfter: 75},
		{UserID: "current", Type: LedgerExpire, Amount: -3, BalanceAfter: 72},
		{UserID: "legacy", Type: LedgerSettle, Amount: -30, BalanceAfter: 50},
	}
	original := append([]LedgerEntry(nil), ledger...)
	result, err := BuildReconciliation(accounts, map[string]string{"current": "当前账户", "legacy": "历史账户"}, ledger, now)
	if err != nil || result.Accounts != 2 || result.Discrepancies != 0 || result.TotalGranted != 100 || result.TotalSettled != 50 || !result.CheckedAt.Equal(now) || !reflect.DeepEqual(ledger, original) {
		t.Fatal("对账重排了原流水、丢失旧结算语义或修改输入", result, err)
	}
	for _, row := range result.Items {
		if row.UserID == "current" && (row.Settled != 20 || row.Reserved != 40 || row.Released != 20 || row.Refunded != 10 || row.Adjusted != 5 || row.Expired != 3 || row.EntryCount != 7) {
			t.Fatal("账户对账未保持各项原账本语义", row)
		}
	}
}

func TestReconciliationRejectsOverflowAndMarksHeldMismatch(t *testing.T) {
	result, err := BuildReconciliation([]Account{{UserID: "held", Balance: 5, Held: 2}}, map[string]string{"held": "冻结差异"}, []LedgerEntry{{UserID: "held", Type: LedgerGrant, Amount: 5, BalanceAfter: 5}}, time.Now())
	if err != nil || result.Discrepancies != 1 || !result.Items[0].BalanceMatches || result.Items[0].HeldMatches || result.Items[0].DiscrepancyNote == "" {
		t.Fatal("冻结差异没有进入对账结果", result, err)
	}
	for _, ledger := range [][]LedgerEntry{
		{{UserID: "held", Type: LedgerGrant, Amount: math.MaxInt64}, {UserID: "held", Type: LedgerGrant, Amount: 1}},
		{{UserID: "held", Type: LedgerSettle, Amount: math.MinInt64}},
	} {
		if _, err := BuildReconciliation([]Account{{UserID: "held"}}, map[string]string{"held": "溢出账户"}, ledger, time.Now()); err == nil {
			t.Fatal("对账数值溢出被静默截断")
		}
	}
}

func TestFreeQuotaKeepsUTCBoundaryAndDoesNotClaimFutureRecords(t *testing.T) {
	now := time.Date(2026, 4, 5, 23, 59, 0, 0, time.UTC)
	last := now.In(time.FixedZone("offset", 8*60*60))
	quota := BuildFreeQuota(false, last, now)
	if quota.CanClaim || quota.GrantedToday != 20 || quota.RemainingPoints != 0 || quota.LastGrantedAt == nil || !quota.LastGrantedAt.Equal(last) || !quota.NextGrantAt.Equal(time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("每日配额使用了非 UTC 日期或没有保留原领取时间", quota)
	}
	if quota := BuildFreeQuota(false, now.Add(48*time.Hour), now); quota.CanClaim {
		t.Fatal("未来领取记录允许再次发放积分")
	}
	if quota := BuildFreeQuota(true, time.Time{}, now); quota.CanClaim || !quota.Member {
		t.Fatal("会员误用了免费领取资格")
	}
}
