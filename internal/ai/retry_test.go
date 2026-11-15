package ai

import (
	"errors"
	"testing"
)

func TestRetryInputRetainsPricingAndToolContext(t *testing.T) {
	job := Job{WorkID: "test-work", Status: JobFailed, Capability: CapImageEdit, Provider: "test-provider", Model: "test-model", Input: map[string]any{
		"prompt": "编辑测试画面", "parameters": map[string]any{"tool": "outpaint", "resolution": "2k", "nested": map[string]any{"source": "asset-test"}},
	}}
	input, err := RetryInput(job)
	if err != nil {
		t.Fatal(err)
	}
	if input.Tool != "outpaint" || input.Provider != job.Provider || input.Model != job.Model || input.WorkID != job.WorkID || input.Prompt != "编辑测试画面" || input.Parameters["resolution"] != "2k" {
		t.Fatal("重试丢失计价或作品上下文")
	}
	input.Parameters["nested"].(map[string]any)["source"] = "other"
	if job.Input["parameters"].(map[string]any)["nested"].(map[string]any)["source"] != "asset-test" {
		t.Fatal("重试修改了原任务输入")
	}
}

func TestRetryInputAllowedStates(t *testing.T) {
	for _, item := range []struct {
		status, capability string
		allowed            bool
	}{
		{JobQueued, CapStory, false}, {JobRunning, CapImage, false}, {JobSucceeded, CapImage, false},
		{JobFailed, CapImage, true}, {JobCanceled, CapStory, true}, {JobSucceeded, CapExport, true},
	} {
		_, err := RetryInput(Job{Status: item.status, Capability: item.capability})
		if item.allowed && err != nil {
			t.Fatal(err)
		}
		if !item.allowed && !errors.Is(err, ErrJobNotRetryable) {
			t.Fatalf("错误允许重试 %s/%s", item.status, item.capability)
		}
	}
}
