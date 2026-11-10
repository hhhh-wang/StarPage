package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/config"
)

type alertPayload struct {
	Event      string `json:"event"`
	Method     string `json:"method"`
	Path       string `json:"path"`
	Status     int    `json:"status"`
	DurationMs int64  `json:"durationMs"`
	TraceID    string `json:"traceId"`
	IP         string `json:"ip"`
	Slow       bool   `json:"slow"`
	Message    string `json:"message"`
}

type alertNotifier struct {
	url    string
	token  string
	logger *slog.Logger
	queue  chan alertPayload
	client *http.Client
}

func newAlertNotifier(cfg config.Config, logger *slog.Logger) *alertNotifier {
	url := strings.TrimSpace(cfg.AlertWebhookURL)
	if url == "" {
		return nil
	}
	notifier := &alertNotifier{
		url: url, token: strings.TrimSpace(cfg.AlertWebhookToken), logger: logger,
		queue: make(chan alertPayload, 128), client: &http.Client{Timeout: 8 * time.Second},
	}
	go notifier.run()
	return notifier
}

func (n *alertNotifier) notify(payload alertPayload) {
	if n == nil {
		return
	}
	select {
	case n.queue <- payload:
	default:
		n.logger.Warn("alert webhook queue full", "event", payload.Event, "path", payload.Path)
	}
}

func (n *alertNotifier) run() {
	for payload := range n.queue {
		body, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(body))
		if err == nil {
			request.Header.Set("Content-Type", "application/json")
			if n.token != "" {
				request.Header.Set("Authorization", "Bearer "+n.token)
			}
			response, requestErr := n.client.Do(request)
			if requestErr == nil {
				_ = response.Body.Close()
				if response.StatusCode >= 300 {
					n.logger.Warn("alert webhook rejected", "status", response.StatusCode, "path", payload.Path)
				}
			} else {
				n.logger.Warn("alert webhook delivery failed", "error", requestErr, "path", payload.Path)
			}
		}
		cancel()
	}
}
