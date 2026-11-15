package billing

import (
	"strings"
	"testing"
)

func TestNormalizeOrderInput(t *testing.T) {
	input, err := NormalizeOrderInput(OrderInput{ProductID: " enjoy ", CouponCode: " save ", IdempotencyKey: " request-test "})
	if err != nil || input.Kind != "plan" || input.PaymentMethod != "wechat" || input.CouponCode != "SAVE" || input.ProductID != "enjoy" {
		t.Fatalf("规范化失败：%v", err)
	}
	for _, invalid := range []OrderInput{{Kind: "other", ProductID: "enjoy"}, {}, {ProductID: "enjoy", IdempotencyKey: "short"}, {ProductID: "enjoy", IdempotencyKey: "invalid/key"}, {ProductID: "enjoy", CouponCode: strings.Repeat("A", 25)}} {
		if _, err := NormalizeOrderInput(invalid); err == nil {
			t.Fatal("非法订单输入未拒绝")
		}
	}
	if !MatchesOrderInput(Order{Kind: input.Kind, ProductID: input.ProductID, PaymentMethod: input.PaymentMethod, CouponCode: "save"}, input) {
		t.Fatal("规范化后的相同购买未匹配")
	}
}

func TestNormalizeInvoiceAndSettlement(t *testing.T) {
	valid := InvoiceInput{OrderID: " order-test ", Title: " 星页测试 ", TaxNumber: " TEST-NUMBER ", Email: " invoice@example.invalid "}
	next, err := NormalizeInvoiceInput(valid)
	if err != nil || next.OrderID != "order-test" || next.Email != "invoice@example.invalid" {
		t.Fatalf("发票规范化失败：%v", err)
	}
	valid.Email = "Name <invoice@example.invalid>"
	if _, err := NormalizeInvoiceInput(valid); err == nil {
		t.Fatal("发票邮箱未校验")
	}
	for _, order := range []Order{{Kind: "plan", Status: OrderPending}, {Kind: "points", Status: OrderPending, Points: -1}, {Kind: "points", Status: OrderPaid, Points: 300}, {Kind: "other", Status: OrderPending}} {
		if ValidateSettlement(order, nil) == nil {
			t.Fatal("无效订单允许结算")
		}
	}
}
