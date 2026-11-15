package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresCommerceOrderReplayPaymentRollbackAndRefundLedger(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	session, _ := identityRepositoryTestUser(t, s)
	actor := identityRepositorySuperActor(t, s)
	var channel *billing.Channel
	var coupon *billing.Coupon
	if err := s.runStateStep(ctx, func() error {
		var err error
		channel, err = s.UpsertChannel(actor, "", ChannelInput{Code: "COMMERCE", Name: "隔离渠道", CommissionPercent: 10, Enabled: true})
		if err != nil {
			return err
		}
		coupon, err = s.UpsertCoupon(actor, "", CouponInput{Code: "COMMERCE", Name: "隔离优惠", Kind: billing.CouponFixed, Value: 100, TotalQuota: 1, PerUserLimit: 1, Enabled: true})
		if err != nil {
			return err
		}
		s.mu.Lock()
		s.users[session.User.ID].ChannelID = channel.ID
		s.markDirtyLocked()
		s.mu.Unlock()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	initial, err := s.BillingOverviewContext(ctx, session.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	var original *billing.Order
	input := CreateOrderInput{Kind: "points", ProductID: "points_300", CouponCode: coupon.Code, IdempotencyKey: "commerce-original-request"}
	if err := s.runStateStep(ctx, func() error { var err error; original, err = s.CreateOrder(session.User.ID, input); return err }); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	if order, err := replica.BillingOrderContext(ctx, session.User.ID, original.ID); err != nil || order.Status != billing.OrderPending || order.IdempotencyKey != input.IdempotencyKey {
		t.Fatal("订单未从另一实例的关系仓储完整读取", err)
	}
	if err := replica.runStateStep(ctx, func() error {
		order, err := replica.CreateOrder(session.User.ID, input)
		if err == nil && order.ID != original.ID {
			t.Fatal("跨实例重放创建了第二个订单")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_paid_order() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated payment commit failure'; END $$;
		CREATE TRIGGER fail_paid_order BEFORE UPDATE ON orders FOR EACH ROW WHEN (NEW.status='paid') EXECUTE FUNCTION fail_paid_order()`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.PayOrder(session.User.ID, original.ID); return err }); err == nil {
		t.Fatal("支付状态提交故障未向上传播")
	}
	current, err := replica.BillingOverviewContext(ctx, session.User.ID)
	if err != nil || current.Account.Balance != initial.Account.Balance {
		t.Fatal("支付回滚仍发放积分", err)
	}
	if order, err := replica.BillingOrderContext(ctx, session.User.ID, original.ID); err != nil || order.Status != billing.OrderPending {
		t.Fatal("支付回滚仍确认订单", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_paid_order ON orders`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.PayOrder(session.User.ID, original.ID); return err }); err != nil {
		t.Fatal(err)
	}
	if err := replica.runStateStep(ctx, func() error { _, err := replica.PayOrder(session.User.ID, original.ID); return err }); err != nil {
		t.Fatal(err)
	}
	current, err = replica.BillingOverviewContext(ctx, session.User.ID)
	if err != nil || current.Account.Balance != initial.Account.Balance+original.Points {
		t.Fatal("模拟支付未一次性发放原订单权益", err)
	}
	paid, err := replica.BillingOrderContext(ctx, session.User.ID, original.ID)
	if err != nil || paid.ChannelID != channel.ID || paid.ChannelCommissionCents != paid.AmountCents/10 {
		t.Fatal("支付时的渠道结算输出没有一起提交", err)
	}
	var applied int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM coupon_redemptions WHERE order_id=$1 AND status='applied'`, original.ID).Scan(&applied); err != nil || applied != 1 {
		t.Fatal("优惠预留没有单次转为已使用", err)
	}
	if _, err := connection.Exec(ctx, `UPDATE orders SET channel_commission_cents=0 WHERE id=$1`, original.ID); err == nil {
		t.Fatal("已结算订单的渠道归属可改写")
	}
	if err := s.runStateStep(ctx, func() error {
		_, err := s.RefundOrder(actor, original.ID, RefundOrderInput{Reason: "隔离内部退款验证"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	current, err = replica.BillingOverviewContext(ctx, session.User.ID)
	if err != nil || current.Account.Balance != initial.Account.Balance {
		t.Fatal("退款账本与账户没有一起提交", err)
	}
	order, err := replica.BillingOrderContext(ctx, session.User.ID, original.ID)
	if err != nil || order.Status != billing.OrderRefunded {
		t.Fatal("退款状态没有跨实例读取", err)
	}
	var refunds int
	if err := connection.QueryRow(ctx, `SELECT count(*) FROM point_ledger WHERE user_id=$1 AND type='refund' AND amount<0`, session.User.ID).Scan(&refunds); err != nil || refunds != 1 {
		t.Fatal("退款没有单次追加负数账本", err)
	}
	if _, err := replica.BillingOrderContext(ctx, "missing-owner", original.ID); err == nil {
		t.Fatal("其他用户读取了原订单")
	} else {
		adminStatus(t, err, http.StatusNotFound)
	}
	if _, err := replica.AdminOrdersContext(ctx, identity.Actor{UserID: session.User.ID, Role: "super_admin"}, ""); err == nil {
		t.Fatal("普通用户通过伪造角色进入财务仓储")
	}
}
