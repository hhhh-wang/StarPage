package app

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type CreateOrderInput = billing.OrderInput
type CreateInvoiceInput = billing.InvoiceInput

func (s *Service) BillingOverview(userID string) (*billing.BillingOverview, error) {
	if repository := s.commerceRepository(); repository != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		result, err := repository.LoadBillingOverview(ctx, userID)
		return result, repositoryReadError(err)
	}
	var committedAccount *billing.Account
	var committedLedger []billing.LedgerEntry
	if s.billingStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		state, err := s.billingStore.LoadAccountLedger(ctx, userID)
		if err != nil {
			return nil, err
		}
		committedAccount, committedLedger = &state.Account, state.Ledger
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, appErr := s.currentUserLocked(userID); appErr != nil {
		return nil, appErr
	}
	account := s.accountViewLocked(userID)
	if committedAccount != nil {
		account = *committedAccount
	}
	subscription, plan := s.activeSubscriptionLocked(userID)
	ledger := make([]billing.LedgerEntry, 0)
	for i := len(s.ledger) - 1; i >= 0 && len(ledger) < 12; i-- {
		entry := s.ledger[i]
		if entry.UserID == userID {
			ledger = append(ledger, copyValue(*entry))
		}
	}
	if committedLedger != nil {
		ledger = committedLedger
		if len(ledger) > 12 {
			ledger = ledger[:12]
		}
	}
	return &billing.BillingOverview{
		Account:      account,
		Subscription: subscription,
		Plan:         plan,
		RecentLedger: ledger,
	}, nil
}

func (s *Service) Ledger(userID string, entryType string) ([]billing.LedgerEntry, error) {
	if s.billingStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		rows, err := s.billingStore.LoadLedger(ctx, userID)
		if err != nil {
			return nil, err
		}
		result := make([]billing.LedgerEntry, 0)
		for _, row := range rows {
			if entryType == "" || entryType == "all" || row.Type == entryType {
				result = append(result, row)
			}
			if len(result) >= 100 {
				break
			}
		}
		return result, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.LedgerEntry, 0)
	for i := len(s.ledger) - 1; i >= 0; i-- {
		entry := s.ledger[i]
		if entry.UserID != userID {
			continue
		}
		if entryType != "" && entryType != "all" && entry.Type != entryType {
			continue
		}
		result = append(result, copyValue(*entry))
		if len(result) >= 100 {
			break
		}
	}
	return result, nil
}

func (s *Service) Plans() []billing.Plan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Plan, 0)
	for _, plan := range s.plans {
		if plan.Enabled {
			result = append(result, copyValue(*plan))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Level < result[j].Level })
	return result
}

func (s *Service) Pricing() []billing.PricingRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.PricingRule, 0, len(s.pricing))
	for _, rule := range s.pricing {
		result = append(result, copyValue(rule))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].Capability < result[j].Capability })
	return result
}

func (s *Service) CreateOrder(userID string, input CreateOrderInput) (*billing.Order, error) {
	input, err := billing.NormalizeOrderInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	kind, productID, paymentMethod := input.Kind, input.ProductID, input.PaymentMethod

	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	if input.IdempotencyKey != "" {
		for _, existing := range s.orders {
			if existing.IdempotencyKey != input.IdempotencyKey {
				continue
			}
			if existing.UserID != userID || !billing.MatchesOrderInput(*existing, input) {
				return nil, apperr.Conflict("购买请求标识已被使用，不能变更该次购买的商品或优惠信息")
			}
			result := copyValue(*existing)
			return &result, nil
		}
	}
	paymentMethods := defaultSiteSettings().PaymentMethods
	if s.settings != nil && len(s.settings.PaymentMethods) > 0 {
		paymentMethods = s.settings.PaymentMethods
	}
	if !containsString(paymentMethods, paymentMethod) {
		return nil, apperr.BadRequest("当前未开放该支付方式")
	}
	now := time.Now().UTC()
	order := &billing.Order{
		ID:             idgen.New("ord"),
		IdempotencyKey: input.IdempotencyKey,
		UserID:         userID,
		UserName:       user.Nickname,
		Kind:           kind,
		ProductID:      productID,
		Status:         billing.OrderPending,
		PaymentMethod:  paymentMethod,
		CreatedAt:      now,
	}
	switch kind {
	case "plan":
		plan := s.plans[productID]
		if plan == nil || !plan.Enabled || plan.PriceCents <= 0 || plan.ID == billing.PlanFree || plan.ID == billing.PlanEducation {
			return nil, apperr.BadRequest("会员套餐不存在或已下架")
		}
		order.ProductName = plan.Name
		order.AmountCents = plan.PriceCents
	case "points":
		points, amountCents, name, ok := pointsProduct(productID)
		if !ok {
			return nil, apperr.BadRequest("积分套餐不存在")
		}
		order.ProductName = name
		order.AmountCents = amountCents
		order.Points = points
	default:
		return nil, apperr.BadRequest("不支持的订单类型")
	}
	order.OriginalAmountCents = order.AmountCents
	if couponCode := strings.TrimSpace(input.CouponCode); couponCode != "" {
		coupon, discount, couponErr := s.validateCouponLocked(userID, couponCode, order.AmountCents)
		if couponErr != nil {
			return nil, couponErr
		}
		order.CouponID = coupon.ID
		order.CouponCode = coupon.Code
		order.DiscountCents = discount
		order.AmountCents -= discount
		coupon.UsedCount++
		s.couponRedemptions = append(s.couponRedemptions, &billing.CouponRedemption{
			ID: idgen.New("cpn"), CouponID: coupon.ID, CouponCode: coupon.Code, UserID: userID,
			OrderID: order.ID, DiscountCents: discount, Status: "reserved", CreatedAt: now,
		})
	}
	s.orders[order.ID] = order
	s.markDirtyLocked()
	result := copyValue(*order)
	return &result, nil
}

