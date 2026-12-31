package app

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) membershipScheduleLocked(userID string) billing.MembershipSchedule {
	var schedule billing.MembershipSchedule
	for _, order := range s.orders {
		if order.UserID == userID {
			schedule.Include(order)
		}
	}
	s.addLegacySubscriptionLocked(userID, &schedule)
	return schedule
}

func (s *Service) addLegacySubscriptionLocked(userID string, schedule *billing.MembershipSchedule) {
	if len(schedule.Orders) > 0 {
		return
	}
	// 旧订阅没有逐笔权益快照。保留原有效期及排队计划，避免续费或退款覆盖此前权益。
	current := s.subscriptions[userID]
	if current == nil || current.Status != "active" {
		return
	}
	if plan := s.plans[current.PlanID]; plan != nil {
		schedule.Prior = append(schedule.Prior, billing.MembershipPeriod{
			PlanID: current.PlanID, PlanName: current.PlanName, Level: plan.Level,
			StartsAt: current.StartsAt, ExpiresAt: current.ExpiresAt,
		})
	}
	if pending := s.plans[current.PendingPlanID]; pending != nil && current.PendingStartsAt != nil {
		schedule.Prior = append(schedule.Prior, billing.MembershipPeriod{
			PlanID: pending.ID, PlanName: pending.Name, Level: pending.Level, Period: pending.Period,
			StartsAt: *current.PendingStartsAt, ExpiresAt: billing.PlanExpiry(pending.Period, *current.PendingStartsAt),
		})
	}
}

func (s *Service) setMembershipLocked(userID string, schedule billing.MembershipSchedule, now time.Time, inactiveStatus string) {
	periods := schedule.Periods(now)
	sub := s.subscriptions[userID]
	if sub == nil {
		if len(periods) == 0 {
			return
		}
		sub = &billing.Subscription{ID: idgen.New("sub"), UserID: userID}
		s.subscriptions[userID] = sub
	}
	sub.PendingPlanID, sub.PendingPlanName, sub.PendingStartsAt = "", "", nil
	active := len(periods) > 0 && !periods[0].StartsAt.After(now)
	if active {
		current := periods[0]
		sub.PlanID, sub.PlanName = current.PlanID, current.PlanName
		sub.StartsAt, sub.ExpiresAt, sub.Status = current.StartsAt, current.ExpiresAt, "active"
		periods = periods[1:]
	} else {
		sub.Status = inactiveStatus
		sub.AutoRenew = false
	}
	if len(periods) > 0 {
		next := periods[0]
		sub.PendingPlanID, sub.PendingPlanName, sub.PendingStartsAt = next.PlanID, next.PlanName, &next.StartsAt
	}
	if user := s.users[userID]; user != nil && user.DeletedAt == nil && user.Status != "deleted" {
		if active && user.Role == identity.RoleUser {
			user.Role, user.UpdatedAt = identity.RoleMember, now
		} else if !active && user.Role == identity.RoleMember {
			user.Role, user.UpdatedAt = identity.RoleUser, now
		}
	}
}

func (s *Service) canCreditLocked(userID string, points int64) bool {
	if points < 0 {
		return false
	}
	account := s.accounts[userID]
	return account == nil || (account.LifetimeEarned <= math.MaxInt64-points && account.Balance <= math.MaxInt64-points-account.Held)
}

func (s *Service) grantMembershipLocked(order *billing.Order, now time.Time) {
	term := order.Membership
	month, expires := term.DueGrant(now)
	if month == 0 {
		return
	}
	user := s.users[order.UserID]
	if user == nil || user.DeletedAt != nil || user.Status == "deleted" {
		return
	}
	if !s.canCreditLocked(order.UserID, term.MonthlyPoints) {
		if s.logger != nil {
			s.logger.Error("membership credit out of range", "order", order.ID, "month", month)
		}
		return
	}
	account := s.accountLocked(order.UserID)
	account.Balance += term.MonthlyPoints
	account.LifetimeEarned += term.MonthlyPoints
	account.UpdatedAt = now
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID: order.UserID, Type: billing.LedgerGrant, Amount: term.MonthlyPoints,
		BalanceAfter: account.Balance, HeldAfter: account.Held,
		Scene: billing.MemberGrant, RefID: order.ID, Note: fmt.Sprintf("%s · 第 %d 期", order.ProductName, month),
		CreatedAt: now, ExpiresAt: &expires,
	})
	term.GrantedMonths = month
	s.markDirtyLocked()
}

func (s *Service) activatePurchaseLocked(order *billing.Order, paidAt time.Time) {
	// 当前订单尚未安排生效日期，补单路径也使用同一份调度结果。
	schedule := s.membershipScheduleLocked(order.UserID)
	schedule.Purchase(order, paidAt)
	s.setMembershipLocked(order.UserID, schedule, paidAt, "expired")
	s.subscriptions[order.UserID].AutoRenew = false
	s.grantMembershipLocked(order, paidAt)
	message := order.ProductName + " 已生效，创作权益已同步更新。"
	if start := order.Membership.StartsAt; start.After(paidAt) {
		message = fmt.Sprintf("%s 将于 %s 生效。", order.ProductName, start.In(chinaNow().Location()).Format("2006-01-02 15:04"))
	}
	s.addNotificationLocked(order.UserID, "billing", "会员订单已支付", message, "/membership")
}

