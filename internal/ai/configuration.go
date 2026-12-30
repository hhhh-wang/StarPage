package ai

import (
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// 合成与声音复刻使用固定服务端客户端，共用该供应商的并发额度。
const SpeechProviderID = "starpage-audio"

type ModelPatch struct {
	Enabled            *bool     `json:"enabled"`
	Weight             *int      `json:"weight"`
	ProviderID         *string   `json:"providerId"`
	Name               *string   `json:"name"`
	Capabilities       *[]string `json:"capabilities"`
	UpstreamCostMicros *int64    `json:"upstreamCostMicros"`
}

func SupportedCapability(value string) bool {
	switch value {
	case CapStory, CapStoryboard, CapImage, CapPageImage, CapCharacter, CapText, CapImageEdit, CapVideo, CapTTS, CapCard, CapExport, CapModeration:
		return true
	}
	return false
}

func PrepareModel(current ModelInfo, patch ModelPatch) (ModelInfo, error) {
	next := current
	next.Capabilities = append([]string(nil), current.Capabilities...)
	if patch.Name != nil {
		next.Name = strings.TrimSpace(*patch.Name)
		if next.Name == "" || utf8.RuneCountInString(next.Name) > 40 {
			return current, errors.New("模型名称需为 1–40 个字符")
		}
	}
	if patch.ProviderID != nil {
		next.ProviderID = strings.TrimSpace(*patch.ProviderID)
	}
	if patch.Weight != nil {
		if *patch.Weight < 0 || *patch.Weight > 1000 {
			return current, errors.New("模型权重需在 0–1000 之间")
		}
		next.Weight = *patch.Weight
	}
	if patch.UpstreamCostMicros != nil {
		if *patch.UpstreamCostMicros < 0 || *patch.UpstreamCostMicros > 100000000 {
			return current, errors.New("单次上游成本需在 0–100 元之间")
		}
		next.UpstreamCostMicros = *patch.UpstreamCostMicros
	}
	if patch.Enabled != nil {
		next.Enabled = *patch.Enabled
	}
	if patch.Capabilities != nil {
		next.Capabilities = []string{}
		seen := map[string]bool{}
		for _, capability := range *patch.Capabilities {
			capability = strings.TrimSpace(capability)
			if !SupportedCapability(capability) {
				return current, errors.New("不支持的模型能力：" + capability)
			}
			if !seen[capability] {
				next.Capabilities = append(next.Capabilities, capability)
				seen[capability] = true
			}
		}
		if len(next.Capabilities) == 0 {
			return current, errors.New("模型至少需要一项能力")
		}
	}
	if next.Enabled && next.ProviderID != SpeechProviderID && slices.Contains(next.Capabilities, CapTTS) {
		return current, errors.New("语音能力只能绑定星页音频网关")
	}
	return next, nil
}
