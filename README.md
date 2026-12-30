# StarPage（星页）

AI 绘本创作与 AIGC 教育平台的重构工程。复刻的是业务流程和数据能力，不复制原站品牌、插画、文案和用户作品。

开发前请阅读 [协作约定](AGENTS.md) 和 [开发文档索引](docs/README.md)。

## 技术栈

- Backend: Go、chi、PostgreSQL、Redis
- Public site: Nuxt 4、Vue 3、TypeScript
- Creator studio: Vue 3、Vite、TypeScript、Pinia、Fabric.js（后续接入）
- Admin: Vue 3、Vite、TypeScript
- Org Admin: Vue 3、Vite、TypeScript
- Worker: Go
- 页面渲染使用 Node.js、Playwright 和 Chromium，服务端 MP4 合成由 API 调用 FFmpeg。
- 文件可使用本地存储或接入对象存储代理，开发环境提供 MinIO。

## 目录

```text
cmd/                    Go 进程入口
internal/               后端业务模块
web/apps/site/          公共站
web/apps/studio/        用户创作台
web/apps/admin/         平台运营后台
web/apps/org-admin/     学校/机构后台
web/packages/           前端共享包
renderer/               Chromium 结构化文档渲染脚本
api/openapi/            OpenAPI 契约
db/migrations/          数据库迁移
docs/                   产品与架构文档
```

## 本地启动

```bash
# 1. 基础设施
docker compose up -d postgres redis minio

# 2. 在各终端注入服务端环境变量。使用 PostgreSQL 时设置 DATABASE_URL 并先执行迁移
go run ./cmd/migrate
go run ./cmd/api

# 3. 使用独立任务进程时设置 EXTERNAL_WORKER、WORKER_TOKEN 和 WORKER_API_URL
go run ./cmd/worker

# 4. 前端与渲染依赖
pnpm install

# 5. 四个独立前端入口，按需在各自终端启动
pnpm dev:site
pnpm dev:studio
pnpm dev:admin
pnpm dev:org
```

默认地址：

- API: `http://localhost:8080`
- Site: `http://localhost:3000`
- Studio: `http://localhost:5180`
- Admin: `http://localhost:5181`
- Org Admin: `http://localhost:5182`

## 本地初始化

服务端读取进程环境变量，配置项见 `.env.example`。新建演示环境时可通过 `ADMIN_BOOTSTRAP_PASSWORD` 设置初始管理员密码，首次登录按页面提示完成动态验证绑定。已存在的账号使用已登记的登录方式。机构后台使用独立的机构编码与账户。

## 数据库迁移

```bash
go run ./cmd/migrate
```

`cmd/migrate` 按文件名顺序执行 `db/migrations` 中的 `-- +goose Up` 段，并在
`schema_migrations` 表记录已执行文件。可使用 `-schema` 在独立 schema 中验证迁移。
API 默认使用 `DATABASE_SCHEMA=public`。数据库按领域保存业务数据，`application_state` 仍参与兼容状态同步。支付、对象存储和模型供应商需要独立配置。
图像编辑使用 `AI_GATEWAY_URL`。个人音色需要 `VOICE_CLONE_PROVIDER_URL` 和配套的 `TTS_PROVIDER_URL`。验证码短信单独配置 `SMS_PROVIDER_URL`。各通道的凭据、请求格式、缺省行为与回执约定见[外部集成说明](docs/architecture/EXTERNAL_INTEGRATIONS.md)。
生产环境还必须配置独立的 `NOTARY_SIGNING_KEY`，用于作品数字存证证书签名。
机构数据表已启用强制 RLS，应用数据库角色必须使用 `NOSUPERUSER NOBYPASSRLS`，并通过
`internal/platform/database.WithTenant` 注入租户事务上下文；迁移角色与运行角色应分离。

当 `EXTERNAL_WORKER=true` 时，独立 Worker 从 PostgreSQL 认领生成与导出任务，回调 API 执行。发票通知和平台 CSV 导出由 API 的数据库投递队列处理。

```bash
go run ./cmd/worker
```

文档和视频画面可以使用本地 Chromium，或经 `RENDERER_URL` 调用独立渲染进程。视频还需在 API 侧配置 `FFMPEG_PATH` 并启用 `export.video`。详见[渲染器配置与验证](renderer/README.md)。

```bash
go run ./cmd/renderer
```

物理备份与恢复：

```bash
go run ./cmd/backup -mode backup -database-url "$DATABASE_URL" -upload-dir data/uploads \
  -output starpage-backup.tar.gz
go run ./cmd/backup -mode restore -archive starpage-backup.tar.gz -database-url "$DATABASE_URL" \
  -upload-dir data/uploads -confirm RESTORE
```

## 说明

- 平台后台和机构后台是独立应用，不与用户创作台共享权限边界。
- 业务开发必须先更新 `docs/product/FEATURE_CATALOG.md` 和 `docs/architecture/CODE_MAP.md`。
