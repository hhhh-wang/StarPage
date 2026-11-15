package app

import (
	"errors"
	"net/http"
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func TestUnavailableToolCannotEstimateOrSubmit(t *testing.T) {
	s := &Service{users: map[string]*identity.User{"test-user": {ID: "test-user", Status: identity.StatusActive}}, tools: map[string]ai.ToolDefinition{
		"disabled": {Key: "disabled", Capability: ai.CapImage, Enabled: false},
		"image":    {Key: "image", Capability: ai.CapImage, Enabled: true},
	}}
	for _, input := range []ai.CreateJobInput{
		{Tool: "disabled", Prompt: "测试"},
		{Parameters: map[string]any{"tool": "disabled"}, Prompt: "测试"},
		{Tool: "image", Capability: ai.CapExport, Prompt: "测试"},
	} {
		_, estimateErr := s.EstimateJob("test-user", input)
		_, submitErr := s.CreateJob("test-user", input)
		for _, err := range []error{estimateErr, submitErr} {
			var business *apperr.Error
			if !errors.As(err, &business) || business.Status != http.StatusBadRequest {
				t.Fatalf("应在计价和供应商请求前拒绝：%v", err)
			}
		}
	}
	if len(s.jobsByID) != 0 || len(s.accounts) != 0 {
		t.Fatal("拒绝的输入发生任务或积分写入")
	}
}
