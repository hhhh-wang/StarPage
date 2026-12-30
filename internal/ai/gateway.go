package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type GenerateRequest struct {
	JobID            string         `json:"jobId,omitempty"`
	RequestID        string         `json:"requestId,omitempty"`
	Capability       string         `json:"capability"`
	Prompt           string         `json:"prompt"`
	Provider         string         `json:"provider"`
	Model            string         `json:"model"`
	WorkID           string         `json:"workId"`
	Parameters       map[string]any `json:"parameters"`
	StoryboardLength int            `json:"-"`
}

type GenerationProvider interface {
	Generate(context.Context, GenerateRequest) (json.RawMessage, error)
}

type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

type Gateway struct {
	BaseURL      string
	Token        string
	PrivateHosts []string
	Client       HTTPClient
}

func (g *Gateway) Close() {
	if closer, ok := g.Client.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

// 发出请求前已用尽的时间属于本地等待，保留超时原因但不计入供应商失败。
func gatewayPreflightError(ctx context.Context) error {
	err := ctx.Err()
	if err == context.DeadlineExceeded {
		return fmt.Errorf("%w: %w", SpeechRequestError("AI gateway request was not sent"), err)
	}
	return err
}

func (g *Gateway) Generate(ctx context.Context, input GenerateRequest) (json.RawMessage, error) {
	if err := gatewayPreflightError(ctx); err != nil {
		return nil, err
	}
	if g == nil || strings.TrimSpace(g.BaseURL) == "" {
		return nil, SpeechRequestError("AI gateway is not configured")
	}
	target, err := url.Parse(strings.TrimRight(strings.TrimSpace(g.BaseURL), "/") + "/v1/generate")
	policy := upstream.Policy{PrivateHosts: g.PrivateHosts}
	if err != nil || policy.CheckURL(target) != nil {
		return nil, SpeechRequestError("AI gateway address is not allowed")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, SpeechRequestError("AI generation request could not be encoded")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, SpeechRequestError("AI generation request could not be created")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if token := strings.TrimSpace(g.Token); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if input.RequestID != "" {
		request.Header.Set("X-Request-ID", input.RequestID)
	}
	if input.JobID != "" {
		digest := sha256.Sum256(body)
		request.Header.Set("Idempotency-Key", input.JobID+":"+hex.EncodeToString(digest[:]))
	}
	client := g.Client
	if client == nil {
		created := upstream.NewClient(g.PrivateHosts, 0)
		defer created.CloseIdleConnections()
		client = created
	}
	if err := gatewayPreflightError(ctx); err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if response == nil {
		return nil, speechTransportError(ctx, err, "AI gateway request failed")
	}
	if response.Body != nil {
		defer response.Body.Close()
	}
	if err != nil || ctx.Err() != nil {
		return gatewayFailure(response, nil, speechTransportError(ctx, err, "AI gateway request failed"))
	}

	success := response.StatusCode >= 200 && response.StatusCode < 300
	result, err := readGatewayBody(ctx, response, success)
	if err != nil || ctx.Err() != nil {
		return gatewayFailure(response, result, speechTransportError(ctx, err, "AI gateway response could not be read"))
	}
	if !success {
		return gatewayFailure(response, result, fmt.Errorf("AI gateway returned HTTP %d", response.StatusCode))
	}
	trimmed := bytes.TrimSpace(result)
	if len(trimmed) == 0 || trimmed[0] != '{' || !json.Valid(result) {
		return gatewayFailure(response, nil, errors.New("AI gateway returned an invalid generation result"))
	}
	if err := ctx.Err(); err != nil {
		return gatewayFailure(response, result, err)
	}
	return json.RawMessage(result), nil
}

type gatewayBodyReader struct {
	ctx  context.Context
	body io.Reader
}

func (r gatewayBodyReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.body.Read(p)
}

func readGatewayBody(ctx context.Context, response *http.Response, success bool) ([]byte, error) {
	limit := int64(8 << 20)
	if !success {
		// 未知长度的错误页仅在声明为 JSON 时读取。
		if response.ContentLength < 0 && !strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "json") {
			return nil, nil
		}
		limit = 8 << 10
	}
	if response.Body == nil || response.ContentLength > limit {
		return nil, nil
	}
	reader := gatewayBodyReader{ctx: ctx, body: response.Body}
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if int64(len(data)) > limit {
		return nil, err
	}
	return data, err
}

// 失败或取消时只传递已收到的费用，不能将错误页或迟到的生成内容交给业务层。
func gatewayFailure(response *http.Response, body []byte, err error) (json.RawMessage, error) {
	var cost *int64
	if len(body) > 0 && jsontext.Value(body).IsValid() {
		cost = ReportedCost(body)
	}
	if cost == nil {
		cost = speechHeaderCost(response.Header)
	}
	if cost == nil {
		return nil, err
	}
	return json.RawMessage(fmt.Sprintf(`{"costMicros":%d}`, *cost)), err
}
