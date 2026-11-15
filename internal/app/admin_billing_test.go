package app

import (
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/print"
)

func TestAdminPlanAndPricingValidateBeforeMutation(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.plans["enjoy"] = &billing.Plan{ID: "enjoy", Name: "原套餐", Period: "月", PriceCents: 100, Level: 2, Benefits: []string{"原权益"}}
	input := *s.plans["enjoy"]
	input.PriceCents = -10
	_, err := s.UpdatePlan(actor, input)
	adminStatus(t, err, http.StatusBadRequest)
	if s.plans["enjoy"].PriceCents != 100 || len(s.audits) != 0 {
		t.Fatal("无效套餐写入")
	}
	input.PriceCents = 1299
	input.Benefits = []string{strings.Repeat("完整权益", 20)}
	next, err := s.UpdatePlan(actor, input)
	if err != nil || next.Benefits[0] != input.Benefits[0] {
		t.Fatal("权益被截断")
	}
	s.pricing["image"] = billing.PricingRule{Capability: "image", Version: 3, Points: 20, MemberPoints: 10, ResolutionPrices: map[string]billing.PriceVariant{"2k": {Points: 50, MemberPoints: 30}}}
	v := 2
	_, err = s.UpdatePricing(actor, PricingUpdateInput{Capability: "image", Points: 10, MemberPoints: 5, ExpectedVersion: &v, Note: "过期版本"})
	adminStatus(t, err, http.StatusConflict)
	v = 3
	changed, err := s.UpdatePricing(actor, PricingUpdateInput{Capability: "image", Points: 10, MemberPoints: 5, ExpectedVersion: &v, Note: "完整恢复", ModelPrices: map[string]billing.PriceVariant{}, ResolutionPrices: map[string]billing.PriceVariant{}})
	if err != nil || len(changed.ResolutionPrices) != 0 || s.pricingVersions[0].Version != 4 {
		t.Fatal("完整恢复没有清除维度覆盖")
	}
}

func TestCouponCopiesDatesAndProtectsConsumedQuota(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	start := time.Now().UTC()
	end := start.Add(time.Hour)
	input := CouponInput{Code: "TEST", Name: "测试优惠", Kind: "fixed", Value: 100, TotalQuota: 5, PerUserLimit: 1, StartsAt: &start, EndsAt: &end}
	coupon, err := s.UpsertCoupon(actor, "", input)
	if err != nil {
		t.Fatal(err)
	}
	start = start.Add(-time.Hour)
	if s.coupons[coupon.ID].StartsAt.Equal(start) {
		t.Fatal("日期共享指针")
	}
	s.coupons[coupon.ID].UsedCount = 4
	before := copyValue(*s.coupons[coupon.ID])
	input.TotalQuota = 3
	_, err = s.UpsertCoupon(actor, coupon.ID, input)
	adminStatus(t, err, http.StatusConflict)
	if !reflect.DeepEqual(before, *s.coupons[coupon.ID]) {
		t.Fatal("额度拒绝仍写入")
	}
}

func TestInvoiceCannotIssueVoidedOrRefundedOrder(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.orders["order"] = &billing.Order{ID: "order", UserID: "owner", Status: billing.OrderPaid, AmountCents: 100}
	s.invoices["invoice"] = &billing.Invoice{ID: "invoice", OrderID: "order", UserID: "owner", Status: "void", AmountCents: 100}
	_, err := s.IssueInvoice(actor, "invoice")
	adminStatus(t, err, http.StatusConflict)
	s.invoices["invoice"].Status = "processing"
	s.orders["order"].Status = billing.OrderRefunded
	_, err = s.IssueInvoice(actor, "invoice")
	adminStatus(t, err, http.StatusConflict)
	s.orders["order"].Status = billing.OrderPaid
	issued, err := s.IssueInvoice(actor, "invoice")
	if err != nil || issued.Status != "issued" || issued.FileURL != "" {
		t.Fatal("登记开具或文件状态错误")
	}
}

