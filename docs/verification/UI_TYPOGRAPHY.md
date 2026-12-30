# 页面字体与星页名称修正

本文保留字体与品牌调整时的检查结果。当前应用构建与交互回归见[逐页验收记录](UI_OPTIMIZATION.md)。

## 改动说明

- Site、Studio、Admin、Org Admin 的页面字体统一使用共享 `--font-ui`，优先微软雅黑；未安装时使用系统中文无衬线字体回退。
- 标题、表单、弹窗、统计数字、价格与 CMS 内嵌预览统一字体；数字采用 `lining-nums tabular-nums`。
- Studio 积分页说明与操作文字调整为 12–14px，余额数字调整为 40px，加深余额卡片的辅助文字，允许标签横向滚动和按钮换行。
- 页面静态文案、导航、SEO、服务端默认标题、错误提示、内置演示内容和导出默认水印统一使用“星页”或相应的故事创作表述。
- 作者作品沿用原来的字体与故事类型。四端的文字层按画布比例缩放字号和字距，使用作者的行距、竖排方向和对齐方式，在文字框边界内换行与裁切。贴纸在图层内居中。
- `web/packages/ui/src/canvas.ts` 识别可见文字层所需的思源黑体与思源宋体，缺省字体按 `Noto Serif SC` 处理。阅读、审核和机构预览按当前页检查，编辑器同时检查页面缩略图。`document-fonts.ts` 复用同一字体请求，网络失败或超时后使用系统回退。

## 验证结果与边界

第四十九组在浏览器中检查四端的微软雅黑、等高等宽数字、作品缩放和作者字体。工作台的可用积分与账本采用中文区域的千位分组。四端封面的测量、导出与完整回归数量见[逐页验收记录](UI_OPTIMIZATION.md)。

### 前期字体专项回归

| 命令或检查 | 结果 |
|---|---|
| `gofmt -w` 本次修改的 Go 文件 | 通过 |
| `go test ./...` | 通过；现有领域、应用与真实 HTTP 路由回归通过 |
| `go vet ./...` | 通过 |
| `pnpm typecheck` | 四个应用通过 |
| `pnpm build:web` | 四个应用通过 |
| `docker compose config --quiet` | 通过 |
| `git diff --check` | 通过 |
| 页面与服务端源码旧名称搜索 | `web/`、`internal/app/` 无旧中文名称残留 |

实际构建路由验收已覆盖四端：公共站 19 个主路由及注册/找回、工作台 32 个已登录路由及匿名入口、机构全部页面和平台后台各分区；Chrome 报告实际标题及数值使用 Microsoft YaHei，数字采用等高等宽形式，四档宽度无整页溢出。公共站使用真实 Nuxt SSR 和浏览器，其他应用使用实际构建，API 由隔离测试数据提供，没有启动开发服务器。完整交互及覆盖边界见 `UI_OPTIMIZATION.md` 第二十六组。

第二十八组接续执行四端类型检查、完整构建及 321 项页面交互回归；共享 API Client 修改后，当时构建的 Site 8 项、Studio 46 项含路由子测试、Admin 9 项、Org Admin 12 项浏览器回归全部通过。新增工具原请求恢复、实际微软雅黑、等高等宽数字及四档排版已验，详情在 `UI_OPTIMIZATION.md` 第二十八组。源码 `web/apps`、`web/packages`、`internal/app` 与 `renderer`（排除测试）旧名称搜索无产品文案残留；浏览器使用实际构建与隔离 API，真实 HTTP / PostgreSQL 单独验证作者字体、正文、冲突、回滚和任务积分。

没有批量改写数据库中的旧 CMS 文章、活动、用户作品、快照、样式名称和自定义水印；它们仍可能包含旧词。种子文案变更只适用于后续初始化。已有作品画布在挂载后按需加载自选字体，网络失败或超时仍可打开页面并使用系统回退；浏览器验证 Georgia/Times New Roman 等作者字体保留。正式 Chromium 导出样本已经核对微软雅黑与作者楷体，PDF 两页经渲染检查且嵌入字体一致；缺失字体明确失败。全部作者字体及不同部署环境的一致性仍需按实际字体配置验收。

## 前期字体专项修改文件

### 共享配置与文档

- `web/packages/ui/package.json`
- `web/packages/ui/src/typography.css`
- `web/packages/ui/src/document-fonts.css`
- `web/packages/ui/src/document-fonts.ts`
- `web/packages/api-client/src/index.ts`
- `web/packages/document-schema/src/index.ts`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/verification/UI_TYPOGRAPHY.md`

### Studio

- `web/apps/studio/src/router/index.ts`
- `web/apps/studio/src/styles/main.css`
- `web/apps/studio/src/styles/views.css`
- `web/apps/studio/src/views/AssignmentsView.vue`
- `web/apps/studio/src/views/AudioView.vue`
- `web/apps/studio/src/views/BookCreateView.vue`
- `web/apps/studio/src/views/EditorView.vue`
- `web/apps/studio/src/views/FavoritesView.vue`
- `web/apps/studio/src/views/HomeView.vue`
- `web/apps/studio/src/views/JobsView.vue`
- `web/apps/studio/src/views/LearningView.vue`
- `web/apps/studio/src/views/ProfileView.vue`
- `web/apps/studio/src/views/RegisterView.vue`
- `web/apps/studio/src/views/RolesView.vue`
- `web/apps/studio/src/views/ToolView.vue`
- `web/apps/studio/src/views/WorksView.vue`
- `web/apps/studio/src/views/works/CoverCropModal.vue`

### Site

- `web/apps/site/nuxt.config.ts`
- `web/apps/site/app/assets/css/main.css`
- `web/apps/site/app/assets/css/home.css`
- `web/apps/site/app/assets/css/pages.css`
- `web/apps/site/app/assets/css/reader.css`
- `web/apps/site/app/components/BookCanvas.vue`
- `web/apps/site/app/layouts/default.vue`
- `web/apps/site/app/pages/about.vue`
- `web/apps/site/app/pages/activities/[id].vue`
- `web/apps/site/app/pages/activities/index.vue`
- `web/apps/site/app/pages/blog/[slug].vue`
- `web/apps/site/app/pages/blog/index.vue`
- `web/apps/site/app/pages/edu/index.vue`
- `web/apps/site/app/pages/index.vue`
- `web/apps/site/app/pages/kids/index.vue`
- `web/apps/site/app/pages/login.vue`
- `web/apps/site/app/pages/membership.vue`
- `web/apps/site/app/pages/read/[id].vue`
- `web/apps/site/app/pages/series/[id].vue`
- `web/apps/site/app/pages/square.vue`
- `web/apps/site/app/pages/topics/[id].vue`

### 管理端

- `web/apps/admin/src/styles/main.css`
- `web/apps/admin/src/views/CmsView.vue`
- `web/apps/admin/src/views/CoursesView.vue`
- `web/apps/admin/src/views/WorksView.vue`
- `web/apps/org-admin/src/styles/main.css`
- `web/apps/org-admin/src/views/CoursesView.vue`

### 服务端默认文案

- `internal/app/catalog.go`
- `internal/app/editor.go`
- `internal/app/export.go`
- `internal/app/generator.go`
- `internal/app/jobs.go`
- `internal/app/print.go`
- `internal/app/seed.go`
- `internal/app/works.go`

仓库原有的 `.env.example` 和 `docker-compose.yml` 修改保持原样，不属于本次字体与文案修正。
