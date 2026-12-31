package billing

import (
	"sort"
	"time"
)

type MembershipPeriod struct {
	PlanID    string    `json:"planId"`
	PlanName  string    `json:"planName"`
	Level     int       `json:"level"`
	StartsAt  time.Time `json:"startsAt"`
	ExpiresAt time.Time `json:"expiresAt"`
	Period    string    `json:"period,omitempty"`
	renewal   bool
}

type MembershipSchedule struct {
	Orders []*Order
	Prior  []MembershipPeriod
}

func (o Order) HasPayment() bool {
	return o.Status == OrderPaid || o.Status == OrderRefundRequested || o.Status == OrderRefundFirstApproved
}

func (o Order) PaidMembership() bool {
	return o.Kind == "plan" && o.HasPayment() && o.Membership != nil &&
		o.Membership.StartsAt != nil && o.Membership.ExpiresAt != nil
}

func (m *MembershipSchedule) Include(order *Order) {
	if !order.PaidMembership() {
		return
	}
	m.Orders = append(m.Orders, order)
	if len(order.Membership.PriorPeriods) > 0 {
		m.Prior = order.Membership.PriorPeriods
	}
}

// 合并连续的同档续期。升级立即生效，保留已经购买的有效期。积分仍按各自订单的期限发放。
func (m MembershipSchedule) Periods(now time.Time) []MembershipPeriod {
	periods := append([]MembershipPeriod(nil), m.Prior...)
	for _, order := range m.Orders {
		term := order.Membership
		periods = append(periods, MembershipPeriod{
			PlanID: order.ProductID, PlanName: order.ProductName, Level: term.Level,
			StartsAt: *term.StartsAt, ExpiresAt: *term.ExpiresAt, renewal: term.Renewal,
		})
	}
	sort.Slice(periods, func(i, j int) bool {
		if periods[i].StartsAt.Equal(periods[j].StartsAt) {
			if periods[i].Level == periods[j].Level {
				return periods[i].PlanID < periods[j].PlanID
			}
			return periods[i].Level > periods[j].Level
		}
		return periods[i].StartsAt.Before(periods[j].StartsAt)
	})
	merged := periods[:0]
	for _, next := range periods {
		if len(merged) == 0 {
			merged = append(merged, next)
			continue
		}
		last := &merged[len(merged)-1]
		// 升级前已经续过的低档月份和原卡连续，升级后另买的降档从排期边界生效。
		continuous := next.PlanID == last.PlanID || (next.renewal && next.Level < last.Level)
		if last.ExpiresAt.Before(next.StartsAt) || (next.StartsAt.Equal(last.ExpiresAt) && !continuous) {
			merged = append(merged, next)
			continue
		}
		if next.Level > last.Level {
			last.PlanID, last.PlanName, last.Level = next.PlanID, next.PlanName, next.Level
			last.StartsAt = next.StartsAt
		}
		if next.ExpiresAt.After(last.ExpiresAt) {
			last.ExpiresAt = next.ExpiresAt
		}
	}
	for len(merged) > 0 && !merged[0].ExpiresAt.After(now) {
		merged = merged[1:]
	}
	return merged
}

func (m *MembershipSchedule) Purchase(order *Order, paidAt time.Time) {
	periods := m.Periods(paidAt)
	start := paidAt
	term := order.Membership
	if len(periods) > 0 {
		current := periods[0]
		switch {
		case current.PlanID == order.ProductID:
			start = current.ExpiresAt
			term.Renewal = true
		case term.Level <= current.Level:
			start = periods[len(periods)-1].ExpiresAt
		}
	}
	term.Schedule(start)
	if len(periods) > 0 && !start.After(periods[0].ExpiresAt) && term.ExpiresAt.After(periods[0].ExpiresAt) {
		m.reschedule(periods[0].ExpiresAt, *term.ExpiresAt)
	}
	if len(m.Orders) == 0 {
		term.PriorPeriods = m.Prior
	}
	m.Orders = append(m.Orders, order)
}

// 移除订单只收拢其留下的空档。升级与原卡可能重叠，退掉尾单不能重写前面已买的生效日。
func (m *MembershipSchedule) Remove(order *Order, now time.Time) {
	var until time.Time
	for index, item := range m.Orders {
		if item.ID == order.ID {
			until = *item.Membership.ExpiresAt
			m.Orders = append(m.Orders[:index], m.Orders[index+1:]...)
			break
		}
	}
	if order.Membership == nil {
		for index, prior := range m.Prior {
			if prior.PlanID == order.ProductID && prior.ExpiresAt.After(now) {
				until = prior.ExpiresAt
				m.Prior = append(m.Prior[:index], m.Prior[index+1:]...)
				break
			}
		}
	}
	if until.After(now) {
		end := now
		for _, period := range m.Prior {
			if period.StartsAt.Before(until) && period.ExpiresAt.After(end) {
				end = period.ExpiresAt
			}
		}
		for _, item := range m.Orders {
			term := item.Membership
			if term.StartsAt.Before(until) && term.ExpiresAt.After(end) {
				end = *term.ExpiresAt
			}
		}
		if end.Before(until) {
			m.reschedule(until, end)
		}
	}
	// 只由一笔仍有效的已付订单保存旧订阅。移除载体时把快照交给另一笔，重载时无需扫描退款历史。
	for _, item := range m.Orders {
		if len(item.Membership.PriorPeriods) > 0 {
			item.Membership.PriorPeriods = m.Prior
			return
		}
	}
	if len(m.Orders) > 0 && len(m.Prior) > 0 {
		m.Orders[0].Membership.PriorPeriods = m.Prior
	}
}

func (m MembershipSchedule) reschedule(from, start time.Time) {
	type pendingPeriod struct {
		begin, end *time.Time
		period     string
	}
	var future []pendingPeriod
	for i := range m.Prior {
		p := &m.Prior[i]
		if !p.StartsAt.Before(from) {
			future = append(future, pendingPeriod{&p.StartsAt, &p.ExpiresAt, p.Period})
		}
	}
	for _, order := range m.Orders {
		if term := order.Membership; term.GrantedMonths == 0 && !term.StartsAt.Before(from) {
			future = append(future, pendingPeriod{term.StartsAt, term.ExpiresAt, term.Period})
		}
	}
	sort.Slice(future, func(i, j int) bool {
		return future[i].begin.Before(*future[j].begin)
	})
	for _, next := range future {
		if !next.begin.Equal(from) {
			break
		}
		from = *next.end
		*next.begin = start
		*next.end = PlanExpiry(next.period, start)
		start = *next.end
	}
}
