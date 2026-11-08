# 艾绘代码地图

> 版本：v1.0  
> 目标：把功能 ID 映射到前端入口、API、Go 包、数据库、异步任务和后台页面。  
> 原则：单仓库、前后端同仓、按运行时分层，不建立顶层 `frontend/`、`backend/` 目录。

## 1. 顶层结构

```text
starpage/
├─ cmd/
│  ├─ api/                       Go API 进程入口
│  └─ worker/                    Go 异步任务进程入口
├─ internal/
│  ├─ identity/                  账号、认证、角色、租户成员
│  ├─ content/                   书本、作品、系列、页面元数据
│  ├─ editor/                    编辑器文档、保存、版本、发布快照
│  ├─ video/                     视频创作流程与镜头
│  ├─ cards/                     卡牌主题、套组、卡牌
│  ├─ ai/                        模型能力、供应商、任务、提示词
│  ├─ media/                     上传、COS、图像处理、素材
│  ├─ community/                 广场、点赞、收藏、举报
│  ├─ billing/                   积分、会员、订单、支付、发票
│  ├─ cms/                       博客、活动、公告、Banner、FAQ
│  ├─ education/                 课程、班级、机构、师生
│  ├─ admin/                     平台后台用例和权限
│  ├─ orgadmin/                  学校/机构后台用例
│  └─ platform/                  配置、日志、审计、HTTP、任务基础
├─ web/
│  ├─ apps/
│  │  ├─ site/                   公共门户、广场、阅读、博客
│  │  ├─ studio/                 工作台、创作向导、编辑器
│  │  ├─ admin/                  平台运营后台
│  │  └─ org-admin/              学校/机构后台（预留）
│  └─ packages/
│     ├─ ui/                     共享设计令牌和组件
│     ├─ api-client/             OpenAPI 生成客户端
│     └─ document-schema/        书本和画布 JSON Schema
├─ renderer/                     Playwright/FFmpeg 导出渲染 Worker
├─ api/openapi/                  OpenAPI 契约
├─ db/migrations/                PostgreSQL 迁移
├─ docs/
│  ├─ product/FEATURE_CATALOG.md
│  └─ architecture/CODE_MAP.md
├─ deploy/                       Nginx、部署模板、环境说明
├─ scripts/                      开发与发布脚本
├─ go.mod
├─ package.json
├─ pnpm-workspace.yaml
├─ docker-compose.yml
├─ Taskfile.yml
└─ README.md
```

## 2. 前端入口边界

| 入口 | 用户 | 职责 | 部署建议 |
|---|---|---|---|
| `web/apps/site` | 访客、用户 | 首页、广场、阅读、系列、博客、活动、会员、教育公开页 | Nuxt SSR，独立部署或 CDN + Node |
| `web/apps/studio` | 用户、会员、机构成员 | 工作台、作品、四步向导、绘本编辑器、视频、卡牌、AI 工具 | Vite SPA，静态资源部署 |
| `web/apps/admin` | 平台运营、审核、财务、系统管理员 | 平台后台；不得混入普通用户路由 | 独立域名/子域、独立构建、严格鉴权 |
| `web/apps/org-admin` | 学校/机构管理员、教师 | 机构配置、班级、课程、配额、学情 | 后续独立构建，预留 |

`web/apps/admin` 与 `web/apps/studio` 必须独立打包。它们可以共享 `web/packages/ui` 和 `web/packages/api-client`，但不能共享登录态存储策略或权限路由表。

## 3. API 分区

| 前缀 | 用途 | 鉴权 |
|---|---|---|
| `/api/v1/auth/*` | 注册、登录、刷新、绑定、注销 | 公共/短期凭证 |
| `/api/v1/*` | 普通用户与创作者 API | 用户 Token |
| `/api/public/v1/*` | 广场、作品阅读、博客、活动、课程 | 可匿名 |
| `/api/admin/v1/*` | 平台管理后台 API | 管理员 Token + 2FA + RBAC |
| `/api/org/v1/*` | 学校/机构后台 API | 机构 Token + 租户范围 |
| `/webhooks/*` | 支付、AI 供应商、审核回调 | 签名验证 + 幂等 |
| `/healthz` | 进程健康 | 内网/公开探针 |

所有管理端接口必须明确带 `/admin` 或 `/org` 前缀，禁止与用户接口混在同一路由组。

## 4. 功能域映射

