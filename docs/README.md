# 星页开发文档

| 需要确认的内容 | 入口 |
|---|---|
| 协作约定、启动与命令 | [仓库约定](../AGENTS.md) · [本地启动](../README.md) |
| 功能 ID、验收范围与明确待办 | [产品功能清单](product/FEATURE_CATALOG.md) |
| 前端入口、后端模块、表和异步任务 | [代码地图](architecture/CODE_MAP.md) · [工程结构](architecture/PROJECT_STRUCTURE.md) |
| 现有能力与分阶段改造 | [工程实现状态](architecture/IMPLEMENTATION_STATUS.md) · [后端重构记录](architecture/BACKEND_REFACTOR.md) |
| API、迁移和外部通道 | [OpenAPI](../api/openapi/openapi.yaml) · [数据库说明](../db/README.md) · [外部集成](architecture/EXTERNAL_INTEGRATIONS.md) |
| 页面验收与字体规范 | [逐页验收记录](verification/UI_OPTIMIZATION.md) · [字体与品牌](verification/UI_TYPOGRAPHY.md) |
| 独立应用与运行时 | [机构后台](../web/apps/org-admin/README.md) · [渲染器](../renderer/README.md) · [部署](../deploy/README.md) |

## 文档盘点

- Git 跟踪 15 份 Markdown，当前工作区均可读取。其中 `docs/` 下有 9 份，包含此索引、1 份功能清单、5 份架构与实现说明、2 份验收记录。其余 6 份位于仓库根目录、数据库、部署、渲染器和机构后台目录。
- 在截至 `ef8b0ab` 的本地可见 Git 历史中，未发现 Markdown、MDX、PDF 或 Word 文档的删除或改名记录。仓库约定提及的旧草稿 `docs/product/FEATURE_CATALOG.doubao-draft.md` 由 `.gitignore` 排除，当前工作区缺失，Git 中未找到可恢复版本。
- 正式功能清单覆盖 19 组、335 个功能编号。V、R、P、X 记录原站采证情况。第 23 节记录当前实现，23.1 节列出待办。第四十八组的实现和回归覆盖发票交付、后台归档、视频合成、机构课程、社区互动和任务成本。第四十九组的[代码地图](architecture/CODE_MAP.md)与[逐页验收记录](verification/UI_OPTIMIZATION.md)覆盖四端页面、示例插画、媒体重试和作品预览。

## 复核入口

在仓库根目录执行基础检查。

```sh
go test ./...
go vet ./...
python api/openapi/verify_contracts.py
pnpm typecheck
pnpm build:web
pnpm -r --if-present run test:pages
docker compose config --quiet
```

浏览器用例读取四端构建结果，可用 `STARPAGE_BROWSER_EXECUTABLE` 指定本机 Chrome 或 Edge。在 PowerShell 中执行以下命令，按文件顺序运行全部浏览器用例。

```powershell
$browserTests = rg --files web/apps -g '*.browser.cjs' -g '*.browser.test.cjs' -g 'browser.test.cjs' | Sort-Object
node --test --test-concurrency=1 @browserTests
```

完整集成回归使用独立 PostgreSQL 16，设置 `STARPAGE_TEST_DATABASE_URL` 指向测试实例。提交回执丢失的协议用例限定本机 `127.0.0.1:25432` 或 `localhost:25432`。测试夹具需要创建和清理独立 schema、角色，并使用 `pgcrypto` 和 `citext`。应用运行角色按数据库说明配置。

为渲染集成测试提供 `STARPAGE_TEST_CHROME_PATH`、`STARPAGE_TEST_NODE_PATH` 和 `STARPAGE_TEST_FFMPEG_PATH`，安装工作区依赖后运行 `go test -count=1 -p=1 -timeout=3600s ./...`。检查跳过项和详细结果可加 `-v`。
