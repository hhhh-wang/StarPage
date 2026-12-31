package billing

import (
	"maps"
	"math"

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
	if err := account.ensureAvailableLots(); err != nil {
		return Account{}, nil, err
	}
	if err := account.reserveLots(refID, cost); err != nil {
		return Account{}, nil, err
	}
	account.Balance -= cost
	account.Held += cost
	account.UpdatedAt = now.UTC()
	account.RefreshExpiry(now)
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
	if err := account.finishLots(refID, cost, true); err != nil {
		return Account{}, nil, err
	}
	account.Held -= cost
	account.LifetimeSpent += cost
	account.UpdatedAt = now.UTC()
	account.RefreshExpiry(now)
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
	if err := account.finishLots(refID, cost, false); err != nil {
		return Account{}, nil, err
	}
	account.Held -= cost
	account.Balance += cost
	account.UpdatedAt = now.UTC()
	account.RefreshExpiry(now)
	return account, &LedgerEntry{UserID: account.UserID, Type: LedgerRelease, Amount: cost, BalanceAfter: account.Balance, HeldAfter: account.Held, Scene: scene, RefID: refID, Note: "预扣积分退回", CreatedAt: account.UpdatedAt}, nil
}

func (account *Account) ensureAvailableLots() error {
	if account.Balance < 0 {
		return apperr.Conflict("积分账户余额无效")
	}
	var covered int64
	for _, lot := range account.Lots {
		available := lot.available()
		if available > math.MaxInt64-covered {
			return apperr.Conflict("积分批次总额超出范围")
		}
		covered += available
	}
	if covered > account.Balance {
		return apperr.Conflict("积分批次与账户余额不一致")
	}
	missing := account.Balance - covered
	if missing == 0 {
		return nil
	}
	for index := range account.Lots {
		lot := &account.Lots[index]
		if lot.Source != "历史余额" || lot.RefID != "" {
			continue
		}
		lot.Amount += missing
		lot.Remaining += missing
		return nil
	}
	createdAt := account.UpdatedAt
	if createdAt.IsZero() {
		createdAt = time.Unix(0, 0).UTC()
	}
	account.Lots = append(account.Lots, PointLot{
		ID: "legacy-balance", Amount: missing, Remaining: missing,
		Source: "历史余额", CreatedAt: createdAt,
	})
	return nil
}

func (account *Account) reserveLots(refID string, amount int64) error {
	account.sortLots()
	for i := range account.Lots {
		if amount == 0 {
			break
		}
		lot := &account.Lots[i]
		take := min(lot.available(), amount)
		if take <= 0 {
			continue
		}
		if lot.Reservations == nil {
			lot.Reservations = make(map[string]int64)
		}
		lot.Reservations[refID] = take
		amount -= take
	}
	if amount > 0 {
		return apperr.Conflict("积分批次不足，请先核对账户余额")
	}
	return nil
}

// 结算只消耗本次预扣的批次。旧任务未携带批次明细时，沿用按到期日扣减的规则。
func (account *Account) finishLots(refID string, cost int64, settle bool) error {
	reservedLots := false
	for i := range account.Lots {
		lot := &account.Lots[i]
		held, found := lot.Reservations[refID]
		if !found {
			continue
		}
		reservedLots = true
		if held <= 0 || held > cost || held > lot.Remaining {
			return apperr.Conflict("预扣批次与任务不一致，请核对积分账本")
		}
		delete(lot.Reservations, refID)
		if settle {
			lot.Remaining -= held
		}
		cost -= held
	}
	if cost > 0 && reservedLots {
		return apperr.Conflict("预扣批次与任务不一致，请核对积分账本")
	}
	if settle && cost > 0 {
		if err := account.ensureAvailableLots(); err != nil {
			return err
		}
		account.ConsumeLots(cost)
	}
	return nil
}

func copyAccount(account Account) Account {
	if account.Lots == nil {
		return account
	}
	account.Lots = append([]PointLot(nil), account.Lots...)
	for index := range account.Lots {
		account.Lots[index].Reservations = maps.Clone(account.Lots[index].Reservations)
		if value := account.Lots[index].ExpiresAt; value != nil {
			expires := *value
			account.Lots[index].ExpiresAt = &expires
		}
	}
	return account
}
