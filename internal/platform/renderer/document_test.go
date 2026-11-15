package renderer

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
)

func rendererFixture() editor.RenderRequest {
	var body bytes.Buffer
	image := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			image.Set(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	_ = png.Encode(&body, image)
	request := editor.RenderRequest{JobID: "render-fixture-job", RequestID: "original-render-request", Document: editor.Document{SchemaVersion: 1, WorkID: "fixture-work", Revision: 8, Meta: editor.Meta{Title: "真实画布与作者字体"}, Pages: []editor.Page{
		{ID: "first", Ratio: "4:3", BackgroundColor: "#ffffff", Objects: []editor.CanvasObject{
			{ID: "image", Type: "image", X: 340, Y: 160, Width: 240, Height: 180, ZIndex: 1, Visible: true, Props: map[string]any{"src": "owned-image", "objectFit": "fill"}},
			{ID: "text", Type: "text", X: 40, Y: 70, Width: 500, Height: 100, ZIndex: 2, Visible: true, Props: map[string]any{"text": "星页 0123456789", "fontFamily": "Microsoft YaHei", "fontSize": 42, "fontWeight": 600}},
			{ID: "shape", Type: "shape", X: 750, Y: 650, Width: 100, Height: 100, ZIndex: 1, Visible: true, Props: map[string]any{"fill": "#0000ff", "borderRadius": 0}},
			{ID: "hidden", Type: "shape", X: 10, Y: 10, Width: 100, Height: 100, Visible: false, Props: map[string]any{"fill": "#ff0000"}},
		}},
		{ID: "second", Ratio: "1:1", BackgroundColor: "#fff8ee", Objects: []editor.CanvasObject{{ID: "author-font", Type: "text", X: 60, Y: 80, Width: 800, Height: 200, Visible: true, Props: map[string]any{"text": "保留原作者楷体", "fontFamily": "KaiTi", "fontSize": 60}}}},
	}}, Options: editor.RenderOptions{Format: "pdf", Resolution: "1080p"}, Resources: map[string]string{"owned-image": "data:image/png;base64," + base64.StdEncoding.EncodeToString(body.Bytes())}}
	return request
}

func actualWorker(t *testing.T) *DocumentWorker {
	t.Helper()
	chrome := os.Getenv("STARPAGE_TEST_CHROME_PATH")
	if chrome == "" {
		t.Skip("STARPAGE_TEST_CHROME_PATH not set; real Chromium export not executed")
	}
	script, err := filepath.Abs("../../../renderer/src/render-document.mjs")
	if err != nil {
		t.Fatal(err)
	}
	return &DocumentWorker{ChromePath: chrome, NodePath: os.Getenv("STARPAGE_TEST_NODE_PATH"), ScriptPath: script, Timeout: 60 * time.Second}
}

func TestDocumentRendererActualGeometryImagesFontsAndPDF(t *testing.T) {
	worker := actualWorker(t)
	request := rendererFixture()
	result, err := worker.RenderDocument(context.Background(), request)
	if err != nil {
		t.Fatal("真实文档渲染失败", err)
	}
	if len(result.Pages) != 2 || !bytes.HasPrefix(result.PDF, []byte("%PDF-")) {
		t.Fatal("正式产物缺少页面或 PDF")
	}
	first, err := png.Decode(bytes.NewReader(result.Pages[0].PNG))
	if err != nil {
		t.Fatal(err)
	}
	for _, position := range []struct {
		x, y  int
		color color.RGBA
	}{{350, 170, color.RGBA{R: 255, A: 255}}, {690, 600, color.RGBA{B: 255, A: 255}}, {20, 20, color.RGBA{R: 255, G: 255, B: 255, A: 255}}} {
		actual := color.RGBAModel.Convert(first.At(position.x, position.y)).(color.RGBA)
		if actual != position.color {
			t.Fatal("实际图片位置、形状或隐藏图层错误", position.x, position.y, actual)
		}
	}
	if output := os.Getenv("STARPAGE_RENDERER_TEST_OUTPUT"); output != "" {
		if err := os.MkdirAll(output, 0o750); err != nil {
			t.Fatal(err)
		}
		for index, page := range result.Pages {
			if err := os.WriteFile(filepath.Join(output, []string{"document-layout.png", "document-author-font.png"}[index]), page.PNG, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(output, "document-layout.pdf"), result.PDF, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDocumentRendererMissingFontAndCorruptMediaFail(t *testing.T) {
	worker := actualWorker(t)
	request := rendererFixture()
	request.Document.Pages = request.Document.Pages[:1]
	request.Document.Pages[0].Objects[1].Props["fontFamily"] = "StarPage Missing Fixture Font"
	if _, err := worker.RenderDocument(context.Background(), request); err == nil || !strings.Contains(err.Error(), "字体") {
		t.Fatal("缺失作者字体被静默替换", err)
	}
	request = rendererFixture()
	request.Document.Pages = request.Document.Pages[:1]
	request.Resources["owned-image"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("invalid-image-fixture"))
	if _, err := worker.RenderDocument(context.Background(), request); err == nil {
		t.Fatal("损坏图片仍导出成功")
	}
}

func TestDocumentRendererCancellationStopsOwnedWorker(t *testing.T) {
	worker := actualWorker(t)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := worker.RenderDocument(ctx, rendererFixture()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("渲染没有响应取消", err)
	}
	if time.Since(started) > 8*time.Second {
		t.Fatal("取消后渲染进程没有及时退出")
	}
}

type fixtureRenderer struct {
	result  *editor.RenderResult
	request editor.RenderRequest
}

func (renderer *fixtureRenderer) RenderDocument(_ context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
	renderer.request = request
	return renderer.result, nil
}

func TestDocumentRendererHandlerRejectsUnstructuredInputAndUnauthorizedCalls(t *testing.T) {
	fixture := &fixtureRenderer{}
	handler := NewHandler("fixture-credential", fixture, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := httptest.NewRequest(http.MethodPost, "/render/document", strings.NewReader(`{"html":"<img src=file:///private>"}`))
	request.Header.Set("Authorization", "Bearer fixture-credential")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatal("渲染器仍接受原始 HTML", response.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/render/document", strings.NewReader(`{}`))
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatal("未授权请求进入渲染器")
	}
}

func TestDocumentRendererClientPreservesStructuredRequestAndDoesNotLeakUpstreamErrors(t *testing.T) {
	request := rendererFixture()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var captured editor.RenderRequest
		if json.NewDecoder(r.Body).Decode(&captured) != nil || captured.Document.Revision != 8 || r.Header.Get("X-Request-ID") != request.RequestID || r.Header.Get("Idempotency-Key") != request.JobID {
			t.Error("原文档或原请求身份丢失")
		}
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "private-upstream-sentinel")
	}))
	defer fixture.Close()
	client := &DocumentClient{URL: fixture.URL}
	if _, err := client.RenderDocument(context.Background(), request); err == nil {
		t.Fatal("默认配置允许本机渲染上游")
	}
	client.PrivateHosts = []string{"127.0.0.1"}
	if _, err := client.RenderDocument(context.Background(), request); err == nil || strings.Contains(err.Error(), "private-upstream-sentinel") || strings.Contains(err.Error(), fixture.URL) {
		t.Fatal("错误暴露了上游信息", err)
	}
}
