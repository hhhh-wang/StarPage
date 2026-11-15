package app

import (
	"strings"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *Service) bindJobToolLocked(input ai.CreateJobInput) (ai.CreateJobInput, error) {
	key := strings.TrimSpace(input.Tool)
	if key == "" {
		key = strings.TrimSpace(stringParameter(input.Parameters, "tool", ""))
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
