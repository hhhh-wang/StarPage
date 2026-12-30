package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/config"
	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type SMSVerifier struct {
	secret   []byte
	debug    bool
	endpoint string
	token    string
	client   *http.Client
}

func NewSMSVerifier(cfg config.Config) *SMSVerifier {
	local := cfg.Environment == "development" || cfg.Environment == "test"
	v := &SMSVerifier{
		secret: []byte(cfg.SessionSecret),
		debug:  local && cfg.SMSProviderURL == "" && cfg.SMSProviderToken == "",
	}
	if len(v.secret) == 0 && local && cfg.DatabaseURL == "" {
		v.secret = []byte(rand.Text())
	}
	if cfg.ValidateSMSProvider() == nil && cfg.SMSProviderURL != "" && strings.TrimSpace(cfg.SMSProviderToken) != "" {
		v.endpoint = cfg.SMSProviderURL
		v.token = strings.TrimSpace(cfg.SMSProviderToken)
		v.client = upstream.NewClient(cfg.NotificationPrivateHosts, 5*time.Second)
		v.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return v
}

func (v *SMSVerifier) Available() bool {
	return v != nil && len(v.secret) != 0 && (v.debug || v.client != nil)
}

func (v *SMSVerifier) Close() {
	if v != nil && v.client != nil {
		v.client.CloseIdleConnections()
	}
}

type smsMessage struct {
	Phone          string `json:"phone"`
	Purpose        string `json:"purpose"`
	Code           string `json:"code"`
	ExpiresIn      int    `json:"expiresIn"`
	RequestID      string `json:"requestId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// 只接受网关明确确认。供应商正文和传输错误可能含手机号、验证码或鉴权信息。
func (v *SMSVerifier) deliver(ctx context.Context, message smsMessage) bool {
	if v.debug {
		return ctx.Err() == nil
	}
	body, err := json.Marshal(message)
	if err != nil {
		return false
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, bytes.NewReader(body))
	if err != nil {
		return false
	}
	request.GetBody = nil
	request.Header.Set("Authorization", "Bearer "+v.token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Request-ID", message.RequestID)
	request.Header.Set("Idempotency-Key", message.IdempotencyKey)
	response, err := v.client.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return false
	}
	const maxReply = 8 << 10
	reply, err := io.ReadAll(io.LimitReader(response.Body, maxReply+1))
	if err != nil || len(reply) > maxReply {
		return false
	}
	// 允许省略追踪 ID。若显式返回，空值、错配和重复字段都不能作为送达确认。
	ack := struct {
		Accepted  bool   `json:"accepted"`
		RequestID string `json:"requestId"`
	}{RequestID: message.RequestID}
	return json.Unmarshal(reply, &ack) == nil && ack.Accepted && ack.RequestID == message.RequestID
}
