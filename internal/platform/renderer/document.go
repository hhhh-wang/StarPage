package renderer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/platform/upstream"
)

type DocumentWorker struct {
	ChromePath    string
	NodePath      string
	ScriptPath    string
	FontDirectory string
	Timeout       time.Duration
}

type DocumentClient struct {
	URL          string
	Token        string
	PrivateHosts []string
	Local        DocumentWorker
}

var _ editor.DocumentRenderer = (*DocumentWorker)(nil)
var _ editor.DocumentRenderer = (*DocumentClient)(nil)

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(value []byte) (int, error) {
	if b.Len()+len(value) > b.limit {
		return 0, errors.New("renderer output limit exceeded")
	}
	return b.Buffer.Write(value)
}

func (worker *DocumentWorker) RenderDocument(ctx context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
	layout, err := editor.RenderHTML(request)
	if err != nil {
		return nil, err
	}
	if worker == nil || worker.ChromePath == "" {
		return nil, errors.New("正式导出尚未配置 Chromium 渲染器")
	}
	script := worker.ScriptPath
	if script == "" {
		script = filepath.Join("renderer", "src", "render-document.mjs")
	}
	script, err = filepath.Abs(script)
	if err != nil {
		return nil, errors.New("渲染 Worker 路径无效")
	}
	if info, err := os.Stat(script); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("正式导出尚未安装渲染 Worker")
	}
	node := worker.NodePath
	if node == "" {
		node = "node"
	}
	timeout := worker.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	directory, err := os.MkdirTemp("", "starpage-document-render-")
	if err != nil {
		return nil, errors.New("渲染临时目录不可用")
	}
	defer os.RemoveAll(directory)
	payload, err := json.Marshal(struct {
		*editor.RenderLayout
		PDF     bool `json:"pdf"`
		Booklet bool `json:"booklet"`
	}{layout, request.Options.Format == "pdf" || request.Options.Format == "saddle", request.Options.Format == "saddle"})
	if err != nil {
		return nil, errors.New("渲染文档编码失败")
	}
	command := exec.CommandContext(ctx, node, script)
	hideWindow(command)
	command.Stdin = bytes.NewReader(payload)
	command.Env = append(os.Environ(), "CHROME_PATH="+worker.ChromePath, "RENDERER_FONT_DIRECTORY="+worker.FontDirectory, "RENDERER_CANCEL_FILE="+filepath.Join(directory, "cancel"))
	command.Cancel = func() error { return os.WriteFile(filepath.Join(directory, "cancel"), []byte("cancel"), 0o600) }
	command.WaitDelay = 5 * time.Second
	output := &boundedBuffer{limit: 192 << 20}
	command.Stdout = output
	command.Stderr = &boundedBuffer{limit: 128 << 10}
	err = command.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var response struct {
		editor.RenderResult
		Error string `json:"error"`
	}
	if decodeErr := json.Unmarshal(output.Bytes(), &response); decodeErr != nil {
		return nil, errors.New("渲染 Worker 响应不完整")
	}
	if err != nil || response.Error != "" {
		switch response.Error {
		case "render-font-unavailable":
			return nil, errors.New("渲染环境缺少作品所选字体，请配置字体后重新导出")
		case "render-media-invalid":
			return nil, errors.New("作品图片无法解码，请检查素材后重新导出")
		case "render-size-limit":
			return nil, errors.New("导出页面或资源超过渲染上限，请降低分辨率或拆分作品")
		default:
			return nil, errors.New("正式文档渲染失败，请核对渲染配置后重试")
		}
	}
	if err := ValidateResult(request, &response.RenderResult); err != nil {
		return nil, err
	}
	return &response.RenderResult, nil
}

func (client *DocumentClient) RenderDocument(ctx context.Context, request editor.RenderRequest) (*editor.RenderResult, error) {
	if client == nil {
		return nil, errors.New("文档渲染器不可用")
	}
	if strings.TrimSpace(client.URL) == "" {
		return client.Local.RenderDocument(ctx, request)
	}
	endpoint := strings.TrimRight(client.URL, "/") + "/render/document"
	target, err := url.Parse(endpoint)
	if err != nil || (upstream.Policy{PrivateHosts: client.PrivateHosts}).CheckURL(target) != nil {
		return nil, errors.New("文档渲染器地址未被允许")
	}
	body, err := json.Marshal(request)
	if err != nil || len(body) > 64<<20 {
		return nil, errors.New("渲染请求无法编码或超过大小限制")
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("文档渲染器请求无效")
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "application/json")
	httpRequest.Header.Set("X-Request-ID", request.RequestID)
	httpRequest.Header.Set("Idempotency-Key", request.JobID)
	if client.Token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+client.Token)
	}
	transport := upstream.NewClient(client.PrivateHosts, 120*time.Second)
	defer transport.CloseIdleConnections()
	response, err := transport.Do(httpRequest)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("文档渲染器暂时无法连接")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("文档渲染器未返回成功产物")
	}
	encoded, err := io.ReadAll(io.LimitReader(response.Body, (192<<20)+1))
	if err != nil || len(encoded) > 192<<20 {
		return nil, errors.New("文档渲染器响应不完整或过大")
	}
	var result editor.RenderResult
	if json.Unmarshal(encoded, &result) != nil {
		return nil, errors.New("文档渲染器产物格式无效")
	}
	if err := ValidateResult(request, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
