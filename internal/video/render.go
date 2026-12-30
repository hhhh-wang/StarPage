package video

import (
	"fmt"
	"math"
	"strings"

	"github.com/hhhh-wang/starpage/internal/editor"
)

const CoverSeconds = 2.4

type Scene struct {
	Duration           float64
	Transition         string
	TransitionDuration float64
}

func (project Project) ExportDimensions(shortSide int) (int, int) {
	longSide := shortSide * 16 / 9
	switch NormalizeProjectRatio(project.Ratio) {
	case "9:16":
		return shortSide, longSide
	case "1:1":
		return shortSide, shortSide
	default:
		return longSide, shortSide
	}
}

// 浏览器录制和服务端合成使用同样的镜头顺序、画面完整性检查和字幕回退。
func (project Project) ExportShots() ([]ExportShot, error) {
	if len(project.Shots) == 0 {
		return nil, fmt.Errorf("请先生成至少一个镜头画面")
	}
	shots := make([]ExportShot, len(project.Shots))
	for i, shot := range project.Shots {
		if strings.TrimSpace(shot.ImageURL) == "" {
			return nil, fmt.Errorf("仍有镜头缺少画面，请补齐后再导出，避免遗漏内容")
		}
		subtitle := strings.TrimSpace(shot.Subtitle)
		if subtitle == "" {
			subtitle = shot.Narration
		}
		shots[i] = ExportShot{
			ID: shot.ID, ImageURL: shot.ImageURL, Narration: shot.Narration, Subtitle: subtitle,
			Duration: shot.Duration, Transition: shot.Transition, TransitionDuration: shot.TransitionDuration,
		}
	}
	return shots, nil
}

// 同一份冻结项目同时决定画面与时间轴，渲染器只接收结构化页面和经核验的图片。
func (source ExportSource) Storyboard() (editor.Document, []Scene, error) {
	project := source.Project
	width, height, err := editor.DesignSize(project.Ratio)
	if err != nil {
		return editor.Document{}, nil, err
	}
	document := editor.Document{
		SchemaVersion: editor.DocumentSchemaVersion, WorkID: project.WorkID, Revision: 1, UpdatedAt: project.UpdatedAt,
		Meta: editor.Meta{Title: source.Title, Ratio: project.Ratio, Language: "zh-CN"},
	}
	if len(project.Shots) > 200 || len(project.Shots) == 200 && project.CoverURL != "" {
		return document, nil, fmt.Errorf("视频最多支持 200 个画面（含封面）")
	}
	shots, err := project.ExportShots()
	if err != nil {
		return document, nil, err
	}
	var scenes []Scene
	appendScene := func(kind, url, text string, scene Scene) error {
		index := len(scenes)
		id := fmt.Sprintf("scene-%03d", index+1)
		objects, err := source.caption(id, text, float64(width), float64(height), kind == "cover")
		if err != nil {
			return err
		}
		page := editor.Page{ID: id, Index: index, Kind: kind, Ratio: project.Ratio, Background: url, BackgroundColor: "#181627", Objects: objects}
		document.Pages = append(document.Pages, page)
		scenes = append(scenes, scene)
		return nil
	}
	if project.CoverURL != "" {
		title := strings.TrimSpace(project.CoverTitle)
		if title == "" {
			title = source.Title
		}
		if subtitle := strings.TrimSpace(project.CoverSubtitle); subtitle != "" {
			title += "\n" + subtitle
		}
		if err := appendScene("cover", project.CoverURL, title, Scene{Duration: CoverSeconds, Transition: "none"}); err != nil {
			return document, nil, err
		}
	}
	for _, shot := range shots {
		if !finite(shot.Duration) || !finite(shot.TransitionDuration) || shot.Duration < 1 || shot.Duration > 30 {
			return document, nil, fmt.Errorf("请核对镜头画面和时长")
		}
		scene := Scene{Duration: shot.Duration, Transition: shot.Transition, TransitionDuration: shot.TransitionDuration}
		if err := appendScene("page", shot.ImageURL, shot.Subtitle, scene); err != nil {
			return document, nil, err
		}
	}
	return document, scenes, nil
}

func (source ExportSource) caption(id, text string, width, height float64, cover bool) ([]editor.CanvasObject, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	size := float64(source.Project.SubtitleFontSize)
	if size < 1 {
		size = 42
	}
	size = min(64, max(28, size)) * math.Min(1, width/1000)
	position := source.Project.SubtitlePosition
	if cover {
		size = width / 19
		position = "middle"
	}
	boxWidth := width * 0.88
	// 按全角字符宽度换行，保留输入换行。字号降至可读下限后仍放不下则阻止截断。
	var lines []string
	for ; size >= 18; size -= 2 {
		lines = lines[:0]
		limit := int((boxWidth - size*1.5) / size)
		for _, paragraph := range strings.Split(text, "\n") {
			runes := []rune(strings.TrimSpace(paragraph))
			for len(runes) > limit {
				lines = append(lines, string(runes[:limit]))
				runes = runes[limit:]
			}
			lines = append(lines, string(runes))
		}
		if float64(len(lines))*size*1.35 <= height*0.35 {
			break
		}
	}
	if size < 18 {
		return nil, fmt.Errorf("字幕或封面文字过长，请拆分文字后再导出")
	}
	textHeight := size * 1.35 * float64(len(lines))
	boxHeight := textHeight + size*0.8
	y := height*0.90 - boxHeight
	switch position {
	case "top":
		y = height * 0.10
	case "middle":
		y = (height - boxHeight) / 2
	}
	fill, color := "rgba(26,20,47,0.78)", "#FFF6D8"
	switch source.Project.SubtitleStyle {
	case "minimal":
		fill, color = "rgba(12,12,18,0.68)", "#FFFFFF"
	case "storybook":
		fill, color = "rgba(255,249,231,0.92)", "#382544"
	}
	left := (width - boxWidth) / 2
	return []editor.CanvasObject{
		{
			ID: id + "-box", Type: "shape", Visible: true,
			X: left, Y: y, Width: boxWidth, Height: boxHeight,
			Props: map[string]any{"fill": fill, "borderRadius": size * 0.36},
		},
		{
			ID: id + "-caption", Type: "text", Visible: true, ZIndex: 1,
			X: left, Y: y + size*0.4, Width: boxWidth, Height: textHeight + size*0.3,
			Props: map[string]any{
				"text": strings.Join(lines, "\n"), "align": "center", "color": color,
				"fontFamily": "Microsoft YaHei", "fontSize": size, "fontWeight": "600", "lineHeight": 1.35,
			},
		},
	}, nil
}
