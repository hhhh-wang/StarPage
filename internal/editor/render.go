package editor

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type RenderOptions struct {
	Format        string `json:"format"`
	Resolution    string `json:"resolution"`
	WatermarkText string `json:"watermarkText,omitempty"`
	Bleed         bool   `json:"bleed"`
	IncludeAudio  bool   `json:"includeAudio"`
	BrandName     string `json:"brandName,omitempty"`
	BrandColor    string `json:"brandColor,omitempty"`
}

type ExportSource struct {
	SchemaVersion int           `json:"schemaVersion"`
	JobID         string        `json:"jobId"`
	OwnerID       string        `json:"ownerId"`
	WorkID        string        `json:"workId"`
	Title         string        `json:"title"`
	Document      Document      `json:"document"`
	Options       RenderOptions `json:"options"`
	CapturedAt    time.Time     `json:"capturedAt"`
}

type RenderRequest struct {
	Document  Document          `json:"document"`
	Options   RenderOptions     `json:"options"`
	Resources map[string]string `json:"resources"`
	RequestID string            `json:"requestId"`
	JobID     string            `json:"jobId"`
}

type RenderPage struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	PNG    []byte `json:"png"`
}

type RenderResult struct {
	PDF   []byte       `json:"pdf,omitempty"`
	Pages []RenderPage `json:"pages"`
}

type DocumentRenderer interface {
	RenderDocument(context.Context, RenderRequest) (*RenderResult, error)
}

type RenderPageSpec struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type RenderLayout struct {
	HTML  string           `json:"html"`
	Pages []RenderPageSpec `json:"pages"`
}

func DesignSize(ratio string) (int, int, error) {
	switch ratio {
	case "1:1":
		return 1000, 1000, nil
	case "16:9":
		return 1280, 720, nil
	case "9:16":
		return 720, 1280, nil
	case "", "4:3":
		return 1200, 900, nil
	case "3:4":
		return 900, 1200, nil
	}
	return 0, 0, errors.New("不支持的页面比例")
}

func ValidateRenderOptions(options RenderOptions) error {
	switch options.Format {
	case "pdf", "png", "ppt", "saddle", "capcut":
	default:
		return errors.New("不支持的文档导出格式")
	}
	switch options.Resolution {
	case "", "720p", "1080p", "2k", "4k":
	default:
		return errors.New("不支持的文档导出分辨率")
	}
	if options.IncludeAudio && options.Format != "capcut" {
		return errors.New("当前格式不包含声音轨，请选择剪映草稿或关闭包含音频")
	}
	if len([]rune(options.WatermarkText)) > 120 || len([]rune(options.BrandName)) > 80 {
		return errors.New("导出水印或机构名称过长")
	}
	return nil
}

