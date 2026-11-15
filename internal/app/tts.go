package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

func (s *Service) storePreparedSpeechLocked(ownerID string, track *speechTrack) (string, string, string, error) {
	if track == nil || len(track.Body) == 0 || track.MimeType == "" {
		return "", "", "", apperr.Internal("语音生成结果尚未准备完成")
	}
	audioURL, err := s.storeTTSAudioLocked(ownerID, track.Body, track.MimeType)
	if err != nil {
		return "", "", "", err
	}
	return audioURL, track.Mode, track.MimeType, nil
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
	if err := s.writeLocalGeneratedFile(ownerID, assetID, "asset", fullPath, s.absoluteURL("/api/public/v1/assets/"+assetID+"/content"), body); err != nil {
		return "", apperr.ServiceUnavailable("语音文件尚未完成保存，请稍后重试")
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
	s.markDirtyLocked()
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
