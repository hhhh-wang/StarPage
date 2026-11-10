package renderer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Chrome struct {
	Path    string
	Timeout time.Duration
}

type PDFRenderer interface {
	RenderPDF(context.Context, string) ([]byte, error)
}

type PDFRequest struct {
	HTML   string `json:"html"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

func NewHandler(token string, renderer PDFRenderer, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"name":"renderer","status":"ok"}`)
	})
	mux.HandleFunc("/render/pdf", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if token != "" && r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 40<<20)
		var request PDFRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(request.HTML) == "" || len(request.HTML) > 32<<20 {
			http.Error(w, "html is required and must not exceed 32MB", http.StatusBadRequest)
			return
		}
		body, err := renderer.RenderPDF(r.Context(), request.HTML)
		if err != nil {
			logger.Error("renderer pdf failed", "error", err)
			http.Error(w, "render failed", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
	return mux
}

func (c *Chrome) RenderPDF(ctx context.Context, html string) ([]byte, error) {
	if c == nil || strings.TrimSpace(c.Path) == "" {
		return nil, errors.New("chrome path is not configured")
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	directory, err := os.MkdirTemp("", "starpage-render-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	htmlPath := filepath.Join(directory, "document.html")
	pdfPath := filepath.Join(directory, "document.pdf")
	if err := os.WriteFile(htmlPath, []byte(html), 0o600); err != nil {
		return nil, err
	}
	fileURL := (&url.URL{Scheme: "file", Path: filepath.ToSlash(htmlPath)}).String()
	command := exec.CommandContext(ctx, c.Path,
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--allow-file-access-from-files",
		"--run-all-compositor-stages-before-draw",
		"--virtual-time-budget=8000",
		"--no-pdf-header-footer",
		"--print-to-pdf="+pdfPath,
		fileURL,
	)
	command.Env = append(os.Environ(), "CHROME_HEADLESS=1")
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("chrome print failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	body, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, err
	}
	if len(body) < 5 || string(body[:5]) != "%PDF-" {
		return nil, errors.New("chrome did not produce a valid PDF")
	}
	return body, nil
}
