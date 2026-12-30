package renderer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/video"
)

const (
	videoFPS      = 25
	maxVideoBytes = 128 << 20
)

type AudioTrack struct {
	Body     []byte
	MimeType string
}

type VideoRequest struct {
	Width, Height    int
	Pages            []editor.RenderPage
	Scenes           []video.Scene
	Narration, Music *AudioTrack
	NarrationDelay   time.Duration
}

// FFmpeg 只读取本次工作目录内的文件。文件名、输入格式和滤镜均由服务端生成。
func RenderVideo(ctx context.Context, executable string, request VideoRequest) ([]byte, error) {
	if executable == "" {
		return nil, errors.New("尚未配置视频合成器")
	}
	if len(request.Scenes) == 0 || len(request.Scenes) != len(request.Pages) || len(request.Pages) > 200 {
		return nil, errors.New("渲染画面与视频时间轴不匹配")
	}
	dir, err := os.MkdirTemp("", "starpage-video-")
	if err != nil {
		return nil, errors.New("视频合成临时目录不可用")
	}
	defer os.RemoveAll(dir)
	args := []string{"-hide_banner", "-nostdin", "-loglevel", "error", "-xerror", "-filter_complex_threads", "1"}
	var filters, clips []string
	totalFrames := 0
	for i, page := range request.Pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		filename := fmt.Sprintf("page-%03d.png", i)
		if err := os.WriteFile(filepath.Join(dir, filename), page.PNG, 0600); err != nil {
			return nil, errors.New("无法暂存视频画面")
		}
		args = append(args, "-protocol_whitelist", "file", "-threads", "1", "-f", "png_pipe", "-i", filename)
		scene := request.Scenes[i]
		frames := int(math.Round(scene.Duration * videoFPS))
		if frames < 1 || frames > 30*videoFPS {
			return nil, errors.New("视频镜头时长无效")
		}
		totalFrames += frames
		clip := fmt.Sprintf("[clip%d]", i)
		filters = append(filters, fmt.Sprintf("[%d:v:0]%s%s", i, sceneFilter(scene, frames, request.Width, request.Height), clip))
		clips = append(clips, clip)
	}
	filters = append(filters, strings.Join(clips, "")+fmt.Sprintf("concat=n=%d:v=1:a=0[video]", len(clips)))
	audioArgs, audioFilters, err := videoAudio(dir, request)
	if err != nil {
		return nil, err
	}
	args = append(args, audioArgs...)
	filters = append(filters, audioFilters...)
	graph := strings.Join(filters, ";")
	// 长项目的滤镜可能超过 Windows 命令行长度，交给 FFmpeg 从工作目录读取。
	if len(graph) > 16000 {
		if err := os.WriteFile(filepath.Join(dir, "filters.txt"), []byte(graph), 0600); err != nil {
			return nil, errors.New("无法暂存视频时间轴")
		}
		args = append(args, "-/filter_complex", "filters.txt")
	} else {
		args = append(args, "-filter_complex", graph)
	}
	args = append(args, "-map", "[video]", "-c:v", "libx264", "-threads", "2", "-preset", "veryfast", "-pix_fmt", "yuv420p")
	if len(audioFilters) != 0 {
		args = append(args, "-map", "[audio]", "-c:a", "aac", "-b:a", "160k", "-ar", "48000", "-ac", "2")
	}
	duration := fmt.Sprintf("%.3f", float64(totalFrames)/videoFPS)
	args = append(args, "-t", duration, "-map_metadata", "-1", "-movflags", "+faststart", "-fs", strconv.Itoa(maxVideoBytes+1), "-progress", "pipe:1", "result.mp4")
	command := exec.CommandContext(ctx, executable, args...)
	hideWindow(command)
	command.Dir = dir
	command.WaitDelay = 5 * time.Second
	progress := &boundedBuffer{limit: 512 << 10}
	command.Stdout = progress
	command.Stderr = &boundedBuffer{limit: 64 << 10}
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("视频合成失败，请核对音轨文件和视频合成器配置")
	}
	if !completeVideo(progress.String(), totalFrames) {
		return nil, errors.New("合成帧数与视频时间轴不一致")
	}
	output := filepath.Join(dir, "result.mp4")
	if info, err := os.Stat(output); err != nil || info.Size() > maxVideoBytes {
		return nil, errors.New("视频产物缺失或超过 128 MB")
	}
	body, err := os.ReadFile(output)
	if err != nil || len(body) < 12 || !bytes.Equal(body[4:8], []byte("ftyp")) {
		return nil, errors.New("视频合成器未返回有效 MP4")
	}
	return body, nil
}

func completeVideo(progress string, frames int) bool {
	lastFrame := 0
	for _, line := range strings.Split(progress, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), "frame="); ok {
			lastFrame, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}
	return lastFrame == frames && strings.HasSuffix(strings.TrimSpace(progress), "progress=end")
}

func sceneFilter(scene video.Scene, frames, width, height int) string {
	transition := max(1, min(frames/2, int(math.Round(scene.TransitionDuration*videoFPS))))
	zoom, x, y := "1", "0", "0"
	var fade string
	switch scene.Transition {
	case "zoom":
		zoom = fmt.Sprintf("1+0.06*max(0,1-on/%d)", transition)
		x, y = "(iw-iw/zoom)/2", "(ih-ih/zoom)/2"
	case "slide":
		zoom = "1.06"
		x = fmt.Sprintf("(iw-iw/zoom)*min(1,on/%d)", transition)
		y = "(ih-ih/zoom)/2"
	case video.TransitionFade:
		fade = fmt.Sprintf(",fade=t=in:s=0:n=%d,fade=t=out:s=%d:n=%d", transition, frames-transition, transition)
	}
	return fmt.Sprintf("zoompan=z='%s':x='%s':y='%s':d=%d:s=%dx%d:fps=%d,setsar=1,format=yuv420p%s", zoom, x, y, frames, width, height, videoFPS, fade)
}

func videoAudio(dir string, request VideoRequest) ([]string, []string, error) {
	var args, filters, labels []string
	for i, track := range []*AudioTrack{request.Narration, request.Music} {
		if track == nil {
			continue
		}
		var format string
		switch track.MimeType {
		case "audio/wav", "audio/x-wav":
			format = "wav"
		case "audio/mpeg":
			format = "mp3"
		case "audio/mp4":
			format = "mov"
		default:
			return nil, nil, errors.New("音轨格式不支持")
		}
		name := fmt.Sprintf("audio-%d.bin", i)
		if err := os.WriteFile(filepath.Join(dir, name), track.Body, 0600); err != nil {
			return nil, nil, errors.New("无法暂存导出音轨")
		}
		effect := fmt.Sprintf("adelay=%d:all=1", request.NarrationDelay.Milliseconds())
		if i == 1 {
			args = append(args, "-stream_loop", "-1")
			effect = "volume=0.6"
			if request.Narration != nil {
				effect = "volume=0.2"
			}
		}
		args = append(args, "-protocol_whitelist", "file", "-f", format, "-i", name)
		label := fmt.Sprintf("[audio%d]", i)
		index := len(request.Pages) + len(labels)
		filters = append(filters, fmt.Sprintf("[%d:a:0]aresample=48000,asetpts=PTS-STARTPTS,%s%s", index, effect, label))
		labels = append(labels, label)
	}
	if len(labels) > 0 {
		mix := "apad"
		if len(labels) > 1 {
			mix = "amix=inputs=2:duration=longest:normalize=0,alimiter=limit=0.95,apad"
		}
		filters = append(filters, strings.Join(labels, "")+mix+"[audio]")
	}
	return args, filters, nil
}