func RenderHTML(request RenderRequest) (*RenderLayout, error) {
	if request.Document.SchemaVersion != DocumentSchemaVersion || len(request.Document.Pages) == 0 || len(request.Document.Pages) > 200 {
		return nil, errors.New("文档版本或页数不支持导出")
	}
	if err := validateStructure(request.Document); err != nil {
		return nil, err
	}
	if err := ValidateRenderOptions(request.Options); err != nil {
		return nil, err
	}
	var content, stylesheet strings.Builder
	result := &RenderLayout{}
	for index, page := range request.Document.Pages {
		width, height, err := DesignSize(page.Ratio)
		if err != nil {
			return nil, err
		}
		if request.Options.Format == "saddle" {
			firstWidth, firstHeight, _ := DesignSize(request.Document.Pages[0].Ratio)
			if width != firstWidth || height != firstHeight {
				return nil, errors.New("骑马钉拼版要求所有页面比例相同")
			}
		}
		longEdge := 1080.0
		switch request.Options.Resolution {
		case "720p":
			longEdge = 720
		case "2k":
			longEdge = 2048
		case "4k":
			longEdge = 3840
		}
		scale := longEdge / float64(max(width, height))
		bleed := 0.0
		if request.Options.Bleed {
			bleed = 3 * 96 / 25.4
		}
		outputWidth := int(math.Round((float64(width) + 2*bleed) * scale))
		outputHeight := int(math.Round((float64(height) + 2*bleed) * scale))
		id := fmt.Sprintf("render-page-%04d", index+1)
		result.Pages = append(result.Pages, RenderPageSpec{ID: id, Width: outputWidth, Height: outputHeight})
		fmt.Fprintf(&stylesheet, "@page p%d{size:%dpx %dpx;margin:0;}#%s{page:p%d;width:%dpx;height:%dpx;}", index, outputWidth, outputHeight, id, index, outputWidth, outputHeight)
		fmt.Fprintf(&content, `<section class="render-page" id="%s" data-source-page="%s"><div class="book-page" style="left:%spx;top:%spx;width:%dpx;height:%dpx;transform:scale(%s);background-color:%s;">`,
			id, html.EscapeString(page.ID), decimal(bleed*scale), decimal(bleed*scale), width, height, decimal(scale), renderColor(page.BackgroundColor, "#FFF8EE"))
		if page.Background != "" {
			value, err := renderResource(request.Resources, page.Background)
			if err != nil {
				return nil, err
			}
			fmt.Fprintf(&content, `<img class="page-background" src="%s" alt="">`, html.EscapeString(value))
		}
		objects := append([]CanvasObject(nil), page.Objects...)
		sort.SliceStable(objects, func(i, j int) bool { return objects[i].ZIndex < objects[j].ZIndex })
		for _, object := range objects {
			if !object.Visible {
				continue
			}
			if err := renderObject(&content, object, request.Resources); err != nil {
				return nil, err
			}
		}
		if request.Options.WatermarkText != "" {
			fmt.Fprintf(&content, `<div class="export-watermark"><span>%s</span><span>%s</span></div>`, html.EscapeString(request.Options.WatermarkText), html.EscapeString(request.Options.WatermarkText))
		}
		if request.Options.BrandName != "" {
			fmt.Fprintf(&content, `<div class="export-brand" style="color:%s;">%s</div>`, renderColor(request.Options.BrandColor, "#7048F6"), html.EscapeString(request.Options.BrandName))
		}
		content.WriteString(`</div></section>`)
	}
	// 用固定输出尺寸隔离每页，避免 Chromium 按缩放前的画布高度分页，截掉缩小后的页脚。
	result.HTML = `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; font-src data:; style-src 'unsafe-inline';"><title>` + html.EscapeString(request.Document.Meta.Title) + `</title><style>` +
		`*{box-sizing:border-box;}html,body{margin:0;padding:0;background:#fff;}body{font-family:"Microsoft YaHei",sans-serif;font-variant-numeric:lining-nums tabular-nums;}` +
		`.render-page{position:relative;contain:size;overflow:hidden;break-after:page;}.render-page:last-child{break-after:auto;}.book-page{position:absolute;transform-origin:top left;overflow:hidden;}` +
		`.page-background{position:absolute;inset:0;width:100%;height:100%;object-fit:cover;}.canvas-object{position:absolute;transform-origin:center center;overflow:hidden;}.canvas-object>img{width:100%;height:100%;display:block;}.canvas-text{width:100%;height:100%;overflow:hidden;white-space:pre-wrap;overflow-wrap:break-word;}` +
		`.canvas-shape{width:100%;height:100%;}.canvas-glyph{width:100%;height:100%;display:flex;align-items:center;justify-content:center;}.export-watermark{position:absolute;inset:0;z-index:2147483646;pointer-events:none;display:flex;flex-direction:column;justify-content:space-evenly;align-items:center;opacity:.14;font-size:38px;}.export-watermark span{transform:rotate(-20deg);}.export-brand{position:absolute;right:20px;bottom:16px;padding:5px 10px;background:#ffffffdd;border-radius:6px;font-size:15px;z-index:2147483647;}` +
		stylesheet.String() + `</style></head><body>` + content.String() + `</body></html>`
	if len(result.HTML) > 64<<20 {
		return nil, errors.New("导出文档及素材超过允许大小")
	}
	return result, nil
}

