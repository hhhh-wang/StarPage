package httpserver

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func TestHealthRoutes(t *testing.T) {
	cfg := config.Config{
		Environment:    "test",
		AllowedOrigins: []string{"http://localhost:5173"},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(cfg, logger)

	for _, path := range []string{
		"/healthz",
		"/api/v1/healthz",
		"/api/admin/v1/healthz",
		"/api/org/v1/healthz",
	} {
		t.Run(path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d", response.Code)
			}

			var payload serviceInfo
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("invalid response: %v", err)
			}
			if payload.Status != "ok" {
				t.Fatalf("expected ok status, got %q", payload.Status)
			}
		})
	}
}
