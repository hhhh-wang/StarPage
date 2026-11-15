package renderer

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/hhhh-wang/starpage/internal/media"
)

type AudioProbe struct{ Path string }

var _ media.AudioProbe = (*AudioProbe)(nil)

func (probe *AudioProbe) Duration(ctx context.Context, body []byte, contentType string) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if contentType == "audio/wav" || contentType == "audio/x-wav" {
		return media.WAVDuration(body)
	}
	extension := ""
	switch contentType {
	case "audio/wav", "audio/x-wav":
		extension = ".wav"
	case "audio/mpeg":
		extension = ".mp3"
	case "audio/mp4":
		extension = ".m4a"
	default:
		return 0, errors.New("不支持的导出音频格式")
	}
	if len(body) == 0 || len(body) > 16<<20 {
		return 0, errors.New("导出音频文件大小无效")
	}
	directory, err := os.MkdirTemp("", "starpage-audio-probe-")
	if err != nil {
		return 0, errors.New("音频验证目录不可用")
	}
	defer os.RemoveAll(directory)
	input := filepath.Join(directory, "audio"+extension)
	if err := os.WriteFile(input, body, 0o600); err != nil {
		return 0, errors.New("音频验证文件无法写入")
	}
	executable := probe.Path
	if executable == "" {
		executable = "ffprobe"
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-v", "error", "-show_entries", "format=duration", "-of", "json", input)
	hideWindow(command)
	result := &boundedBuffer{limit: 64 << 10}
	command.Stdout = result
	command.Stderr = &boundedBuffer{limit: 64 << 10}
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("音频时长无法验证，请配置 FFprobe 并检查音频文件")
	}
	var info struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if json.Unmarshal(result.Bytes(), &info) != nil {
		return 0, errors.New("音频验证响应无效")
	}
	duration, err := strconv.ParseFloat(info.Format.Duration, 64)
	if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || duration > 3600 {
		return 0, errors.New("音频时长不在支持范围内")
	}
	return duration, nil
}
