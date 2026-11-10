package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

func (s *Service) archiveExport(ctx context.Context, jobID, table, filename string, body []byte) (string, error) {
	endpoint := strings.TrimSpace(s.cfg.ExportArchiveURL)
	if endpoint == "" {
		return "", nil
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
	if token := strings.TrimSpace(s.cfg.ExportArchiveToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return "", fmt.Errorf("export archive returned %d: %s", response.StatusCode, strings.TrimSpace(string(message)))
	}
	archiveURL := strings.TrimSpace(response.Header.Get("Location"))
	var decoded struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&decoded); err == nil && decoded.URL != "" {
		archiveURL = decoded.URL
	}
	if archiveURL == "" {
		return "", fmt.Errorf("export archive did not return an object URL")
	}
	return archiveURL, nil
}
