package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type PaymentWebhookInput struct {
	EventID        string    `json:"eventId"`
	OrderID        string    `json:"orderId"`
	ChannelTradeNo string    `json:"channelTradeNo"`
	AmountCents    int64     `json:"amountCents"`
	Status         string    `json:"status"`
	PaidAt         time.Time `json:"paidAt"`
}

type PaymentWebhookResult struct {
	OrderID   string `json:"orderId"`
	Status    string `json:"status"`
	Duplicate bool   `json:"duplicate"`
}

// PaymentSignature computes the webhook HMAC over eventId, orderId, amount and
// status. The channel trade number is deliberately excluded so retries that
// only change the channel reference still verify.
func PaymentSignature(secret string, input PaymentWebhookInput) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%s|%s|%d|%s", input.EventID, input.OrderID, input.AmountCents, input.Status)))
	return hex.EncodeToString(mac.Sum(nil))
}

func VerifyPaymentSignature(secret, signature string, input PaymentWebhookInput) bool {
	expected := PaymentSignature(secret, input)
	return hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(signature))), []byte(expected))
}

// HandlePaymentWebhook applies a verified channel callback. It is idempotent per
// event ID and rejects amount mismatches, so a replayed or tampered callback
// cannot double-grant entitlements.
func (s *Service) HandlePaymentWebhook(input PaymentWebhookInput) (*PaymentWebhookResult, error) {
	if strings.TrimSpace(input.EventID) == "" {
		return nil, apperr.BadRequest("缺少支付事件 ID")
	}
	status := strings.ToLower(strings.TrimSpace(input.Status))
	if status != "paid" && status != "refunded" {
		return nil, apperr.BadRequest("不支持的支付回调状态")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.paymentEvents[input.EventID] {
		order := s.orders[input.OrderID]
		result := &PaymentWebhookResult{OrderID: input.OrderID, Duplicate: true}
		if order != nil {
			result.Status = order.Status
		}
		return result, nil
	}
	order := s.orders[input.OrderID]
	if order == nil {
		return nil, apperr.NotFound("订单不存在")
	}
	// 金额必须先校验：否则伪造的回调只要落在已支付订单上就会被当作重复事件放过。
	if input.AmountCents != order.AmountCents {
		return nil, apperr.BadRequest("回调金额与订单金额不一致")
	}
	if status == "paid" {
		if order.Status == billing.OrderPaid {
			s.paymentEvents[input.EventID] = true
			return &PaymentWebhookResult{OrderID: order.ID, Status: order.Status, Duplicate: true}, nil
		}
		if order.Status != billing.OrderPending {
			return nil, apperr.Conflict("订单状态不允许支付回调")
		}
		paidAt := input.PaidAt.UTC()
		if paidAt.IsZero() {
			paidAt = time.Now().UTC()
		}
		if err := s.markOrderPaidLocked(order, paidAt, firstNonEmpty(input.ChannelTradeNo, "CHANNEL-"+input.EventID)); err != nil {
			return nil, err
		}
	} else {
		if order.Status != billing.OrderPaid {
			return nil, apperr.Conflict("仅已支付订单可以退款回调")
		}
		if err := s.markOrderRefundedLocked(order, "渠道退款回调"); err != nil {
			return nil, err
		}
	}
	s.paymentEvents[input.EventID] = true
	return &PaymentWebhookResult{OrderID: order.ID, Status: order.Status}, nil
}
