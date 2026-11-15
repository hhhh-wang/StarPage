package billing

import (
	"math"
	"testing"
	"time"
)

func TestDirectoryAccountViewCannotChangeLotsAndClampsExpiryWithoutOverflow(t *testing.T) {
	now := time.Now().UTC()
	expires := now.Add(time.Hour)
	account := Account{Balance: 100, Lots: []PointLot{{ID: "exhausted"}, {ID: "first", Remaining: math.MaxInt64, ExpiresAt: &expires}, {ID: "second", Remaining: math.MaxInt64, ExpiresAt: &expires}}}
	view := AccountView(account, now)
	if view.ExpiringSoon != 100 || len(view.Lots) != 2 || len(account.Lots) != 3 || account.Lots[0].ID != "exhausted" || account.ExpiringSoon != 0 {
		t.Fatal("读取积分到期摘要改变原批次或累计溢出")
	}
	*view.Lots[0].ExpiresAt = now
	if !account.Lots[1].ExpiresAt.Equal(expires) {
		t.Fatal("返回积分摘要共享原到期指针")
	}
}
