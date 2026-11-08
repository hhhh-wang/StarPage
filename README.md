# StarPage（星页）

AI 绘本创作与 AIGC 教育平台的重构工程。复刻的是业务流程和数据能力，不复制原站品牌、插画、文案和用户作品。

开发前请先阅读 [AGENTS.md](AGENTS.md)，其中定义了仓库边界、管理端预留、验证纪律和交付规则。

## 技术栈

- Backend: Go、chi、PostgreSQL、Redis
- Public site: Nuxt 4、Vue 3、TypeScript
- Creator studio: Vue 3、Vite、TypeScript、Pinia、Fabric.js（后续接入）
- Admin: Vue 3、Vite、TypeScript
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
```

默认地址：

- API: `http://localhost:8080`
- Site: `http://localhost:3000`
- Studio: `http://localhost:5180`
- Admin: `http://localhost:5181`

## 说明

- 平台后台和机构后台是独立应用，不与用户创作台共享权限边界。
- 业务开发必须先更新 `docs/product/FEATURE_CATALOG.md` 和 `docs/architecture/CODE_MAP.md`。
