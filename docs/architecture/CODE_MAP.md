# 艾绘代码地图

> 版本：v1.0  
> 目标：把功能 ID 映射到前端入口、API、Go 包、数据库、异步任务和后台页面。  
> 原则：单仓库、前后端同仓、按运行时分层，不建立顶层 `frontend/`、`backend/` 目录。

## 1. 顶层结构

```text
starpage/
├─ cmd/
│  ├─ api/                       Go API 进程入口
│  ├─ worker/                    Go 持久任务 Worker 进程入口
│  ├─ renderer/                  独立 Chromium PDF 渲染进程入口
│  ├─ backup/                    数据库/上传目录备份恢复 CLI
│  └─ migrate/                   PostgreSQL 迁移执行器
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
│  └─ platform/                  配置、日志、审计、HTTP、数据库、Worker、Renderer、微信支付、备份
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
├─ renderer/                     渲染 Worker 说明与预留资源；执行入口为 cmd/renderer
├─ api/openapi/                  OpenAPI 契约
├─ db/migrations/                PostgreSQL 迁移
├─ cmd/migrate/                 PostgreSQL 迁移执行器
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
| PUB-001~014 公共门户 | `site: /, /square, /blog, /activities, /membership`, `server/routes/sitemap.xml.ts` | `/api/public/v1/content/*`, `/sitemap.xml` | `internal/cms` + `internal/content` | `cms_pages`, `banners`, `articles`, `activities` | sitemap 动态生成 |
| AUTH-001~018 账号身份 | `site/studio/admin/org-admin: /login, /profile` | `/api/v1/auth/*`, `/api/v1/me/*`, `/api/v1/me/sessions*` | `internal/identity` | `users`, `identities`, `sessions`, `roles`, `user_roles`, `organizations`, `org_members`, `account_deletion_requests` | `sms.send`, `session.cleanup`, 注销到期处理 |
| WORK-001~020 工作台 | `studio: /, /works, /works/:type, /favorites, /assets, /audio`；封面裁剪 `views/works/CoverCropModal.vue` | `/api/v1/works/*`, `/api/v1/media/*`, `/api/v1/media/favorites`, `/api/v1/media/assets/{assetID}/favorite`, `/api/v1/community/favorites` | `internal/content` + `internal/media` + `internal/community` | `works`, `work_versions`, `assets`, `asset_favorites`, `series`, `series_items`, `favorites` | `asset.scan`, `work.thumbnail`, 浏览器封面裁剪 |
| BOOK-001~020 绘本主线 | `studio: /create/book/*`, `/works/:id/book` | `/api/v1/books/*`, `/api/v1/generation/*` | `internal/content` + `internal/editor` + `internal/ai` | `books`, `book_pages`, `book_characters`, `generation_jobs` | `ai.story`, `ai.storyboard`, `ai.scene` |
| EDIT-001~030 编辑器 | `studio: /editor/:workId` | `/api/v1/editor/*`, `/api/v1/works/{workID}/versions*`, `/api/v1/assets/*` | `internal/editor` + `internal/media` | `editor_documents`, `editor_revisions`, `book_pages`, `page_audio` | `editor.snapshot`, 版本差异对比, `tts.synthesize`, `render.preview` |
| VIDEO-001~014 视频创作 | `studio: /create/video/:id` | `/api/v1/videos`, `/api/v1/works/{workID}/video/*` | `internal/video` + `internal/ai` | `video_projects`, `video_shots`, `video_exports` | `ai.video`（脚本/分镜/镜头），浏览器 WebM/MP4 合成 |
| ROLE-001~008 角色创作 | `studio: /roles`, `/roles/new` | `/api/v1/characters*`, `/api/v1/catalog/character-motion` | `internal/content` + `internal/ai` | `characters`, `character_assets`, `character_versions` | `ai.character`, 角色版本与动作/表情一致性 |
| CARD-001~011 卡牌工坊 | `studio: /cards/:id`; `admin: /ai` | `/api/v1/cards/*`, `/api/v1/catalog/card-themes`, `/api/admin/v1/card-themes*` | `internal/cards` | `card_themes`, `card_sets`, `cards` | `ai.card` 卡面主图, 主题模板版本管理 |
| TOOL-001~018 AI 工具 | `studio: /tools/*, /audio, /editor/:workId` | `/api/v1/tools/*`, `/api/v1/jobs/estimate`, `/api/v1/works/{workID}/pages/{pageID}/tts` | `internal/ai` + `internal/media` | `tool_runs`, `generation_jobs`, `assets`, `tool_presets` | `ai.text`, `ai.image`, `ai.video`, `ai.audio`, `ai.voice`, `ai.moderation`；TTS 供应商/本地降级音轨写入媒体资产 |
| EXPORT-001~012 导出交付 | `studio: /editor/:id/export`, `/works` → 数字存证/实体书; `site: /notary/:certificateNo` | `/api/v1/exports/*`, `/api/v1/works/{workID}/notary*`, `/api/v1/print/*`, `/api/public/v1/notary/*`, `cmd/renderer /render/pdf` | `internal/editor` + `internal/media` + `internal/notary` + `internal/print` + `cmd/renderer` | `export_jobs`, `export_artifacts`, `print_products`, `print_addresses`, `print_orders`, `notary_records` | Chromium PDF（本地 Go PDF 降级）、PNG ZIP/PPTX/骑马钉/剪映草稿、浏览器视频合成、实体书生产/物流 |
| COMM-001~020 社区阅读 | `site: /square, /read/:id, /series/:id` | `/api/public/v1/community/*` | `internal/community` | `publications`, `publication_pages`, `likes`, `favorites`, `reports`, `view_events` | `community.counter`, `moderation.publish`; 阅读器本地进度与广场返回状态 |
| BILL-001~020 商业化 | `site: /membership`, `studio: /billing`, admin `/billing` | `/api/v1/billing/*`, `/api/v1/billing/orders/{orderID}/wechat-native`, `/api/admin/v1/points/reconciliation`, `/api/admin/v1/invites*`, `/api/admin/v1/coupons*`, `/api/admin/v1/channels*`, `/webhooks/payment`, `/webhooks/wechat-pay` | `internal/billing` + `internal/app` + `internal/platform/wechatpay` | `point_accounts`, `point_ledger`, `plans`, `subscriptions`, `entitlements`, `orders`, `payments`, `invoices`, `invites`, `coupons`, `coupon_redemptions`, `channels` | 微信 Native 下单/二维码/证书验签/AES-GCM 回调、`billing.grant`, `billing.expire`, `billing.reconcile`, 优惠券核销、渠道归因/佣金、邀请风控与人工补发 |
| CMS-001~013 内容运营 | `site: /blog, /activities, /activities/:id, /topics/:id`; `admin: /cms` | `/api/public/v1/cms/*`, `/api/v1/me/activity-signups`, `/api/admin/v1/activities/*`, `/api/admin/v1/activity-signups*`, `/api/admin/v1/activity-submissions*`, `/api/admin/v1/topics*`, `/api/admin/v1/banners*`, `/api/admin/v1/notices*`, `/api/admin/v1/faqs*`, `/api/admin/v1/feedback*` | `internal/cms` + `internal/app` + `internal/admin` | `articles`, `activities`, `activity_signups`, `activity_submissions`, `activity_judge_scores`, `topics`, `banners`, `notices`, `faqs`, `feedbacks` | `cms.publish`, 报名审核, 赛事征稿/评审/排行榜, 人工专题编排, Banner/公告/FAQ 编辑, 反馈附件 ZIP 归档 |
| KID-001~009 儿童模式 | `site: /kids/*`; `studio: /profile?tab=guardian` | `/api/public/v1/kids/*`, `/api/v1/me/guardian-consent*` | `internal/identity` + `internal/content` + `internal/ai` | `guardian_consents`, `content_policies` | `moderation.kids` |
| EDU-001~020 教育平台 | `site: /edu/*, /read/:id`; `studio: /assignments`; `org-admin: /courses` | `/api/public/v1/edu/*`, `/api/v1/me/assignments*`, `/api/v1/me/course-progress/*`, `/api/v1/me/reading-progress/*`, `/api/org/v1/*`, `/api/org/v1/templates*` | `internal/education` + `internal/orgadmin` | `courses`, `lessons`, `org_templates`, `classes`, `enrollments`, `assignments`, `submissions`, `schools` | `education.progress`, `education.report`, 课时完成记录, 跨设备阅读进度 |
| ADMIN-001~040 平台后台 | `admin: /dashboard, /admins, /users, /works, /reviews, /billing, /ai, /jobs, /cms, /courses, /system` | `/api/admin/v1/*`, `/api/admin/v1/works/batch/*`, `/api/admin/v1/users/batch/status`, `/api/admin/v1/admins*`, `/api/admin/v1/moderation*`, `/api/admin/v1/organizations*`, `/api/admin/v1/courses*`, `/api/admin/v1/tags*`, `/api/admin/v1/export-jobs*`, `/api/admin/v1/system/flags*` | `internal/app` + `internal/admin` 模型 | `admin_users`, `asset_moderation_items`, `courses`, `lessons`, `admin_tags`, `audit_logs`, `feature_flags`, `organizations`, `admin_export_jobs`, `user_activity_events` | 管理员账号、发布/素材审核、作品及用户批量操作、课程与课时管理、标签体系与专题推荐、机构套餐绑定/批量开通、模型上游成本/毛利、事件级留存分析、异步导出、任务重试、多渠道通知、站点支付/分享配置、审计、功能开关 |
| ORG-001~012 机构后台 | `org-admin: /dashboard, /members, /courses, /works, /quota, /settings` | `/api/org/v1/*`, `/api/org/v1/assets`, `/api/org/v1/exhibitions*`, `/api/org/v1/templates*`, `/api/org/v1/assignments/{assignmentID}/submissions`, `/api/org/v1/submissions/{submissionID}/review` | `internal/app` + `internal/education` | `organizations`, `org_admins`, `org_members`, `classes`, `assignments`, `submissions`, `org_templates`, `org_exhibitions` | 成员导入、作业提交/点评、跨班展映、租户素材库、教学内容模板、审计 |
| SYS-001~022 平台基础 | 全站 | `/internal/jobs/{jobID}/process`, `/render/pdf`, 对象存储代理 `/v1/direct-uploads` 与 `/v1/objects` | `internal/platform` + 各域 | `outbox_events`, `idempotency_keys`, `audit_logs`, `application_state`, `async_worker_tasks`，机构相关表强制 RLS | 持久任务租约/认领/重试/死信、独立 Worker、Chromium renderer、预签名直传、图片转码/CDN、备份恢复、限流（Redis 回退）与告警 |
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
| 视频 | `video_projects`, `video_shots`, `video_exports` |
| 卡牌 | `card_themes`, `card_sets`, `cards` |
| 媒体 | `assets`, `asset_variants`, `uploads`, `media_quota` |
| AI | `ai_providers`, `ai_models`, `prompt_templates`, `generation_jobs`, `job_attempts`, `usage_records` |
| 商业化 | `point_accounts`, `point_ledger`, `plans`, `plan_entitlements`, `subscriptions`, `orders`, `payments`, `invoices`, `invites` |
| 社区 | `publications`, `publication_pages`, `likes`, `favorites`, `reports`, `view_events` |
| 教育 | `schools`, `courses`, `lessons`, `classes`, `class_members`, `assignments`, `submissions` |
| 运营 | `articles`, `activities`, `banners`, `notices`, `faqs`, `feature_flags` |
| 管理 | `admins`, `admin_roles`, `admin_role_bindings`, `audit_logs`, `webhook_events` |
| 审核 | `asset_moderation_items`, `reviews`, `reports`, `audit_logs` |
| 系统 | `application_state`, `idempotency_keys`, `outbox_events` |
| 存证 | `notary_records` |
| 实体书 | `print_products`, `print_addresses`, `print_orders` |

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
| `/admin/activities` | 活动、报名、赛事 | `/api/admin/v1/activities/*`, `/api/admin/v1/activity-signups/*` |
| `/admin/education` | 课程、学校、师生 | `/api/admin/v1/education/*` |
| `/admin/system` | 配置、开关、审计、导出 | `/api/admin/v1/system/*` |
| `/org/dashboard` | 机构概览 | `/api/org/v1/dashboard` |
| `/org/members` | 教师、学生、班级 | `/api/org/v1/members/*` |
| `/org/courses` | 课程、作业、点评 | `/api/org/v1/courses/*` |
| `/org/works` | 校内作品、推荐与跨班展映 | `/api/org/v1/works/*`, `/api/org/v1/exhibitions/*` |
| `/org/quota` | 积分与配额 | `/api/org/v1/quota/*` |
| `/org/settings` | 机构设置与审计 | `/api/org/v1/settings/*` |

## 8. 代码地图维护规则

- 新增功能必须先获得 `FEATURE_CATALOG.md` 中的功能 ID。
- 新增 API 必须同时更新 `api/openapi/openapi.yaml`。
- 新增后台能力必须同时有 `admin` 或 `org` 的 Go 用例、前端页面和权限项。
- 新增长任务必须定义队列名、重试规则、幂等键和积分策略。
- 新增数据表必须通过 `db/migrations` 迁移，不允许手工改库。
- 修改公开作品读取路径时，必须同时检查社区阅读和导出快照。

## 9. 当前实现入口

| 入口 | 当前实现 |
|---|---|
| `cmd/api` | 启动 `internal/app.Service`，挂载用户、公开、平台后台和机构路由 |
| `cmd/worker` | 从 PostgreSQL `async_worker_tasks` 认领任务，使用内部 Worker Token 调用 API 业务执行入口 |
| `cmd/renderer` | 独立监听 Chromium PDF 渲染请求，供 API/部署侧调用 |
| `cmd/backup` | 物理数据库 dump、上传目录和脱敏配置归档，支持安全恢复与对象存储签名 URL 上传下载 |
| `cmd/migrate` | 执行 `db/migrations`，记录 `schema_migrations` |
| `internal/app` | 当前演示闭环的领域用例、种子数据、任务执行器、导出生成 |
| `internal/platform/httpserver` | 统一响应、鉴权、限流、路由与端到端路由测试 |
| `internal/platform/database` | PostgreSQL 迁移执行、`-- +goose Up` 解析、版本化状态快照、`WithTenant` RLS 上下文与 Worker 任务租约 |
| `internal/platform/worker` | 独立 Worker 的任务认领、API 调用、重试延期和终态回写 |
| `internal/platform/renderer` | 独立 renderer HTTP 服务与 headless Chrome PDF 执行 |
| `internal/platform/wechatpay` | 微信支付 v3 请求签名、Native 下单、回调证书验签与资源解密 |
| `internal/platform/backup` | `pg_dump`/`pg_restore`、tar.gz、校验、防穿越解包和对象存储传输 |
| `web/apps/site` | Nuxt 公共站、阅读器、博客、活动、会员、教育、儿童模式 |
| `web/apps/studio` | 创作台、四步向导、结构化编辑器、AI 工具、任务与计费 |
| `web/apps/admin` | 平台独立后台与 RBAC 页面 |
| `web/apps/org-admin` | 机构独立后台与租户页面 |

当前 `internal/<domain>` 子包提供共享领域模型；跨域用例集中在 `internal/app`，
后续接入 PostgreSQL repository 时再按领域拆分实现，避免在迁移前固化错误依赖。
