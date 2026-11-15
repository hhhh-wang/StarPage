package httpserver

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	written, err := r.ResponseWriter.Write(body)
	r.bytes += written
	return written, err
}

func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// requestLogger records one structured line per request. SSE streams skip it
// because they stay open for the whole generation and would log misleading
// durations.
func (s *server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		startedAt := time.Now()
		traceID := middleware.GetReqID(r.Context())
		w.Header().Set("X-Trace-ID", traceID)
		recorder := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(recorder, r)
		if strings.HasPrefix(r.URL.Path, "/api/v1/jobs/") && strings.HasSuffix(r.URL.Path, "/events") {
			return
		}
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		level := "info"
		if status >= 500 {
			level = "error"
		} else if status >= 400 {
			level = "warn"
		}
		attributes := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"bytes", recorder.bytes,
			"duration_ms", time.Since(startedAt).Milliseconds(),
			"trace_id", traceID,
			"ip", clientIP(r),
		}
		elapsed := time.Since(startedAt)
		slowThreshold := s.cfg.SlowRequest
		if slowThreshold <= 0 {
			slowThreshold = 2 * time.Second
		}
		slow := elapsed > slowThreshold
		if slow {
			level = "warn"
			attributes = append(attributes, "slow_request", true)
		}
		if status >= 500 || slow {
			event := "slow_request"
			message := "request exceeded latency threshold"
			if status >= 500 {
				event = "http_5xx"
				message = "server error"
			}
			if status >= 500 && slow {
				event = "http_5xx_slow"
				message = "server error and request exceeded latency threshold"
			}
			s.alerts.notify(alertPayload{
				Event: event, Method: r.Method, Path: r.URL.Path, Status: status,
				DurationMs: elapsed.Milliseconds(), TraceID: traceID, IP: clientIP(r), Slow: slow,
				Message: message,
			})
		}
		if level == "error" {
			s.logger.Error("http request", attributes...)
			return
		}
		if level == "warn" {
			s.logger.Warn("http request", attributes...)
			return
		}
		s.logger.Info("http request", attributes...)
	})
}

func (s *server) metrics(w http.ResponseWriter, r *http.Request) {
	metrics, err := s.service.RuntimeMetricsContext(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(metrics.PrometheusText()))
}
