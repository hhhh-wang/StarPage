package app

import (
	"context"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/ai"
)

func (s *Service) moderateExternal(kind, text, name, mimeType string, data []byte) (string, string, error) {
	if strings.TrimSpace(s.cfg.ModerationProviderURL) == "" && s.moderationProvider == nil {
		return "", "", nil
	}
	parent := s.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	result, err := s.contentModerationProvider().Moderate(ctx, ai.ModerationRequest{Kind: kind, Text: text, Name: name, MimeType: mimeType, Body: data})
	if err != nil {
		return "", "", err
	}
	return result.Risk, result.Reason, nil
}

func normalizeModerationRisk(value string) string {
	return ai.NormalizeModerationRisk(value)
}

func moderationRiskRank(risk string) int {
	return ai.ModerationRiskRank(risk)
}

func (s *Service) contentModerationProvider() ai.ModerationProvider {
	if s.moderationProvider != nil {
		return s.moderationProvider
	}
	return &ai.ModerationGateway{URL: s.cfg.ModerationProviderURL, Token: s.cfg.ModerationProviderToken, PrivateHosts: s.cfg.AIUpstreamPrivateHosts}
}
