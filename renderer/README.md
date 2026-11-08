# Renderer Worker

独立导出与视频渲染 Worker。

计划能力：

- Playwright/Chromium 渲染页面为高清 PNG、PDF。
- PptxGenJS 生成 PPTX。
- FFmpeg 合成动画和 MP4。
- 生成剪映草稿和素材包。

该进程不处理用户认证和计费，只消费渲染任务并回写产物。
