package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSpeechGatewayPreservesAudioAndRejectsUnsupportedProviderResults(t *testing.T) {
	for _, jsonMode := range []bool{false, true} {
		t.Run(map[bool]string{false: "audio-response", true: "json-response"}[jsonMode], func(t *testing.T) {
			data := []byte("isolated-audio-bytes")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Header.Get("X-Request-ID") != "speech-trace" || !strings.HasPrefix(request.Header.Get("Idempotency-Key"), "speech-job:") {
					t.Error("speech request lost tracing or replay context")
				}
				if jsonMode {
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(map[string]string{"audioBase64": base64.StdEncoding.EncodeToString(data), "mimeType": "audio/wav"})
				} else {
					w.Header().Set("Content-Type", "audio/x-wav")
					w.Write(data)
				}
			}))
			defer server.Close()
			provider := &SpeechGateway{URL: server.URL, PrivateHosts: []string{"127.0.0.1"}}
			result, err := provider.Synthesize(context.Background(), SpeechRequest{JobID: "speech-job", RequestID: "speech-trace", Text: "测试朗读", Voice: "test-voice", Speed: 1})
			if err != nil || result.MimeType != "audio/wav" || string(result.Body) != string(data) {
				t.Fatal("speech adapter changed provider audio", err)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"audioBase64":"invalid-base64-placeholder","mimeType":"audio/wav"}`)
	}))
	defer server.Close()
	provider := &SpeechGateway{URL: server.URL, PrivateHosts: []string{"127.0.0.1"}}
	if _, err := provider.Synthesize(context.Background(), SpeechRequest{}); err == nil {
		t.Fatal("invalid encoded audio was accepted")
	}
}
