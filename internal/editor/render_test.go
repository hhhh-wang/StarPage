package editor

import (
	"encoding/base64"
	"math"
	"strings"
	"testing"
)

func renderDocumentFixture() RenderRequest {
	return RenderRequest{Document: Document{SchemaVersion: 1, WorkID: "fixture-work", Revision: 7, Meta: Meta{Title: "原标题"}, Pages: []Page{{ID: "page", Ratio: "4:3", BackgroundColor: "#ffffff", Objects: []CanvasObject{
		{ID: "text", Type: "text", X: 20, Y: 30, Width: 300, Height: 120, ZIndex: 3, Visible: true, Props: map[string]any{"text": "<script>原作者文字</script>", "fontFamily": "KaiTi", "fontWeight": 600, "fontSize": 36, "vertical": true, "letterSpacing": 2}},
		{ID: "shape", Type: "shape", X: 500, Y: 400, Width: 150, Height: 100, ZIndex: 1, Visible: true, Rotation: 30, Props: map[string]any{"fill": "#010203", "borderRadius": 0}},
		{ID: "hidden", Type: "sticker", Width: 50, Height: 50, Visible: false, Props: map[string]any{"glyph": "隐藏字符"}},
	}}}}, Options: RenderOptions{Format: "pdf", Resolution: "1080p"}, Resources: map[string]string{}}
}

func TestRenderHTMLPreservesAuthorObjectsGeometryFontAndLayerOrder(t *testing.T) {
	request := renderDocumentFixture()
	result, err := RenderHTML(request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Pages[0].Width != 1080 || result.Pages[0].Height != 810 {
		t.Fatal("导出尺寸没有按文档比例计算")
	}
	for _, value := range []string{`left:20px;top:30px;width:300px;height:120px;`, `font-family:&quot;KaiTi&quot;`, `font-weight:600`, `writing-mode:vertical-rl`, `letter-spacing:2px`, `rotate(30deg)`, `border-radius:0px`, `&lt;script&gt;原作者文字&lt;/script&gt;`} {
		if !strings.Contains(result.HTML, value) {
			t.Fatal("作者属性没有完整呈现", value)
		}
	}
	if strings.Index(result.HTML, `data-object="shape"`) > strings.Index(result.HTML, `data-object="text"`) || strings.Contains(result.HTML, "隐藏字符") || strings.Contains(result.HTML, "<script>原作者文字") {
		t.Fatal("图层顺序、可见性或文字转义错误")
	}
	if request.Document.Pages[0].Objects[0].Props["fontFamily"] != "KaiTi" || request.Document.Revision != 7 {
		t.Fatal("渲染修改了原文档")
	}
}

func TestRenderHTMLRejectsMissingImageUnsafeStylesAndUnsupportedOptions(t *testing.T) {
	request := renderDocumentFixture()
	request.Document.Pages[0].Objects = append(request.Document.Pages[0].Objects, CanvasObject{ID: "image", Type: "image", Visible: true, Width: 100, Height: 100, Props: map[string]any{"src": "https://image.invalid/owned.png"}})
	if _, err := RenderHTML(request); err == nil {
		t.Fatal("缺失图片仍生成成功文档")
	}
	request.Resources["https://image.invalid/owned.png"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("fixture bytes"))
	if _, err := RenderHTML(request); err != nil {
		t.Fatal("已准备的资源不能进入渲染", err)
	}
	request.Document.Pages[0].Objects[0].Props["fontFamily"] = `KaiTi";background:url(https://private.invalid)`
	if _, err := RenderHTML(request); err == nil {
		t.Fatal("字体属性可注入样式")
	}
	request = renderDocumentFixture()
	request.Document.Pages[0].Objects[0].Props["fontSize"] = math.Inf(1)
	if _, err := RenderHTML(request); err == nil {
		t.Fatal("非有限数字进入渲染")
	}
	request = renderDocumentFixture()
	request.Options.IncludeAudio = true
	if _, err := RenderHTML(request); err == nil {
		t.Fatal("静态 PDF 伪称含音轨")
	}
	request = renderDocumentFixture()
	request.Options.Resolution = "unknown"
	if _, err := RenderHTML(request); err == nil {
		t.Fatal("未知分辨率被忽略")
	}
}
