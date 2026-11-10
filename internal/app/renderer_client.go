package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"strings"
	"time"
)

func (s *Service) renderPDFBody(ctx context.Context, pages []renderedPage) ([]byte, error) {
	if strings.TrimSpace(s.cfg.RendererURL) == "" {
		return buildPDF(pages)
	}
	body, err := s.callRendererPDF(ctx, pages)
	if err == nil {
		return body, nil
	}
	s.logger.Warn("external renderer unavailable; using local PDF renderer", "error", err)
	return buildPDF(pages)
}

func (s *Service) callRendererPDF(ctx context.Context, pages []renderedPage) ([]byte, error) {
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages to render")
	}
	html, err := exportPrintHTML(pages)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(map[string]any{
		"html": html, "width": pages[0].Width, "height": pages[0].Height,
	})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.RendererURL+"/render/pdf", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/pdf")
	if token := strings.TrimSpace(s.cfg.RendererToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return nil, fmt.Errorf("renderer returned %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 256<<20))
	if err != nil || len(body) < 5 || string(body[:5]) != "%PDF-" {
		return nil, fmt.Errorf("renderer returned an invalid PDF")
	}
	return body, nil
}

func exportPrintHTML(pages []renderedPage) (string, error) {
	if len(pages) == 0 {
		return "", fmt.Errorf("no pages to render")
	}
	var builder strings.Builder
	builder.WriteString("<!doctype html><html><head><meta charset=\"utf-8\"><style>")
	builder.WriteString("@page{margin:0;size:")
	builder.WriteString(fmt.Sprintf("%dpx %dpx", pages[0].Width, pages[0].Height))
	builder.WriteString(";}html,body{margin:0;padding:0;background:#fff;}body{display:grid;gap:0;}")
	builder.WriteString(".page{position:relative;width:100%;height:100vh;overflow:hidden;page-break-after:always;display:grid;place-items:center;background:#fff;}")
	builder.WriteString(".page:last-child{page-break-after:auto;}.page img{display:block;max-width:100%;max-height:100%;width:auto;height:auto;}")
	builder.WriteString("</style></head><body>")
	for _, page := range pages {
		var encoded bytes.Buffer
		if err := png.Encode(&encoded, page.Image); err != nil {
			return "", err
		}
		builder.WriteString(`<section class="page"><img alt="" src="data:image/png;base64,`)
		builder.WriteString(base64.StdEncoding.EncodeToString(encoded.Bytes()))
		builder.WriteString(`"></section>`)
	}
	builder.WriteString("</body></html>")
	return builder.String(), nil
}