type CouponInput struct {
	Code             string     `json:"code"`
	Name             string     `json:"name"`
	Kind             string     `json:"kind"`
	Value            int64      `json:"value"`
	MinAmountCents   int64      `json:"minAmountCents"`
	MaxDiscountCents int64      `json:"maxDiscountCents"`
	StartsAt         *time.Time `json:"startsAt"`
	EndsAt           *time.Time `json:"endsAt"`
	TotalQuota       int        `json:"totalQuota"`
	PerUserLimit     int        `json:"perUserLimit"`
	Enabled          bool       `json:"enabled"`
}

func (s *Service) AdminCoupons() []billing.Coupon {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Coupon, 0, len(s.coupons))
	for _, coupon := range s.coupons {
		result = append(result, copyValue(*coupon))
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

type ChannelInput struct {
	Code              string `json:"code"`
	Name              string `json:"name"`
	Contact           string `json:"contact"`
	CommissionPercent int64  `json:"commissionPercent"`
	Enabled           bool   `json:"enabled"`
}

func (s *Service) AdminChannels() []billing.Channel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Channel, 0, len(s.channels))
	for _, channel := range s.channels {
		result = append(result, copyValue(*channel))
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].SalesCents != result[j].SalesCents {
			return result[i].SalesCents > result[j].SalesCents
		}
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

