package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type GenerateRequest struct {
	JobID      string         `json:"jobId,omitempty"`
	RequestID  string         `json:"requestId,omitempty"`
	Capability string         `json:"capability"`
	Prompt     string         `json:"prompt"`
	Provider   string         `json:"provider"`
	Model      string         `json:"model"`
	WorkID     string         `json:"workId"`
	Parameters map[string]any `json:"parameters"`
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

func (g *Gateway) Generate(ctx context.Context, input GenerateRequest) (json.RawMessage, error) {
	if g == nil || strings.TrimSpace(g.BaseURL) == "" {
		return nil, errors.New("AI gateway is not configured")
	}
	target, err := url.Parse(strings.TrimRight(strings.TrimSpace(g.BaseURL), "/") + "/v1/generate")
	policy := upstream.Policy{PrivateHosts: g.PrivateHosts}
	if err != nil || policy.CheckURL(target) != nil {
		return nil, errors.New("AI gateway address is not allowed")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return nil, errors.New("AI generation request could not be encoded")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("AI generation request could not be created")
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
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("AI gateway request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("AI gateway returned HTTP %d", response.StatusCode)
	}
	const maxResponse = 8 << 20
	result, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil || len(result) > maxResponse || !json.Valid(result) || len(bytes.TrimSpace(result)) == 0 || bytes.TrimSpace(result)[0] != '{' {
		return nil, errors.New("AI gateway returned an invalid generation result")
	}
	return json.RawMessage(result), nil
}
