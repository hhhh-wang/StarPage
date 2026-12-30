# 部署入口

- 四个前端分别构建为 Site、Studio、Admin 和 Org Admin。Site 可使用 Nuxt SSR，静态资源可接 CDN。平台和机构后台使用独立站点、认证与权限，平台后台启用动态验证和审计。
- 先用迁移角色执行 `cmd/migrate`。API 使用 `NOSUPERUSER NOBYPASSRLS` 运行角色。发布前按[数据库说明](../db/README.md)在隔离库验证旧数据升级和回滚边界。
- 启用 `EXTERNAL_WORKER` 时由 `cmd/worker` 认领 PostgreSQL 任务，使用内部鉴权调用 API。内部代理应覆盖导出的 150 秒处理窗口和写响应时间。运营通知、发票通知和后台 CSV 导出由 API 后台处理。
- 文档与视频画面可在 API 本机或独立 `cmd/renderer` 使用 Chromium。正式 MP4 合成的 FFmpeg 依赖安装在 API 环境，需启用视频功能开关。浏览器录制的完成回执随 Studio 同步发布。详见[渲染器说明](../renderer/README.md)。
- 文件使用本地存储或对象存储代理。多实例部署需共享可持久访问的文件存储。通道与归档服务的配置、去重协议见[外部集成](../docs/architecture/EXTERNAL_INTEGRATIONS.md)。
- 通过健康检查及请求 ID 跟踪服务状态。验收同时覆盖登录、写入、任务结算和产物下载。