func (s *Service) UpsertChannel(actor identity.Actor, channelID string, input ChannelInput) (*billing.Channel, error) {
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	if len([]rune(code)) < 2 || len([]rune(code)) > 24 {
		return nil, apperr.BadRequest("渠道码需为 2-24 个字符")
	}
	for _, char := range code {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '-' {
			return nil, apperr.BadRequest("渠道码只能包含大写字母、数字和连字符")
		}
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 40 {
		return nil, apperr.BadRequest("渠道名称需为 1-40 个字符")
	}
	if input.CommissionPercent < 0 || input.CommissionPercent > 50 {
		return nil, apperr.BadRequest("渠道佣金比例需在 0-50 之间")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if len([]rune(strings.TrimSpace(input.Contact))) > 80 {
		return nil, apperr.BadRequest("渠道联系人最多 80 个字符")
	}
	for _, candidate := range s.channels {
		if candidate.ID != channelID && strings.EqualFold(candidate.Code, code) {
			return nil, apperr.Conflict("渠道码已存在")
		}
	}
	now := time.Now().UTC()
	channel := s.channels[channelID]
	action := "admin.channel.update"
	if channelID != "" && channel == nil {
		return nil, apperr.NotFound("渠道不存在")
	}
	if channel == nil {
		channel = &billing.Channel{ID: idgen.New("chn"), CreatedAt: now}
		action = "admin.channel.create"
	}
	channel.Code = code
	channel.Name = name
	channel.Contact = truncateRunes(strings.TrimSpace(input.Contact), 80)
	channel.CommissionPercent = input.CommissionPercent
	channel.Enabled = input.Enabled
	channel.UpdatedAt = now
	s.channels[channel.ID] = channel
	s.auditLocked(actor, action, "channel", channel.ID, "保存渠道《"+channel.Name+"》")
	s.markDirtyLocked()
	result := copyValue(*channel)
	return &result, nil
}

func (s *Service) UpsertCoupon(actor identity.Actor, couponID string, input CouponInput) (*billing.Coupon, error) {
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	if len([]rune(code)) < 3 || len([]rune(code)) > 24 {
		return nil, apperr.BadRequest("兑换码需为 3-24 个字符")
	}
	for _, char := range code {
		if (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '-' {
			return nil, apperr.BadRequest("兑换码只能包含大写字母、数字和连字符")
		}
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 40 {
		return nil, apperr.BadRequest("优惠券名称需为 1-40 个字符")
	}
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	if kind != billing.CouponFixed && kind != billing.CouponPercent {
		return nil, apperr.BadRequest("优惠券类型需为 fixed 或 percent")
	}
	if input.Value <= 0 {
		return nil, apperr.BadRequest("优惠面额必须大于 0")
	}
	if kind == billing.CouponPercent && input.Value > 100 {
		return nil, apperr.BadRequest("百分比优惠不能超过 100%")
	}
	if input.MinAmountCents < 0 || input.MaxDiscountCents < 0 {
		return nil, apperr.BadRequest("金额阈值不能为负数")
	}
	if input.StartsAt != nil && input.EndsAt != nil && !input.EndsAt.After(*input.StartsAt) {
		return nil, apperr.BadRequest("结束时间必须晚于开始时间")
	}
	if input.TotalQuota < 0 {
		return nil, apperr.BadRequest("总数量不能为负数")
	}
	perUserLimit := input.PerUserLimit
	if perUserLimit <= 0 {
		perUserLimit = 1
	}
	if perUserLimit > 20 {
		return nil, apperr.BadRequest("单用户使用次数不能超过 20")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if input.Value > billing.MaxAdminAmount || input.MinAmountCents > billing.MaxAdminAmount || input.MaxDiscountCents > billing.MaxAdminAmount {
		return nil, apperr.BadRequest("优惠券金额超过允许范围")
	}
	for _, candidate := range s.coupons {
		if candidate.ID != couponID && strings.EqualFold(candidate.Code, code) {
			return nil, apperr.Conflict("兑换码已存在")
		}
	}
	now := time.Now().UTC()
	coupon := s.coupons[couponID]
	action := "admin.coupon.update"
	if couponID != "" && coupon == nil {
		return nil, apperr.NotFound("优惠券不存在")
	}
	if coupon != nil && input.TotalQuota > 0 && input.TotalQuota < coupon.UsedCount {
		return nil, apperr.Conflict("总额度不能低于已使用及已预留数量")
	}
	if coupon == nil {
		coupon = &billing.Coupon{ID: idgen.New("cpn"), CreatedAt: now}
		action = "admin.coupon.create"
	}
	coupon.Code = code
	coupon.Name = name
	coupon.Kind = kind
	coupon.Value = input.Value
	coupon.MinAmountCents = input.MinAmountCents
	coupon.MaxDiscountCents = input.MaxDiscountCents
	coupon.StartsAt = copyValue(input.StartsAt)
	coupon.EndsAt = copyValue(input.EndsAt)
	coupon.TotalQuota = input.TotalQuota
	coupon.PerUserLimit = perUserLimit
	coupon.Enabled = input.Enabled
	coupon.UpdatedAt = now
	s.coupons[coupon.ID] = coupon
	s.auditLocked(actor, action, "coupon", coupon.ID, "保存优惠券《"+coupon.Name+"》")
	s.markDirtyLocked()
	result := copyValue(*coupon)
	return &result, nil
}

func (s *Service) validateCouponLocked(userID, code string, amountCents int64) (*billing.Coupon, int64, error) {
	now := time.Now().UTC()
	var coupon *billing.Coupon
	for _, candidate := range s.coupons {
		if strings.EqualFold(candidate.Code, strings.TrimSpace(code)) {
			coupon = candidate
			break
		}
	}
	if coupon == nil || !coupon.Enabled {
		return nil, 0, apperr.BadRequest("优惠券不存在或已停用")
	}
	if coupon.StartsAt != nil && coupon.StartsAt.After(now) {
		return nil, 0, apperr.Conflict("优惠券尚未生效")
	}
	if coupon.EndsAt != nil && !coupon.EndsAt.After(now) {
		return nil, 0, apperr.Conflict("优惠券已过期")
	}
	if coupon.TotalQuota > 0 && coupon.UsedCount >= coupon.TotalQuota {
		return nil, 0, apperr.Conflict("优惠券已领完")
	}
	usedByUser := 0
	for _, redemption := range s.couponRedemptions {
		if redemption.CouponID == coupon.ID && redemption.UserID == userID && redemption.Status != "released" {
			usedByUser++
		}
	}
	if usedByUser >= coupon.PerUserLimit {
		return nil, 0, apperr.Conflict("该优惠券已达到单用户使用上限")
	}
	if amountCents < coupon.MinAmountCents {
		return nil, 0, apperr.BadRequest("订单金额未达到优惠券使用门槛")
	}
	discount := coupon.Value
	if coupon.Kind == billing.CouponPercent {
		discount = amountCents * coupon.Value / 100
	}
	if coupon.MaxDiscountCents > 0 && discount > coupon.MaxDiscountCents {
		discount = coupon.MaxDiscountCents
	}
	if discount > amountCents {
		discount = amountCents
	}
	if discount <= 0 {
		return nil, 0, apperr.BadRequest("该订单没有可抵扣金额")
	}
	return coupon, discount, nil
}

func (s *Service) releaseCouponReservationLocked(orderID string) {
	for _, redemption := range s.couponRedemptions {
		if redemption.OrderID != orderID || redemption.Status != "reserved" {
			continue
		}
		redemption.Status = "released"
		if coupon := s.coupons[redemption.CouponID]; coupon != nil && coupon.UsedCount > 0 {
			coupon.UsedCount--
		}
	}
}

func (s *Service) PayOrder(userID, orderID string) (*billing.Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[orderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status == billing.OrderPaid {
		result := copyValue(*order)
		return &result, nil
	}
	if order.Status != billing.OrderPending {
		return nil, apperr.Conflict("订单状态不允许支付")
	}
	if order.AmountCents > 0 && !s.cfg.MockPaymentsEnabled() {
		return nil, apperr.Forbidden("当前环境已关闭模拟支付，请使用真实支付渠道")
	}
	now := time.Now().UTC()
	tradeNo := "MOCK-" + strings.ToUpper(order.ID)
	if order.AmountCents == 0 {
		tradeNo = "ZERO-" + strings.ToUpper(order.ID)
	}
	if err := s.markOrderPaidLocked(order, now, tradeNo); err != nil {
		return nil, err
	}
	result := copyValue(*order)
	return &result, nil
}

// markOrderPaidLocked is the single settlement path shared by the mock pay
// endpoint and the signed channel webhook, so entitlements cannot diverge.
func (s *Service) markOrderPaidLocked(order *billing.Order, paidAt time.Time, channelTradeNo string) error {
	if err := billing.ValidateSettlement(*order, s.plans[order.ProductID]); err != nil {
		return apperr.Conflict(err.Error())
	}
	for _, existing := range s.orders {
		if existing.ID != order.ID && channelTradeNo != "" && existing.ChannelTradeNo == channelTradeNo {
			return apperr.Conflict("该渠道交易号已绑定其他订单")
		}
	}
	order.Status = billing.OrderPaid
	order.PaidAt = &paidAt
	order.ChannelTradeNo = channelTradeNo
	for _, redemption := range s.couponRedemptions {
		if redemption.OrderID == order.ID && redemption.Status == "reserved" {
			redemption.Status = "applied"
		}
	}
	userID := order.UserID
	now := paidAt
	if user := s.users[userID]; user != nil && user.ChannelID != "" {
		if channel := s.channels[user.ChannelID]; channel != nil && channel.Enabled {
			order.ChannelID = channel.ID
			order.ChannelCode = channel.Code
			order.ChannelCommissionCents = order.AmountCents * channel.CommissionPercent / 100
			channel.PaidOrders++
			channel.SalesCents += order.AmountCents
			channel.CommissionCents += order.ChannelCommissionCents
			channel.UpdatedAt = now
		}
	}
	switch order.Kind {
	case "plan":
		plan := s.plans[order.ProductID]
		subscription := s.subscriptions[userID]
		if subscription == nil {
			subscription = &billing.Subscription{
				ID:       idgen.New("sub"),
				UserID:   userID,
				Status:   "active",
				StartsAt: now,
			}
			s.subscriptions[userID] = subscription
		}
		applyPlanPurchase(subscription, plan, now)
		subscription.AutoRenew = false
		if user := s.users[userID]; user != nil && user.Role == "user" {
			user.Role = "member"
			user.UpdatedAt = now
		}
		s.addNotificationLocked(userID, "billing", "会员已开通", plan.Name+" 已生效，创作权益已同步更新。", "/membership")
	case "points":
		account := s.accountLocked(userID)
		account.Balance += order.Points
		account.LifetimeEarned += order.Points
		account.UpdatedAt = now
		s.appendLedgerLocked(billing.LedgerEntry{
			UserID:       userID,
			Type:         billing.LedgerGrant,
			Amount:       order.Points,
			BalanceAfter: account.Balance,
			HeldAfter:    account.Held,
			Scene:        "积分充值",
			RefID:        order.ID,
			Note:         order.ProductName,
		})
	case "physical_book":
		s.markPrintOrderPaidLocked(userID, order.ID, now)
	}
	s.recordUserEventLocked(userID, "pay", order.Kind)
	s.markDirtyLocked()
	return nil
}

// markOrderRefundedLocked is shared by direct refunds, refund reviews and callbacks.
func (s *Service) markOrderRefundedLocked(order *billing.Order, reason string) error {
	if order.Status != billing.OrderPaid && order.Status != billing.OrderRefundRequested && order.Status != billing.OrderRefundFirstApproved {
		return apperr.Conflict("订单状态不允许退款")
	}
	if order.Kind == "points" {
		account := s.accounts[order.UserID]
		if order.Points <= 0 || account == nil || account.Balance < order.Points {
			return apperr.Conflict("用户积分已消耗，需人工回收后再退款")
		}
	}
	now := time.Now().UTC()
	order.Status = billing.OrderRefunded
	order.RefundedAt = &now
	order.RefundReason = reason
	s.rollbackChannelOrderLocked(order, now)
	userID := order.UserID
	refundPoints := int64(0)
	if order.Kind == "points" {
		account := s.accountLocked(userID)
		s.consumePointLotsLocked(account, order.Points)
		account.Balance -= order.Points
		account.UpdatedAt = now
		refundPoints = -order.Points
	}
	account := s.accountLocked(userID)
	s.appendLedgerLocked(billing.LedgerEntry{UserID: userID, Type: billing.LedgerRefund, Amount: refundPoints, BalanceAfter: account.Balance, HeldAfter: account.Held, Scene: "订单退款", RefID: order.ID, Note: reason})
	if order.Kind == "physical_book" {
		for _, printOrder := range s.printOrders {
			if printOrder.BillingOrderID == order.ID {
				printOrder.Status = "refunded"
				printOrder.UpdatedAt = now
			}
		}
	}
	s.addNotificationLocked(userID, "billing", "退款已登记", "订单 "+order.ID+" 的退款状态和内部结算已登记："+reason+"。渠道资金到账请另行核对。", "/billing")
	s.markDirtyLocked()
	return nil
}

func (s *Service) rollbackChannelOrderLocked(order *billing.Order, now time.Time) {
	if order.ChannelID == "" {
		return
	}
	channel := s.channels[order.ChannelID]
	if channel == nil {
		return
	}
	if channel.PaidOrders > 0 {
		channel.PaidOrders--
	}
	channel.SalesCents -= order.AmountCents
	if channel.SalesCents < 0 {
		channel.SalesCents = 0
	}
	channel.CommissionCents -= order.ChannelCommissionCents
	if channel.CommissionCents < 0 {
		channel.CommissionCents = 0
	}
	channel.UpdatedAt = now
}

func applyPlanPurchase(subscription *billing.Subscription, plan *billing.Plan, now time.Time) {
	active := subscription.Status == "active" && subscription.ExpiresAt.After(now)
	currentLevel := 0
	if active {
		if current := planLevel(subscription.PlanID); current > 0 {
			currentLevel = current
		}
	}
	switch {
	case !active:
		subscription.PlanID = plan.ID
		subscription.PlanName = plan.Name
		subscription.StartsAt = now
		subscription.ExpiresAt = planExpiry(plan, now)
		subscription.Status = "active"
	case subscription.PlanID == plan.ID:
		subscription.ExpiresAt = planExpiry(plan, subscription.ExpiresAt)
	case plan.Level > currentLevel:
		remaining := subscription.ExpiresAt
		upgradedExpiry := planExpiry(plan, now)
		if upgradedExpiry.Before(remaining) {
			upgradedExpiry = remaining
		}
		subscription.PlanID = plan.ID
		subscription.PlanName = plan.Name
		subscription.StartsAt = now
		subscription.ExpiresAt = upgradedExpiry
		subscription.Status = "active"
	default:
		startAt := subscription.ExpiresAt
		subscription.PendingPlanID = plan.ID
		subscription.PendingPlanName = plan.Name
		subscription.PendingStartsAt = &startAt
	}
}

func planExpiry(plan *billing.Plan, from time.Time) time.Time {
	switch {
	case strings.Contains(plan.Period, "年"):
		return from.AddDate(1, 0, 0)
	case strings.Contains(plan.Period, "季"):
		return from.AddDate(0, 3, 0)
	case strings.Contains(plan.Period, "天"):
		days := 7
		if _, err := fmt.Sscanf(plan.Period, "%d", &days); err != nil || days <= 0 {
			days = 7
		}
		return from.AddDate(0, 0, days)
	default:
		return from.AddDate(0, 1, 0)
	}
}

func planLevel(planID string) int {
	switch planID {
	case "experience":
		return 1
	case "enjoy":
		return 2
	case "omni":
		return 3
	case "education":
		return 4
	default:
		return 0
	}
}

func (s *Service) Orders(userID string) []billing.Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Order, 0)
	for _, order := range s.orders {
		if order.UserID == userID {
			result = append(result, copyValue(*order))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

func (s *Service) BillingOrder(userID, orderID string) (*billing.Order, error) {
	if repository := s.commerceRepository(); repository != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		result, err := repository.LoadOrder(ctx, userID, orderID)
		return result, repositoryReadError(err)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	order := s.orders[orderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("订单不存在")
	}
	result := copyValue(*order)
	return &result, nil
}

type RefundRequestInput struct {
	Reason string `json:"reason"`
}

type RefundReviewInput struct {
	ExpectedStatus string `json:"expectedStatus"`
	Action         string `json:"action"`
	Note           string `json:"note"`
}

// RequestRefund lets the buyer submit a refund request without changing the
// paid entitlement yet. Approval reuses the normal refund settlement; rejection
// returns the order to paid so it can still be invoiced or used.
func (s *Service) RequestRefund(userID, orderID string, input RefundRequestInput) (*billing.Order, error) {
	reason := strings.TrimSpace(input.Reason)
	if len([]rune(reason)) < 5 || len([]rune(reason)) > 300 {
		return nil, apperr.BadRequest("请填写 5-300 个字符的退款原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[orderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status != billing.OrderPaid {
		return nil, apperr.Conflict("仅已支付订单可以申请退款")
	}
	for _, invoice := range s.invoices {
		if invoice.OrderID == order.ID && invoice.Status == "issued" {
			return nil, apperr.Conflict("该订单已开具发票，请联系客服处理退款")
		}
	}
	now := time.Now().UTC()
	order.Status = billing.OrderRefundRequested
	order.RefundRequestedAt = &now
	order.RefundRequestReason = reason
	order.RefundReviewedAt = nil
	order.RefundReviewedBy = ""
	order.RefundReviewNote = ""
	order.RefundFirstApprovedByID = ""
	order.RefundFirstApprovedBy = ""
	order.RefundFirstApprovedAt = nil
	order.RefundFirstApprovalNote = ""
	s.addNotificationLocked(userID, "billing", "退款申请已提交", "订单 "+order.ID+" 的退款申请已提交，审核进度会通过通知告知。", "/billing")
	s.auditChangeLocked(identity.Actor{UserID: userID, DisplayName: order.UserName}, "billing.refund.request", "order", order.ID,
		"用户申请退款："+reason, map[string]any{"status": billing.OrderPaid},
		map[string]any{"status": order.Status, "reason": reason})
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) AdminReviewRefund(actor identity.Actor, orderID string, input RefundReviewInput) (*billing.Order, error) {
	action := strings.ToLower(strings.TrimSpace(input.Action))
	note := strings.TrimSpace(input.Note)
	if action != "approve" && action != "reject" {
		return nil, apperr.BadRequest("退款审批动作需为 approve 或 reject")
	}
	if action == "reject" && note == "" {
		return nil, apperr.BadRequest("驳回退款需填写原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	note, noteErr := identity.AdministrationReason(note)
	if noteErr != nil {
		return nil, apperr.BadRequest(noteErr.Error())
	}
	order := s.orders[orderID]
	if order == nil {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status != billing.OrderRefundRequested && order.Status != billing.OrderRefundFirstApproved {
		return nil, apperr.Conflict("仅待审批或待复核退款申请可以处理")
	}
	if input.ExpectedStatus != "" && input.ExpectedStatus != order.Status {
		return nil, apperr.Conflict("退款阶段已变化，请重新读取后确认")
	}
	now := time.Now().UTC()
	actorID := firstNonEmpty(actor.AdminID, actor.UserID)
	if action == "reject" {
		order.RefundReviewedAt = &now
		order.RefundReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
		order.RefundReviewNote = note
		previousStatus := order.Status
		order.Status = billing.OrderPaid
		s.addNotificationLocked(order.UserID, "billing", "退款申请未通过", "订单 "+order.ID+" 的退款申请未通过："+note, "/billing")
		s.auditChangeLocked(actor, "admin.refund.reject", "order", order.ID, "驳回退款申请："+note,
			map[string]any{"status": previousStatus},
			map[string]any{"status": order.Status, "note": note})
		result := copyValue(*order)
		return &result, nil
	}
	if order.Status == billing.OrderRefundRequested {
		order.RefundReviewedAt = &now
		order.RefundReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
		order.RefundReviewNote = note
		order.Status = billing.OrderRefundFirstApproved
		order.RefundFirstApprovedByID = actorID
		order.RefundFirstApprovedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
		order.RefundFirstApprovedAt = &now
		order.RefundFirstApprovalNote = note
		s.addNotificationLocked(order.UserID, "billing", "退款初审通过", "订单 "+order.ID+" 已通过财务初审，等待独立复核后完成退款。", "/billing")
		s.auditChangeLocked(actor, "admin.refund.first_approve", "order", order.ID, "财务初审通过退款申请",
			map[string]any{"status": billing.OrderRefundRequested},
			map[string]any{"status": order.Status, "note": note})
		result := copyValue(*order)
		return &result, nil
	}
	if order.RefundFirstApprovedByID != "" && order.RefundFirstApprovedByID == actorID {
		return nil, apperr.Forbidden("退款复核必须由与初审不同的管理员完成")
	}
	reason := firstNonEmpty(note, order.RefundRequestReason, "用户退款申请")
	if err := s.validateAdminRefundLocked(order); err != nil {
		return nil, err
	}
	if err := s.markOrderRefundedLocked(order, reason); err != nil {
		return nil, err
	}
	order.RefundReviewedAt = &now
	order.RefundReviewedBy = firstNonEmpty(actor.DisplayName, actor.AdminID)
	order.RefundReviewNote = note
	s.auditChangeLocked(actor, "admin.refund.approve", "order", order.ID, "批准退款："+reason,
		map[string]any{"status": billing.OrderRefundFirstApproved, "firstApprovedBy": order.RefundFirstApprovedBy},
		map[string]any{"status": order.Status, "note": note})
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) Subscription(userID string) *billing.Subscription {
	s.mu.RLock()
	defer s.mu.RUnlock()
	subscription, _ := s.activeSubscriptionLocked(userID)
	return subscription
}

func (s *Service) CreateInvoice(userID string, input CreateInvoiceInput) (*billing.Invoice, error) {
	input, err := billing.NormalizeInvoiceInput(input)
	if err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[input.OrderID]
	if order == nil || order.UserID != userID {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status != billing.OrderPaid {
		return nil, apperr.BadRequest("仅已支付订单可申请发票")
	}
	for _, invoice := range s.invoices {
		if invoice.OrderID == order.ID && invoice.Status != "void" {
			return nil, apperr.Conflict("该订单已申请发票")
		}
	}
	now := time.Now().UTC()
	invoice := &billing.Invoice{
		ID:          idgen.New("inv"),
		UserID:      userID,
		OrderID:     order.ID,
		Title:       strings.TrimSpace(input.Title),
		TaxNumber:   strings.TrimSpace(input.TaxNumber),
		Email:       strings.TrimSpace(input.Email),
		AmountCents: order.AmountCents,
		Status:      "processing",
		CreatedAt:   now,
	}
	s.invoices[invoice.ID] = invoice
	result := copyValue(*invoice)
	return &result, nil
}

func (s *Service) Invoices(userID string) []billing.Invoice {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]billing.Invoice, 0)
	for _, invoice := range s.invoices {
		if invoice.UserID == userID {
			result = append(result, copyValue(*invoice))
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result
}

type AdminOrderActionInput struct {
	Reason         string `json:"reason"`
	ChannelTradeNo string `json:"channelTradeNo"`
	PaymentMethod  string `json:"paymentMethod"`
}

// AdminCloseOrder closes an unpaid order. Paid orders must go through the
// refund path so points, subscriptions and physical-book state stay consistent.
func (s *Service) AdminCloseOrder(actor identity.Actor, orderID string, input AdminOrderActionInput) (*billing.Order, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, apperr.BadRequest("请填写关单原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if _, err := identity.AdministrationReason(reason); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	order := s.orders[orderID]
	if order == nil {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status != billing.OrderPending {
		return nil, apperr.Conflict("仅待支付订单可以关闭")
	}
	before := map[string]any{"status": order.Status}
	order.Status = billing.OrderClosed
	s.releaseCouponReservationLocked(order.ID)
	s.auditChangeLocked(actor, "admin.order.close", "order", order.ID, "关闭订单："+reason,
		before, map[string]any{"status": order.Status, "reason": reason})
	result := copyValue(*order)
	return &result, nil
}

type AdminReconcileOrderInput struct {
	Reason         string `json:"reason"`
	ChannelTradeNo string `json:"channelTradeNo"`
}

// AdminReconcileOrder records a paid channel order that missed its callback.
// It requires a channel trade number, settles through the same entitlement path
// as webhooks, and never reopens refunded or closed orders.
func (s *Service) AdminReconcileOrder(actor identity.Actor, orderID string, input AdminReconcileOrderInput) (*billing.Order, error) {
	reason := strings.TrimSpace(input.Reason)
	channelTradeNo := strings.TrimSpace(input.ChannelTradeNo)
	if reason == "" {
		return nil, apperr.BadRequest("请填写补单原因")
	}
	if channelTradeNo == "" {
		return nil, apperr.BadRequest("请填写渠道交易号")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if _, err := identity.AdministrationReason(reason); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	if len([]rune(channelTradeNo)) > 120 {
		return nil, apperr.BadRequest("渠道交易号最多 120 个字符")
	}
	order := s.orders[orderID]
	if order == nil {
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status == billing.OrderPaid {
		if order.ChannelTradeNo != channelTradeNo {
			return nil, apperr.Conflict("订单已支付且渠道交易号不一致")
		}
		result := copyValue(*order)
		return &result, nil
	}
	if order.Status != billing.OrderPending && order.Status != billing.OrderClosed {
		return nil, apperr.Conflict("仅待支付或已关闭订单可以补单")
	}
	for _, existing := range s.orders {
		if existing.ID != order.ID && existing.ChannelTradeNo == channelTradeNo {
			return nil, apperr.Conflict("该渠道交易号已绑定其他订单")
		}
	}
	beforeStatus := order.Status
	now := time.Now().UTC()
	settlement := *order
	settlement.Status = billing.OrderPending
	if err := s.markOrderPaidLocked(&settlement, now, channelTradeNo); err != nil {
		return nil, err
	}
	*order = settlement
	s.auditChangeLocked(actor, "admin.order.reconcile", "order", order.ID, "补单："+reason,
		map[string]any{"status": beforeStatus},
		map[string]any{"status": order.Status, "channelTradeNo": channelTradeNo, "reason": reason})
	result := copyValue(*order)
	return &result, nil
}

func (s *Service) AdminVoidInvoice(actor identity.Actor, invoiceID, reason string) (*billing.Invoice, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, apperr.BadRequest("请填写作废原因")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		return nil, permissionErr
	}
	if _, err := identity.AdministrationReason(reason); err != nil {
		return nil, apperr.BadRequest(err.Error())
	}
	invoice := s.invoices[invoiceID]
	if invoice == nil {
		return nil, apperr.NotFound("发票不存在")
	}
	if invoice.Status == "void" {
		return nil, apperr.Conflict("发票已作废")
	}
	if s.invoiceDelivering[invoiceID] {
		return nil, apperr.Conflict("发票正在交付，请先核对交付结果")
	}
	now := time.Now().UTC()
	before := map[string]any{"status": invoice.Status}
	invoice.Status = "void"
	invoice.VoidReason = reason
	invoice.VoidedAt = &now
	s.auditChangeLocked(actor, "admin.invoice.void", "invoice", invoice.ID, "作废发票："+reason,
		before, map[string]any{"status": invoice.Status, "reason": reason})
	result := copyValue(*invoice)
	return &result, nil
}

type InvoiceDeliveryInput struct {
	DeliveryType string `json:"deliveryType"`
	TrackingNo   string `json:"trackingNo"`
}

func (s *Service) AdminDeliverInvoice(actor identity.Actor, invoiceID string, input InvoiceDeliveryInput) (*billing.Invoice, error) {
	deliveryType := strings.ToLower(strings.TrimSpace(input.DeliveryType))
	if deliveryType != "email" && deliveryType != "express" {
		return nil, apperr.BadRequest("交付方式需为 email 或 express")
	}
	if deliveryType == "express" && strings.TrimSpace(input.TrackingNo) == "" {
		return nil, apperr.BadRequest("快递寄送需填写运单号")
	}
	s.mu.Lock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "billing.write")
	if permissionErr != nil {
		s.mu.Unlock()
		return nil, permissionErr
	}
	if len([]rune(strings.TrimSpace(input.TrackingNo))) > 120 {
		s.mu.Unlock()
		return nil, apperr.BadRequest("运单号最多 120 个字符")
	}
	invoice := s.invoices[invoiceID]
	if invoice == nil {
		s.mu.Unlock()
		return nil, apperr.NotFound("发票不存在")
	}
	if invoice.Status != "issued" {
		s.mu.Unlock()
		return nil, apperr.Conflict("仅已开具发票可以交付")
	}
	if deliveryType == "email" && strings.TrimSpace(invoice.Email) == "" {
		s.mu.Unlock()
		return nil, apperr.BadRequest("发票未填写收件邮箱")
	}
	if invoice.DeliveredAt != nil {
		result := copyValue(*invoice)
		s.mu.Unlock()
		if result.DeliveryType != deliveryType || result.TrackingNo != strings.TrimSpace(input.TrackingNo) {
			return nil, apperr.Conflict("发票已登记交付，请先核对原记录")
		}
		return &result, nil
	}
	if s.invoiceDelivering[invoiceID] {
		s.mu.Unlock()
		return nil, apperr.Conflict("发票交付正在进行中")
	}
	if s.invoiceDelivering == nil {
		s.invoiceDelivering = map[string]bool{}
	}
	s.invoiceDelivering[invoiceID] = true
	defer func() { s.mu.Lock(); delete(s.invoiceDelivering, invoiceID); s.mu.Unlock() }()
	snapshot := copyValue(*invoice)
	s.mu.Unlock()
	if deliveryType == "email" && strings.TrimSpace(s.cfg.SMTPAddr) != "" {
		if err := s.sendNotificationEmail(externalNotification{
			Channel: "email", Email: snapshot.Email, Title: "星页发票交付",
			Body: "发票 " + snapshot.Title + " 已开具。金额：" + formatCents(snapshot.AmountCents) + "。",
		}); err != nil {
			return nil, apperr.Internal("邮件发票投递失败：" + err.Error())
		}
	}
	if deliveryType == "express" && strings.TrimSpace(s.cfg.ExpressWebhookURL) != "" {
		if err := s.postNotificationWebhook(s.cfg.ExpressWebhookURL, s.cfg.ExpressWebhookToken, map[string]any{
			"event": "starpage.invoice.express", "invoiceId": snapshot.ID, "trackingNo": strings.TrimSpace(input.TrackingNo),
			"recipient": snapshot.Title, "amountCents": snapshot.AmountCents, "fileUrl": snapshot.FileURL,
		}); err != nil {
			return nil, apperr.Internal("快递交付通知失败：" + err.Error())
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	invoice = s.invoices[invoiceID]
	if invoice == nil {
		return nil, apperr.NotFound("发票不存在")
	}
	if invoice.Status != "issued" {
		return nil, apperr.Conflict("仅已开具发票可以交付")
	}
	now := time.Now().UTC()
	invoice.DeliveryType = deliveryType
	invoice.TrackingNo = strings.TrimSpace(input.TrackingNo)
	invoice.DeliveredAt = &now
	s.auditLocked(actor, "admin.invoice.deliver", "invoice", invoice.ID, "交付发票："+deliveryType)
	result := copyValue(*invoice)
	return &result, nil
}

func (s *Service) InviteSummary(userID string) map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, err := s.inviteSummaryLocked(userID)
	if err != nil {
		return map[string]any{}
	}
	return map[string]any{"code": result.Code, "link": result.Link, "invitees": result.Invitees, "total": result.Total, "earned": result.Earned, "rewardRule": result.RewardRule}
}

func (s *Service) inviteSummaryLocked(userID string) (*billing.InviteSummary, error) {
	user, err := s.currentUserLocked(userID)
	if err != nil {
		return nil, err
	}
	invitees := make([]billing.Invite, 0)
	for _, invite := range s.invites {
		if invite.InviterID == userID {
			invitees = append(invitees, copyValue(*invite))
		}
	}
	billing.SortInvites(invitees)
	earned, rewardErr := billing.InviteRewards(invitees)
	if rewardErr != nil {
		return nil, rewardErr
	}
	return &billing.InviteSummary{Code: user.InviteCode, Link: s.absoluteURL("/register?invite=" + url.QueryEscape(user.InviteCode)), Invitees: invitees, Total: len(invitees), Earned: earned, RewardRule: "好友注册成功，双方各得 50 积分"}, nil
}

func pointsProduct(productID string) (points int64, amountCents int64, name string, ok bool) {
	for _, item := range billing.PointPackages() {
		if item.ID == productID {
			return item.Points, item.PriceCents, item.Name, true
		}
	}
	return 0, 0, "", false
}

func (s *Service) AdjustPoints(actor identity.Actor, userID string, amount int64, reason string) (*billing.Account, error) {
	if actor.AdminID == "" || !identity.HasAdminPermission(actor.Role, "users.write") {
		return nil, apperr.Forbidden("当前管理员无积分调整权限")
	}
	reason, reasonErr := identity.AdministrationReason(reason)
	if reasonErr != nil {
		return nil, apperr.BadRequest(reasonErr.Error())
	}
	if amount == 0 {
		return nil, apperr.BadRequest("调整积分不能为 0")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	user, appErr := s.currentUserLocked(userID)
	if appErr != nil {
		return nil, appErr
	}
	current := s.accounts[userID]
	balance, earned := int64(0), int64(0)
	if current != nil {
		balance, earned = current.Balance, current.LifetimeEarned
	}
	if amount == -1<<63 || amount < 0 && balance < -amount {
		return nil, apperr.BadRequest("调整后余额不能为负数")
	}
	if amount > 0 && (balance > (1<<63-1)-amount || earned > (1<<63-1)-amount) {
		return nil, apperr.BadRequest("积分调整超出可用数值范围")
	}
	account := s.accountLocked(userID)
	before := map[string]any{"balance": account.Balance, "held": account.Held}
	if amount < 0 {
		s.consumePointLotsLocked(account, -amount)
	}
	account.Balance += amount
	if amount > 0 {
		account.LifetimeEarned += amount
	}
	account.UpdatedAt = time.Now().UTC()
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       userID,
		Type:         billing.LedgerAdjust,
		Amount:       amount,
		BalanceAfter: account.Balance,
		HeldAfter:    account.Held,
		Scene:        "管理员调整",
		Note:         fmt.Sprintf("%s（用户：%s）", reason, user.Nickname),
	})
	s.auditChangeLocked(actor, "admin.user.points.adjust", "user", userID, "调整积分："+reason, before, map[string]any{"balance": account.Balance, "held": account.Held, "amount": amount, "reason": reason})
	result := copyValue(*account)
	return &result, nil
}
