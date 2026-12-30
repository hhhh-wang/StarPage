package app

import (
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) bindJobToolLocked(input ai.CreateJobInput) (ai.CreateJobInput, error) {
	for key := range input.Parameters {
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "referencebase64", "maskbase64", "audiobase64", "providervoiceid", "provider", "model":
			return ai.CreateJobInput{}, apperr.BadRequest("请使用平台提供的素材、音色与模型选项")
		}
	}
	key := strings.TrimSpace(input.Tool)
	parameterTool := strings.TrimSpace(stringParameter(input.Parameters, "tool", ""))
	if key == "" {
		key = parameterTool
	} else if parameterTool != "" && parameterTool != key {
		return ai.CreateJobInput{}, apperr.BadRequest("工具参数与当前入口不一致，请重新提交")
	}
	input.Capability = strings.TrimSpace(input.Capability)
	if key == "" {
		return input, nil
	}
	tool, ok := s.tools[key]
	if !ok {
		return ai.CreateJobInput{}, apperr.BadRequest(ai.ErrToolUnavailable.Error())
	}
	bound, err := ai.BindToolInput(input, tool)
	if err != nil {
		return ai.CreateJobInput{}, apperr.BadRequest(err.Error())
	}
	return bound, nil
}
