package app

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var imageTranscoderHTTPClient = &http.Client{Timeout: 15 * time.Second}

func (s *Service) transcodeImageThumbnail(data []byte) ([]byte, string, string, error) {
	request, err := http.NewRequest(http.MethodPost, s.cfg.ImageTranscoderURL, bytes.NewReader(data))
	if err != nil {
		return nil, "", "", err
	}
	request.Header.Set("Content-Type", "image/jpeg")
	request.Header.Set("Accept", "image/webp, image/avif, image/jpeg")
	request.Header.Set("X-Image-Format", "auto")
	request.Header.Set("X-Image-Max-Edge", "512")
	request.Header.Set("X-Image-Quality", "82")
	if token := strings.TrimSpace(s.cfg.ImageTranscoderToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := imageTranscoderHTTPClient.Do(request)
	if err != nil {
		return nil, "", "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("image transcoder returned %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 5<<20+1))
	if err != nil || len(body) == 0 || len(body) > 5<<20 {
		return nil, "", "", fmt.Errorf("image transcoder returned an invalid body")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	extension := ""
	switch contentType {
	case "image/webp":
		extension = ".webp"
	case "image/avif":
		extension = ".avif"
	case "image/jpeg":
		extension = ".jpg"
	default:
		return nil, "", "", fmt.Errorf("image transcoder returned unsupported type %q", contentType)
	}
	return body, contentType, extension, nil
}