func TestRefundFinalApprovalProtectsInvoicesAndProduction(t *testing.T) {
	for _, kind := range []string{"invoice", "production"} {
		t.Run(kind, func(t *testing.T) {
			s, actor := adminAccountsFixture(t)
			order := &billing.Order{ID: "order", UserID: "owner", Kind: "physical_book", Status: billing.OrderRefundFirstApproved, RefundFirstApprovedByID: "another", AmountCents: 100}
			s.orders["order"] = order
			if kind == "invoice" {
				s.invoices["invoice"] = &billing.Invoice{OrderID: "order", Status: "issued"}
			} else {
				s.printOrders["print"] = &print.Order{BillingOrderID: "order", Status: "production"}
			}
			before := *order
			_, err := s.AdminReviewRefund(actor, "order", RefundReviewInput{Action: "approve", Note: "独立复核"})
			adminStatus(t, err, http.StatusConflict)
			if !reflect.DeepEqual(before, *order) || len(s.ledger) != 0 {
				t.Fatal("拒绝退款仍写入")
			}
		})
	}
}

func TestRefundExpectedStagePreventsStaleApproval(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.orders["order"] = &billing.Order{ID: "order", Status: billing.OrderRefundFirstApproved, RefundFirstApprovedByID: "another"}
	_, err := s.AdminReviewRefund(actor, "order", RefundReviewInput{Action: "approve", Note: "过期页面", ExpectedStatus: billing.OrderRefundRequested})
	adminStatus(t, err, http.StatusConflict)
}

func TestReconciliationIncludesHeldOnlySettlementAndRefundRecovery(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.users["owner"] = &identity.User{ID: "owner", Nickname: "测试用户", Status: identity.StatusActive}
	s.accounts["owner"] = &billing.Account{UserID: "owner", Balance: 90}
	s.ledger = []*billing.LedgerEntry{{UserID: "owner", Type: billing.LedgerGrant, Amount: 100, BalanceAfter: 100}, {UserID: "owner", Type: billing.LedgerReserve, Amount: -20, BalanceAfter: 80, HeldAfter: 20}, {UserID: "owner", Type: billing.LedgerSettle, Amount: 0, BalanceAfter: 80, HeldAfter: 0}, {UserID: "owner", Type: billing.LedgerGrant, Amount: 20, BalanceAfter: 100}, {UserID: "owner", Type: billing.LedgerRefund, Amount: -10, BalanceAfter: 90}}
	rows := s.ReconcilePoints()
	if len(rows) != 1 || rows[0].Settled != 20 || rows[0].Refunded != 10 || !rows[0].BalanceMatches {
		t.Fatal("对账结算和回收金额错误")
	}
	dashboard, err := s.AdminDashboard()
	if err != nil || dashboard.PointsSpent != 20 {
		t.Fatal("概览消耗不一致")
	}
	ledger, err := s.AdminLedger("owner", 1)
	if err != nil || ledger.Total != 5 || ledger.Items[0].Type != billing.LedgerRefund {
		t.Fatal("账本查询错误")
	}
	ledger.Items[0].Amount = 999
	if s.ledger[4].Amount == 999 {
		t.Fatal("账本查询共享数据")
	}
	_ = actor
}

func TestInvitePreflightRejectsMissingSelfAndOverflowWithoutGrant(t *testing.T) {
	for _, kind := range []string{"missing", "self", "overflow"} {
		t.Run(kind, func(t *testing.T) {
			s, actor := adminAccountsFixture(t)
			s.users["one"] = &identity.User{ID: "one", Status: identity.StatusActive}
			s.users["two"] = &identity.User{ID: "two", Status: identity.StatusActive}
			invite := &billing.Invite{ID: "invite", InviterID: "one", InviteeID: "two", Status: "blocked", Reward: 50}
			s.invites["invite"] = invite
			if kind == "missing" {
				delete(s.users, "two")
			} else if kind == "self" {
				invite.InviteeID = "one"
			} else {
				s.accounts["two"] = &billing.Account{UserID: "two", Balance: math.MaxInt64}
			}
			_, err := s.ReviewInvite(actor, "invite", InviteReviewInput{Action: "approve", Reason: "核验后补发"})
			if err == nil || len(s.ledger) != 0 || invite.Status != "blocked" {
				t.Fatal("无效邀请奖励产生部分写入")
			}
		})
	}
}

