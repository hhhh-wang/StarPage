# 文档渲染与视频合成

独立 Chromium 渲染服务，入口为 `cmd/renderer`。

- `CHROME_PATH`：Chrome/Chromium 可执行文件路径，必填。
- `RENDERER_ADDR`：监听地址，默认 `127.0.0.1:8081`。
- `RENDERER_TOKEN`：可选内部 Bearer Token；生产环境必须与 API 配置一致。
- `POST /render/document` 返回逐页 PNG 和按导出选项生成的 PDF。请求类型为 `internal/editor` 中的 `RenderRequest`，包含版本化文档、资源及选项。
- `POST /render/pdf` 接收相同结构，限 PDF 和骑马钉格式，返回 PDF 文件。
- `GET /healthz`：进程健康检查。

从仓库根目录安装工作区依赖并设置 `CHROME_PATH`。默认使用 `node` 和 `renderer/src/render-document.mjs`，可通过 `RENDERER_NODE_PATH`、`RENDERER_WORKER_PATH` 和 `RENDERER_FONT_DIRECTORY` 指定运行环境。

API 设置 `RENDERER_URL` 时调用独立进程，否则可使用本地文档 Worker。缺失字体、素材损坏、渲染失败或页面尺寸不符都会导致本次导出失败。

独立渲染进程使用以下命令启动。

```bash
go run ./cmd/renderer
```

## 服务端视频

1. 在 API 运行环境设置 `FFMPEG_PATH` 指向支持 libx264、AAC、zoompan 和滤镜文件输入的 FFmpeg。使用本地画面渲染时配置 Node、Playwright、`CHROME_PATH` 和作品字体。使用独立渲染时配置 `RENDERER_URL`、内部鉴权及对应的私网主机白名单。
2. 检查平台功能开关 `export.video` 及用户范围。初始化已有库时保留原开关值。即使使用独立的 `cmd/worker` 认领任务，运行 FFmpeg 的仍是 API 进程。
3. 在 Studio 的视频项目保存镜头并选择 720p 或 1080p，可选本人审核通过的 WAV、MP3 或 M4A 作为整片旁白和配乐。旁白从封面结束后开始，配乐循环到片尾。音轨每条最多 16 MiB，画面资源合计最多 48 MiB，画面与音轨合计最多 64 MiB。
4. 提交时冻结项目与音轨引用。最多 200 个画面，含可选的 2.4 秒封面。输出为 25 fps H.264 MP4，选择音轨时包含 48 kHz AAC。成片最大 128 MiB，成功后可在任务中心下载，保留 7 天。缺失素材、无效音轨或渲染失败会记录错误。

免费账号每滚动 24 小时 1 次，排队和运行时占位，成功提交成片才计次，失败或取消释放。会员不限次数。

浏览器兼容录制生成本机静音 MP4/WebM。票据有效时间为录制时长加 15 分钟，同版本重录时可续用原票据。首选编码器返回空文件时，若有可用的备用编码且票据时间足够，工作台复用同一份素材和票据自动重录 1 次。停止或两次结果均为空时不提交完成回执。

工作台收到匹配的完成回执后下载文件。确认遇到断网、限流、超时或回执缺失时，本页暂存成片，可重试确认。文件只存于页面内存，关闭或刷新页面后需要重新录制。已完成票据可在 24 小时内重复确认。旧版工作台需同步升级以提交完成回执。

## 隔离验证

先准备独立 PostgreSQL 16 测试库，在测试进程设置 `STARPAGE_TEST_DATABASE_URL`、`STARPAGE_TEST_CHROME_PATH`、`STARPAGE_TEST_FFMPEG_PATH`，按需设置 `STARPAGE_TEST_NODE_PATH`。以下用例分别验证实际编码、重启与下载，以及渲染失败和票据恢复。使用 `-v` 检查依赖缺失导致的跳过。

```bash
go test -count=1 -v ./internal/app -run TestPostgresVideoExportMP4AfterCancelAndRestart
go test -count=1 -v ./internal/platform/httpserver -run TestPostgresHTTPVideoExportFailureAndTicketRecovery
```
