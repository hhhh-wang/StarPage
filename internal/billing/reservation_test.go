package billing

import (
	"math"
	"reflect"
	"testing"
	"time"
)

func TestReservationReplaySettlementAndReleaseKeepEachOtherExclusive(t *testing.T) {
	now := time.Unix(100, 0)
	account := Account{UserID: "owner", Balance: 20, LifetimeEarned: 20}
	held, reserve, err := PrepareReservation(account, 3, "job", "text", nil, now)
	if err != nil || held.Balance != 17 || held.Held != 3 || reserve == nil || account.Balance != 20 {
		t.Fatal(held, reserve, err)
	}
	entries := []LedgerEntry{*reserve}
	replay, entry, err := PrepareReservation(held, 3, "job", "text", entries, now)
	if err != nil || entry != nil || !reflect.DeepEqual(replay, held) {
		t.Fatal("reservation replay charged again", replay, entry, err)
	}
	done, settle, err := PrepareSettlement(held, 3, "job", entries, now)
	if err != nil || done.Held != 0 || done.Balance != 17 || done.LifetimeSpent != 3 {
		t.Fatal(done, err)
	}
	entries = append(entries, *settle)
	if _, entry, err := PrepareSettlement(done, 3, "job", entries, now); err != nil || entry != nil {
		t.Fatal("settlement replay appended another entry", entry, err)
	}
	if _, _, err := PrepareRelease(done, 3, "job", "cancel", entries, now); err == nil {
		t.Fatal("a settled reservation was released")
	}
	returned, release, err := PrepareRelease(held, 3, "job", "cancel", entries[:1], now)
	if err != nil || returned.Balance != 20 || returned.Held != 0 || release.Amount != 3 {
		t.Fatal(returned, release, err)
	}
	if _, _, err := PrepareSettlement(returned, 3, "job", append(entries[:1:1], *release), now); err == nil {
		t.Fatal("a released reservation was settled")
	}
}

func TestReservationRejectsBrokenHeldAmountAndConsumesExpiringLotsFirst(t *testing.T) {
	now := time.Unix(100, 0)
	expires := now.Add(time.Hour)
	account := Account{UserID: "owner", Balance: 5, Held: 4, Lots: []PointLot{{ID: "permanent", Remaining: 5}, {ID: "expiring", Remaining: 4, ExpiresAt: &expires}}}
	before := copyAccount(account)
	entries := []LedgerEntry{{UserID: "owner", RefID: "job", Type: LedgerReserve, Amount: -4}}
	done, _, err := PrepareSettlement(account, 4, "job", entries, now)
	if err != nil || len(done.Lots) != 1 || done.Lots[0].ID != "permanent" || done.ExpiringSoon != 0 || !reflect.DeepEqual(account, before) {
		t.Fatal("settlement changed the original lots or consumed them in the wrong order", done, err)
	}
	account.Held = 3
	if _, _, err := PrepareRelease(account, 4, "job", "cancel", entries, now); err == nil {
		t.Fatal("a missing held amount was silently clamped")
	}
	account.Held, account.Balance = 4, math.MaxInt64
	if _, _, err := PrepareRelease(account, 4, "job", "cancel", entries, now); err == nil {
		t.Fatal("a release overflowed the account")
	}
	if _, _, err := PrepareSettlement(account, 3, "job", entries, now); err == nil {
		t.Fatal("a reservation was settled for a different cost")
	}
}