func TestInvoiceDeliverySingleFlightAndRepeatDoesNotSendAgain(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	var sends atomic.Int32
	var enterOnce, releaseOnce sync.Once
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sends.Add(1)
		enterOnce.Do(func() { close(entered) })
		<-release
		w.WriteHeader(200)
	}))
	defer server.Close()
	defer releaseOnce.Do(func() { close(release) })
	s.cfg.ExpressWebhookURL = server.URL
	s.cfg.NotificationPrivateHosts = []string{"127.0.0.1"}
	s.invoices["invoice"] = &billing.Invoice{ID: "invoice", Status: "issued", Title: "测试抬头"}
	result := make(chan error, 1)
	go func() {
		_, err := s.AdminDeliverInvoice(actor, "invoice", InvoiceDeliveryInput{DeliveryType: "express", TrackingNo: "TEST-NO"})
		result <- err
	}()
	select {
	case <-entered:
	case err := <-result:
		t.Fatal("交付未到达测试端点", err)
	case <-time.After(3 * time.Second):
		t.Fatal("交付测试超时")
	}
	_, err := s.AdminDeliverInvoice(actor, "invoice", InvoiceDeliveryInput{DeliveryType: "express", TrackingNo: "TEST-NO"})
	adminStatus(t, err, http.StatusConflict)
	_, err = s.AdminVoidInvoice(actor, "invoice", "测试作废")
	adminStatus(t, err, http.StatusConflict)
	releaseOnce.Do(func() { close(release) })
	if err = <-result; err != nil {
		t.Fatal(err)
	}
	if _, err = s.AdminDeliverInvoice(actor, "invoice", InvoiceDeliveryInput{DeliveryType: "express", TrackingNo: "TEST-NO"}); err != nil {
		t.Fatal(err)
	}
	if sends.Load() != 1 {
		t.Fatal("重复发送交付通知")
	}
}

func TestBillingMutationsRejectReadonlyActor(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.admins[actor.AdminID].Role = "auditor"
	_, err := s.AdminCloseOrder(actor, "missing", AdminOrderActionInput{Reason: "测试"})
	adminStatus(t, err, http.StatusForbidden)
	_, err = s.IssueInvoice(actor, "missing")
	adminStatus(t, err, http.StatusForbidden)
	_, err = s.UpsertChannel(actor, "", ChannelInput{Code: "TEST", Name: "测试", CommissionPercent: 10})
	adminStatus(t, err, http.StatusForbidden)
}

func TestPrintProductionRequiresSettledPayment(t *testing.T) {
	s, actor := adminAccountsFixture(t)
	s.printOrders["print"] = &print.Order{ID: "print", BillingOrderID: "payment", Status: "paid"}
	s.orders["payment"] = &billing.Order{ID: "payment", Status: billing.OrderRefundRequested}
	_, err := s.StartPrintProduction(actor, "print")
	adminStatus(t, err, http.StatusConflict)
	if s.printOrders["print"].Status != "paid" {
		t.Fatal("退款中的支付订单开始生产")
	}
}

func TestCompletedChannelRefundNotBlockedByAdminPreflight(t *testing.T) {
	s, _ := adminAccountsFixture(t)
	s.orders["order"] = &billing.Order{ID: "order", UserID: "owner", Kind: "plan", Status: billing.OrderPaid}
	s.invoices["invoice"] = &billing.Invoice{OrderID: "order", Status: "issued"}
	s.mu.Lock()
	err := s.markOrderRefundedLocked(s.orders["order"], "渠道已退款")
	s.mu.Unlock()
	if err != nil || s.orders["order"].Status != billing.OrderRefunded {
		t.Fatal("管理员退款前置条件阻断了已发生的渠道退款记账")
	}
}
