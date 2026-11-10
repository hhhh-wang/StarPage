package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type moderationProviderResponse struct {
	Risk   string `json:"risk"`
	Reason string `json:"reason"`
}

var moderationHTTPClient = &http.Client{Timeout: 12 * time.Second}

func (s *Service) moderateExternal(kind, text, name, mimeType string, data []byte) (string, string, error) {
	if strings.TrimSpace(s.cfg.ModerationProviderURL) == "" {
		return "", "", nil
	}
	payload := map[string]any{"kind": kind, "text": text, "name": name, "mimeType": mimeType}
	if len(data) > 0 {
		if len(data) > 12<<20 {
			return "", "", fmt.Errorf("moderation payload exceeds 12MB")
		}
		payload["contentBase64"] = base64.StdEncoding.EncodeToString(data)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", "", err
	}
	request, err := http.NewRequest(http.MethodPost, s.cfg.ModerationProviderURL, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	request.Header.Set("Content-Type", "application/json")
	if token := strings.TrimSpace(s.cfg.ModerationProviderToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := moderationHTTPClient.Do(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", "", fmt.Errorf("moderation provider returned %d", response.StatusCode)
	}
	var result moderationProviderResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return "", "", err
	}
	risk := normalizeModerationRisk(result.Risk)
	if risk == "" {
		return "", "", fmt.Errorf("moderation provider returned an invalid risk")
	}
	return risk, truncateRunes(strings.TrimSpace(result.Reason), 300), nil
}

func normalizeModerationRisk(value string) string {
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

func moderationRiskRank(risk string) int {
	switch risk {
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
