package app

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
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

type gatewayResult struct {
	Data       aiGatewayResponse
	CostMicros *int64
	Err        error
}

// 在应用锁外解析响应。上游即使返回 2xx，也可能只有计费字段或返回了其他能力的数据。
func prepareGatewayResult(request *ai.GenerateRequest, body json.RawMessage, err error) *gatewayResult {
	result := &gatewayResult{Err: err, CostMicros: ai.ReportedCost(body)}
	if err != nil {
		return result
	}
	if err := json.Unmarshal(body, &result.Data); err != nil {
		result.Err = errors.New("生成结果格式无效")
		return result
	}
	if !result.Data.normalizeFor(request) {
		result.Err = errors.New("生成通道未返回可用内容")
	}
	return result
}

func (data *aiGatewayResponse) normalizeFor(request *ai.GenerateRequest) bool {
	switch request.Capability {
	case ai.CapText:
		return strings.TrimSpace(data.Text) != ""
	case ai.CapStory, ai.CapStoryboard:
		data.normalizeBookShots()
		if request.Capability == ai.CapStory {
			return strings.TrimSpace(data.Story) != ""
		}
		return len(data.Shots) > 0
	case ai.CapVideo:
		if request.WorkID != "" {
			switch strings.ToLower(stringParameter(request.Parameters, "stage", "")) {
			case "script":
				return strings.TrimSpace(data.Story) != ""
			case "storyboard":
				return data.normalizeVideoStoryboard(request.StoryboardLength)
			}
		}
	}
	images := data.Images[:0]
	for _, raw := range data.Images {
		if image := gatewayImageURL(raw); image != "" {
			images = append(images, image)
		}
	}
	if len(images) == 0 {
		if image := gatewayImageURL(data.ImageURL); image != "" {
			images = append(images, image)
		}
	}
	data.Images = images
	if request.Capability == ai.CapImageEdit && ai.UsesImageCanvas(stringParameter(request.Parameters, "tool", "")) {
		return len(images) >= intParameter(request.Parameters, "count", 1)
	}
	return len(images) > 0
}

func (data *aiGatewayResponse) normalizeBookShots() {
	shots := data.Shots[:0]
	for _, shot := range data.Shots {
		shot.Title = strings.TrimSpace(shot.Title)
		shot.Description = strings.TrimSpace(shot.Description)
		shot.Narration = strings.TrimSpace(shot.Narration)
		shot.Visual = strings.TrimSpace(shot.Visual)
		if shot.Title == "" && shot.Description == "" && shot.Narration == "" && shot.Visual == "" {
			continue
		}
		if shot.ID == "" {
			shot.ID = idgen.New("sht")
		}
		shot.Index = len(shots) + 1
		if shot.Status == "" {
			shot.Status = "ready"
		}
		shots = append(shots, shot)
	}
	data.Shots = shots
}

// 视频的镜头与剧本段落按位置对应，缺图时留空，避免后续镜头错位。
func (data *aiGatewayResponse) normalizeVideoStoryboard(limit int) bool {
	if limit <= 0 || limit > maxVideoStoryboardShots {
		limit = maxVideoStoryboardShots
	}
	data.Images = data.Images[:min(len(data.Images), limit)]
	data.Shots = data.Shots[:min(len(data.Shots), limit)]
	usable := false
	for index, raw := range data.Images {
		data.Images[index] = gatewayImageURL(raw)
		usable = usable || data.Images[index] != ""
	}
	if !usable {
		if image := gatewayImageURL(data.ImageURL); image != "" {
			data.Images = []string{image}
			usable = true
		}
	}
	for index := range data.Shots {
		shot := &data.Shots[index]
		shot.Title = strings.TrimSpace(shot.Title)
		shot.Narration = strings.TrimSpace(shot.Narration)
		shot.Visual = strings.TrimSpace(shot.Visual)
		usable = usable || shot.Title != "" || shot.Narration != "" || shot.Visual != ""
	}
	return usable
}

func (prepared *gatewayResult) output() (*aiGatewayResponse, error) {
	if prepared == nil {
		return nil, errors.New("当前任务未调用生成通道")
	}
	return &prepared.Data, prepared.Err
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
	return storyResult{
		Story: result.Story, Synopsis: result.Synopsis, Moral: result.Moral,
		Characters: characters, Shots: result.Shots,
	}
}

func gatewayImageURL(value string) string {
	value = strings.TrimSpace(value)
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Hostname() == "" || parsed.User != nil || strings.HasSuffix(parsed.Host, ":") {
		return ""
	}
	if port := parsed.Port(); port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return ""
		}
	}
	return value
}
