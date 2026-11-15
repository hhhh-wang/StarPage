package ai

import (
	"errors"
	"strings"
)

var ErrToolUnavailable = errors.New("AI 工具不存在或已停用")
var ErrToolCapabilityMismatch = errors.New("任务能力与所选工具不一致")

// BindToolInput 约束工具对应的能力，避免重试或直接调用绕过工具停用与能力边界。
func BindToolInput(input CreateJobInput, tool ToolDefinition) (CreateJobInput, error) {
	if !tool.Enabled || tool.Key == "" {
		return CreateJobInput{}, ErrToolUnavailable
	}
	if capability := strings.TrimSpace(input.Capability); capability != "" && capability != tool.Capability {
		return CreateJobInput{}, ErrToolCapabilityMismatch
	}
	input.Tool = tool.Key
	input.Capability = tool.Capability
	return input, nil
}
