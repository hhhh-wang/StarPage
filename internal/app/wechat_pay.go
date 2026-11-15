package app

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/wechatpay"
)

type WeChatPaymentIntent struct {
	OrderID   string    `json:"orderId"`
	CodeURL   string    `json:"codeUrl"`
	QRDataURL string    `json:"qrDataUrl"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Service) WeChatPayAvailable() bool {
	return s.wechatPay != nil
}

func (s *Service) CreateWeChatNativePayment(userID, orderID string) (*WeChatPaymentIntent, error) {
	if s.wechatPay == nil {
		return nil, apperr.BadRequest("微信支付尚未配置")
	}
	s.mu.RLock()
	order := s.orders[orderID]
	if order == nil || order.UserID != userID {
		s.mu.RUnlock()
		return nil, apperr.NotFound("订单不存在")
	}
	if order.Status == billing.OrderPaid {
		s.mu.RUnlock()
		return nil, apperr.Conflict("订单已支付")
	}
	if order.Status != billing.OrderPending {
		s.mu.RUnlock()
		return nil, apperr.Conflict("订单状态不允许发起支付")
	}
	if order.PaymentMethod != "wechat" {
		s.mu.RUnlock()
		return nil, apperr.BadRequest("该订单未选择微信支付")
	}
	if order.AmountCents <= 0 {
		s.mu.RUnlock()
		return nil, apperr.BadRequest("订单无需支付")
	}
	snapshot := copyValue(*order)
	s.mu.RUnlock()
	codeURL, expiresAt, err := s.wechatPay.CreateNative(context.Background(), wechatpay.NativeInput{
		OutTradeNo: snapshot.ID, Description: snapshot.ProductName,
		AmountCents: snapshot.AmountCents, Attach: "starpage:" + snapshot.Kind,
	})
	if err != nil {
		return nil, apperr.Internal("微信支付下单失败：" + err.Error())
	}
	qrPNG, err := qrcode.Encode(codeURL, qrcode.Medium, 320)
	if err != nil {
		return nil, apperr.Internal("生成支付二维码失败")
	}
	return &WeChatPaymentIntent{
		OrderID: snapshot.ID, CodeURL: codeURL,
		QRDataURL: "data:image/png;base64," + base64.StdEncoding.EncodeToString(qrPNG),
		ExpiresAt: expiresAt,
	}, nil
}

func (s *Service) HandleWeChatPayNotification(headers http.Header, body []byte) (*PaymentWebhookResult, error) {
	if s.wechatPay == nil {
		return nil, apperr.NotFound("微信支付尚未配置")
	}
	notification, err := s.wechatPay.VerifyAndDecryptNotification(headers, body)
	if err != nil {
		return nil, apperr.Unauthorized(err.Error())
	}
	if notification.TradeState != "SUCCESS" {
		return nil, apperr.BadRequest("微信支付交易尚未成功")
	}
	if notification.Currency != "CNY" {
		return nil, apperr.BadRequest("微信支付币种不受支持")
	}
	if strings.TrimSpace(notification.OrderID) == "" {
		return nil, apperr.BadRequest("微信支付回调缺少订单标识")
	}
	paidAt := notification.SuccessAt
	if paidAt.IsZero() {
		paidAt = time.Now().UTC()
	}
	switch notification.EventType {
	case "TRANSACTION.SUCCESS":
		if strings.TrimSpace(notification.TransactionID) == "" {
			return nil, apperr.BadRequest("微信支付回调缺少交易号")
		}
		return s.HandlePaymentWebhook(PaymentWebhookInput{
			EventID: "wechat:" + notification.TransactionID, OrderID: notification.OrderID,
			ChannelTradeNo: notification.TransactionID, AmountCents: notification.AmountCents,
			Status: "paid", PaidAt: paidAt,
		})
	case "REFUND.SUCCESS":
		if strings.TrimSpace(notification.RefundID) == "" {
			return nil, apperr.BadRequest("微信退款回调缺少退款单号")
		}
		return s.HandlePaymentWebhook(PaymentWebhookInput{
			EventID: "wechat:refund:" + notification.RefundID, OrderID: notification.OrderID,
			ChannelTradeNo: notification.RefundID, AmountCents: notification.AmountCents,
			Status: "refunded", PaidAt: paidAt,
		})
	default:
		return nil, apperr.BadRequest("不支持的微信支付事件")
	}
}
