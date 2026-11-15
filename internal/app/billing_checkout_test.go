package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func billingServiceFixture() *Service {
	s := profileServiceFixture()
	s.admins = map[string]*identity.Admin{}
	for _, id := range []string{"finance-test", "first-admin", "second-admin"} {
		s.admins[id] = &identity.Admin{ID: id, Role: "finance", Status: identity.StatusActive}
	}
	s.orders = map[string]*billing.Order{}
	s.plans = map[string]*billing.Plan{"enjoy": {ID: "enjoy", Name: "畅享版", PriceCents: 9900, Level: 2, Enabled: true}}
	s.subscriptions = map[string]*billing.Subscription{}
	s.invoices = map[string]*billing.Invoice{}
	s.channels = map[string]*billing.Channel{}
	s.coupons = map[string]*billing.Coupon{}
	s.paymentEvents = map[string]bool{}
	return s
}

func TestCreateOrderConcurrentReplayReservesCouponOnce(t *testing.T) {
	s := billingServiceFixture()
	s.coupons["coupon-test"] = &billing.Coupon{ID: "coupon-test", Code: "SAVE", Kind: billing.CouponFixed, Value: 100, PerUserLimit: 1, TotalQuota: 1, Enabled: true}
	input := CreateOrderInput{Kind: "points", ProductID: "points_300", CouponCode: "save", IdempotencyKey: "purchase-test"}
	var group sync.WaitGroup
	ids := make(chan string, 12)
	for i := 0; i < 12; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			order, err := s.CreateOrder("owner-test", input)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- order.ID
		}()
	}
	group.Wait()
	close(ids)
	var first string
	for id := range ids {
		if first == "" {
			first = id
		}
		if id != first {
			t.Fatal("重复创建了不同订单")
		}
	}
	if len(s.orders) != 1 || s.coupons["coupon-test"].UsedCount != 1 || len(s.couponRedemptions) != 1 {
		t.Fatal("重复请求消耗多个优惠名额")
	}
	data, err := json.Marshal(s.orders)
	if err != nil {
		t.Fatal(err)
	}
	var restored map[string]*billing.Order
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	s.orders = restored
	replay, err := s.CreateOrder("owner-test", input)
	if err != nil || replay.ID != first {
		t.Fatal("快照恢复后丢失请求标识")
	}
	input.ProductID = "points_800"
	if _, err := s.CreateOrder("owner-test", input); err == nil {
		t.Fatal("相同请求标识允许变更商品")
	}
	s.users["other-test"] = &identity.User{ID: "other-test", Status: identity.StatusActive}
	if result, err := s.CreateOrder("other-test", input); err == nil || result != nil {
		t.Fatal("请求标识返回了其他用户订单")
	}
}

func TestOrderReplayAfterUnconfirmedPersistenceUsesSameOrder(t *testing.T) {
	s := billingServiceFixture()
	s.cfg.UploadDir = t.TempDir()
	failed := true
	var snapshot persistedState
	s.stateStore = testSnapshotStore{save: func(_ context.Context, _ int, body []byte) error {
		if failed {
			return errors.New("storage unavailable")
		}
		return json.Unmarshal(body, &snapshot)
	}}
	input := CreateOrderInput{Kind: "points", ProductID: "points_300", IdempotencyKey: "request-test"}
	first, err := s.CreateOrder("owner-test", input)
	if err != nil {
		t.Fatal(err)
	}
	s.MarkDirty()
	if err := s.Persist(context.Background()); err == nil {
		t.Fatal("未模拟存储故障")
	}
	replayed, err := s.CreateOrder("owner-test", input)
	if err != nil || replayed.ID != first.ID || len(s.orders) != 1 {
		t.Fatal("未确认提交导致重复订单")
	}
	failed = false
	if err := s.Persist(context.Background()); err != nil {
		t.Fatal(err)
	}
	if snapshot.Orders[first.ID].IdempotencyKey != input.IdempotencyKey {
		t.Fatal("实际快照未保留订单请求标识")
	}
}