func (s *Service) processMemberships(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	expiring := make(map[string]*billing.MembershipSchedule)
	for userID, sub := range s.subscriptions {
		if sub.Status == "active" && !sub.ExpiresAt.After(now) {
			expiring[userID] = &billing.MembershipSchedule{}
		}
	}
	// 周期任务只遍历一次订单，按用户收集需要换档的订阅。
	for _, order := range s.orders {
		if !order.PaidMembership() {
			continue
		}
		if schedule := expiring[order.UserID]; schedule != nil {
			schedule.Include(order)
		}
		s.grantMembershipLocked(order, now)
	}
	for userID, schedule := range expiring {
		s.addLegacySubscriptionLocked(userID, schedule)
		s.setMembershipLocked(userID, *schedule, now, "expired")
		s.markDirtyLocked()
	}
}

// 老订单没有下单快照时，仅从下单时相邻的套餐变更审计中恢复已核实的条款。
func (s *Service) legacyMembershipTermLocked(order *billing.Order) *billing.MembershipTerm {
	var data map[string]any
	var recordedAt time.Time
	for _, log := range s.audits {
		if log.Action != "admin.plan.update" || log.ResourceType != "plan" || log.ResourceID != order.ProductID {
			continue
		}
		if log.CreatedAt.After(order.CreatedAt) {
			if recordedAt.IsZero() || log.CreatedAt.Before(recordedAt) {
				data, recordedAt = log.Before, log.CreatedAt
			}
		} else if recordedAt.IsZero() || log.CreatedAt.After(recordedAt) {
			data, recordedAt = log.After, log.CreatedAt
		}
	}
	var plan billing.Plan
	raw, err := json.Marshal(data["plan"])
	if err != nil || json.Unmarshal(raw, &plan) != nil || plan.ID != order.ProductID ||
		plan.Name != order.ProductName || plan.PriceCents != order.AmountCents+order.DiscountCents {
		return nil
	}
	return plan.NewTerm()
}

func (s *Service) refundLegacyMembershipLocked(order *billing.Order, now time.Time) error {
	schedule := s.membershipScheduleLocked(order.UserID)
	for _, prior := range schedule.Prior {
		if prior.PlanID != order.ProductID || !prior.ExpiresAt.After(now) {
			continue
		}
		// 多笔旧单合并时无法从订阅摘要拆分出各自时长，需先人工核对。
		for _, other := range s.orders {
			if other.ID != order.ID && other.UserID == order.UserID && other.Kind == "plan" &&
				other.ProductID == order.ProductID && other.Membership == nil && other.HasPayment() {
				return apperr.Conflict("多笔历史套餐共用当前订阅，请先核对退款对应的权益")
			}
		}
		schedule.Remove(order, now)
		s.setMembershipLocked(order.UserID, schedule, now, "canceled")
		return nil
	}
	return nil
}

func (s *Service) refundMembershipLocked(order *billing.Order, now time.Time) (int64, error) {
	term := order.Membership
	if term == nil {
		return 0, s.refundLegacyMembershipLocked(order, now)
	}
	if !order.PaidMembership() {
		return 0, apperr.Conflict("会员有效期异常，请核对原订单")
	}
	account := s.accounts[order.UserID]
	view := billing.Account{}
	if account != nil {
		view = billing.AccountView(*account, now)
	}
	var amount, available int64
	for _, lot := range view.Lots {
		if lot.RefID != order.ID {
			continue
		}
		if len(lot.Reservations) > 0 {
			return 0, apperr.Conflict("本期会员积分仍有预扣，请先核对进行中的任务")
		}
		if lot.Remaining < 0 || amount > math.MaxInt64-lot.Remaining {
			return 0, apperr.Conflict("会员积分批次异常，请核对原订单")
		}
		amount += lot.Remaining
		if lot.ExpiresAt == nil || lot.ExpiresAt.After(now) {
			available += lot.Remaining
		}
	}
	if term.GrantedMonths > 0 && term.GrantExpiry(term.GrantedMonths).After(now) && available < term.MonthlyPoints {
		return 0, apperr.Conflict("本期会员积分已使用，请核对原订单后再退款")
	}
	if amount > 0 && view.Balance < amount {
		return 0, apperr.Conflict("会员积分仍在使用中，请先核对进行中的任务")
	}
	schedule := s.membershipScheduleLocked(order.UserID)
	schedule.Remove(order, now)
	if account != nil {
		s.expireAccountLocked(account, now)
	}
	if amount > 0 {
		for i := range account.Lots {
			if account.Lots[i].RefID == order.ID {
				account.Lots[i].Remaining = 0
			}
		}
		account.Balance -= amount
		account.UpdatedAt = now
		account.RefreshExpiry(now)
	}
	s.setMembershipLocked(order.UserID, schedule, now, "canceled")
	return amount, nil
}
