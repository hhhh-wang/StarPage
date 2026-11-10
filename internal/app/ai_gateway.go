package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type aiGatewayResponse struct {
	Text       string              `json:"text"`
	Story      string              `json:"story"`
	Synopsis   string              `json:"synopsis"`
	Moral      string              `json:"moral"`
	Characters []content.Character `json:"characters"`
	Shots      []content.Shot      `json:"shots"`
	Images     []string            `json:"images"`
	ImageURL   string              `json:"imageUrl"`
}

func (s *Service) callAIGateway(capability, prompt, provider, model, workID string, parameters map[string]any) (*aiGatewayResponse, error) {
	if strings.TrimSpace(s.cfg.AIGatewayURL) == "" {
		return nil, fmt.Errorf("AI gateway is not configured")
	}
	payload, err := json.Marshal(map[string]any{
		"capability": capability, "prompt": prompt, "provider": provider, "model": model,
		"workId": workID, "parameters": parameters,
	})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.cfg.AIGatewayURL+"/v1/generate", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if token := strings.TrimSpace(s.cfg.AIGatewayToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("AI gateway returned %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	var result aiGatewayResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func normalizeGatewayStory(result *aiGatewayResponse, style string) storyResult {
	now := time.Now().UTC()
	characters := result.Characters
	if len(characters) == 0 {
		characters = nil
	}
	for index := range characters {
		if characters[index].ID == "" {
			characters[index].ID = idgen.New("chr")
		}
		if characters[index].Style == "" {
			characters[index].Style = style
		}
		if characters[index].CreatedAt.IsZero() {
			characters[index].CreatedAt = now
		}
		if characters[index].Status == "" {
			characters[index].Status = "ready"
		}
	}
	shots := result.Shots
	for index := range shots {
		if shots[index].ID == "" {
			shots[index].ID = idgen.New("sht")
		}
		if shots[index].Index == 0 {
			shots[index].Index = index + 1
		}
		if shots[index].Status == "" {
			shots[index].Status = "ready"
		}
	}
	return storyResult{
		Story: result.Story, Synopsis: result.Synopsis, Moral: result.Moral,
		Characters: characters, Shots: shots,
	}
}

func gatewayImageURLs(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://") {
			result = append(result, value)
		}
	}
	return result
}