func TestPaymentPreflightFailureDoesNotMutateOrderCouponOrChannel(t *testing.T) {
	s := billingServiceFixture()
	order := &billing.Order{ID: "order-test", UserID: "owner-test", Kind: "plan", ProductID: "missing", Status: billing.OrderPending, AmountCents: 100}
	s.orders[order.ID] = order
	s.couponRedemptions = []*billing.CouponRedemption{{OrderID: order.ID, Status: "reserved"}}
	s.users["owner-test"].ChannelID = "channel-test"
	s.channels["channel-test"] = &billing.Channel{ID: "channel-test", Enabled: true}
	before := *order
	if _, err := s.PayOrder("owner-test", order.ID); err == nil {
		t.Fatal("缺失套餐允许付款")
	}
	if !reflect.DeepEqual(before, *order) || s.couponRedemptions[0].Status != "reserved" || s.channels["channel-test"].PaidOrders != 0 || len(s.notifications) != 0 {
		t.Fatal("结算失败产生部分副作用")
	}
}

func TestMockPaymentDisabledAndZeroOrderSettlement(t *testing.T) {
	s := billingServiceFixture()
	s.cfg.DisableMockPayments = true
	order, err := s.CreateOrder("owner-test", CreateOrderInput{Kind: "points", ProductID: "points_300"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.PayOrder("owner-test", order.ID)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Status != http.StatusForbidden {
		t.Fatalf("模拟支付未被关闭：%v", err)
	}
	s.orders[order.ID].AmountCents = 0
	for i := 0; i < 2; i++ {
		if _, err := s.PayOrder("owner-test", order.ID); err != nil {
			t.Fatal(err)
		}
	}
	if s.accounts["owner-test"].Balance != 300 || len(s.ledger) != 1 {
		t.Fatal("零元订单权益重复发放")
	}
}

func TestRefundFailureLeavesReviewAndFinancialStateUnchanged(t *testing.T) {
	s := billingServiceFixture()
	order := &billing.Order{ID: "order-test", UserID: "owner-test", Kind: "points", Points: 300, Status: billing.OrderRefundFirstApproved, RefundFirstApprovedByID: "first-admin", ChannelID: "channel-test", AmountCents: 1900}
	s.orders[order.ID] = order
	s.accounts[order.UserID] = &billing.Account{UserID: order.UserID, Balance: 100}
	s.channels["channel-test"] = &billing.Channel{PaidOrders: 1, SalesCents: 1900}
	before := *order
	for _, actor := range []string{"first-admin", "second-admin"} {
		if _, err := s.AdminReviewRefund(identity.Actor{AdminID: actor}, order.ID, RefundReviewInput{Action: "approve", Note: "测试复核"}); err == nil {
			t.Fatal("无效复核通过")
		}
		if !reflect.DeepEqual(before, *order) || s.accounts[order.UserID].Balance != 100 || len(s.ledger) != 0 || s.channels["channel-test"].SalesCents != 1900 {
			t.Fatal("失败写入审核或财务状态")
		}
	}
}

func TestRefundLedgerMatchesRemainingBalance(t *testing.T) {
	s := billingServiceFixture()
	order := &billing.Order{ID: "order-test", UserID: "owner-test", Kind: "points", Points: 300, Status: billing.OrderPaid}
	s.orders[order.ID] = order
	s.accounts[order.UserID] = &billing.Account{UserID: order.UserID, Balance: 500, Held: 20}
	s.mu.Lock()
	err := s.markOrderRefundedLocked(order, "测试退款")
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	entry := s.ledger[len(s.ledger)-1]
	if s.accounts[order.UserID].Balance != 200 || entry.Amount != -300 || entry.BalanceAfter != 200 || entry.HeldAfter != 20 {
		t.Fatal("退款账本与账户余额不一致")
	}
}

func TestDirectRefundUsesSamePreflightAndLedger(t *testing.T) {
	s := billingServiceFixture()
	order := &billing.Order{ID: "order-test", UserID: "owner-test", Kind: "points", Points: 300, Status: billing.OrderPaid}
	s.orders[order.ID] = order
	s.accounts[order.UserID] = &billing.Account{UserID: order.UserID, Balance: 100}
	if _, err := s.RefundOrder(identity.Actor{AdminID: "finance-test"}, order.ID, RefundOrderInput{Reason: "测试退款"}); err == nil {
		t.Fatal("余额不足却退款成功")
	}
	if order.Status != billing.OrderPaid || len(s.ledger) != 0 {
		t.Fatal("失败部分更新了订单")
	}
	s.accounts[order.UserID].Balance = 300
	if _, err := s.RefundOrder(identity.Actor{AdminID: "finance-test"}, order.ID, RefundOrderInput{Reason: "测试退款"}); err != nil {
		t.Fatal(err)
	}
	if s.ledger[0].Amount != -300 || s.ledger[0].BalanceAfter != 0 {
		t.Fatal("直接退款未使用统一账本")
	}
}

func TestPaymentTransactionCannotSettleTwoOrders(t *testing.T) {
	s := billingServiceFixture()
	first, _ := s.CreateOrder("owner-test", CreateOrderInput{Kind: "points", ProductID: "points_300"})
	second, _ := s.CreateOrder("owner-test", CreateOrderInput{Kind: "points", ProductID: "points_300"})
	if _, err := s.HandlePaymentWebhook(PaymentWebhookInput{EventID: "event-first", OrderID: first.ID, ChannelTradeNo: "transaction-test", AmountCents: first.AmountCents, Status: "paid"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.HandlePaymentWebhook(PaymentWebhookInput{EventID: "event-second", OrderID: second.ID, ChannelTradeNo: "transaction-test", AmountCents: second.AmountCents, Status: "paid"}); err == nil {
		t.Fatal("相同交易号结算了两个订单")
	}
	if s.orders[second.ID].Status != billing.OrderPending || s.accounts["owner-test"].Balance != 300 || len(s.ledger) != 1 {
		t.Fatal("被拒绝的交易仍发放权益")
	}
}

func TestAdminReconcileClosedOrderStillWorks(t *testing.T) {
	s := billingServiceFixture()
	order := &billing.Order{ID: "order-test", UserID: "owner-test", Kind: "points", Points: 300, Status: billing.OrderClosed}
	s.orders[order.ID] = order
	_, err := s.AdminReconcileOrder(identity.Actor{AdminID: "finance-test"}, order.ID, AdminReconcileOrderInput{Reason: "已核对测试交易", ChannelTradeNo: "test-transaction"})
	if err != nil || order.Status != billing.OrderPaid || s.accounts[order.UserID].Balance != 300 {
		t.Fatalf("已关闭订单补单被破坏：%v", err)
	}
}

func TestInvoiceValidationAndConcurrentDuplicate(t *testing.T) {
	s := billingServiceFixture()
	s.orders["order-test"] = &billing.Order{ID: "order-test", UserID: "owner-test", Status: billing.OrderPaid, AmountCents: 1900, CreatedAt: time.Now()}
	input := CreateInvoiceInput{OrderID: "order-test", Title: "测试抬头", TaxNumber: "TEST-NUMBER", Email: "invalid"}
	if _, err := s.CreateInvoice("owner-test", input); err == nil || len(s.invoices) != 0 {
		t.Fatal("无效邮箱创建了发票")
	}
	input.Email = "invoice@example.invalid"
	var group sync.WaitGroup
	for i := 0; i < 4; i++ {
		group.Add(1)
		go func() { defer group.Done(); _, _ = s.CreateInvoice("owner-test", input) }()
	}
	group.Wait()
	if len(s.invoices) != 1 {
		t.Fatal("并发申请生成重复发票")
	}
}
