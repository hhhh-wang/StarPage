package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestGatewayPreservesRequestAndUpstreamReplayKey(t *testing.T) {
	var keys []string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var input GenerateRequest
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil || input.Capability != CapText || input.JobID != "job-test" || input.RequestID != "request-test" {
			t.Error("the generation port lost request context", input, err)
		}
		if request.Header.Get("Authorization") != "Bearer isolated-test-placeholder" || request.Header.Get("X-Request-ID") != input.RequestID {
			t.Error("provider authentication or tracing headers were missing")
		}
		mu.Lock()
		keys = append(keys, request.Header.Get("Idempotency-Key"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"text":"测试生成结果"}`)
	}))
	defer server.Close()
	gateway := &Gateway{BaseURL: server.URL, Token: "isolated-test-placeholder", PrivateHosts: []string{"127.0.0.1"}}
	input := GenerateRequest{JobID: "job-test", RequestID: "request-test", Capability: CapText, Prompt: "测试生成", Parameters: map[string]any{"count": 1}}
	for range 2 {
		body, err := gateway.Generate(context.Background(), input)
		if err != nil || !strings.Contains(string(body), "测试生成结果") {
			t.Fatal(string(body), err)
		}
	}
	input.Prompt = "另一个分镜的生成"
	if _, err := gateway.Generate(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if keys[0] == "" || keys[0] != keys[1] || keys[0] == keys[2] {
		t.Fatal("upstream idempotency keys changed for replay or collided across generation inputs", keys)
	}
}

func TestGatewayFailureDoesNotExposeProviderBodyAndHonorsCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(502)
		io.WriteString(w, "private-provider-response-placeholder")
	}))
	defer server.Close()
	gateway := &Gateway{BaseURL: server.URL, PrivateHosts: []string{"127.0.0.1"}}
	if _, err := gateway.Generate(context.Background(), GenerateRequest{}); err == nil || strings.Contains(err.Error(), "private-provider-response-placeholder") {
		t.Fatal("a provider failure exposed its response body", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := gateway.Generate(ctx, GenerateRequest{}); err != context.Canceled {
		t.Fatal("a canceled generation still contacted its provider", err)
	}
	gateway.PrivateHosts = nil
	if _, err := gateway.Generate(context.Background(), GenerateRequest{}); err == nil {
		t.Fatal("the provider port allowed an unlisted private endpoint")
	}
}
