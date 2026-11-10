# Renderer Worker

独立 Chromium 渲染服务，入口为 `cmd/renderer`。

- `CHROME_PATH`：Chrome/Chromium 可执行文件路径，必填。
- `RENDERER_ADDR`：监听地址，默认 `127.0.0.1:8081`。
- `RENDERER_TOKEN`：可选内部 Bearer Token；生产环境必须与 API 配置一致。
- `POST /render/pdf`：接收 `{ html, width, height }`，返回 PDF。
- `GET /healthz`：进程健康检查。

API 配置 `RENDERER_URL` / `RENDERER_TOKEN` 后，PDF 导出会优先使用该进程；不可用时回退 Go PDF
生成器。PNG ZIP、PPTX、骑马钉和剪映草稿仍由 API 生成，视频画面/字幕由 Studio 浏览器合成。

启动：

```bash
CHROME_PATH="C:/Program Files/Google/Chrome/Application/chrome.exe" \
RENDERER_TOKEN="replace-with-random-token" \
go run ./cmd/renderer
```
