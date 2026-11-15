package ai

import (
	"errors"
	"testing"
)

func TestBindToolInputUsesConfiguredCapability(t *testing.T) {
	tool := ToolDefinition{Key: "text-to-image", Capability: CapImage, Enabled: true}
	input := CreateJobInput{Prompt: "测试提示词", Parameters: map[string]any{"count": 2}}
	got, err := BindToolInput(input, tool)
	if err != nil {
		t.Fatal(err)
	}
	if got.Capability != CapImage || got.Tool != tool.Key || got.Parameters["count"] != 2 || input.Capability != "" {
		t.Fatal("工具绑定错误或修改了输入")
	}
	input.Capability = CapTTS
	if _, err := BindToolInput(input, tool); !errors.Is(err, ErrToolCapabilityMismatch) {
		t.Fatalf("跨能力提交未拒绝：%v", err)
	}
	tool.Enabled = false
	if _, err := BindToolInput(input, tool); !errors.Is(err, ErrToolUnavailable) {
		t.Fatalf("停用工具未拒绝：%v", err)
	}
}
