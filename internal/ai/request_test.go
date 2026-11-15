package ai

import (
	"math"
	"testing"
)

func TestRequestTraceCreatesStableTargetKeysWithoutMergingDifferentPages(t *testing.T) {
	input := CreateJobInput{RequestID: "trace-test", WorkID: "work-test", Capability: CapPageImage, Parameters: map[string]any{"pageId": "page-one"}}
	first := RequestKeyFromTrace(input)
	if first == "" || first != RequestKeyFromTrace(input) {
		t.Fatal("the originating request lost its stable target key")
	}
	input.Parameters["pageId"] = "page-two"
	if first == RequestKeyFromTrace(input) {
		t.Fatal("a batch trace merged independent page requests")
	}
}

func TestGenerationRequestKeyBindsExactParameters(t *testing.T) {
	input := CreateJobInput{RequestKey: " original-request ", Prompt: "原提示词", Capability: CapImage, Parameters: map[string]any{"ratio": "4:3"}}
	key, digest, err := GenerationRequest(input)
	if err != nil || key != "original-request" || len(digest) != 64 || input.RequestKey != " original-request " {
		t.Fatal("请求摘要改变了输入或格式错误", err)
	}
	input.Parameters["ratio"] = "1:1"
	_, changed, err := GenerationRequest(input)
	if err != nil || changed == digest {
		t.Fatal("参数变化仍使用相同摘要")
	}
	input.Parameters["invalid"] = math.NaN()
	if _, _, err := GenerationRequest(input); err == nil {
		t.Fatal("不可编码的参数仍进入幂等写入")
	}
}
