package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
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

func gatewayRequest(capability, prompt, provider, model, workID string, parameters map[string]any) ai.GenerateRequest {
	requestParameters := copyMap(parameters)
	jobID, _ := requestParameters["__jobId"].(string)
	requestID, _ := requestParameters["__requestId"].(string)
	delete(requestParameters, "__jobId")
	delete(requestParameters, "__requestId")
	return ai.GenerateRequest{JobID: jobID, RequestID: requestID, Capability: capability, Prompt: prompt, Provider: provider, Model: model, WorkID: workID, Parameters: requestParameters}
}

func decodeGatewayResult(prepared *gatewayResult) (*aiGatewayResponse, error) {
	if prepared == nil {
		return nil, errors.New("AI generation result has not been prepared")
	}
	if prepared.Err != nil {
		return nil, prepared.Err
	}
	var result aiGatewayResponse
	if err := json.Unmarshal(prepared.Body, &result); err != nil {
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
