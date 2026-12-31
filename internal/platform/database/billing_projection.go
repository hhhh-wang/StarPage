package database

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/jackc/pgx/v5"
)

type commerceProjection struct {
	editorProjection
	Plans           map[string]*billing.Plan         `json:"plans"`
	Pricing         map[string]billing.PricingRule   `json:"pricing"`
	PricingVersions []*billing.PricingVersion        `json:"pricingVersions"`
	Subscriptions   map[string]*billing.Subscription `json:"subscriptions"`
	Orders          map[string]*billing.Order        `json:"orders"`
	Invoices        map[string]*billing.Invoice      `json:"invoices"`
	Invites         map[string]*billing.Invite       `json:"invites"`
	Coupons         map[string]*billing.Coupon       `json:"coupons"`
	Redemptions     []*billing.CouponRedemption      `json:"couponRedemptions"`
	Channels        map[string]*billing.Channel      `json:"channels"`
	PaymentEvents   map[string]bool                  `json:"paymentEvents"`
}

func syncCommerceProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous commerceProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if current.Users == nil && current.Plans == nil {
		return nil
	}
	initialFlag := "0"
	if initial {
		initialFlag = "1"
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true),set_config('app.commerce_initial_projection',$1,true)`, initialFlag); err != nil {
		return err
	}
	for _, id := range sortedIDs(current.Channels) {
		value := current.Channels[id]
		if value == nil || value.ID != id {
			return errors.New("commerce channel is invalid")
		}
		if !initial && projectionEqual(value, previous.Channels[id]) {
			continue
		}
		fields := map[string]any{"id": id, "code": value.Code, "name": value.Name, "contact": value.Contact, "commission_percent": value.CommissionPercent, "enabled": value.Enabled, "users": value.Users, "paid_orders": value.PaidOrders, "sales_cents": value.SalesCents, "commission_cents": value.CommissionCents, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "channels", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "channels", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Coupons) {
		value := current.Coupons[id]
		if value == nil || value.ID != id {
			return errors.New("commerce coupon is invalid")
		}
		if !initial && projectionEqual(value, previous.Coupons[id]) {
			continue
		}
		fields := map[string]any{"id": id, "code": value.Code, "name": value.Name, "kind": value.Kind, "value": value.Value, "min_amount_cents": value.MinAmountCents, "max_discount_cents": value.MaxDiscountCents, "starts_at": value.StartsAt, "ends_at": value.EndsAt, "total_quota": value.TotalQuota, "per_user_limit": value.PerUserLimit, "used_count": value.UsedCount, "enabled": value.Enabled, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "coupons", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "coupons", "id", fields); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(current.Pricing) {
		value := current.Pricing[key]
		if value.Capability != key {
			return errors.New("commerce pricing capability is invalid")
		}
		if !initial && projectionEqual(value, previous.Pricing[key]) {
			continue
		}
		fields := map[string]any{"capability": key, "name": value.Name, "points": value.Points, "member_points": value.MemberPoints, "unit": value.Unit, "version": value.Version, "updated_by_label": value.UpdatedBy, "updated_at": value.UpdatedAt, "model_prices": value.ModelPrices, "resolution_prices": value.ResolutionPrices}
		if initial {
			base := map[string]any{"name": value.Name, "points": value.Points, "member_points": value.MemberPoints, "unit": value.Unit, "version": value.Version, "updated_at": value.UpdatedAt}
			matches, err := existingProjectionRowByKey(ctx, tx, "tool_pricing", "capability", key, base)
			if err != nil {
				return err
			}
			if matches {
				var oldLabel string
				var oldModels, oldResolutions []byte
				if err := tx.QueryRow(ctx, `SELECT updated_by_label,model_prices,resolution_prices FROM tool_pricing WHERE capability=$1`, key).Scan(&oldLabel, &oldModels, &oldResolutions); err != nil {
					return err
				}
				if oldLabel != "" && oldLabel != value.UpdatedBy {
					return errors.New("initial pricing actor conflicts with SQL")
				}
				if err := validateCommercePriceMap(oldModels, value.ModelPrices); err != nil {
					return err
				}
				if err := validateCommercePriceMap(oldResolutions, value.ResolutionPrices); err != nil {
					return err
				}
			}
		}
		if err := upsertDomainFields(ctx, tx, "tool_pricing", "capability", fields); err != nil {
			return err
		}
	}
	for _, value := range current.PricingVersions {
		if value == nil || value.ID == "" {
			return errors.New("pricing history is invalid")
		}
		fields := map[string]any{"capability": value.Capability, "version": value.Version, "points": value.Points, "member_points": value.MemberPoints, "model_prices": value.ModelPrices, "resolution_prices": value.ResolutionPrices, "note": value.Note, "created_by": value.CreatedBy, "created_at": value.CreatedAt}
		matches, err := existingProjectionRow(ctx, tx, "pricing_versions", value.ID, fields)
		if err != nil {
			return err
		}
		if matches {
			continue
		}
		models, _ := json.Marshal(value.ModelPrices)
		resolutions, _ := json.Marshal(value.ResolutionPrices)
		if _, err := tx.Exec(ctx, `INSERT INTO pricing_versions(id,capability,version,points,member_points,model_prices,resolution_prices,note,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$9,$10)`, value.ID, value.Capability, value.Version, value.Points, value.MemberPoints, string(models), string(resolutions), value.Note, value.CreatedBy, value.CreatedAt); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Orders) {
		value := current.Orders[id]
		if value == nil || value.ID != id || current.Users[value.UserID] == nil {
			return errors.New("commerce order ownership is invalid")
		}
		if !initial && projectionEqual(value, previous.Orders[id]) {
			continue
		}
		if original := previous.Orders[id]; original != nil && !sameOriginalOrder(*original, *value) {
			return errors.New("original order request cannot be changed")
		}
		if err := setOwnerContext(ctx, tx, value.UserID, current.Users[value.UserID].OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "user_id": value.UserID, "user_name": value.UserName, "kind": value.Kind, "product_id": value.ProductID, "product_name": value.ProductName, "amount_cents": value.AmountCents, "original_amount_cents": value.OriginalAmountCents, "discount_cents": value.DiscountCents, "coupon_id": nullableValue(value.CouponID), "coupon_code": nullableValue(value.CouponCode), "channel_id": nullableValue(value.ChannelID), "channel_code": nullableValue(value.ChannelCode), "channel_commission_cents": value.ChannelCommissionCents, "points": value.Points, "status": value.Status, "payment_method": value.PaymentMethod, "channel_trade_no": nullableValue(value.ChannelTradeNo), "idempotency_key": nullableValue(value.IdempotencyKey), "paid_at": value.PaidAt, "refunded_at": value.RefundedAt, "refund_reason": value.RefundReason, "refund_requested_at": value.RefundRequestedAt, "refund_request_reason": value.RefundRequestReason, "refund_first_approved_by_id": nullableValue(value.RefundFirstApprovedByID), "refund_first_approved_by": nullableValue(value.RefundFirstApprovedBy), "refund_first_approved_at": value.RefundFirstApprovedAt, "refund_first_approval_note": value.RefundFirstApprovalNote, "refund_reviewed_at": value.RefundReviewedAt, "refund_reviewed_by": nullableValue(value.RefundReviewedBy), "refund_review_note": value.RefundReviewNote, "created_at": value.CreatedAt}
		fields["membership"] = value.Membership
		if initial {
			if err := validateIdentityInitial(ctx, tx, "orders", id, fields, map[string]any{"user_name": "", "membership": nil}, false); err != nil {
				return err
			}
		}
		// 旧订单省略该列，保留 SQL NULL，也允许尚未迁至 88 的库继续投影旧数据。
		if value.Membership == nil {
			delete(fields, "membership")
		}
		if err := upsertDomainFields(ctx, tx, "orders", "id", fields); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(current.Subscriptions) {
		value := current.Subscriptions[key]
		if value == nil || value.UserID != key || current.Users[key] == nil || current.Plans[value.PlanID] == nil {
			return errors.New("commerce subscription ownership is invalid")
		}
		if !initial && projectionEqual(value, previous.Subscriptions[key]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, key, current.Users[key].OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE subscriptions SET is_current=false WHERE user_id=$1 AND id<>$2 AND is_current`, key, value.ID); err != nil {
			return err
		}
		fields := map[string]any{"id": value.ID, "user_id": key, "plan_id": value.PlanID, "plan_name": value.PlanName, "status": value.Status, "starts_at": value.StartsAt, "expires_at": value.ExpiresAt, "auto_renew": value.AutoRenew, "pending_plan_id": nullableValue(value.PendingPlanID), "pending_plan_name": value.PendingPlanName, "pending_starts_at": value.PendingStartsAt, "is_current": true}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "subscriptions", value.ID, fields, map[string]any{"plan_name": "", "pending_plan_id": nil, "pending_plan_name": "", "pending_starts_at": nil, "is_current": false}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "subscriptions", "id", fields); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(previous.Subscriptions) {
		if current.Subscriptions[key] != nil {
			continue
		}
		if err := setOwnerContext(ctx, tx, key, ""); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE subscriptions SET is_current=false WHERE user_id=$1 AND is_current`, key); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Invoices) {
		value := current.Invoices[id]
		if value == nil || value.ID != id || current.Users[value.UserID] == nil || current.Orders[value.OrderID] == nil || current.Orders[value.OrderID].UserID != value.UserID {
			return errors.New("commerce invoice ownership is invalid")
		}
		if !initial && projectionEqual(value, previous.Invoices[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, value.UserID, current.Users[value.UserID].OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "user_id": value.UserID, "order_id": value.OrderID, "title": value.Title, "tax_number": value.TaxNumber, "email": value.Email, "amount_cents": value.AmountCents, "status": value.Status, "file_url": value.FileURL, "delivery_type": value.DeliveryType, "tracking_no": value.TrackingNo, "void_reason": value.VoidReason, "voided_at": value.VoidedAt, "delivered_at": value.DeliveredAt, "issued_at": value.IssuedAt, "created_at": value.CreatedAt}
		if value.DeliveryNotice != "" {
			fields["delivery_notice"] = value.DeliveryNotice
		}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "invoices", id, fields, map[string]any{"file_url": ""}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "invoices", "id", fields); err != nil {
			return err
		}
		if value.DeliveryNotice == "pending" && (previous.Invoices[id] == nil || previous.Invoices[id].DeliveryNotice != "pending") {
			if value.Status != "issued" || value.DeliveredAt == nil {
				return errors.New("invalid invoice delivery registration")
			}
			if err := enqueueDispatch(ctx, tx, admin.InvoiceDelivery, "invoice", id); err != nil {
				return err
			}
		}
	}
	for _, value := range current.Redemptions {
		if value == nil || current.Coupons[value.CouponID] == nil || current.Orders[value.OrderID] == nil || current.Orders[value.OrderID].UserID != value.UserID {
			return errors.New("coupon redemption ownership is invalid")
		}
		if err := setOwnerContext(ctx, tx, value.UserID, ""); err != nil {
			return err
		}
		fields := map[string]any{"id": value.ID, "coupon_id": value.CouponID, "coupon_code": value.CouponCode, "user_id": value.UserID, "order_id": value.OrderID, "discount_cents": value.DiscountCents, "status": value.Status, "created_at": value.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "coupon_redemptions", value.ID, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "coupon_redemptions", "id", fields); err != nil {
			return err
		}
	}
	inviteIDs := map[string]bool{}
	for _, key := range sortedIDs(current.Invites) {
		value := current.Invites[key]
		if value == nil || value.ID == "" || current.Users[value.InviterID] == nil || inviteIDs[value.ID] {
			return errors.New("invite ownership is invalid")
		}
		inviteIDs[value.ID] = true
		id := value.ID
		if !initial && projectionEqual(value, previous.Invites[key]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, value.InviterID, ""); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "code": value.Code, "inviter_id": value.InviterID, "invitee_id": nullableValue(value.InviteeID), "status": value.Status, "reward": value.Reward, "device": value.Device, "ip": value.IP, "user_agent": value.UserAgent, "risk": value.Risk, "reason": value.Reason, "reviewed_by": value.ReviewedBy, "reviewed_at": value.ReviewedAt, "created_at": value.CreatedAt, "accepted_at": value.AcceptedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "invites", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "invites", "id", fields); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(current.PaymentEvents) {
		if _, err := tx.Exec(ctx, `INSERT INTO payment_event_receipts(event_key,processed) VALUES($1,$2) ON CONFLICT(event_key) DO UPDATE SET processed=EXCLUDED.processed`, key, current.PaymentEvents[key]); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `UPDATE application_state SET commerce_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func sameOriginalOrder(a, b billing.Order) bool {
	if (a.Status == billing.OrderPending || a.Status == billing.OrderClosed) && b.Status == billing.OrderPaid {
		a.ChannelID, b.ChannelID = "", ""
		a.ChannelCode, b.ChannelCode = "", ""
		a.ChannelCommissionCents, b.ChannelCommissionCents = 0, 0
		// 旧套餐订单在首次支付或补单时才绑定权益。
		if a.Kind == "plan" && a.Membership == nil {
			b.Membership = nil
		}
	}
	// 下单时的四项承诺不可变。结算和按月发放只推进调度状态。
	if a.Membership != nil && b.Membership != nil {
		left, right := a.Membership, b.Membership
		if left.SchemaVersion != right.SchemaVersion || left.MonthlyPoints != right.MonthlyPoints ||
			left.Period != right.Period || left.Level != right.Level {
			return false
		}
		a.Membership, b.Membership = nil, nil
	}
	a.Status, b.Status = "", ""
	a.ChannelTradeNo, b.ChannelTradeNo = "", ""
	a.PaidAt, b.PaidAt = nil, nil
	a.RefundedAt, b.RefundedAt = nil, nil
	a.RefundReason, b.RefundReason = "", ""
	a.RefundRequestedAt, b.RefundRequestedAt = nil, nil
	a.RefundRequestReason, b.RefundRequestReason = "", ""
	a.RefundFirstApprovedByID, b.RefundFirstApprovedByID = "", ""
	a.RefundFirstApprovedBy, b.RefundFirstApprovedBy = "", ""
	a.RefundFirstApprovedAt, b.RefundFirstApprovedAt = nil, nil
	a.RefundFirstApprovalNote, b.RefundFirstApprovalNote = "", ""
	a.RefundReviewedAt, b.RefundReviewedAt = nil, nil
	a.RefundReviewedBy, b.RefundReviewedBy = "", ""
	a.RefundReviewNote, b.RefundReviewNote = "", ""
	return projectionEqual(a, b)
}

func validateCommercePriceMap(saved []byte, desired map[string]billing.PriceVariant) error {
	var value map[string]billing.PriceVariant
	if err := json.Unmarshal(saved, &value); err != nil {
		return err
	}
	if len(value) > 0 && !projectionEqual(value, desired) {
		return errors.New("initial pricing dimensions conflict with SQL")
	}
	return nil
}

func sameBillingPlan(a, b billing.Plan) bool {
	if a.GrantPoints() != b.GrantPoints() {
		return false
	}
	a.MonthlyPoints, b.MonthlyPoints = nil, nil
	return projectionEqual(a, b)
}

func syncBillingPlans(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous struct {
		Plans map[string]*billing.Plan `json:"plans"`
	}
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	var schemaChecked, hasMonthlyPoints bool
	for _, id := range sortedIDs(current.Plans) {
		plan := current.Plans[id]
		if plan == nil || plan.ID != id {
			return errors.New("billing plan projection is invalid")
		}
		if old := previous.Plans[id]; !initial && old != nil && sameBillingPlan(*plan, *old) {
			continue
		}
		if !schemaChecked {
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_attribute
				WHERE attrelid='plans'::regclass AND attname='monthly_points' AND NOT attisdropped)`).Scan(&hasMonthlyPoints); err != nil {
				return err
			}
			schemaChecked = true
		}
		fields := map[string]any{
			"id": id, "name": plan.Name, "tagline": plan.Tagline,
			"price_cents": plan.PriceCents, "original_price_cents": plan.OriginalPriceCents,
			"period": plan.Period, "level": plan.Level, "benefits": plan.Benefits,
			"highlight": plan.Highlight, "enabled": plan.Enabled, "badge": plan.Badge,
		}
		if hasMonthlyPoints {
			fields["monthly_points"] = plan.GrantPoints()
		} else {
			legacy := *plan
			legacy.MonthlyPoints = nil
			if plan.GrantPoints() != legacy.GrantPoints() {
				return errors.New("custom monthly points require the membership terms migration")
			}
		}
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "plans", id, fields)
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		if err := upsertDomainFields(ctx, tx, "plans", "id", fields); err != nil {
			return err
		}
	}
	return nil
}
