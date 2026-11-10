package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

var ttsHTTPClient = &http.Client{Timeout: 15 * time.Second}

type ttsProviderResult struct {
	AudioBase64 string `json:"audioBase64"`
	MimeType    string `json:"mimeType"`
}

// synthesizeTTSTrackLocked creates a real downloadable track. When a provider
// is configured, its audio bytes are persisted under the owner's media
// namespace; otherwise a deterministic local waveform keeps the workflow
// available for development and offline verification.
func (s *Service) synthesizeTTSTrackLocked(ownerID, text, voice string, speed float64) (string, string, string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "", "", apperr.BadRequest("请填写需要朗读的文本")
	}
	if len([]rune(text)) > 5000 {
		return "", "", "", apperr.BadRequest("单次语音合成最多 5000 个字符")
	}
	if speed <= 0 {
		speed = 1
	}
	speed = math.Max(0.6, math.Min(1.5, speed))
	body, mimeType, mode := localNarrationWAV(text, speed), "audio/wav", "local-synthesis"
	if strings.TrimSpace(s.cfg.TTSProviderURL) != "" {
		providerBody, providerMime, err := s.callTTSProviderLocked(text, voice, speed)
		if err != nil {
			mode = "local-fallback"
		} else {
			body, mimeType, mode = providerBody, providerMime, "provider"
		}
	}
	audioURL, err := s.storeTTSAudioLocked(ownerID, body, mimeType)
	if err != nil {
		return "", "", "", err
	}
	return audioURL, mode, mimeType, nil
}

func (s *Service) callTTSProviderLocked(text, voice string, speed float64) ([]byte, string, error) {
	payload, err := json.Marshal(map[string]any{
		"text": text, "voice": voice, "speed": speed, "format": "wav",
	})
	if err != nil {
		return nil, "", err
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, s.cfg.TTSProviderURL, bytes.NewReader(payload))
	if err != nil {
		return nil, "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "audio/*, application/json")
	if token := strings.TrimSpace(s.cfg.TTSProviderToken); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := ttsHTTPClient.Do(request)
	if err != nil {
		return nil, "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, "", fmt.Errorf("tts provider status %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 16<<20+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) == 0 || len(body) > 16<<20 {
		return nil, "", fmt.Errorf("tts provider returned an invalid audio length")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if strings.HasPrefix(contentType, "audio/") {
		contentType = normalizeTTSMimeType(contentType)
		if contentType == "" {
			return nil, "", fmt.Errorf("tts provider returned an unsupported audio type")
		}
		return body, contentType, nil
	}
	var decoded ttsProviderResult
	if err := json.Unmarshal(body, &decoded); err != nil || strings.TrimSpace(decoded.AudioBase64) == "" {
		return nil, "", fmt.Errorf("tts provider response is not audio")
	}
	audio, err := base64.StdEncoding.DecodeString(strings.TrimSpace(decoded.AudioBase64))
	if err != nil || len(audio) == 0 || len(audio) > 16<<20 {
		return nil, "", fmt.Errorf("tts provider audio payload is invalid")
	}
	contentType = normalizeTTSMimeType(decoded.MimeType)
	if contentType == "" {
		contentType = "audio/wav"
	}
	return audio, contentType, nil
}

func normalizeTTSMimeType(value string) string {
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

func (s *Service) storeTTSAudioLocked(ownerID string, body []byte, mimeType string) (string, error) {
	extension := ".wav"
	if mimeType == "audio/mpeg" {
		extension = ".mp3"
	} else if mimeType == "audio/mp4" {
		extension = ".m4a"
	}
	assetID := idgen.New("aud")
	user := s.users[ownerID]
	storageParts := []string{"users", ownerID}
	if user != nil && strings.TrimSpace(user.OrganizationID) != "" {
		storageParts = []string{"organizations", user.OrganizationID, ownerID}
	}
	relative := filepath.Join(append(storageParts, "generated-audio", assetID+extension)...)
	fullPath := filepath.Join(s.cfg.UploadDir, relative)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o750); err != nil {
		return "", apperr.Internal("创建语音目录失败")
	}
	if err := os.WriteFile(fullPath, body, 0o640); err != nil {
		return "", apperr.Internal("保存语音文件失败")
	}
	hash := sha256.Sum256(body)
	asset := &media.Asset{
		ID:         assetID,
		OwnerID:    ownerID,
		Name:       "AI 旁白" + extension,
		URL:        s.absoluteURL("/api/public/v1/assets/" + assetID + "/content"),
		MimeType:   mimeType,
		Size:       int64(len(body)),
		Kind:       media.KindAudio,
		Hash:       fmt.Sprintf("%x", hash[:]),
		Status:     "ready",
		StorageKey: fullPath,
		CreatedAt:  time.Now().UTC(),
	}
	if user != nil {
		asset.OwnerName = user.Nickname
		asset.OrganizationID = user.OrganizationID
	}
	s.assets[assetID] = asset
	return asset.URL, nil
}

func localNarrationWAV(text string, speed float64) []byte {
	const sampleRate = 22050
	runes := []rune(text)
	duration := math.Min(30, math.Max(0.8, float64(len(runes))*0.16/speed))
	samples := int(duration * sampleRate)
	pcm := make([]int16, samples)
	punctuation := func(value rune) bool {
		return unicode.IsSpace(value) || strings.ContainsRune("，。！？；：,.!?;:、", value)
	}
	for index := range pcm {
		position := float64(index) / float64(sampleRate)
		runeIndex := int(position / duration * float64(len(runes)))
		if runeIndex >= len(runes) {
			runeIndex = len(runes) - 1
		}
		if len(runes) > 0 && punctuation(runes[runeIndex]) {
			continue
		}
		segmentPosition := math.Mod(position, 0.16/speed) / (0.16 / speed)
		envelope := math.Sin(math.Pi * math.Min(1, segmentPosition))
		frequency := 165 + float64(int(runes[runeIndex])%7)*18
		wave := math.Sin(2*math.Pi*frequency*position) +
			0.35*math.Sin(2*math.Pi*frequency*2.01*position) +
			0.16*math.Sin(2*math.Pi*frequency*3.02*position)
		fade := math.Min(1, math.Min(position/0.03, (duration-position)/0.04))
		if fade < 0 {
			fade = 0
		}
		pcm[index] = int16(math.Max(-1, math.Min(1, wave*envelope*fade*0.22)) * 32767)
	}
	var buffer bytes.Buffer
	dataSize := uint32(len(pcm) * 2)
	buffer.WriteString("RIFF")
	_ = binary.Write(&buffer, binary.LittleEndian, uint32(36)+dataSize)
	buffer.WriteString("WAVEfmt ")
	_ = binary.Write(&buffer, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buffer, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buffer, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buffer, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buffer, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buffer, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buffer, binary.LittleEndian, uint16(16))
	buffer.WriteString("data")
	_ = binary.Write(&buffer, binary.LittleEndian, dataSize)
	_ = binary.Write(&buffer, binary.LittleEndian, pcm)
	return buffer.Bytes()
}
