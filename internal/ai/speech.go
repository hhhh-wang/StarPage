package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type SpeechRequest struct {
	JobID     string  `json:"jobId,omitempty"`
	RequestID string  `json:"requestId,omitempty"`
	Text      string  `json:"text"`
	Voice     string  `json:"voice"`
	Speed     float64 `json:"speed"`
	Format    string  `json:"format"`
}

type SpeechResult struct {
	Body       []byte
	MimeType   string
	CostMicros *int64
}

type SpeechProvider interface {
	Synthesize(context.Context, SpeechRequest) (SpeechResult, error)
}

type SpeechGateway struct {
	URL          string
	Token        string
	PrivateHosts []string
	Client       HTTPClient
}

func (g *SpeechGateway) Close() {
	if closer, ok := g.Client.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func (g *SpeechGateway) Synthesize(ctx context.Context, input SpeechRequest) (SpeechResult, error) {
	if g == nil || strings.TrimSpace(g.URL) == "" {
		return SpeechResult{}, errors.New("speech provider is not configured")
	}
	target, err := url.Parse(g.URL)
	if err != nil || (upstream.Policy{PrivateHosts: g.PrivateHosts}).CheckURL(target) != nil {
		return SpeechResult{}, errors.New("speech provider address is not allowed")
	}
	if input.Format == "" {
		input.Format = "wav"
	}
	body, err := json.Marshal(input)
	if err != nil {
		return SpeechResult{}, errors.New("speech request could not be encoded")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return SpeechResult{}, errors.New("speech request could not be created")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "audio/*, application/json")
	if token := strings.TrimSpace(g.Token); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if input.JobID != "" {
		digest := sha256.Sum256(body)
		request.Header.Set("Idempotency-Key", input.JobID+":"+hex.EncodeToString(digest[:]))
	}
	if input.RequestID != "" {
		request.Header.Set("X-Request-ID", input.RequestID)
	}
	client := g.Client
	if client == nil {
		created := upstream.NewClient(g.PrivateHosts, 15*time.Second)
		defer created.CloseIdleConnections()
		client = created
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return SpeechResult{}, ctx.Err()
		}
		return SpeechResult{}, errors.New("speech provider request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return SpeechResult{}, fmt.Errorf("speech provider returned HTTP %d", response.StatusCode)
	}
	const maxAudio = 16 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAudio+1))
	if err != nil || len(data) == 0 || len(data) > maxAudio {
		return SpeechResult{}, errors.New("speech provider returned an invalid audio length")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if strings.HasPrefix(contentType, "audio/") {
		mimeType := NormalizeSpeechMimeType(contentType)
		if mimeType == "" {
			return SpeechResult{}, errors.New("speech provider returned an unsupported audio type")
		}
		var reported *int64
		if value, err := strconv.ParseInt(strings.TrimSpace(response.Header.Get("X-Cost-Micros")), 10, 64); err == nil && value >= 0 {
			reported = &value
		}
		return SpeechResult{Body: data, MimeType: mimeType, CostMicros: reported}, nil
	}
	var decoded struct {
		AudioBase64 string `json:"audioBase64"`
		MimeType    string `json:"mimeType"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil || strings.TrimSpace(decoded.AudioBase64) == "" {
		return SpeechResult{}, errors.New("speech provider response is not audio")
	}
	audio, err := base64.StdEncoding.DecodeString(strings.TrimSpace(decoded.AudioBase64))
	if err != nil || len(audio) == 0 || len(audio) > maxAudio {
		return SpeechResult{}, errors.New("speech provider audio payload is invalid")
	}
	mimeType := NormalizeSpeechMimeType(decoded.MimeType)
	if strings.TrimSpace(decoded.MimeType) == "" {
		mimeType = "audio/wav"
	}
	if mimeType == "" {
		return SpeechResult{}, errors.New("speech provider returned an unsupported audio type")
	}
	return SpeechResult{Body: audio, MimeType: mimeType, CostMicros: ReportedCost(data)}, nil
}

func NormalizeSpeechMimeType(value string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(value, ";")[0])) {
	case "audio/wav", "audio/x-wav", "audio/wave":
		return "audio/wav"
	case "audio/mpeg", "audio/mp3":
		return "audio/mpeg"
	case "audio/mp4", "audio/m4a":
		return "audio/mp4"
	default:
		return ""
	}
}
