package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type SpeechRequest struct {
	JobID     string  `json:"jobId,omitempty"`
	RequestID string  `json:"requestId,omitempty"`
	Text      string  `json:"text"`
	Voice     string  `json:"voice"`
	Speed     float64 `json:"speed"`
	Format    string  `json:"format"`
}

type SpeechResult struct {
	Body       []byte
	MimeType   string
	CostMicros *int64
}

type SpeechProvider interface {
	Synthesize(context.Context, SpeechRequest) (SpeechResult, error)
}

type SpeechGateway struct {
	URL          string
	Token        string
	PrivateHosts []string
	Client       HTTPClient
}

const speechTimeout = 15 * time.Second

// SpeechRequestError 表示请求在本地被拒绝，不能计入供应商熔断。
type SpeechRequestError string

func (e SpeechRequestError) Error() string { return string(e) }

// 客户端可能早于任务上下文超时。只传递原因类别，避免返回含地址的底层错误。
func speechTransportError(ctx context.Context, err error, message string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, upstream.ErrAddressDenied) {
		return SpeechRequestError(message)
	}
	var timeout interface{ Timeout() bool }
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout() {
		return context.DeadlineExceeded
	}
	return errors.New(message)
}

func speechHeaderCost(header http.Header) *int64 {
	values := header.Values("X-Cost-Micros")
	if len(values) != 1 {
		return nil
	}
	value, err := strconv.ParseInt(strings.TrimSpace(values[0]), 10, 64)
	if err != nil || value < 0 {
		return nil
	}
	return &value
}

// 失败响应也可能已经收费。只读取有限的费用信息，不把响应正文拼进错误。
func speechHTTPFailure(ctx context.Context, response *http.Response, message string) (*int64, error) {
	const maxErrorBody = 8 << 10
	reported := speechHeaderCost(response.Header)
	if err := ctx.Err(); err != nil {
		return reported, err
	}
	// 未知长度的错误页只读取声明为 JSON 的响应。
	knownLength := response.ContentLength >= 0
	isJSON := strings.Contains(strings.ToLower(response.Header.Get("Content-Type")), "json")
	if reported == nil && response.Body != nil && response.ContentLength <= maxErrorBody && (knownLength || isJSON) {
		data, err := io.ReadAll(io.LimitReader(response.Body, maxErrorBody+1))
		if err != nil || ctx.Err() != nil {
			return nil, speechTransportError(ctx, err, message)
		}
		if len(data) <= maxErrorBody && jsontext.Value(data).IsValid() {
			reported = ReportedCost(data)
		}
	}
	return reported, fmt.Errorf("%s HTTP %d", message, response.StatusCode)
}

func (g *SpeechGateway) Close() {
	if closer, ok := g.Client.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func (g *SpeechGateway) Synthesize(ctx context.Context, input SpeechRequest) (SpeechResult, error) {
	if err := ctx.Err(); err != nil {
		return SpeechResult{}, err
	}
	if g == nil || strings.TrimSpace(g.URL) == "" {
		return SpeechResult{}, SpeechRequestError("speech provider is not configured")
	}
	target, err := url.Parse(g.URL)
	if err != nil || (upstream.Policy{PrivateHosts: g.PrivateHosts}).CheckURL(target) != nil {
		return SpeechResult{}, SpeechRequestError("speech provider address is not allowed")
	}
	if input.Format == "" {
		input.Format = "wav"
	}
	body, err := json.Marshal(input)
	if err != nil {
		return SpeechResult{}, SpeechRequestError("speech request could not be encoded")
	}
	ctx, cancel := context.WithTimeout(ctx, speechTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return SpeechResult{}, SpeechRequestError("speech request could not be created")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "audio/*, application/json")
	if token := strings.TrimSpace(g.Token); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if input.JobID != "" {
		digest := sha256.Sum256(body)
		request.Header.Set("Idempotency-Key", input.JobID+":"+hex.EncodeToString(digest[:]))
	}
	if input.RequestID != "" {
		request.Header.Set("X-Request-ID", input.RequestID)
	}
	client := g.Client
	if client == nil {
		created := upstream.NewClient(g.PrivateHosts, speechTimeout)
		defer created.CloseIdleConnections()
		client = created
	}
	response, err := client.Do(request)
	if response != nil && response.Body != nil {
		defer response.Body.Close()
	}
	if err != nil || response == nil {
		return SpeechResult{}, speechTransportError(ctx, err, "speech provider request failed")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		cost, failure := speechHTTPFailure(ctx, response, "speech provider returned")
		return SpeechResult{CostMicros: cost}, failure
	}
	result := SpeechResult{CostMicros: speechHeaderCost(response.Header)}
	const maxAudio = 16 << 20
	if response.Body == nil || response.ContentLength > maxAudio || ctx.Err() != nil {
		return result, speechTransportError(ctx, nil, "speech provider returned an invalid audio length")
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAudio+1))
	if err != nil || ctx.Err() != nil || len(data) == 0 || len(data) > maxAudio {
		return result, speechTransportError(ctx, err, "speech provider returned an invalid audio length")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if !strings.HasPrefix(contentType, "audio/") {
		if reported := ReportedCost(data); reported != nil {
			result.CostMicros = reported
		}
		var decoded struct {
			AudioBase64 string `json:"audioBase64"`
			MimeType    string `json:"mimeType"`
		}
		if err := json.Unmarshal(data, &decoded); err != nil || strings.TrimSpace(decoded.AudioBase64) == "" {
			return result, errors.New("speech provider response is not audio")
		}
		data, err = base64.StdEncoding.DecodeString(strings.TrimSpace(decoded.AudioBase64))
		if err != nil || len(data) == 0 || len(data) > maxAudio {
			return result, errors.New("speech provider audio payload is invalid")
		}
		contentType = strings.TrimSpace(decoded.MimeType)
		if contentType == "" {
			contentType = "audio/wav"
		}
	}
	mimeType := NormalizeSpeechMimeType(contentType)
	if mimeType == "" {
		return result, errors.New("speech provider returned an unsupported audio type")
	}
	if mimeType == "audio/wav" {
		if _, err := media.WAVDuration(data); err != nil {
			return result, speechTransportError(ctx, err, "speech provider returned invalid WAV audio")
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	result.Body, result.MimeType = data, mimeType
	return result, nil
}

func NormalizeSpeechMimeType(value string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0])) {
	case "audio/wav", "audio/x-wav", "audio/wave":
		return "audio/wav"
	case "audio/mpeg", "audio/mp3":
		return "audio/mpeg"
	case "audio/mp4", "audio/m4a":
		return "audio/mp4"
	default:
		return ""
	}
}