| 功能范围 | 前端入口与路由 | API | Go 包 | 主要数据表 | 异步任务 |
|---|---|---|---|---|---|
| PUB-001~014 公共门户 | `site: /, /square, /blog, /membership, /activity` | `/api/public/v1/content/*` | `internal/cms` + `internal/content` | `cms_pages`, `banners`, `articles`, `activities` | 无 |
| AUTH-001~018 账号身份 | `site/studio/admin/org-admin: /login, /profile` | `/api/v1/auth/*`, `/api/v1/me/*` | `internal/identity` | `users`, `identities`, `sessions`, `roles`, `user_roles`, `organizations`, `org_members` | `sms.send`, `session.cleanup` |
| WORK-001~020 工作台 | `studio: /, /works, /works/:type` | `/api/v1/works/*` | `internal/content` + `internal/media` | `works`, `work_versions`, `assets`, `series`, `series_items` | `asset.scan`, `work.thumbnail` |
| BOOK-001~020 绘本主线 | `studio: /create/book/*`, `/works/:id/book` | `/api/v1/books/*`, `/api/v1/generation/*` | `internal/content` + `internal/editor` + `internal/ai` | `books`, `book_pages`, `book_characters`, `generation_jobs` | `ai.story`, `ai.storyboard`, `ai.scene` |
| EDIT-001~030 编辑器 | `studio: /editor/:workId` | `/api/v1/editor/*`, `/api/v1/assets/*` | `internal/editor` + `internal/media` | `editor_documents`, `editor_revisions`, `book_pages`, `page_audio` | `editor.snapshot`, `tts.synthesize`, `render.preview` |
| VIDEO-001~014 视频创作 | `studio: /create/video/*`, `/works/:id/video` | `/api/v1/videos/*` | `internal/video` + `internal/ai` | `video_projects`, `video_shots`, `video_tracks` | `ai.video`, `render.video` |
| ROLE-001~008 角色创作 | `studio: /roles`, `/roles/new` | `/api/v1/roles/*` | `internal/content` + `internal/ai` | `characters`, `character_assets`, `character_versions` | `ai.character` |
| CARD-001~011 卡牌工坊 | `studio: /cards/*` | `/api/v1/cards/*` | `internal/cards` | `card_themes`, `card_sets`, `cards`, `card_stats` | `ai.card` |
| TOOL-001~018 AI 工具 | `studio: /tools/*` | `/api/v1/tools/*` | `internal/ai` + `internal/media` | `tool_runs`, `generation_jobs`, `assets`, `tool_presets` | `ai.text`, `ai.image`, `ai.video`, `ai.audio`, `ai.voice`, `ai.moderation` |
| EXPORT-001~012 导出交付 | `studio: /editor/:id/export`, `/editor/:id/animation` | `/api/v1/exports/*` | `internal/editor` + `internal/media` + `renderer` | `export_jobs`, `export_artifacts`, `print_orders`, `notary_records` | `render.pdf`, `render.ppt`, `render.capcut`, `render.video` |
| COMM-001~020 社区阅读 | `site: /square, /book/:id, /series/:id` | `/api/public/v1/community/*` | `internal/community` | `publications`, `publication_pages`, `likes`, `favorites`, `reports`, `view_events` | `community.counter`, `moderation.publish` |
| BILL-001~020 商业化 | `site: /membership`, `studio: /billing/*` | `/api/v1/billing/*`, `/webhooks/payment/*` | `internal/billing` | `point_accounts`, `point_ledger`, `plans`, `subscriptions`, `entitlements`, `orders`, `payments`, `invoices`, `invites` | `billing.grant`, `billing.expire`, `billing.reconcile` |
| CMS-001~013 内容运营 | `site: /blog, /activity`; `admin: /cms/*` | `/api/public/v1/cms/*`, `/api/admin/v1/cms/*` | `internal/cms` + `internal/admin` | `articles`, `activities`, `banners`, `notices`, `faqs` | `cms.publish` |
| KID-001~009 儿童模式 | `site: /kids/*` | `/api/public/v1/kids/*`, `/api/v1/kids/*` | `internal/identity` + `internal/content` + `internal/ai` | `kid_profiles`, `content_policies`, `kids_tool_runs` | `moderation.kids` |
| EDU-001~020 教育平台 | `site: /edu/*`; `org-admin: /*` | `/api/public/v1/edu/*`, `/api/org/v1/*` | `internal/education` + `internal/orgadmin` | `courses`, `lessons`, `classes`, `enrollments`, `assignments`, `submissions`, `schools` | `education.progress`, `education.report` |
| ADMIN-001~040 平台后台 | `admin: /admin/*` | `/api/admin/v1/*` | `internal/admin` | `admins`, `admin_roles`, `audit_logs`, `feature_flags` | `admin.export`, `admin.reconcile` |
| ORG-001~012 机构后台 | `org-admin: /org/*` | `/api/org/v1/*` | `internal/orgadmin` + `internal/education` | `organizations`, `org_members`, `org_quotas`, `org_audit_logs` | `org.import`, `org.report` |
| SYS-001~022 平台基础 | 全站 | 全站 | `internal/platform` + 各域 | `outbox_events`, `idempotency_keys`, `audit_logs` | `outbox.dispatch`, `cleanup`, `reconcile` |
| EXT-001~014 外部集成 | 全站 | `/webhooks/*` | `internal/platform/integrations` | `integration_configs`, `webhook_events` | 各外部任务 |

