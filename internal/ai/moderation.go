package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type ModerationRequest struct {
	JobID, RequestID string
	Kind, Text, Name string
	MimeType         string
	Body             []byte
}

type ModerationResult struct {
	Risk   string `json:"risk"`
	Reason string `json:"reason"`
}

type ModerationProvider interface {
	Moderate(context.Context, ModerationRequest) (*ModerationResult, error)
}

type ModerationGateway struct {
	URL          string
	Token        string
	PrivateHosts []string
	Client       HTTPClient
}

func (g *ModerationGateway) Moderate(ctx context.Context, input ModerationRequest) (*ModerationResult, error) {
	if g == nil || strings.TrimSpace(g.URL) == "" {
		return nil, errors.New("content moderation provider is not configured")
	}
	if len(input.Body) > 12<<20 || len(input.Text) > 4<<20 {
		return nil, errors.New("content moderation request exceeds its size limit")
	}
	target, err := url.Parse(strings.TrimSpace(g.URL))
	if err != nil || (upstream.Policy{PrivateHosts: g.PrivateHosts}).CheckURL(target) != nil {
		return nil, errors.New("content moderation provider address is not allowed")
	}
	payload := map[string]any{"kind": input.Kind, "text": input.Text, "name": input.Name, "mimeType": input.MimeType}
	if len(input.Body) > 0 {
		payload["contentBase64"] = base64.StdEncoding.EncodeToString(input.Body)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, errors.New("content moderation request could not be encoded")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("content moderation request could not be created")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if g.Token != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(g.Token))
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
		created := upstream.NewClient(g.PrivateHosts, 12*time.Second)
		defer created.CloseIdleConnections()
		client = created
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("content moderation request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("content moderation provider returned HTTP %d", response.StatusCode)
	}
	resultBody, err := io.ReadAll(io.LimitReader(response.Body, (64<<10)+1))
	if err != nil || len(resultBody) > 64<<10 {
		return nil, errors.New("content moderation provider returned an invalid result")
	}
	var result ModerationResult
	if json.Unmarshal(resultBody, &result) != nil {
		return nil, errors.New("content moderation provider returned an invalid result")
	}
	result.Risk = NormalizeModerationRisk(result.Risk)
	if result.Risk == "" {
		return nil, errors.New("content moderation provider returned an invalid risk")
	}
	reason := []rune(strings.TrimSpace(result.Reason))
	if len(reason) > 300 {
		reason = reason[:300]
	}
	result.Reason = string(reason)
	return &result, nil
}

func NormalizeModerationRisk(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "low", "safe", "pass":
		return "low"
	case "medium", "review", "warn":
		return "medium"
	case "high", "risky":
		return "high"
	case "blocked", "reject", "violation":
		return "blocked"
	default:
		return ""
	}
}

func ModerationRiskRank(value string) int {
	switch value {
	case "blocked":
		return 3
	case "high":
		return 2
	case "medium":
		return 1
	default:
		return 0
	}
}
