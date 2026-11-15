package print

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestPrintQuoteRejectsOverflowAndPreservesExactCents(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	product := Product{ID: "quote-product", Enabled: true, MinPages: 1, MaxPages: 100, ProductionDays: 5, BasePriceCents: 6800, PerPageCents: 180}
	quote, err := BuildQuote("work", "原作品", 6, product, 3, now)
	if err != nil || quote.UnitPriceCents != 7880 || quote.SubtotalCents != 23640 || quote.ShippingCents != 1200 || quote.TotalCents != 24840 || !quote.EstimatedShipAt.Equal(now.AddDate(0, 0, 7)) {
		t.Fatal("报价不按整数分计算原页数、份数、运费和交付时间", quote, err)
	}
	for _, input := range []Product{
		{Enabled: true, MinPages: 1, MaxPages: 100, ProductionDays: 5, BasePriceCents: math.MaxInt64, PerPageCents: 1},
		{Enabled: true, MinPages: 1, MaxPages: 100, ProductionDays: 5, BasePriceCents: math.MaxInt64 / 2},
		{Enabled: true, MinPages: 1, MaxPages: 100, ProductionDays: 5, BasePriceCents: -1},
		{Enabled: true, MinPages: 1, MaxPages: 100, ProductionDays: math.MaxInt},
	} {
		if _, err := BuildQuote("work", "原作品", 6, input, 3, now); err == nil {
			t.Fatal("无效配置或金额溢出仍可购买", input)
		}
	}
	product.BasePriceCents, product.PerPageCents = math.MaxInt64-800, 0
	if edge, err := BuildQuote("work", "原作品", 1, product, 1, now); err != nil || edge.TotalCents != math.MaxInt64 {
		t.Fatal("可表示的整数边界报价被错误拒绝", err)
	}
}

func TestPrintOriginalRequestCannotChangeTargets(t *testing.T) {
	input := CreateOrderInput{WorkID: " work ", ProductID: " product ", AddressID: " address ", RequestID: "original-trace"}
	normalized, err := NormalizeOrderInput(input)
	if err != nil || normalized.Copies != 1 || normalized.RequestKey == "" || normalized.WorkID != "work" {
		t.Fatal("原请求未规范化并绑定", normalized, err)
	}
	again, err := NormalizeOrderInput(input)
	if err != nil || again.RequestKey != normalized.RequestKey {
		t.Fatal("同一请求追踪创建了新购买标识", err)
	}
	order := Order{WorkID: normalized.WorkID, ProductID: normalized.ProductID, AddressID: normalized.AddressID, Copies: normalized.Copies}
	changed := normalized
	changed.Copies = 2
	if !MatchesOrderInput(order, normalized) || MatchesOrderInput(order, changed) {
		t.Fatal("不同份数被当成同一原订单重放")
	}
	changed = normalized
	changed.RequestKey = "bad key"
	if _, err := NormalizeOrderInput(changed); err == nil {
		t.Fatal("无效实体书请求标识被接受")
	}
	original := Order{ID: "original-order", WorkID: "work", Recipient: "原收货人", AddressText: "原收货地址", AmountCents: 10000, CreatedAt: time.Now().UTC()}
	shipped := original
	shipped.Status, shipped.TrackingCompany, shipped.TrackingNo = "shipped", "隔离物流", "isolated-tracking"
	if !SameOriginalOrder(original, shipped) {
		t.Fatal("生产状态被当成原订单内容")
	}
	shipped.AddressText = "另一个地址"
	if SameOriginalOrder(original, shipped) {
		t.Fatal("历史收货快照允许改写")
	}
}

func TestPrintAddressRejectsOversizeBeforeChangingContent(t *testing.T) {
	input := AddressInput{Recipient: " 原收货人 ", Phone: "1" + strings.Repeat("0", 10), Province: "隔离省", City: "隔离市", District: "隔离区", Detail: "隔离测试地址"}
	address, err := PrepareAddress(input)
	if err != nil || address.Recipient != "原收货人" || input.Recipient != " 原收货人 " {
		t.Fatal("合法地址未规范化或输入被修改", err)
	}
	input.Detail = strings.Repeat("长", 161)
	if _, err := PrepareAddress(input); err == nil || len([]rune(input.Detail)) != 161 {
		t.Fatal("超长地址被静默截断而未拒绝", err)
	}
}
