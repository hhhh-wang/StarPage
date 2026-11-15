package renderer

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/hhhh-wang/starpage/internal/editor"
)

func NewHandler(token string, renderer editor.DocumentRenderer, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"renderer","status":"ok"}`)
	})
	render := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		var request editor.RenderRequest
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid structured document", http.StatusBadRequest)
			return
		}
		if _, err := editor.RenderHTML(request); err != nil {
			http.Error(w, "invalid document or resources", http.StatusBadRequest)
			return
		}
		result, err := renderer.RenderDocument(r.Context(), request)
		if err != nil {
			if logger != nil {
				logger.Warn("structured document render failed")
			}
			http.Error(w, "document render failed", http.StatusBadGateway)
			return
		}
		if err := ValidateResult(request, result); err != nil {
			http.Error(w, "invalid renderer output", http.StatusBadGateway)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		if r.URL.Path == "/render/pdf" {
			if request.Options.Format != "pdf" && request.Options.Format != "saddle" {
				http.Error(w, "pdf format required", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(result.PDF)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
	mux.HandleFunc("/render/document", render)
	mux.HandleFunc("/render/pdf", render)
	return mux
}