## 5. 后端模块依赖规则

```text
platform  <- 所有模块可依赖基础库
identity  <- content / editor / billing / community / education / admin
content   <- editor / community
editor    <- video / cards / export
ai        <- content / editor / video / cards
billing   <- content / ai / community / education
admin     <- 读取各域，但不直接跨域写表
orgadmin  <- education / billing / content
```

约束：

- 不允许 `content` 直接写 `billing` 表。
- 不允许 `admin` 直接修改业务表，必须调用对应领域用例。
- 所有跨域异步事件通过 outbox 和队列传递，禁止在 HTTP 请求里串联长任务。
- 任何生成任务都必须先经过 `billing` 预扣，再由 `ai` 执行，最后由回调或 worker 结算。
- 所有公开作品从 `publications` 读取，不能直接读编辑器草稿。

## 6. 核心数据表分组

| 分组 | 表 |
|---|---|
| 身份 | `users`, `identities`, `sessions`, `roles`, `user_roles`, `organizations`, `org_members` |
| 内容 | `works`, `books`, `book_pages`, `book_characters`, `series`, `series_items` |
| 编辑器 | `editor_documents`, `editor_revisions`, `page_audio`, `canvas_snapshots` |
| 媒体 | `assets`, `asset_variants`, `uploads`, `media_quota` |
| AI | `ai_providers`, `ai_models`, `prompt_templates`, `generation_jobs`, `job_attempts`, `usage_records` |
| 商业化 | `point_accounts`, `point_ledger`, `plans`, `plan_entitlements`, `subscriptions`, `orders`, `payments`, `invoices`, `invites` |
| 社区 | `publications`, `publication_pages`, `likes`, `favorites`, `reports`, `view_events` |
| 教育 | `schools`, `courses`, `lessons`, `classes`, `class_members`, `assignments`, `submissions` |
| 运营 | `articles`, `activities`, `banners`, `notices`, `faqs`, `feature_flags` |
| 管理 | `admins`, `admin_roles`, `admin_role_bindings`, `audit_logs`, `webhook_events` |

## 7. 管理后台路由预留

| 路由 | 页面 | 所属 API |
|---|---|---|
| `/admin/login` | 管理员登录/2FA | `/api/admin/v1/auth/*` |
| `/admin/dashboard` | 运营仪表盘 | `/api/admin/v1/dashboard` |
| `/admin/users` | 用户与会员 | `/api/admin/v1/users/*` |
| `/admin/works` | 作品与审核 | `/api/admin/v1/works/*` |
| `/admin/reviews` | 内容审核队列 | `/api/admin/v1/reviews/*` |
| `/admin/reports` | 举报处理 | `/api/admin/v1/reports/*` |
| `/admin/billing` | 积分、订单、退款、发票 | `/api/admin/v1/billing/*` |
| `/admin/plans` | 套餐、权益、价格目录 | `/api/admin/v1/plans/*` |
| `/admin/ai` | 供应商、模型、渠道、提示词 | `/api/admin/v1/ai/*` |
| `/admin/jobs` | 生成任务和失败重试 | `/api/admin/v1/jobs/*` |
| `/admin/cms` | 博客、公告、Banner、FAQ | `/api/admin/v1/cms/*` |
| `/admin/activities` | 活动、报名、赛事 | `/api/admin/v1/activities/*` |
| `/admin/education` | 课程、学校、师生 | `/api/admin/v1/education/*` |
| `/admin/system` | 配置、开关、审计、导出 | `/api/admin/v1/system/*` |
| `/org/dashboard` | 机构概览 | `/api/org/v1/dashboard` |
| `/org/members` | 教师、学生、班级 | `/api/org/v1/members/*` |
| `/org/courses` | 课程、作业、点评 | `/api/org/v1/courses/*` |
| `/org/works` | 校内作品与展示 | `/api/org/v1/works/*` |
| `/org/quota` | 积分与配额 | `/api/org/v1/quota/*` |
| `/org/settings` | 机构设置与审计 | `/api/org/v1/settings/*` |

## 8. 代码地图维护规则

- 新增功能必须先获得 `FEATURE_CATALOG.md` 中的功能 ID。
- 新增 API 必须同时更新 `api/openapi/openapi.yaml`。
- 新增后台能力必须同时有 `admin` 或 `org` 的 Go 用例、前端页面和权限项。
- 新增长任务必须定义队列名、重试规则、幂等键和积分策略。
- 新增数据表必须通过 `db/migrations` 迁移，不允许手工改库。
- 修改公开作品读取路径时，必须同时检查社区阅读和导出快照。
