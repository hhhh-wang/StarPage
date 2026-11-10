# StarPage（星页）

AI 绘本创作与 AIGC 教育平台的重构工程。复刻的是业务流程和数据能力，不复制原站品牌、插画、文案和用户作品。

开发前请先阅读 [AGENTS.md](AGENTS.md)，其中定义了仓库边界、管理端预留、验证纪律和交付规则。

## 技术栈

- Backend: Go、chi、PostgreSQL、Redis
- Public site: Nuxt 4、Vue 3、TypeScript
- Creator studio: Vue 3、Vite、TypeScript、Pinia、Fabric.js（后续接入）
- Admin: Vue 3、Vite、TypeScript
- Org Admin: Vue 3、Vite、TypeScript
- Worker: Go
- Renderer: Node.js、Playwright、FFmpeg（预留）
- Storage: 腾讯云 COS（生产）/ MinIO（本地）

## 目录

```text
cmd/                    Go 进程入口
internal/               后端业务模块
web/apps/site/          公共站
web/apps/studio/        用户创作台
web/apps/admin/         平台运营后台
web/apps/org-admin/     学校/机构后台（预留）
web/packages/           前端共享包
renderer/               导出和视频渲染 Worker
api/openapi/            OpenAPI 契约
db/migrations/          数据库迁移
docs/                   产品与架构文档
```

## 本地启动

```bash
# 1. 基础设施
docker compose up -d postgres redis minio

# 2. Go API
go run ./cmd/api

# 3. Go Worker
go run ./cmd/worker

# 4. 前端依赖
pnpm install

# 5. 三个前端入口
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

## 本地演示账号

- 用户/创作者：`13800138000` / `starpage123`
- 平台超级管理员：`admin` / `StarPage@2026`，2FA `246810`
- 机构管理员：学校编码 `XHXX`，账号 `orgadmin` / `Org@2026`

## 数据库迁移

```bash
DATABASE_URL="postgres://starpage:starpage_dev_password@localhost:5432/starpage?sslmode=disable" \
  go run ./cmd/migrate
```

`cmd/migrate` 按文件名顺序执行 `db/migrations` 中的 `-- +goose Up` 段，并在
`schema_migrations` 表记录已执行文件。可使用 `-schema` 在独立 schema 中验证迁移。
API 默认使用 `DATABASE_SCHEMA=public`；配置 `DATABASE_URL` 后会将版本化应用状态快照写入
`application_state`，并在进程重启时恢复。真实支付、对象存储和模型供应商仍需单独配置；
`TTS_PROVIDER_URL`、供应商内容审核、短信/微信 Webhook、SMTP、快递与告警 Webhook 为可选外部通道，未配置时会
拒绝对应投递或使用本地降级。
生产环境还必须配置独立的 `NOTARY_SIGNING_KEY`，用于作品数字存证证书签名。
机构数据表已启用强制 RLS，应用数据库角色必须使用 `NOSUPERUSER NOBYPASSRLS`，并通过
`internal/platform/database.WithTenant` 注入租户事务上下文；迁移角色与运行角色应分离。

独立异步 Worker：

```bash
EXTERNAL_WORKER=true WORKER_TOKEN="..." WORKER_API_URL="http://127.0.0.1:8080" \
  go run ./cmd/worker
```

独立 Chromium renderer：

```bash
CHROME_PATH="C:/Program Files/Google/Chrome/Application/chrome.exe" \
RENDERER_TOKEN="..." RENDERER_ADDR="127.0.0.1:8081" go run ./cmd/renderer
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
