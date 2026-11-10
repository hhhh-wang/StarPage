# 项目结构说明

## 目录原则

- 根目录是唯一代码入口，不再建立互相独立的 `frontend/`、`backend/`。
- Go 业务代码放在根目录的 `cmd/`、`internal/`。
- 前端代码统一放在 `web/`，但按应用拆分，避免管理端和用户端共享权限边界。
- 导出渲染属于独立运行时，放在 `renderer/`，由队列调用。
- 文档、迁移、OpenAPI 契约和部署文件保持在根目录，便于统一版本管理。

## 应用划分

| 应用 | 路径 | 目标 |
|---|---|---|
| 公共站 | `web/apps/site` | SEO、广场、阅读、博客、会员、教育公开页 |
| 创作台 | `web/apps/studio` | 工作台、绘本、视频、卡牌、AI 工具 |
| 平台后台 | `web/apps/admin` | 审核、财务、模型、CMS、用户和系统管理 |
| 机构后台 | `web/apps/org-admin` | 学校/机构师生、课程、配额和学情，独立构建与独立令牌 |

## 后端进程

| 进程 | 入口 | 职责 |
|---|---|---|
| API | `cmd/api` | HTTP API、认证、查询与业务执行；`EXTERNAL_WORKER=true` 时关闭进程内 AI 任务执行器 |
| Worker | `cmd/worker` | 从 PostgreSQL 任务表认领任务，通过内部鉴权调用 API 执行业务；支持租约、重试和死信 |
| Renderer | `cmd/renderer` | 独立 headless Chromium PDF 渲染；PNG/PPTX/剪映草稿仍由 API 和 Studio 完成 |
| Backup | `cmd/backup` | `pg_dump`/`pg_restore`、上传目录归档、校验和可选对象存储签名 URL 传输 |
| Migration | `cmd/migrate` | 按领域执行 `db/migrations`，记录 `schema_migrations` |

## 开发边界

- 生产启用 `EXTERNAL_WORKER=true` 后，API 不直接执行长耗时 AI 任务；外部 Worker 通过租约认领任务。
- Worker 不直接暴露公网 HTTP。
- Renderer 只接受内部鉴权请求，不持有用户会话、计费或业务数据。
- 管理后台 API 与用户 API 分路由、分权限、分日志。
- 机构后台 API 必须带租户上下文，所有查询自动按 `organization_id` 约束。
- 公开阅读页只读已发布快照，不读草稿表。

补充说明：

- `web/apps/org-admin` 现已具备可运行的 Vite 应用，本地端口 `5182`。
- 当前 API 在配置 `DATABASE_URL` 后使用 `application_state` 版本化快照持久化业务状态，
  并在重启时恢复；迁移执行器提供完整领域表。生产化时仍需用按领域拆分的 repository
  替换快照桥接，并验证多实例事务与并发写入。
