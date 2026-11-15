package ai

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type moderationTestClient func(*http.Request) (*http.Response, error)

func (f moderationTestClient) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestModerationGatewayPropagatesOriginalIdentityAndBoundsResponse(t *testing.T) {
	calls := 0
	gateway := &ModerationGateway{URL: "https://moderation.example.invalid/check", Client: moderationTestClient(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("X-Request-ID") != "original-moderation-request" || !strings.HasPrefix(r.Header.Get("Idempotency-Key"), "original-job:") {
			t.Error("未传递原任务/请求标识")
		}
		if r.URL.RawQuery != "" {
			t.Error("请求地址包含凭据或标识")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"risk":"pass","reason":"原审核理由"}`))}, nil
	})}
	result, err := gateway.Moderate(context.Background(), ModerationRequest{JobID: "original-job", RequestID: "original-moderation-request", Kind: "text", Text: "完整原发布正文"})
	if err != nil || result.Risk != "low" || result.Reason != "原审核理由" || calls != 1 {
		t.Fatal("审核网关未返回规范结果", result, err)
	}
	gateway.Client = moderationTestClient(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", (64<<10)+1)))}, nil
	})
	if _, err := gateway.Moderate(context.Background(), ModerationRequest{}); err == nil {
		t.Fatal("超大上游响应未拒绝")
	}
	for _, url := range []string{"http://127.0.0.1/check", "https://user:pass@moderation.example.invalid/check"} {
		gateway.URL = url
		if _, err := gateway.Moderate(context.Background(), ModerationRequest{}); err == nil {
			t.Fatal("未白名单私网或URL凭据未拒绝")
		}
	}
}

func TestModerationSystemTaskCannotBecomeUserRetry(t *testing.T) {
	if _, err := RetryInput(Job{Status: JobFailed, Capability: CapModeration, Input: map[string]any{"systemKind": "publication_moderation"}}); err == nil {
		t.Fatal("内部发布审核被当作普通用户生成重试")
	}
}