func renderObject(output *strings.Builder, object CanvasObject, resources map[string]string) error {
	fmt.Fprintf(output, `<div class="canvas-object" data-object="%s" style="left:%spx;top:%spx;width:%spx;height:%spx;transform:rotate(%sdeg);z-index:%d;">`,
		html.EscapeString(object.ID), decimal(object.X), decimal(object.Y), decimal(object.Width), decimal(object.Height), decimal(object.Rotation), object.ZIndex+1)
	switch object.Type {
	case "text":
		family := propString(object.Props, "fontFamily", "Noto Serif SC")
		if len([]rune(family)) > 128 || strings.ContainsAny(family, "\r\n\t\\\"'{};()") {
			return errors.New("文档字体名称无效")
		}
		align := propString(object.Props, "align", "left")
		if align != "left" && align != "center" && align != "right" && align != "justify" {
			return errors.New("文字对齐方式无效")
		}
		size, err := propNumber(object.Props, "fontSize", 36, .1, 1000)
		if err != nil {
			return err
		}
		lineHeight, err := propNumber(object.Props, "lineHeight", 1.35, .1, 10)
		if err != nil {
			return err
		}
		spacing, err := propNumber(object.Props, "letterSpacing", 0, -100, 300)
		if err != nil {
			return err
		}
		weight := propString(object.Props, "fontWeight", "400")
		if numeric, ok := object.Props["fontWeight"].(float64); ok {
			weight = decimal(numeric)
		}
		if numeric, ok := object.Props["fontWeight"].(int); ok {
			weight = strconv.Itoa(numeric)
		}
		if !regexp.MustCompile(`^(normal|bold|[1-9]00)$`).MatchString(weight) {
			return errors.New("文字字重无效")
		}
		writing := "horizontal-tb"
		if vertical, _ := object.Props["vertical"].(bool); vertical {
			writing = "vertical-rl"
		}
		fmt.Fprintf(output, `<div class="canvas-text" data-font-family="%s" style="color:%s;font-family:&quot;%s&quot;;font-size:%spx;font-weight:%s;text-align:%s;line-height:%s;letter-spacing:%spx;writing-mode:%s;">%s</div>`,
			html.EscapeString(family), renderColor(propString(object.Props, "color", "#2B1E3E"), "#2B1E3E"), html.EscapeString(family), decimal(size), weight, align, decimal(lineHeight), decimal(spacing), writing, html.EscapeString(propString(object.Props, "text", "")))
	case "image":
		value, err := renderResource(resources, propString(object.Props, "src", ""))
		if err != nil {
			return err
		}
		fit := propString(object.Props, "objectFit", "cover")
		if fit != "cover" && fit != "contain" && fit != "fill" && fit != "none" && fit != "scale-down" {
			return errors.New("图片缩放方式无效")
		}
		fmt.Fprintf(output, `<img src="%s" alt="%s" style="object-fit:%s;">`, html.EscapeString(value), html.EscapeString(object.Name), fit)
	case "shape":
		radius, err := propNumber(object.Props, "borderRadius", 22, 0, 1000)
		if err != nil {
			return err
		}
		border := ""
		if value := propString(object.Props, "border", ""); value != "" {
			width, err := propNumber(object.Props, "borderWidth", 2, 0, 1000)
			if err != nil {
				return err
			}
			border = "border:" + decimal(width) + "px solid " + renderColor(value, "#000000") + ";"
		}
		fmt.Fprintf(output, `<div class="canvas-shape" style="background:%s;border-radius:%spx;%s"></div>`, renderColor(propString(object.Props, "fill", "#F3C9A7"), "#F3C9A7"), decimal(radius), border)
	case "icon", "sticker":
		size, err := propNumber(object.Props, "size", 64, .1, 2000)
		if err != nil {
			return err
		}
		fmt.Fprintf(output, `<div class="canvas-glyph" style="color:%s;font-size:%spx;">%s</div>`, renderColor(propString(object.Props, "color", "#F5B84B"), "#F5B84B"), decimal(size), html.EscapeString(propString(object.Props, "glyph", "✦")))
	default:
		return errors.New("不支持的画布对象类型")
	}
	output.WriteString(`</div>`)
	return nil
}

var renderHexColor = regexp.MustCompile(`^#(?:[a-fA-F0-9]{3}|[a-fA-F0-9]{4}|[a-fA-F0-9]{6}|[a-fA-F0-9]{8})$`)
var renderRGBColor = regexp.MustCompile(`^rgba?\([0-9.%, ]+\)$`)

func renderColor(value, fallback string) string {
	value = strings.TrimSpace(value)
	if renderHexColor.MatchString(value) || renderRGBColor.MatchString(value) || value == "transparent" || value == "black" || value == "white" {
		return value
	}
	return fallback
}

func propString(values map[string]any, key, fallback string) string {
	if value, ok := values[key].(string); ok {
		return value
	}
	return fallback
}

func propNumber(values map[string]any, key string, fallback, minimum, maximum float64) (float64, error) {
	value := fallback
	switch number := values[key].(type) {
	case float64:
		value = number
	case int:
		value = float64(number)
	case string:
		var err error
		value, err = strconv.ParseFloat(number, 64)
		if err != nil {
			return 0, errors.New("画布数值属性无效")
		}
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || value < minimum || value > maximum {
		return 0, errors.New("画布数值属性超出允许范围")
	}
	return value, nil
}

func decimal(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

func renderResource(resources map[string]string, source string) (string, error) {
	value := resources[source]
	if value == "" && strings.HasPrefix(source, "data:image/") {
		value = source
	}
	if len(value) > 24<<20 || !strings.HasPrefix(value, "data:image/") {
		return "", errors.New("导出图片尚未完整读取")
	}
	metadata, encoded, found := strings.Cut(value, ",")
	if !found {
		return "", errors.New("导出图片编码无效")
	}
	typeName := strings.Split(strings.TrimPrefix(metadata, "data:"), ";")[0]
	switch typeName {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml", "image/avif":
	default:
		return "", errors.New("导出图片格式不支持")
	}
	var decoded []byte
	var err error
	if strings.HasSuffix(metadata, ";base64") {
		decoded, err = base64.StdEncoding.DecodeString(encoded)
	} else {
		var value string
		value, err = url.PathUnescape(encoded)
		decoded = []byte(value)
	}
	if err != nil || len(decoded) == 0 {
		return "", errors.New("导出图片数据不完整")
	}
	return "data:" + typeName + ";base64," + base64.StdEncoding.EncodeToString(decoded), nil
}
