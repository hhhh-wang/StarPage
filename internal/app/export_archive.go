package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

func (s *Service) archiveExport(ctx context.Context, jobID, table, filename string, body []byte) (string, error) {
	endpoint := strings.TrimSpace(s.cfg.ExportArchiveURL)
	if endpoint == "" {
		return "", fmt.Errorf("export archive is not configured")
	}
	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	if err := writer.WriteField("jobId", jobID); err != nil {
		return "", err
	}
	if err := writer.WriteField("table", table); err != nil {
		return "", err
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(body); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &payload)
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Idempotency-Key", jobID)
	request.Header.Set("X-Request-ID", jobID)
	if token := strings.TrimSpace(s.cfg.ExportArchiveToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	client := upstream.NewClient(s.cfg.NotificationPrivateHosts, 60*time.Second)
	defer client.CloseIdleConnections()
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("export archive returned %d", response.StatusCode)
	}
	archiveURL := strings.TrimSpace(response.Header.Get("Location"))
	var decoded struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&decoded); err == nil && decoded.URL != "" {
		archiveURL = decoded.URL
	}
	target, err := url.Parse(strings.TrimSpace(archiveURL))
	if err != nil || target.Host == "" || target.User != nil || target.RawQuery != "" || target.Fragment != "" ||
		(target.Scheme != "https" && (target.Scheme != "http" || s.cfg.Environment == "production")) {
		return "", fmt.Errorf("invalid export archive receipt URL")
	}
	return target.String(), nil
}
