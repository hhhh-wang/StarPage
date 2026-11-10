package httpserver

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) wechatPayWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeWeChatAck(w, http.StatusBadRequest, "回调内容读取失败")
		return
	}
	if _, appErr := s.service.HandleWeChatPayNotification(r.Header, body); appErr != nil {
		s.logger.Warn("wechat pay callback rejected", "error", appErr.Error(), "ip", clientIP(r))
		status := http.StatusBadRequest
		if typed, ok := appErr.(*apperr.Error); ok {
			status = typed.Status
		}
		writeWeChatAck(w, status, appErr.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"code":"SUCCESS","message":"成功"}`))
}

func writeWeChatAck(w http.ResponseWriter, status int, message string) {
	payload, _ := json.Marshal(map[string]string{"code": "FAIL", "message": message})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// paymentWebhook verifies the channel signature over the raw body. Reading the
// body once keeps the signed bytes exactly as the provider produced them.
func (s *server) paymentWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, r, apperr.BadRequest("回调内容读取失败"))
		return
	}
	var input app.PaymentWebhookInput
	if err := json.Unmarshal(body, &input); err != nil {
		writeError(w, r, apperr.BadRequest("回调内容格式不正确"))
		return
	}
	signature := firstNonEmptyString(r.Header.Get("X-Payment-Signature"), r.URL.Query().Get("signature"))
	if !app.VerifyPaymentSignature(s.cfg.PaymentWebhookKey, signature, input) {
		s.logger.Warn("payment webhook signature rejected", "event", input.EventID, "ip", clientIP(r))
		writeError(w, r, apperr.Unauthorized("支付回调签名无效"))
		return
	}
	result, appErr := s.service.HandlePaymentWebhook(input)
	if appErr != nil {
		writeError(w, r, appErr)
		return
	}
	writeSuccess(w, r, http.StatusOK, result)
}
