# 全站逐页优化进度

目标：根据功能清单逐页优化所有应用的可读性、信息层级、真实数据状态、操作反馈、键盘交互和响应式布局。保留 Vue/Nuxt/Vite 与各应用独立权限边界，界面使用微软雅黑和“星页”名称。

> 第五十组将 Go、Web 与渲染器的测试文件移至仓库外。此前各组列出的测试路径、命令与结果是当时的验收记录。当前复核入口见[开发文档](../README.md)。

## 验收口径

- 导航、正文与关键操作可读，数值基线一致，宽屏不过度稀疏，窄屏不挤压内容。
- 页面加载、空数据、筛选无结果、失败与重试分别可辨认。
- 主操作、次要操作和危险操作有清晰层级；键盘可以到达操作，焦点清楚。
- 现有功能清单要求保持可用，页面数据来自真实 API。
- 每组页面完成类型检查和构建后，必须在实际路由验收桌面/平板及必要的移动端和失败路径；源码与构建检查不能代替浏览器证据。

## 第五十三组　成品完整性与套餐权益

| 入口 | 已核对的操作与结果 |
|---|---|
| Studio 图像工具、本人录音 | 9 组浏览器场景共 471 项检查。换图失败时保留原图、笔迹和选区，成功后移除旧上传错误。克隆失败或取消后，重新录音清除旧提示。另验授权迟到、刷新、重新报价及预扣保护。麦克风和供应商响应由隔离环境提供。 |
| Studio 批量导出 | 对两份共 7 页的文档分别导出 720p 与 1080p 的 PDF、PPTX，下载并逐页比对。修复前两档 PDF 分别有 5 页的底部被裁切，修复后 14 页的背景与可提取中文页脚均完整，PPTX 画面逐像素一致。 |
| 独立渲染器 | 覆盖 720p、1080p、2K、4K，检查 48 页混合比例文档的 PDF、PNG、PPTX，16 个骑马钉拼版面及 200 页长文档。验证跨输入分块的中文字符、出血与水印，另验缺字库、坏图、尺寸超限、取消等 19 条异常路径。 |

## 第五十二组　作品列表的批量操作

| 入口 | 已核对的操作与结果 |
|---|---|
| Studio `/works` | 13 组浏览器场景、27 项检查。网格和列表可按 ID 多选，移动系列、移出、跳过同系列、回收和导出均逐项展示状态。检查 320、390、844 横屏及桌面布局，键盘取消选择后焦点可见。 |
| 批量确认与恢复 | 作品修改后拒绝旧版操作，单项失败时其他条目可完成。模拟请求或响应丢失、重排、换号、刷新和存储不可用。两份文档真实报价并提交，连续导出触发限流后暂停后续项。原请求恢复只查询与本人和原作品匹配的结果。 |

## 第五十一组　账号与权限

| 入口 | 已核对的操作与结果 |
|---|---|
| Site、Studio `/login` | 在受控响应下完成两轮共 99 项浏览器检查。覆盖密码登录、短信、找回、发码倒计时、快速切换、残缺会话、刷新、换号和 429。生产与开发构建分别核对验证码的显示范围。 |
| Admin 管理员账号 | 浏览器联接进程内 Go API，完成 9 组检查。覆盖新增、编辑、重置密码、停用、冲突、响应丢失与刷新、错误回执和迟到响应。只有原操作人可核对原命令，同一操作保留相同请求标识。 |
| 机构登录 | 普通数据库角色下复核已有成员回执的学校。教师登录、状态变更与重新登录均按所在学校核对，跨实例重载保留原有回执。 |

## 第五十组　图像、录音、任务和发布

| 入口 | 已核对的操作与结果 |
|---|---|
| Studio 图像工具 | 涂鸦、消除、重绘与扩图在 320 至 1440 像素及横屏下检查绘制、撤销、缩放、区域、原图对照和失败重试。像素复核使用独立合成底图。上游缺失时本地预览按配置显示。 |
| Studio 语音工具 | 模拟浏览器麦克风，复核授权、设备异常、录音试听、提交、撤销与刷新恢复。Go 使用可控上游，核对个人音色的归属、授权版本、失败退分和后续 TTS。 |
| Studio 编辑器 | 批量生图完成 11 组浏览器场景，覆盖整批成功、部分提交、回执缺失、改稿、取消和恢复。普通数据库角色联测跨实例原批查询、实际执行与私有素材读取。 |
| Studio 导出与任务中心 | 66 组浏览器场景完成 1356 项检查。覆盖 320、390、844 横屏和桌面，包含保存冲突、报价变化、任务来源、失联后原键恢复、取消、后台继续、任务中心重试与下载异常。任务请求进入进程内 Go 服务，成功文件与异常网络响应使用受控数据。 |
| Admin 任务、供应商和文章 | 核对通道并发、实际费用、版本、驳回与排期。两个 API 实例共享隔离 PostgreSQL，调度器按稿件版本更新公开文章，编辑期间仍可读取原在线版。 |

浏览器使用隔离的本地构建与临时账号，脚本保存在仓库外。后端复核包含普通 PostgreSQL 角色与行级隔离，网关的 216 项输入和费用检查通过普通运行及竞态检查。短信送达、真实模型效果与供应商账单须另行联调。

## 第四十九组　四端界面、原创配图和多页导出

| 入口 | 界面与操作 | 仓库内的复核入口 |
|---|---|---|
| 公共站 · 19 个主路由 | 首页入口、广场、系列与专题、阅读、儿童、教育、博客、活动、会员、登录、协议、关于与存证。系列或专题封面失败后顺序尝试可读作品，最后使用书架插图。另测注册、找回密码、登录态导航和失效地址的 HTTP 404 与返回操作 | `web/apps/site/tests/public.browser.cjs`、`public.test.cjs`、`reader-tests.cjs` |
| 创作台 · 34 个页面场景 | 32 个已登录入口及登录、注册。新建与继续创作分别检查，覆盖 13 种工具、编辑器、视频、卡牌、资料、学习、素材、余额与任务。灵感示例填入后焦点回到输入框，生成请求次数为零。语音克隆页提供历史核对和语音合成入口。卡牌纹样标记待创作状态 | `web/apps/studio/tests/studio.browser.cjs`、`pages.test.cjs`、`document-fonts.test.cjs` 和内容操作用例 |
| 平台后台 · 14 个页面 | 登录、权限、账号安全、运营、用户、管理员、作品、审核、计费、模型、任务、内容、课程和系统。作品表在窄屏保留选择、封面、作者、更新时间和操作，审核媒体与音频可分别重试 | `web/apps/admin/tests/browser.test.cjs` 及同目录的 `*.browser.test.cjs` |
| 机构后台 · 9 个页面 | 登录、会话恢复、权限、概览、成员、课程、作品、配额与设置。班级筛选、作业点评、作品预览、媒体权限和退出恢复使用机构身份 | `web/apps/org-admin/tests/*.browser.cjs` |
| 示例内容与媒体 | 36 幅界面插图、90 幅内置内容插图，另有 9 份缩小版本。按引用和归属读取，延迟媒体靠近视口时解析。验证并发复用、取消、账号变化、解码失败、富文本单张补载及历史画稿保留 | `internal/app/seed_artwork_test.go`、`web/packages/api-client/tests/request-trace.test.cjs`、四端媒体浏览器用例 |
| 作品与导出 | 阅读、编辑、审核和校内预览使用同一坐标与文字样式。窄屏横向预览把工具和旁白移到画布侧面。多页导出时每次将下一页排在视口顶部，普通 PDF 恢复全书，骑马钉按页图拼版 | `internal/platform/renderer/document_test.go`、`renderer/tests/render-document.test.mjs` |

### 本轮实测

- 使用四端生产构建、真实 Nuxt SSR、Chrome 和隔离接口，按应用计 76 个入口与场景。扩展测量覆盖公共站 170 组、创作台 272 组、平台 166 组和机构 105 组，共 713 组页面、弹窗与视口组合。主检查宽度为 320、390、600、768、880、1024 和 1440 像素，公共站与创作台另测 1180 像素等断点。
- 上述样本的页面宽度均在视口内。额外核对了可见按钮与链接的可访问名称，以及可确定纯色底的文字和输入提示对比度。复查窄屏表头的视觉隐藏、页缩略图和预览中按作品比例缩放的文字。图片底色、透明叠层和用户作品内的文字需结合实拍检查。
- 另用 Chrome 模拟触屏，在 360 × 800、844 × 390 和 820 × 1180 下核对 282 组页面与弹窗。公共站扩大了公告、页脚和活动榜单的链接触控区。创作台用 10 个宽度检查角色、分镜、素材与音频在 6 种数据状态下的配图和按钮。
- 全屏编辑器的首次 Tab 聚焦“保存并返回作品”。另对 8 组低高度窗口逐键检查，页列的关闭、添加和复制按钮均可到达。宽度至少 568 像素且高度至多 540 像素时，页列竖排，支持上下与左右方向键。测试包含 568 × 320、844 × 390 和 1024 × 440 下的实际点击位置。
- 创作台入口 CSS 从 146,922 字节降至 27,295 字节，gzip 后从 25,956 字节降至 6,525 字节。按页面加载的 CSS 计入总量后，构建目录下所有 CSS 从 473,490 字节降至 441,826 字节。
- 使用 Go 初始化的示例内容检查公开阅读、课程与活动。对《月亮邮递员》在四端测量 52 次，含 4 个宽度下的 16 个封面。换算回设计坐标后，标题位置及尺寸的最大偏差小于 0.08 像素。另测 22 种窗口与 5 种画幅的 110 个组合，预览画布均在可用区域内。
- 正式渲染器连续三轮导出 5 本书、每轮 35 页，逐页解码的 PNG 像素一致。按相同分辨率回读普通 PDF 的 35 页及骑马钉的 4 个对页，核对页序、画面和白带。新增 `TestDocumentRendererPaintsEveryRowAcrossPages` 用多种宽高逐行检查，另测损坏媒体、缺少字体和取消。扩展测量及整书比较为本次专项检查。

### 验证命令与边界

按[开发文档的复核入口](../README.md)运行。四端类型检查、构建、`go test ./...`、`go vet ./...`、Compose 配置和 OpenAPI 契约校验通过。

| 命令 | 结果 |
|---|---|
| `pnpm -r --if-present run test:pages` | 公共站 56、创作台 175、平台 122、机构 76，共 429 项通过 |
| `node --test --test-concurrency=1` 加四端 20 个浏览器用例文件 | 含路由子测试共 130 项通过 |
| `node --test web/packages/api-client/tests/request-trace.test.cjs` | 12 项通过 |
| 设置 `CHROME_PATH` 后运行 `node --test renderer/tests/render-document.test.mjs` | 2 项通过 |
| 隔离 PostgreSQL 16、Chrome、FFmpeg 下运行 `go test -json -count=1 -p=1 -timeout 65m ./...` | 1,065 项通过。Windows 跳过的父目录符号链接用例 `TestLocalFilesRejectParentSymlinkEscape` 在 Linux 隔离环境单独通过 |

演示内容适用于新初始化和缺少创作目录的存档。已有作品和发布快照沿用原媒体。浏览器用例的业务数据来自隔离接口或 Go 示例响应，数据库权限、真实 HTTP 及事务由 Go 集成测试覆盖。生产供应商、短信、支付、真实租户流量、其他浏览器与实体移动设备仍待联调。功能待办见[功能清单第 23.1 节](../product/FEATURE_CATALOG.md)。

## 第四十八组　机构操作恢复、社区互动、后台投递与视频合成

| 入口 | 核对内容 | 测试入口 |
|---|---|---|
| 机构后台课程与作业 | 创建班级、发布作业时丢失响应，先核对原操作。仅在回执明确缺失时允许人工确认结束恢复。业务列表读取失败继续保留标识。点评按当前租户和 `assignment.review` 校验 | `org-admin/tests/curriculum.test.cjs`、`curriculum.browser.cjs` |
| 公共站、阅读与工作台收藏 | 读者可对其他作者作品点赞、收藏或留言。历史回执保留当前计数。点赞和收藏交替操作沿用各自标识，切换账号清除旧预览和等待状态。素材列表失败时仍可核对作品收藏。正文变化和作品下架均复核 | `community_interactions_test.go`、`community_interactions_postgres_test.go`、`public.browser.cjs`、`studio.browser.cjs` |
| 平台发票 | 交付登记回滚时外发 0 次。成功登记后才发送，页面区分待处理、成功、失败及跳过 | `TestPostgresInvoiceDispatchAfterRollback`、`admin/tests/browser.test.cjs` |
| 平台 CSV 导出 | 归档使用冻结文件和稳定请求标识。模拟外部回执已保存、业务终态回滚，重启后恢复，同一归档端点共接收 1 次 | `TestPostgresExportDispatchRestoresReceiptAfterRollback`、`system-console.browser.test.cjs` |
| 生成任务与费用 | 对比本地、估算、明确回传零费用、上游失败降级、取消和租约接管。接管后保留两次执行，只结算有效回执。平台详情展示每次执行及费用来源 | `cost_test.go`、`generation_plan_postgres_test.go`、`admin/tests/browser.test.cjs` |
| 视频创作与任务中心 | 提交断网后刷新找回原任务，明确查空可复用原版本重试。领票、等待画面和等待编码都可停止，编码器异常会释放轨道。确认断网、超时、限流或回执不完整时，保留当前页面的成片，用原票据重试。首选编码为空时复用票据更换编码，Chrome 下载后解码得到 640 × 360 画面 | `video-content-operations.test.cjs`、`pages.test.cjs`、`video-content-operations.browser.cjs` |
| 工作台订单恢复 | 分别在查询中、明确查空和重新打开购买进度时核对请求次数。手动重试保持原标识和商品，显示实付 ¥19.00，付款请求为 0 次 | `studio/tests/studio.browser.cjs` |

### 数据库与渲染

- 迁移 `000080` 至 `000082` 验证空库回退、普通角色读取、旧任务回填及有业务凭据时拒绝有损降级。运营群发、发票和归档按各自主题核对投递记录。
- 画稿增量保存保留旧版本登记。旧封面缺少归属时校验已有媒体记录后补录。作者、资源或内容不匹配的补录会被拒绝。旧版缺少摘要的文件重新进入登记流程。
- 使用隔离 PostgreSQL、Chromium 和 FFmpeg 生成并解码 5.60 秒、1280 × 720、H.264 / AAC 的 MP4。排队后改字幕、合成期间另一个实例将草稿改为竖屏，下载成片保留原横屏和冻结字幕，重启后可读到新草稿。
- 单独验证三种画幅字幕边界、200 镜头滤镜文件、静音竖屏、损坏音轨、取消、素材变化和缺少渲染器。声轨使用本地测试信号。浏览器页面使用当前构建与隔离接口，真实 API、权限和事务另由 Go 集成测试验证。
- 真实 SMTP、快递、税务、外部归档、模型供应商账单及生产升级待联调。外部服务接收至本地保存回执之间的重试仍取决于渠道去重。

### 本组验证结果

- `go test ./...`、`go vet ./...`、`docker compose config --quiet`、`git diff --check` 通过。对涉及的 68 个 Go 文件运行 `gofmt -l`，全部符合格式。
- 按[隔离测试配置](../README.md)运行 `go test -count=1 -json -p=1 -timeout=3600s ./...`。PostgreSQL 16 全量回归按顶层用例统计，711 项通过、0 项失败。Windows 缺少目录符号链接创建权限，`TestLocalFilesRejectParentSymlinkEscape` 跳过。
- 常规环境下执行 `go test -race -count=1 -p=2 -timeout=900s ./internal/ai ./internal/video ./internal/app ./internal/platform/database ./internal/platform/httpserver ./internal/platform/renderer ./internal/platform/worker`，7 个包通过竞争检测。
- `python api/openapi/verify_contracts.py` 通过，OpenAPI 含 357 个唯一路径和 2246 个本地引用。另核对 335 个功能编号、19 组功能域、代码地图中的接口与表名、82 个迁移文件及本地文档链接。
- `pnpm typecheck`、`pnpm build:web` 通过。`pnpm -r --if-present run test:pages` 共 427 项通过，Site 55、Studio 174、Admin 122、Org Admin 76。
- 对四端当前构建执行 `node --test --test-concurrency=1`，传入[浏览器脚本清单](../README.md)中的 20 个入口。Chrome 共 117 项通过、0 项失败、0 项跳过。会员购买查询和两条录制用例另连续通过 3 轮。
- 早期回归在等待录制确认时出现过超时。增加诊断后观察到首选编码器返回空文件，现已验证备用编码成功、两种编码均为空和票据即将过期三种情况。订单用例曾在查询返回前后读到不同的按钮状态，现通过隔离接口控制响应时机，分别验证等待和查空状态。

<details>
<summary>本组改动文件共 113 份，修改 85 份，新增 28 份</summary>

| 目录 | 修改 | 新增 |
|---|---|---|
| `.` | `.env.example`、`README.md` | — |
| `api/openapi` | `openapi.yaml` | — |
| `db/migrations` | — | `000080_business_dispatch.sql`、`000081_generation_attempts.sql`、`000082_video_exports.sql` |
| `db` | `README.md` | — |
| `deploy` | `README.md` | — |
| `docs/architecture` | `BACKEND_REFACTOR.md`、`CODE_MAP.md`、`EXTERNAL_INTEGRATIONS.md`、`IMPLEMENTATION_STATUS.md`、`PROJECT_STRUCTURE.md` | — |
| `docs/product` | `FEATURE_CATALOG.md` | — |
| `docs` | `README.md` | — |
| `docs/verification` | `UI_OPTIMIZATION.md`、`UI_TYPOGRAPHY.md` | — |
| `internal/admin` | `model.go` | `dispatch.go` |
| `internal/ai` | `execution.go`、`model.go`、`speech.go` | `cost_test.go`、`cost.go` |
| `internal/app` | `admin_export_jobs.go`、`billing.go`、`community.go`、`document_export_postgres_test.go`、`document_export.go`、`editor_repository.go`、`editor.go`、`export_archive.go`、`external_notifications.go`、`generated_file_cleanup_test.go`、`generation_plan_postgres_test.go`、`generation_plan.go`、`jobs.go`、`media_access.go`、`persistence.go`、`seed.go`、`service.go`、`video.go` | `community_interactions.go`、`dispatch_postgres_test.go`、`dispatch.go`、`invoice_delivery.go`、`video_export_postgres_test.go`、`video_export_quota.go`、`video_export.go` |
| `internal/billing` | `model.go` | `invoice_delivery.go` |
| `internal/community` | — | `interaction.go` |
| `internal/media` | `snapshot_references.go` | — |
| `internal/platform/config` | `config.go` | — |
| `internal/platform/database` | `admin_jobs.go`、`billing_projection.go`、`domain_command.go`、`export_projection.go`、`generated_files.go`、`generation_projection.go`、`generation.go`、`operations_projection.go`、`operations_test.go`、`publication_commands.go`、`publication_events.go`、`state.go` | `business_dispatch.go`、`business_migrations_test.go`、`community_interactions_test.go`、`community_interactions.go`、`generation_attempts.go` |
| `internal/platform/httpserver` | `handlers_jobs.go`、`handlers_public.go`、`handlers_video.go`、`middleware.go`、`router.go`、`worker_postgres_test.go` | `community_interactions_postgres_test.go`、`video_export_postgres_test.go` |
| `internal/platform/renderer` | — | `video_test.go`、`video.go` |
| `internal/platform/worker` | `worker.go` | — |
| `internal/video` | `model.go` | `render_test.go`、`render.go` |
| `renderer` | `README.md` | — |
| `web/apps/admin/src` | `types.ts` | — |
| `web/apps/admin/src/views/billing` | `schema.ts`、`values.ts` | — |
| `web/apps/admin/src/views` | `BillingView.vue`、`JobsView.vue` | — |
| `web/apps/admin/tests` | `browser.test.cjs` | — |
| `web/apps/org-admin` | `README.md` | — |
| `web/apps/org-admin/src/views` | `CoursesView.vue` | — |
| `web/apps/org-admin/tests` | `curriculum.browser.cjs`、`curriculum.test.cjs` | — |
| `web/apps/site/app/composables` | `usePublicationActions.ts`、`useSiteApi.ts` | — |
| `web/apps/site/app/pages/read` | `[id].vue` | — |
| `web/apps/site/tests` | `public.browser.cjs`、`public.test.cjs` | — |
| `web/apps/studio/src` | `types.ts` | — |
| `web/apps/studio/src/views` | `FavoritesView.vue`、`JobsView.vue`、`VideoCreateView.vue` | — |
| `web/apps/studio/src/views/video` | `workspace.css` | `exports.ts`、`recording.ts` |
| `web/apps/studio/tests` | `pages.test.cjs`、`studio-fixtures.cjs`、`studio.browser.cjs`、`video-content-operations.browser.cjs`、`video-content-operations.test.cjs` | — |

</details>

## 第四十七组：机构课程、模板、展映与积分直接事务

- `education.InstitutionCurriculumCommands` 接管课程完整课时保存、模板创建/修改和使用。事务锁定当前机构课程、课时原顺序及模板当前版本，保留课时 ID、正文、视频、教学关联、已有学习记录和模板使用次数；旧创建/使用请求只按当前授权读取原目标，不重放后来内容。
- `education.InstitutionExhibitionCommands` 接管展映创建、保存和删除，先在当前机构重新核对管理员身份、注册会话、原版本及可参展作品成员关系，再提交草稿/发布/归档字段、作品顺序、封面、审计和冻结回执。选择无效或跨租户作品时不产生部分写入，删除由明确命令回执表达。
- `billing.OrgQuotaCommandRepository` 接管管理员向机构成员发放额度和教师从本人 FIFO 积分转给当前班级学生。账户批次、机构已用额度、只追加账本、通知、审计及强类型原回执同事务提交；教师转分先在同一事务回收到期批次，再按有效余额扣减，余额不足、跨班目标、累计溢出和每个写入阶段故障均不留下半次结果。管理员回执在后续教师转分后仍保持原成员余额和池已用事实，当前配额视图单独读取最新账户；已提交回执只重验当前机构、操作者、登记会话、权限和请求摘要，目标成员后续停用、删除或调班不阻断同键及 GET 恢复。
- 迁移`000076`保护课程、课时和模板的命令边界、原身份及初始化/兼容投影，并允许无机构归属的平台公共课程继续沿用既有平台管理事务；`000077`保护展映原身份、原创建时间、租户作品成员和精确命令；`000078`建立账本顺序元信息、全局提交锁校验、RLS、不可截断/普通改写及兼容账本逐项一致性，拒绝跳号和有损降级；`000079`让课程媒体可见策略和课程投影同时承认`classes.teacher_id`任课教师，并幂等回填现有 active 师生的课程`user`引用。
- 课程媒体授权会随后续加入或恢复 active 的师生同步，只复制当前机构课程已有的`organization` scope 授权；实时班级/成员策略在成员停用或移出班级时立即撤权，不依赖清理旧`user`引用。课程 API、模板 API、展映 API和配额分配要求有效`requestKey`，恢复分别使用`GET /api/org/v1/curriculum-commands/{requestKey}`、`GET /api/org/v1/exhibition-commands/{requestKey}`和`GET /api/org/v1/quota/commands/{requestKey}`。
- 机构写入统一使用严格JSON，拒绝大小写变体、任意层级重复键、未知字段、缺失原版本和尾随JSON。全部`/api/org/v1/*`在鉴权前设置`Cache-Control: private, no-store`与`Pragma: no-cache`，健康检查、登录、刷新、成功、401/403/404/409/402/503和未知结果均已覆盖。
- Org Admin课程、作品/展映和配额页面只在`sessionStorage`保存机构、操作者、请求键、类型、目标和原版本，正文、封面及作品ID留在当前实例；账号或权限切换立即清空旧资格并隔离迟到回复。未知写入只查询对应原回执；只有该查询明确返回HTTP 404后，才显示二次确认的“人工结束未知状态”。弹窗明确提示404不证明写入未执行，确认后仅删除当前账号作用域的本机恢复元数据和写锁，不重发、不取消、不删除服务端回执，草稿继续保留。

文件：`education/{institution_commands,curriculum_commands,exhibition_commands}.go`、`billing/org_quota_commands.go`；`app/{institution_commands,institution_compatibility_commands,org_curriculum_commands,org_exhibition_commands{,_memory},org_quota_commands,org_curriculum,org_exhibitions,org_templates}.go`；`database/{org_curriculum_commands*,org_exhibition_commands*,org_quota_commands,point_ledger_order*,org_member_commands,education_projection,generation_projection}.go`、课程媒体引用投影；机构HTTP处理器、严格解码、路由与缓存中间件；迁移`000076`–`000079`；Org Admin课程、作品/展映、配额恢复与人工结束模块，以及领域、内存、PostgreSQL/RLS、HTTP、状态和浏览器回归；同步功能清单、代码地图、后端重构、OpenAPI及契约校验。

阶段检查：四端`pnpm typecheck`和`pnpm build:web`通过，四端页面累计418项全部通过（Site 54、Studio 167、Admin 122、Org Admin 75），机构后台当前构建浏览器13项通过。浏览器在1440、1024、768、390px四档宽度验证课程、展映和积分404人工结束弹窗均为整页无横向溢出且弹窗位于视口内。最终`go test ./... -p=2 -count=1 -timeout=1800s`全部通过，其中`internal/app`1133.460秒、`internal/platform/database`1403.314秒、`internal/platform/httpserver`708.613秒；`go vet ./...`通过。OpenAPI唯一键、2199个本地引用、机构请求/恢复/错误/回执生命周期契约、`docker compose config --quiet`、全部变更Go文件`gofmt -l`无输出及`git diff --check`均通过。回执生命周期修复后的真实PostgreSQL专项为6.193秒、HTTP专项为22.029秒。

实际查看`org-curriculum-review-mobile.png`、`org-works-exhibition-form-mobile.png`和`org-quota-allocation-mobile.png`：390px课程点评、展映表单和积分分配弹窗的中文、字段、提示、操作按钮及内部滚动可读，固定页脚未被横向截断；所用浏览器API均为内存夹具，不含凭据。真实事务、非超级用户RLS、逐阶段回滚、实际TCP丢失COMMIT回复后的原请求恢复、同键异输入、账号/权限切换和成员停用撤权另由隔离PostgreSQL验证。没有启动开发服务器或升级既有业务库。

本组完成不表示全部后端直接命令或外部副作用完成。`000079`已幂等回填当前有效师生按成员班级或`classes.teacher_id`应获得的课程`user`媒体引用，Down 保留历史引用并只恢复旧可见函数；停用、删除、移班、调班及教师失去任课关系由实时 RLS 立即撤权，不依赖清理历史引用。其他身份、社区、CMS、商业化、生成、正式视频音轨/产物、发票/归档外部副作用及真实供应商成本/完整尝试历史继续迁移，兼容快照桥接仍在，真实对象存储、审核、支付、消息和供应商联调不因隔离测试通过而宣称完成。

## 第四十六组：角色库、视频、卡牌和平台内容整理直接事务

- 独立角色库创建/编辑/删除/历史恢复/复制接入同一内容命令仓储。当前SQL作者、登记会话、角色版本、真实书本引用、运行生成任务和历史素材在事务核对；修改或恢复追加历史，复制生成独立标识和初始版本。删除只清目标当前/历史及相关旧私有回执，独立副本和素材保留，当次删除原结果可核对。
- 专用视频创建/保存、卡组创建/保存、卡面保存/增删和主题维护沿用内容原回执，命令共29种。完整项目、镜头或卡面原顺序、作品元信息、引用、审计和精确兼容补丁同事务提交。卡组保存实际返回`set/theme/cards`；新增卡使用套组条件版本，卡面保存/删除使用卡面版本。全局主题回执无用户作者，仅当前管理员`ai.write`可执行；文件保留系统归属，不升级上传/AI素材审核状态。
- 平台作品整理与系列整理保留独立字段规则，当前管理员/MFA/登记会话、原版本、真实作者和租户在关系事务核对。管理员先在既有只读内容范围查出作者，再按真实作者锁定资源，RLS不增加平台更新绕过。回收站恢复只恢复草稿，公开快照仍关闭；彻底删除继续检查真实任务、印刷、存证、作业、投稿和展映引用。
- `000073`/`000074`增加角色和创作命令初始化标记、身份/历史保护；旧历史只在内容和SQL微秒时间不变时补齐已知原纳秒。角色库和主题历史的真实`{}`→已知时间成功回填均已验证，普通UPDATE/DELETE明确由不可变保护拒绝。`000075`给新创作任务保存服务器来源摘要，开始前来源变化则供应商调用0次、释放1次、结算0次；新重试重新捕获来源，旧空绑定保留原开始核验与执行CAS，不猜造旧历史。
- Studio角色、视频和卡牌使用同键原版本恢复，刷新仅保存标识、目标、原版本和字段名，正文只留在当前实例内存。GET确切null后用户才可主动重试，普通表单支持重新填原资料；409/429保留标识，409后再次成功GETnull才允许本地放弃，放弃不发送写入或取消。保存期间保留后来草稿，恢复后暂停自动写；视频退出等待同范围已有保存，未知或失败不能导航。账号、项目和会话世代变化隔离迟到加载、保存、预估、生成和导出回复。
- Admin作品、系列和回收站采用独立管理员恢复模块。GET原结果null且授权读取明确证明原目标已不存在时，可只结束本地恢复；403、网络失败和读取失败仍保留。平台原结果重新检查当前权限，缺`works.preview`时不返回原稿。全部`/api/admin/v1/`在鉴权前设置`private, no-store`，401/403、成功及业务失败均已专项核验。

文件：`content/{commands,command_actor,library_commands,creative_commands,curation_commands}.go`、`video/commands.go`、`cards/commands.go`；`app/{content_compatibility_commands,library_commands,creative_commands,creative_commands_memory,admin_content_commands,generation_plan,jobs}.go`及原入口/seed/相邻测试；`database/content_library_*`、`content_curation_commands.go`、`creative_commands*`、生成来源及共用内容回执/投影/时间接线；内容/视频/卡牌/平台HTTP、缓存中间件及迁移`000073`–`000075`；Studio角色/视频/卡牌及私有样式、共享内容恢复、Admin作品/CMS/恢复模块；领域、SQL、app、HTTP、状态及浏览器专项和同步文档/OpenAPI/校验。

阶段检查：独立PostgreSQL16的`go test ./... -p=2 -count=1 -timeout=900s`全部通过，623.930秒（app378.621秒、SQL406.713秒、HTTP243.085秒）；`go vet ./...`通过。四端`pnpm typecheck`、`pnpm build:web`、OpenAPI唯一键和2089个本地引用、`docker compose config --quiet`通过；视频同范围在途保存修正后Studio再次typecheck/build及167项页面回归通过。四端页面累计408项全部通过（54/167/122/65），新22项状态专项均包含其中。当前构建浏览器累计107项通过：原96项与新增库1/视频2/卡牌3/平台5项；完整路由组的32个实际路由及父测试单独复验33项通过，四宽布局、CDP字体、数字和原业务断言不变。首次整组因全路由截图耗时超过父测试180秒预算，复验只关闭可选全路由截图输出，重点场景截图另行保存并实际查看，不将取消项作为通过证据。

隔离数据库专项覆盖当前SQL来源、原输入/跨实例、真实非超级用户RLS、回滚、实际TCP丢失COMMIT回复、初次回填/升降级、UTC零时间和旧精确版本。首轮学校HTTP夹具持有旧无Context入口时再调用公开直接命令，已改传真实mutation上下文且单例与最终整仓通过。生成租约替换诊断窗现为10秒，保留租约、输出和单次结算断言；最近完整app观测到的替换租约约5.606秒完成，未取得此前超时的具体故障阶段，不宣称已定位或修复生产死锁。完整本地 Worker 重启恢复测试使用20秒宽裕诊断窗，实际约5.66秒完成，仍保留单次尝试、原 request ID、积分释放和单次结算断言。每次文本状态保存仍会验证已存在的文件并提交兼容快照，这项既有成本随生成直接命令继续迁移。

实际查看平台系列普通重填和卡牌原请求/重填390px截图，中文与操作按钮可读，弹窗内部滚动及页脚完整，正文未进入sessionStorage，截图没有凭据。所有浏览器API由内存路由隔离，真实事务与权限另由独立PostgreSQL测试验证；没有启动开发服务器或升级既有业务库。机构课程、模板、展映与配额由第四十七组接续；其他身份/商业化/CMS/生成直接命令、正式视频音轨/产物、发票/归档外部副作用及真实供应商成本/完整尝试历史继续迁移，兼容桥接仍存在，整个后端目标仍在进行。

## 第四十五组：机构成员、教学与创作内容直接事务

- 机构成员创建、1–100行导入、启停和监护资料进入 `identity.OrgMemberCommands`。当前机构、操作员或教师、登记会话、班级和原条件在关系事务核对；账号、密码哈希、两种登录别名、零账户、两套班级关联、有效人数、审计与原回执整体提交。创建原请求只读取原资源，不重置密码；启停撤销成对会话，恢复不复活旧凭据。仅明确的手机号唯一冲突作为逐行业务409，其他SQL失败整体回滚，不暴露其他租户成员。
- `education.InstitutionCommands` 接续班级/作业创建、课时完成/取消、学生提交、教师点评、精选和设置。教师任课取成员班级与 `classes.teacher_id` 的真实关系；原回执仍核对当前班级访问。课程顺序、默认作业期限、零分、原提交和点评时间保留；通知、审计、冻结结果和精确兼容补丁同事务提交，不新增不存在的班级PATCH或版本。
- 内容13种命令接入 `content.CommandRepository`：作品创建/修改/复制/软删除/恢复/彻底删除，系列创建/修改/重排，创作设定保存，角色新增/删除/复用。准备与执行核对当前SQL身份、登记会话、归属和精确版本，原输入回执先于新版本和限流检查；原请求返回冻结结果，不重放后续状态。管理员写权限与原稿预览权限分别核对，缺少 `works.preview` 的结果不携带原稿结构。
- 新封面先生成纯SVG，再登记受保护文件，业务事务验证真实文件归属、路径、哈希和尺寸后关联；文件登记不在持有状态提交锁的业务事务中调用。作品复制同时重映射角色、画布对象、分镜和页面引用，作者正文和字体保留。彻底删除核对真实任务、印刷、存证、作业、投稿和展映引用，只清理目标内容、历史、引用、相关回执和对应阅读进度。
- `000071` 增加机构命令结果、源时间、课程顺序及初始化标记，旧缺列能力保持兼容；`000072` 增加内容命令强制RLS、不可变回执和资源清理索引。初次差异、额外SQL证据、普通兼容写丢失回执和有损降级均拒绝。旧已提交封面仅在当前SQL素材元数据完整匹配时允许补齐空归属，不能覆盖已有归属或复用删除文件。
- 机构成员原结果查询与 Studio 作品/向导恢复保持主体隔离。成功GET返回null后才开放用户主动同请求重试；正文只在当前实例内存，刷新仅保留键、路径、目标、原版本及字段名，通过普通表单重填。重试409/429仍保留原标识，409后再次成功查询null才可显式放弃本地恢复；放弃不发送取消或写请求。向导保留后来草稿，原角色不重复创建；账号、会话世代和作品变化隔离迟到回复并清空旧表单和封面资料。

文件：`identity/org_member_commands.go`、`education/institution_commands.go`、`content/{commands,work_commands,character_commands}.go`；`app/{content_commands,content_commands_memory,institution_commands,institution_commands_memory}.go` 及原业务入口、提交协调、纯SVG和素材审核标记；`database/org_*commands*.go`、共享机构scope/receipt/projection、`content_commands*.go`、`book_commands.go`及相邻读取/投影；机构/内容HTTP处理器与路由、迁移`000071`/`000072`；Org成员、Studio作品/向导和原请求恢复模块、状态/浏览器回归；同步功能清单、代码地图、重构、数据库和OpenAPI/校验。

阶段检查：独立PostgreSQL16的 `go test ./... -p=2 -count=1 -timeout=900s` 全部通过（536.206秒，应用326.084秒、数据库344.055秒、HTTP207.715秒），`go vet ./...` 通过。四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共386项（Site54、Studio151、Admin116、Org65）通过。当前构建浏览器合计96项通过，其中Studio58项覆盖全部原路由与新增恢复操作，其余三端38项已验证；0失败/0取消/0跳过。最后账号表单清理后重新构建Studio，实际Works恢复状态5项及两类恢复浏览器通过。OpenAPI唯一键及1976个本地引用、`docker compose config --quiet`、gofmt和diff检查通过。首次整仓进程被验证工具中断，不作为通过证据；上述完整结果来自恢复后的独立检查。

真实PostgreSQL、HTTP和竞态专项覆盖当前SQL来源、跨实例、当前角色/班级/会话、100行导入、24个成员写步骤回滚、真实非超级用户RLS、冻结结果、准确旧时间、初次回填、升降级及实际TCP丢失COMMIT回复。内容专项覆盖真实封面文件/下载/哈希、旧空归属严格补齐、重放不重复准备文件、复制引用独立、真实业务引用阻止彻底删除和管理员原稿过滤；最终整仓检查包含当前HTTP完整包。

验收中修复了两处业务问题：直接命令准备原结果前先标记直接提交，防止重放再次保存整站快照；素材批准/驳回自行标记脏数据，避免下一次SQL刷新丢失尚未提交的批准。失败响应仅保存已有脏数据，无效请求不产生空快照提交，失败登录计数仍持久化。测试夹具改用真实登记会话；竞态夹具停止其隔离实例的后台循环后才替换计数仓储，生产锁和权限未放宽。

实际查看 `studio-works-explicit-retry-mobile.png`、`studio-book-original-retry-mobile.png` 和 `studio-book-reentered-character-mobile.png`：390px恢复提示、普通输入和页脚操作可读，角色弹窗内部滚动及固定页脚完整；四档宽度无整页横向溢出。截图和网络夹具不含凭据，API请求全部在测试内存路由完成；真实事务和权限另由隔离数据库验证。

全部数据库回归使用随机隔离schema及任务临时目录，既有业务schema未升级，未启动开发服务器或发送真实消息。平台内容整理、独立角色库、专用视频/卡牌由第四十六组接续，机构课程/模板/展映/额度由第四十七组接续；其他直接领域命令、正式视频音轨、发票/归档外部副作用和供应商费用/完整尝试历史继续迁移，兼容快照桥接仍存在，全后端目标继续进行。

## 第四十四组：管理员TOTP、受限绑定与身份直接事务

- 管理员登录校验账号独立的6位SHA1 TOTP，30秒步长与相邻窗口允许时钟偏差，已消费窗口不能重复使用。设备密钥按账号绑定的AES-GCM保存，原请求使用独立派生HMAC摘要；密码、动态码和明文密钥不进入SQL回执、审计或截图。已有旧配置码账号只能进入受限迁移，不能取得普通后台权限；新账号直接进入首次绑定。
- 登录、绑定、确认、设备轮换、关闭、刷新与退出接入直接身份事务。当前账号、登记会话、版本和验证要求与因子、原结果、会话撤销及审计一起提交；兼容状态只维护精确JSONB补丁。原请求重放不重复消费或签发，失败回滚全部写入；COMMIT回复丢失后先核对原结果。普通后台、私有媒体与相邻领域仓储均拒绝尚未完成绑定的旧会话。
- 绑定凭据只可读取或确认本次绑定，10分钟有效，5次错误后取消。成功后保留`consumed`原状态、清除临时密钥并撤销全部旧平台会话；原token在有效期内仍可只读核对终态，不能借此再绑定、刷新或访问本人资料。当前账号资料编辑不能直接关闭已要求或已绑定的因子。
- 生产要求独立`ADMIN_MFA_ENCRYPTION_KEY`及持久强制验证；首次超级管理员可使用显式`ADMIN_BOOTSTRAP_PASSWORD`初始化，不修改已有账号密码。读取与初始化拒绝SQL/兼容因子差异或额外原证据，迁移拒绝有损降级。认证成功及错误响应均为private/no-store，登录与确认审计关联实际requestId。
- Admin登录与`/security`只在组件内存保留绑定资料和本次凭据。Confirm的401/429、未知503先查询原绑定；pending后才允许用户显式输入下一码和新请求标识。begin/disable POST的重新验证401不触发共享客户端自动刷新、重放或清除合法会话，先只读核对本人状态。刷新、账号变化和迟到回复不能恢复旧绑定密钥。

文件：`identity/{admin_mfa,admin_auth_policy,totp,mfa_cipher}.go`及领域回归；`app/{admin_authentication,admin_mfa_memory,admin,admin_accounts,admin_publications,persistence,service,seed}.go`；`database/admin_auth_*`、`admin_mfa_*`、身份/媒体会话校验及投影；HTTP认证、`handlers_admin_mfa.go`、路由与缓存中间件；迁移`000070`、配置示例；Admin登录、会话、本人安全、绑定组件、状态/浏览器回归，共享API Client；功能清单、代码地图、重构、数据库与OpenAPI/校验同步。

验证通过：独立PostgreSQL16的`go test ./... -p=2 -count=1 -timeout=600s`、`go vet ./...`；`go test -race ./internal/identity ./internal/app ./internal/platform/database ./internal/platform/httpserver -p=1 -run '^TestAdminMFA|^TestPostgresAdminMFA|^TestPostgresHTTPAdminMFA|^TestAdminAuth' -count=1 -timeout=300s`。四端`pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages`共363项（54/129/116/64），共享Client另12项通过。13个当前构建浏览器入口共89项验证通过，0取消/0跳过。OpenAPI唯一键及1794个本地引用、`docker compose config --quiet`、gofmt与`git diff --check`通过。

真实数据库与HTTP覆盖同码并发仅一次成功、跨账号/实例、受限token拒绝后台/刷新、轮换和关闭、5次失败及共享重新验证锁定、会话成对撤销、原结果、逐步骤回滚、COMMIT回复丢失、当前权限、真实非超级用户RLS、原时间精度、回填冲突、安全降级、令牌到期和原凭据哈希损坏。旧测试夹具先随机化初始密码并完成真实绑定，再执行原管理业务断言；普通会话初始数量与LastLoginAt不改变。最后内存摘要与SQL操作格式已统一，相关内存专项通过。

实际浏览器覆盖登录受限绑定、原结果核对、账号切换与刷新清理、设备轮换/关闭、required边界及三类401失败恢复。截图`admin-mfa-binding-mobile.png`、`admin-mfa-security-desktop.png`、`admin-mfa-status-mobile.png`已核对，密钥以等长占位符遮盖，密码/验证码清空，390px布局与主要操作可读。两个首次浏览器失败来自URL等待通配符无法匹配查询中的`/security`；改用精确pathname/notice/redirect判断并保留原10秒超时，复验对应两项全部通过，业务断言未削弱。

完整检查后补充的新鲜生产初始化专项已通过：生产Open与全部迁移、空旧验证码配置和随机初始密码可进入首次受限绑定；确认不创建普通会话，已有账号不受后续初始密码配置影响，弱初始密码拒绝启动且不回填业务数据。该专项只验证MFA启动与密码边界，不代表外部支付等生产配置已联调。memory→SQL原请求回填专项也已通过：两次密码重置与一次绑定后，已消费确认及当前登录原回执保留原结果、时间、会话与计数；未确认旧内存授权纪元不得静默取得SQL当前确认权限，需要重新开始绑定，原payload与源时间完整保留。新安装及相邻应用/HTTP集合复验通过，不因旧夹具绕过新绑定边界。

所有数据库回归仅使用随机隔离schema与临时目录；未升级已有业务schema、启动开发服务器或发送真实消息。其余直接领域写命令、正式视频音轨/产物、发票/归档外部副作用及供应商费用/完整尝试历史继续迁移，全目标保持进行中；设备轮换不证明主加密密钥版本轮换或账号恢复已完成。

## 第四十三组：后台公开状态、举报处置与原结果恢复

- 单作品下架/恢复、单举报受理/解决/驳回/核实下架及批量处置接入社区直接命令，HTTP共用可取消请求入口。当前SQL管理员/登记会话、作品/快照及举报同事务核对；恢复重查作者、监护/机构策略、素材及原机器任务绑定，原正文/字体和创作草稿保留。
- 举报下架停止所有公开/待审版本及原机器任务，运行尝试记录取消，迟到结果不再公开。原自动审核绑定作者、作品、快照、审核记录和内部能力，其他成功任务不能替代；任务读取故障保留真实存储错误。
- 批量最多50个作品/100条举报，原顺序去重，保存点只隔离逐项业务失败。成功项、通知、逐项/批量审计、原结果及兼容JSONB补丁整体提交；数据库错误整体回滚，同作品多举报保留各自决定。原请求在后续变更后仍返回原结果，不能复用到其他操作/参数。
- `000069` 的原回执、私有摘要/清理索引和强制RLS同步兼容状态，初次额外SQL证据或有损降级拒绝。普通兼容写不能改写/移除；合法作品彻底删除或相关用户注销清理回执，注销同时补齐编辑器和发布原正文回执清理。
- Admin作品及举报保存管理员隔离的原标识、目标、动作、版本/快照，说明和证据保留在页面内存。刷新只查询原结果和当前状态；空回执继续锁定，填写原说明后可显式同请求重试；成功后的读取失败仍保留原标识。账号/会话世代变化清理当前页面并隔离迟到响应。

文件：`community/moderation_commands.go`；`app/moderation_commands{,_memory}.go` 及原入口、提交协调和注销/清理接线，`database/moderation_{commands,work,reports,effects,receipts}.go`、机器任务绑定/尝试取消辅助、HTTP处理器/路由、迁移`000069`；Admin `lib/moderation.ts`、作品/审核页面和状态/浏览器回归；同步功能清单、代码地图、重构、数据库及OpenAPI/校验。

验证通过：独立PostgreSQL16的 `go test ./... -p=2 -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/ai ./internal/community ./internal/app ./internal/platform/database ./internal/platform/httpserver -p=1 -run '^TestModeration|^TestPostgresModeration|^TestPostgresHTTPModeration|^TestPublication|^TestPreparePublication|^TestPostgresPublication|^TestPostgresHTTPPublication' -count=1 -timeout=300s`。四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共347项（54/129/100/64）；12个当前构建浏览器入口80个用例最终通过，0取消/0跳过。OpenAPI唯一键/1721个本地引用、`docker compose config --quiet`、gofmt及 `git diff --check` 通过。

真实数据库/HTTP覆盖下架/恢复、原结果、100条批量、各写入步骤失败回滚、当前角色/监护/素材、机器对象错配、COMMIT回复丢失、跨实例读取及注销清理。迁移专项按正式 `InitializeEditorProjection` 启动入口证明额外SQL证据拒绝回填，升降级保留原结果。首次专项错误地用原始快照Load判断回填，已按实际入口修正后通过；原始Load职责保持不变。

浏览器验收覆盖原下架刷新、空回执继续锁定、同标识/版本/快照显式重试、原举报批量刷新及准确原结果，1440/1024/768/390四档布局无整页溢出。截图 `admin-work-original-mobile.png` 和 `admin-report-original-mobile.png` 已核对提示、主要操作和批量结果可读。全量并发启动时4个入口在业务交互前触发8秒加载超时，保持原超时与业务断言，串行复验对应入口全部通过；网络夹具不替代真实数据库事务与权限证据。

所有数据库回归仅使用随机隔离schema与临时目录，既有业务schema未升级，未启动开发服务器或发送真实消息。其他直接领域命令、身份/TOTP、正式视频音轨/产物、发票/归档外部副作用及真实供应商费用/完整尝试历史继续迁移，全目标保持进行中。

## 第四十二组：发布、撤回、审核与持久自动审核

- 星页、视频和卡牌发布从当前SQL来源冻结不可变快照，原作者正文、字体、顺序和版本保留。用户/会话、监护授权、机构策略及素材审核状态同事务核对，未成年人自动审核另检查数据处理授权。新待审版本保留旧公开版本直到批准，撤回/替代关闭旧待审记录，迟到审批不重新公开。
- 发布、撤回、批准和驳回直接提交作品、快照、历史/素材引用、通知、用户事件、审计与原回执；兼容字段以同事务JSONB补丁维护，不重放整站候选。同主体原请求复用原结果，跨操作/作品/参数复用拒绝；查询重验当前身份/会话，不返回私有摘要。管理员窄查找与真实非超级用户RLS覆盖当前审核对象；同父集合补丁只初始化一次，保留新旧版本和各审核记录。
- `000068` 提供原请求回执、不可变保护、机器状态/任务标识与严格回填标记；普通兼容写不能移除/改写原回执，合法作品彻底删除才清理。来源差异、额外SQL证据、有损降级或丢失机器要求时拒绝降级。
- 数据库模式配置外部审核时，发布与原任务/持久队列同事务提交，HTTP返回taskId并立即结束。Worker先提交开始状态，再释放写入口审核冻结正文，按当前租约/执行标识保存结果；最多三次失败、撤回/替代取消、迟到结果拒绝。自动审核未成功不可人工批准，拦截只停止目标新快照；内部审核不扣创作积分，尝试起止和终态写入关系表。上游经 `ai.ModerationProvider` 网关校验地址/响应大小/上下文，原请求与幂等标识保留，凭据只进入服务端请求头。
- Studio发布/撤回保留原请求与版本，未知或成功后的读取失败只查询原结果，再读取实际作品状态；刷新不自动写入，空查询后仅允许同请求显式重试。审核端带准确快照与管理员隔离请求，机器未完成时禁批，未知时查询原结果与当前队列。sessionStorage只包含主体隔离标识和版本，不保存正文、说明或凭据。

文件：`community/publication_command.go`、`ai/moderation.go`、应用发布/审核入口与Worker分派、`database/publication_{commands,status_commands,source,review_state,media,events,receipts,moderation}.go`及投影/状态/删除接线，HTTP路由/处理器和迁移`000068`；Studio发布恢复模块/弹窗、审核端机器状态与原请求恢复、对应状态/浏览器回归；同步功能清单、OpenAPI/校验、数据库、代码地图和重构文档。

验证通过：独立PostgreSQL16的 `go test ./... -p=2 -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/ai ./internal/community ./internal/app ./internal/platform/database ./internal/platform/httpserver -p=1 -run '^TestPublication|^TestPreparePublication|^TestModeration|^TestPostgresPublication|^TestPostgresHTTPPublication' -count=1 -timeout=300s`。四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共343项（54/129/96/64）；12个当前构建浏览器入口共80项，0失败/0取消/0跳过。OpenAPI唯一键/1681个本地引用、Compose配置、gofmt及diff检查通过。专项覆盖当前来源、原输入重放、新旧公开切换、失败步骤全部回滚、真实RLS、COMMIT响应丢失、监护/素材变化、机器有界失败和拦截、等待不阻断文档保存、冻结正文独立及零创作积分检查。

浏览器专项覆盖发布结果核对、原请求刷新恢复、机器禁批和查询原审核；1440/1024/768/390四档布局、实际微软雅黑和数值形式按当前构建验证。事务、权限、失败与等待由真实数据库/HTTP证据证明，浏览器网络夹具不等同上游真实账户联调。

截图核对 `studio-publication-original-mobile.png` 与 `admin-machine-review-mobile.png`，核对提示、主要操作与滚动快照可读。首次机器禁批断言遇到浏览器辅助方法对option的状态判断差异，DOM诊断已证明disabled属性实际生效；回归改为验证原生属性并继续测试启用/处理/原请求查询，全部通过，没有放宽生产禁批规则。

全部业务数据库回归仅使用随机隔离schema及临时目录，未升级既有业务schema、启动开发服务器或发送真实消息。其他业务直接命令、后台下架/举报等处置、正式视频音轨/产物、发票/归档外部副作用和真实供应商费用/完整尝试历史继续迁移；内存开发兼容通道及真实模型/资金/短信/税务/生产联调不由本组证明，全目标仍未完成。

## 第四十一组：编辑器历史、页操作与原恢复查询

- 手动版本、历史恢复和服务端增删页接入直接事务。领域规则校验原文档版本、复制来源、插入位置、比例和页数；复制重新分配页/对象ID且不改原对象，手动历史不推进文档时间，恢复在当前版本后保存新文档，会员降级仍可减少已有页数，最后一页不得删除。
- 当前用户/登记会话、作品、SQL文档与不可变历史在同一命令事务核对；文档/作品、历史、当前/历史素材引用、原回执及兼容字段一起提交。私有媒体和已删除素材不能通过恢复为自己授予访问权，原作者待审媒体仍可保留私有历史，原字体与正文不改写。
- `000067` 保存作者隔离的操作、原请求、摘要、精确结果和时间，并增加强制RLS、不可变保护和回填标记。同请求在后续编辑后仍返回原历史/页面/恢复文档，跨操作、作品或参数复用拒绝；原结果查询只读，不返回私有摘要。普通兼容写入必须保留 `editorCommands` 原结果，合法作品彻底删除才清理；初次差异和有损降级拒绝。
- Studio先保存当前修改，再带原版本/请求恢复。未知提交或已提交后的读取失败保留原画布并阻断新恢复、保存和离开；刷新仅恢复标识并查询原操作。查询空结果后只允许用户显式使用同一请求重试，版本冲突可刷新已保存当前草稿后重新选择。账号/作品/会话世代变化隔离迟到回复，包括切换后重回原账号；sessionStorage只包含原请求、历史ID和原版本。浏览器本地增删页和撤销继续通过文档保存提交。
- 历史对比读取同一只读事务的当前SQL草稿和指定SQL历史，不因兼容缓存未收录历史而失败；三类页面摘要合计最多60项，保留原中文字段截断提示，读取失败不返回旧对比。

文件：`editor/{commands,version_diff,repository,save}.go`、`app/{editor,editor_mutations,editor_mutations_memory,editor_command,persistence,service,work_removal}.go`、`database/{editor_mutations,editor_version_diff,editor_command_write,editor_command_projection,editor_document_command,editor_document_media,domain_command,editor,projection_versions,state}.go`，HTTP处理器/路由、素材引用、迁移`000067`；Studio编辑器/私有样式、恢复状态与浏览器测试；同步OpenAPI/校验、功能清单、代码地图、重构和数据库说明。

验证通过：独立PostgreSQL16的 `go test ./... -p=2 -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/editor ./internal/app ./internal/platform/database ./internal/platform/httpserver -p=1 -run '^TestEditorCommand|^TestEditorMutation|^TestEditorVersionDiff|^TestPostgresHTTPEditorMutation|^TestPostgresHTTPDocumentSave' -count=1 -timeout=300s`。四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共339项（54/126/95/64）；12个当前构建浏览器入口共79项，0失败/0取消/0跳过，恢复弹窗覆盖1440/1024/768/390四档宽度及实际微软雅黑和等高数字。`python api/openapi/verify_contracts.py` 唯一键/1634个本地引用、`docker compose config --quiet`、gofmt和 `git diff --check` 通过。

专项证明SQL当前文档/未入缓存历史、手动历史时间、复制独立性、会员降级删页、版本冲突、并发同请求、原恢复/页/历史结果重放零写入、跨操作/作品拒绝、失败步骤整体回滚、回执不可变、严格初次投影/有损降级、真实非超级用户RLS和COMMIT发送/回复故障后的原证据核对。HTTP覆盖旧入口兼容、单次提交、原恢复查询、回执失败503无部分状态和跨作者拒绝。浏览器覆盖未知结果、刷新只查询、控件锁定、原标识保留、当前版本恢复和窄屏弹窗；网络夹具不代替真实数据库事务证据。

截图核对 `studio-editor-restore-original-desktop.png` 和 `studio-editor-restore-original-mobile.png`，恢复提示和查询/原请求重试按钮完整可读，未确认时关闭/对比/新恢复保持锁定，原画布继续保留。测试实例曾停止，确认进程不存在与端口空闲后恢复同一隔离数据目录，用户数据库保持原进程；所有业务回归仍使用随机隔离schema与临时目录。未启动开发服务器、修改既有业务schema、发送真实消息或验证真实模型/资金/税务/供应链联调。其他直接业务命令、发布/审核、正式视频音轨/产物、发票/归档外部副作用和真实成本/尝试历史继续迁移，阶段完成不代表全目标已完成。

## 第四十组：编辑器文档直接事务保存

- `editor.DocumentCommandRepository` 在事务内核对当前用户/登记会话、作品归属、SQL文档及有效会员页数；直接更新目标文档、作品元信息、不可变历史、原输入回执和媒体引用，同事务补丁兼容JSONB状态，不接收整站候选快照。当前权益由共用规则计算，作者正文及字体保留。
- 不同作品按各自当前文档并发保存，不被旧进程整站缓存覆盖；同文档旧输入保持409。原输入在后续保存后仍返回原版本/时间，回执查询不产生新提交。COMMIT发送失败或成功响应丢失通过精确原事务证据核对，新实例后续修改不影响原提交确认；未确认时禁止自动重放。
- 实际媒体字段先检查旧授权再写新引用，私有素材不能通过新文档为自己授权；普通正文/标识引用只保护删除。原作者可保存待审素材，已删除素材与正在清理/已清理文件拒绝引用。仅替换当前文档引用，新历史引用追加，其他来源及原历史权限保留。
- 请求把已持有的可取消入口传给直接命令，独立调用等待进行中的写入；命令后HTTP中间件在无额外待提交内容时跳过持久化，不在成功/失败/未知结果后重放整站快照。提交后刷新失败保留恢复状态，后续读取实际提交而不再次执行命令。
- `000066` 增加窄作品查找与素材/引用RLS，禁止修改/删除原历史和保存回执；合法作品彻底删除通过明确作品上下文清理。真实非超级用户连接与策略升降级覆盖保存和越权拒绝，没有新业务列或正文回填。

文件：`editor/repository.go`、`billing/free_quota.go`、`app/{editor,editor_command,state_mutation,service}.go`、`database/{domain_command,editor_document_command,editor_document_media,editor}.go`；HTTP保存处理器/中间件，三个专用测试文件、导出相邻回归、迁移`000066`，同步OpenAPI/校验、数据库、功能清单、重构文档和代码地图。

验证通过：独立PostgreSQL16的 `go test ./... -p=2 -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/app ./internal/platform/database ./internal/platform/httpserver -p=1 -run '^TestEditorCommand|^TestEditorDocumentCommand|^TestPostgresHTTPEditorCommand|^TestPostgresHTTPDocumentSave' -count=1 -timeout=300s`。四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共333项（54/120/95/64），当前构建浏览器78项，0失败/0取消/0跳过；`python api/openapi/verify_contracts.py` 唯一键/1582个本地引用及文档命令契约、`docker compose config --quiet`、gofmt与 `git diff --check` 通过。

专项覆盖SQL当前文档/元信息与旧聚合独立、跨作品并发/同文档冲突、当前会话/会员变化、私有媒体拒绝及待审媒体保存、原历史引用、删除文件、普通文字不授予媒体权、各写入步骤注入失败全部回滚、历史不可变/合法彻底删除、非超级用户RLS及真实COMMIT发送/回复故障。HTTP验证仅推进一次兼容版本、原回执重放零写入、引用失败503无部分状态与显式恢复。会话停用/撤销测试遵循真实授权版本失效，不通过重新启用复活旧会话。

截图核对 `studio-editor-work-1-desktop.png` 与 `studio-editor-work-1-mobile.png`，实际路由的保存/预览/导出、微软雅黑、数字、窄屏控件及原作者画布字体沿用当前构建证据。浏览器采用隔离API，保存事务由真实PostgreSQL/HTTP证明。其他直接写命令、正式视频音轨/产物、发票/归档外部副作用和真实成本/尝试历史仍继续迁移；本组不代表全目标已完成，不包含真实模型/资金/短信/税务/生产升级联调。测试没有启动开发服务器、改动既有业务schema或发送真实消息。

## 第三十九组：账户状态、对账与活动参与关系读取

- 免费配额、当前注销请求、有效监护授权及平台积分对账进入领域仓储，当前主体/角色和登记会话在同一只读重复读事务核对。查询不创建账户、不发积分、不改变生命周期状态；读取失败维持1507并禁止缓存。
- 每日资格按 UTC、当前会员及原领取时间计算，未来记录不重复领取；对账使用完整追加顺序及同一核对时间，保留历史负数结算、held-only结算、各项账本语义和实际余额/冻结差异，汇总溢出拒绝。
- `000065` 同步每日领取、当前注销标记和监护历史，原时间/政策/范围保留；本人状态只读RLS和公开赛事作品只读范围各自验证，初次冲突拒绝覆盖，有损降级拒绝。
- 活动报名仅读本人，赛事匿名只返回榜单摘要，本人投稿及逐评委点评保持私有；榜单须审核通过、有评分、同作者快照仍公开且作品未删除。零分有效，下架后本人仍可核对原提交，公开榜单即时排除。

文件：`billing/{free_quota,reconciliation,reconciliation_test,commerce_repository}.go`、`identity/repository.go`、`cms/{repository,competition}.go`；`database/{account_reads,account_read_projection,account_reads_test,activity_participation,state,projection_versions,projection_fields,source_timestamps}.go`；`app/{quotas,commerce_repository,identity_repository,cms_repository,activity_competition}.go`；HTTP `handlers_quotas.go`、`handlers_privacy.go`、`handlers_guardian.go`、`handlers_public.go`、`account_reads_postgres_test.go`；迁移 `000065`、OpenAPI/校验、数据库、功能清单和架构文档。

验证通过：独立 PostgreSQL 16 的 `go test ./... -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/billing ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestReconciliation|^TestFreeQuota|^TestAccountRead|^TestActivityRead|^TestPostgresHTTPAccountRead|^TestPostgresHTTPActivityRead' -count=1 -timeout=300s`；四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共333项（54/120/95/64）及当前构建浏览器78项，0失败/0取消/0跳过。`python api/openapi/verify_contracts.py` 唯一键/1578个本地引用及新增账户/活动读取契约、`docker compose config --quiet`、gofmt和 `git diff --check` 通过。

领域、数据库和HTTP覆盖对账/UTC/未来记录/溢出、本人状态、历史/精度、零分/私有投稿、会员变化、退出拒绝、RLS只读、迁移往返及候选失败回滚；真实HTTP覆盖领取/重复领取、注销撤销、监护提交/撤销、报名/投稿/下架、财务权限与读表故障。活动HTTP夹具的旧前缀已按实际 `/api/public/v1/cms/activities` 修正。初轮全量发现新的赛事作品读取策略依赖 `work_deleted`，阻止旧社区迁移的空数据降级；策略改为基于既有发布状态及作品删除时间，查询保留完整可读条件，针对性升降级及再次完整Go通过。业务路由与公开边界没有放宽。

继续范围：全部直接领域写命令、正式视频音轨/产物、发票/归档外部副作用和真实成本/尝试历史；关系读取完成不等于聚合写协调已退出。本组不覆盖真实资金、模型、短信、公证、供应链或生产升级，未启动开发服务器、发送真实消息、改动既有业务schema或创建Git提交。

## 第三十八组：配置、账本、邀请及审核标签关系读取

- 模型供应商/映射、音色/音乐/画风与官方/个人预设读取迁入领域仓储，当前主体、权限及登记会话在同一只读重复读事务核对。后台包含停用项，用户只取启用目录和本人/官方预设；私有供应商配置与他人个人提示词不返回，读取错误不回退旧缓存。
- 用户账本先按本人和类型筛选再取100条，平台50条分页和准确总数在同一事务读取，保留追加顺序与原时间。邀请摘要/审核及价格历史保留原纳秒排序；奖励仅计accepted记录，不创建缺失账户或修改余额。注册使用来源邀请码时分配独立本人码、记录有效邀请人；旧账号不重写。
- 素材审核核对当前素材归属，删除素材退出待审队列，已确认历史保留。标签目录统计实际未删除作品，推荐要求实际可读的同作者发布快照并读取当前公开互动量；撤回/删除即时排除，查询不修改引用计数。
- `000061`–`000064` 提供强制 RLS、回填标记、原时间和创作目录/预设关系表。管理员邀请读取与写策略分离，价格历史仅允许原内容不变的首次时间补齐；已有 SQL 差异或额外记录拒绝回填，有损降级拒绝。预设创建/最近使用自行标记待提交，候选失败一起回滚。

本组文件：`ai/{catalog,configuration_repository}.go`、`billing/{account_activity,commerce_repository}.go`、`admin/operations_repository.go`；`database/{ai_configuration,ai_configuration_projection,ai_configuration_test,ai_catalog_test,account_activity,account_activity_projection,account_activity_test,catalog_moderation,catalog_moderation_projection,catalog_moderation_test,commerce,domain_read,projection_versions,projection_fields,source_timestamps,state}.go`；`app/{ai_configuration_repository,catalog,commerce_repository,admin_billing,billing,identity_repository,auth,operations_repository,tag_catalog}.go`；HTTP `handlers_admin.go`、`handlers_jobs.go`、`handlers_billing.go` 和三个对应的 `*_postgres_test.go`；迁移 `000061`–`000064`；OpenAPI及校验、功能清单、代码地图、数据库及重构文档。

验证通过：独立 PostgreSQL 16 的 `go test ./... -count=1 -timeout=480s`、`go vet ./...`，以及 `go test -race ./internal/ai ./internal/billing ./internal/admin ./internal/identity ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestAIConfiguration|^TestConfigurationProviderCatalog|^TestAccountActivity|^TestCatalogModeration|^TestPostgresHTTPConfiguration|^TestPostgresHTTPAccountActivity|^TestPostgresHTTPCatalogModeration|^TestRegister|^TestInvite|^TestModeration' -count=1 -timeout=300s`。四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共333项（54/120/95/64）；当前构建浏览器78项全部通过，0失败/0取消/0跳过，1440/1024/768/390四档布局、实际微软雅黑、等高等宽数字、账本与配置失败恢复保留。`python api/openapi/verify_contracts.py` 的唯一键、1565个本地引用及新增读取/邀请契约，`docker compose config --quiet` 和 `git diff --check` 均通过。

截图已核对 `admin-ai-providers-mobile.png` 与 `admin-billing-ledger.png`，配置卡片、中文和数值可读，账本弹窗完整可见。浏览器使用当前构建和隔离 API；真实注册、邀请奖励、个人预设、素材审批、目录和账本由独立 PostgreSQL/HTTP 回归证明。

继续范围：积分对账、免费配额、剩余账号/活动查询、全部直接领域写命令、正式视频音轨/产物、发票/归档外部副作用和真实成本/尝试历史。业务写入仍经兼容快照协调；本组不证明真实模型、资金、短信、税务或生产升级已联调。未启动开发服务器、修改既有业务 schema、发送真实消息或创建 Git 提交。

## 第三十七组：机构作品配额与平台任务关系读取

- 机构作品/精选/原稿/配额与平台任务数组/分页/详情接入领域仓储，在同一只读重复读事务核对当前角色、登记会话、成员/任课班级和实际数据。账户查询不创建缺失记录、不修改积分批次；读取失败延续1507，敏感响应禁止缓存。
- 教师主体仅本人及负责班级学生，成员班级与 `classes.teacher_id` 同样生效；教学、成员、学情、作品及私有媒体共用班级解析，其他教师、停用/注销/移班和跨租户成员排除。机构原稿保留作者字体、结构化文档与原创作结构。
- 平台任务计完整未删除总数，保留当前筛选、准确详情和旧200条数组上限。同SQL微秒的任务按可追溯原纳秒排序，不以标识替换时间顺序。原重试键按当前操作员隔离，复用时继续检查原用户/任务；`000060` 将索引改为操作员+请求键，不改原数据，跨操作者同键存在时拒绝退回全局索引。
- 真实非超级用户 RLS 验证机构原稿/配额和平台任务，只读事务不能删除业务数据。真实 HTTP 覆盖 TeacherID 任课、学生移班后目录/预览/配额撤权、已提交任务读取、注销/退出及关系表故障。207条任务验证完整分页，原纳秒倒序、跨操作员请求键和降级拒绝均有独立数据库回归。

本组文件：`orgadmin/library_repository.go`、`ai/administration_repository.go`；`database/{school_scope,school_library,school_library_test,school_jobs_rls_test,admin_jobs,admin_jobs_test,content_directory,statistics,education,identity,media_access,media_access_test,domain_read}.go`、`000060_school_library_jobs.sql`；`app/{org_library_repository,org_work_preview,admin_generation_repository,admin_generation_repository_test,admin_jobs,education,service,persistence}.go`；HTTP任务/机构处理器与`school_jobs_postgres_test.go`；OpenAPI、契约校验、功能清单、代码地图、数据库和重构文档。

验证通过：独立PostgreSQL 16的`go test ./... -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestSchoolLibrary|^TestAdminJobRepository|^TestPostgresHTTPSchoolLibrary|^TestAdminJobRequests|^TestPostgresHTTPMedia|^TestStatisticsInstitution' -count=1 -timeout=300s`；四端`pnpm typecheck`、`pnpm build:web`和333项`test:pages`（54/120/95/64）；Compose、OpenAPI唯一键/1521个本地引用及新增机构/任务契约、gofmt与diff检查。最新四端构建浏览器78项全部通过，0失败/0取消/0跳过，机构预览/配额和平台任务页面的四档布局、实际微软雅黑、等高数字及失败恢复沿用当前构建验收。

初轮原稿RLS误用了不存在的编辑器作者列，现改为实际作品关联；测试修改的页数组与原历史共享，现复制页数组并推进新文档版本，不放宽不可变保护。重试键原全局唯一约束与操作者隔离要求不符，现同步修改应用和索引，退回旧索引前检查冲突。HTTP创建任务使用既有`/api/v1/tools/chat/runs`，没有新增无效POST任务入口。全量媒体回归中“未分配班级”夹具实际设置了同一教师的TeacherID，现使目标班级没有此任课关系；针对性媒体/HTTP及再次完整Go通过，线上权限未放宽。

继续范围：剩余AI配置、素材审核、账务/邀请/标签读取，全部直接领域写命令、正式视频音轨/产物、发票/归档外部副作用和真实成本/尝试历史。业务写入仍由兼容快照协调，本组关系读取不表示全部后端已完成；真实模型、资金、短信、税务、供应链和用户业务库迁移仍独立验收。没有启动开发服务器、改动运行业务表、发送真实消息或创建Git提交。

## 第三十六组：平台身份目录与独立原稿预览仓储

- 用户/账户/订阅、有效用户会话、管理员账号、机构及课程归属选择，以及作品/回收站/系列迁入领域仓储。当前管理员、登记会话和目标数据在同一只读重复读事务核对，旧实例不再用缓存拼接目录；敏感响应禁止缓存。
- 用户及系列公开数量按实际可读发布快照计数。积分到期摘要使用副本，不创建缺失账户、修改原批次或共享到期指针；无有效订阅时返回已有免费套餐，不补造权益。用户昵称/作品作者和关系计数读取当前 SQL。
- 既有 HTTP 已裁剪无预览权限的正文，本组将限制下沉到仓储读取。没有当前 `works.preview` 时不查询星页设定、编辑器、视频或卡牌正文，保留兼容发布元信息（空 summary/null pages）；有权限的回收站预览继续保留原结构、顺序、精确视频时长与作者字体。公开及可恢复快照分别使用实际可读状态和原撤回记录。
- `000059` 只增加平台身份/内容目录和独立预览的只读 RLS，无业务字段回填或原数据重写。真实非超级用户/无 RLS 绕过权限的连接验证目录和预览，读取策略不允许删除业务数据。目录、原稿、回收站、系列与用户关系读表故障返回既有 503/code 1507，不泄露内部存储，也不返回旧成功结果。

本组文件：`admin/directory_repository.go`；`content/administration_repository.go`；`billing/{account_view,account_view_test}.go`；`database/{directory,directory_test,content_directory,creative,domain_read}.go`、`000059_platform_directory.sql`；`app/{directory_repository,directory_repository_test,directory_postgres_test,admin,service,persistence,generation_plan_postgres_test}.go`；HTTP 管理目录/账号处理器与 `directory_postgres_test.go`；OpenAPI、契约校验、功能清单、代码地图、数据库和重构文档。

验证通过：独立 PostgreSQL 16 的 `go test ./... -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/billing ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestDirectory|^TestPostgresDirectory|^TestPostgresHTTPDirectory|^TestAdminUserViews' -count=1 -timeout=240s`；四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共333项（54/120/95/64）；`docker compose config --quiet`；OpenAPI唯一键/1503个本地引用及目录鉴权/错误/响应契约；`git diff --check`。最新四端构建浏览器78项通过，0失败/0取消/0跳过，原字体、等高数字、四档宽度、目录失败恢复与只读预览路径均保留。

初轮迁移误引用代码地图中的预留 `book_pages`，现删除此无实现策略并验证完整迁移；失败路由回归最初误认统一读取机器码，依据当前 `repositoryReadError` 修正为既有1507并同步上一组契约说明，没有改动业务错误语义。旧实例回归固定缓存以排除后台定时刷新的干扰。全量中一次并行生成等待未在3秒内到达供应商；原测试单独连续3次通过，现逐任务确认进入后才准备下一个，两者仍共同等待释放，提前失败立即报告，测试上下文留出数据库准备时间。修复后连续3次与再次完整Go通过，业务超时不变。

继续范围：剩余平台任务/AI/审核及机构作品/配额查询、全部直接领域写命令、正式视频音轨/产物、发票/归档外部副作用和真实成本/尝试历史。关系读取完成不等于兼容快照协调全部迁出；浏览器网络夹具与随机 PostgreSQL schema 不等于真实模型、资金、短信、税务、供应链或生产迁移已联调。没有启动开发服务器、修改用户业务表、发送真实消息或创建 Git 提交。

## 第三十五组：统计关系仓储、观察期与学情导出提交

- 平台概览、转化/留存/成本、平台与机构学情以及运行指标接入关系仓储；同一只读重复读事务核对当前角色、登记会话、机构成员和教师负责班级。旧实例读取已提交新作品/付款，读取故障明确失败，不用旧内存或空统计补齐。
- `000058` 保留任务、账本、订单、事件、审计和课时完成的原时间；追加历史只允许内容不变的一次性精度补齐。未来活动、提交和完成时间排除，平均耗时只取有效终态样本，开始早于创建不计入样本。已结算积分按账本追加顺序计算，不把预扣、释放或待完成任务额度当成消耗。
- 留存显示近 14 个 UTC 注册日批次；D1/D7 观察日全部结束后才成为可用比率，不用最近登录补造历史。页面区分待观察、无样本和实际 0%，显示耗时样本数量及已记录/可能估算的上游成本；账号或财务权限变化清理旧数据。概览任务/审计使用明确摘要类型，去掉原载荷、私有主体、IP 和请求标识。
- 平台和机构学情复用相同有效师生、实际分配课时和可读发布快照口径；CSV 按实际身份写入审计并等待提交成功才返回，读取和提交故障保留不同机器码，失败不暴露部分下载。教师不能导出全机构学情。真实 PostgreSQL 夹具发现业务 `reviewed` 点评状态被旧数据库约束拒绝，迁移补齐此状态并保留旧状态。
- 真实非超级用户、无 RLS 绕过权限的连接验证平台统计、持久队列、机构余额和教师范围；统计只读策略不能删除业务或追加历史。运行指标保持受限标签，相同规范标签合并，避免重复 Prometheus 序列。

本组文件：`admin/{model,statistics_repository,statistics,statistics_test,learning,runtime_metrics,runtime_metrics_test,dashboard_test}.go`；`billing/{ledger_totals,ledger_totals_test}.go`；`orgadmin/{statistics_repository,overview}.go`；`database/{statistics,statistics_timestamps,statistics_test,runtime_metrics,generation,generation_test,education,projection_versions,state,source_timestamps}.go`、迁移 `000058_statistics_repository.sql`；`app/{statistics,statistics_postgres_test,runtime_metrics,admin,admin_learning,org_overview,service,persistence}.go` 和旧概览回归；删除旧 `app/metrics.go`；HTTP 概览/学情/指标入口与 `statistics_postgres_test.go`；Admin `DashboardView.vue`、类型、`styles/console.css`、页面和浏览器回归；OpenAPI、校验脚本、功能清单、代码地图、数据库及重构文档。

验证通过：独立 PostgreSQL 16 的 `go test ./... -count=1 -timeout=480s`、`go vet ./...`；`go test -race ./internal/admin ./internal/billing ./internal/orgadmin ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestStatistics|^TestSettledTotals|^TestOverview|^TestPostgresStatistics|^TestPostgresHTTPStatistics|^TestGenerationAccountLedgerAndQueueRollbackTogether' -count=1 -timeout=300s`；四端 `pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages` 共333项（Site 54 / Studio 120 / Admin 95 / Org Admin 64）；共享 Client 10项；`docker compose config --quiet`；OpenAPI 唯一键/1453个本地引用及统计鉴权/观察期/样本/错误契约；`git diff --check`。

当前四端构建浏览器78项全部通过，0失败/0取消/0跳过。最后的窄屏留存样式另通过 Admin 类型/构建及5项实际路由复验；1440/1024/768/390四档中留存四列无需横向隐藏，截图 `admin-statistics-{desktop,mobile}.png` 已视觉核对，标题无遮挡、微软字体和数字排版有实际浏览器证据。能力成本明细保留局部横向滚动。

初轮真实夹具暴露点评状态 SQL 约束不符，完整检查发现3个生成功能夹具只加载旧迁移，现接入完整迁移而保留旧迁移自己的回填/升降级/RLS测试。race 复验发现旧实例夹具会被后台定时刷新影响，现固定该实例状态入口并在锁内检查旧缓存，再验证关系读取；修复后的单项及完整相关 race 通过。上述修复没有放宽权限、错误或时间保护。

继续范围：剩余平台/机构目录查询、全部直接领域写命令、正式视频与音轨产物、发票/归档外部副作用、真实供应商成本和尝试历史。统计切换不表示兼容快照协调全部移除；隔离数据库/HTTP 和页面网络夹具不等于真实模型、资金、短信、税务、供应链或生产升级已联调。本组未启动开发服务器、修改用户业务表、发送真实消息或创建 Git 提交。

## 第三十四组：存证实体书仓储、原请求与账号变化

- 存证、印刷规格、地址、报价、作者订单和平台生产查询迁入独立仓储。原证书签名、纳秒签发时间和结构化签名源随业务事务保留；验真重新核对不可变正文，后续草稿和作品撤回不改变原签名。旧快照已经丢失原时间导致哈希不符时如实失败，不重新签名冒充历史。
- `000057` 保存订单的原发布标识、金额、收货快照、请求键和付款绑定，付款与印刷同事务提交。地址簿删除保留历史订单，新下单校验真实归属，旧缺失地址不根据掩码补造手机号。原证书、签名源、订单和创建时间不可修改或删除，撤销不能重新激活；空数据 Up/Down 往返，有已提交边界时拒绝有损降级。
- 整数报价校验页数、份数、规格和溢出；下单同用户同键同内容返回原订单，不同内容冲突。取消、生产、发货和完成迁入领域准备函数，失败不产生部分修改，重复动作保留原时间、运单、通知和审计。最新发布选择先比内容版本、再比精确发布时间，标识只用于同刻排序；同版本、同微秒的原时间不会丢失。
- 证书下载改为 POST 创建或复用原产物；旧 GET 自行进入状态事务，确认文件和元信息后才返回。HTTP 附件是独立 JSON 文件，不使用普通业务响应包装；下载重新核对本人及哈希。
- Studio 先创建实体订单、核对实际金额和原收货信息，再到订单中心选择实际可用付款方式；不在浏览器合成已支付状态。未确认和刷新只查询原键，地址未知保存也先重新查询。账号切换、迟到退出/资料/刷新和旧 401 不回填或重放到新账号，登录失败不刷新或退出当前会话；独立 resetSession 同时释放媒体，单独清理媒体缓存不改请求身份。
- 存证显示实际验真结果，查询失败不会冒充无记录。截图复核发现原印刷/存证信息仍为 5–8px，现统一为 12–14px，哈希完整换行，窄屏操作区覆盖整行；弹窗高度、原生下载、实际微软雅黑和等高等宽数字另作浏览器验收。

本组文件：`internal/notary/{repository,snapshot,snapshot_test}.go`；`internal/print/{repository,order,address,lifecycle,model,order_test}.go`；`editor/publication_order.go` 与回归；`database/{delivery,delivery_projection,delivery_test,projection_versions,projection_fields,source_timestamps,state,domain_read,content,editor}.go`、`000057_delivery_repository.sql`；`app/{delivery_repository,delivery_postgres_test,notary,print,service,persistence}.go` 及媒体订单封面引用；HTTP 存证/印刷入口、路由和真实 PostgreSQL 回归；Studio `WorksView.vue`、`works/print-order.ts`、`BillingView.vue`、`billing/checkout.ts`、类型、会话和样式，四端会话及共享 Client，Studio 页面/会话/构建浏览器与 Site 验收工具；OpenAPI、契约校验、功能清单、代码地图、数据库/重构文档与本记录。

验证通过：最新代码的 `go test ./... -count=1 -timeout=480s`（独立 PostgreSQL 16）、`go vet ./...`；印刷、存证、媒体、应用、数据库及 HTTP 的相关完整 race 回归；`pnpm typecheck`、`pnpm build:web`、四端 `pnpm -r --if-present test:pages` 共331项（54/120/93/64）；共享 Client 10项及独立创作会话2项；`docker compose config --quiet`、OpenAPI 唯一键/1431个本地引用/交付鉴权、请求和错误契约、`git diff --check`。同版本发布选择另完成领域、数据库、应用与 HTTP 针对性回归，随后重新通过 Go 全量和 vet。

最新四端浏览器整组77项通过，Site 19路由验收因旧90秒总时限取消；没有页面失败，其他7项 Site 回归完成。耗时诊断显示每页加载约0.6–1秒、四档排版/字体检查约8.4秒，全部19个真实SSR路由及注册/找回入口在独立复验通过。总时限改为240秒并保留逐页耗时诊断，每个浏览器动作仍有自己的超时；78个现有浏览器场景均已有通过证据。最新印刷/存证弹窗另验证四档宽度与完整可见高度、12px最低字号、实际微软雅黑、原键恢复、未确认拦截、真实验真和附件下载。当前视口截图为 `studio-print-original-order-{desktop,mobile}.png`、`studio-notary-verification-{desktop,mobile}.png`，复核未发现裁切。

真实 PostgreSQL 和 HTTP 覆盖原证书/原订单往返、旧实例读取、签名和出版时间、草稿/地址变更、原请求重放/参数冲突、当前平台权限及登记会话、注销主体拒绝、产物提交失败、支付与印刷一起回滚、未付款生产拒绝、重复生产/发货/完成、撤回后仍可验真及读取故障。初轮发现社区正文拆出发布时间引起旧哈希差异、SQL空会话变量漏掉原时间保护和测试夹具把JSON附件误当业务响应，均已分别修复并复验。

继续范围：全部直接领域命令、剩余平台/机构统计、正式视频和音轨、其余外部副作用及真实成本/尝试历史。隔离验证不证明真实供应链、公证服务、模型、资金、短信、税务或生产迁移已联调；浏览器使用隔离 API，真实业务由 PostgreSQL/HTTP 回归单独证明。没有启动开发服务器、修改运行业务表、发送真实消息或创建Git提交。

## 第三十三组：私有媒体、当前权限与富文本原地址

- 素材和生成图片建立独立访问仓储及真实媒体引用投影。匿名仅能读取当前公开内容引用、且审核通过的资源；作品撤回后重新核对。用户、平台与机构分别使用鉴权二进制入口，保留 GET/HEAD/Range，所有媒体响应使用 private/no-store，避免缓存跳过撤回和权限校验。
- `000056` 将元信息和引用随业务事务提交，SQL 查询和 RLS 共用当前可见性函数；读取重新核对有效主体、管理员权限、登记会话、机构成员和教师班级。文件读取后再次核对访问权限与原哈希/大小，新生成图片保留原作者和机构。普通正文提到地址不会授予读取权限，新内容不能通过引用或发布给自己授权其他作者的私有媒体。
- SQL 中独立保留的文档、角色和卡牌主题历史继续授予合法预览范围，缓存裁剪不丢失历史访问。资源访问索引失败回滚全部业务修改；空库 Up/Down 往返，有已提交访问边界时拒绝降级丢失权限记录。
- 四端共享 Client 将原资源地址解析为各自鉴权入口，复用并发读取并释放 Blob URL；超时、取消、离开页面和账号切换均有清理，令牌不进入 URL 或外部地址。图片、背景、音频、视频、富文本、沙箱预览与原文件链接接入统一指令；阅读音轨和录制预载也使用同一资源租约。
- CMS 可编辑富文本预览私有图片时保留原地址，保存/源码切换恢复规范正文，临时 Blob 和 DOM 属性不会写入内容。失败显示重试，不通过重画整段正文破坏当前选区。

本组文件：`internal/media/{access,access_test}.go`；`database/{media_access,media_access_projection,media_access_test,state,projection_versions}.go`、迁移 `000056_media_access.sql`；`app/{media_access,media,artwork,service,persistence,editor,admin,works,jobs,cards,video}.go` 与媒体/HTTP PostgreSQL回归；HTTP 媒体/机构处理器和路由；`web/packages/api-client/src/index.ts` 与媒体回归、`web/packages/ui/src/media.ts`、四端注册及媒体绑定、阅读音轨/视频预载、后台 `CmsRichEditor.vue`；Studio 私有画布及 Admin 私有富文本浏览器回归；OpenAPI、校验、功能清单、代码地图、数据库/重构文档与本记录。

验证通过：独立 PostgreSQL 16 的 `go test ./... -count=1 -timeout=480s`、`go vet ./...`、媒体/应用/数据库/HTTP相关 race 回归、`pnpm typecheck`、`pnpm build:web`、四端 `test:pages` 共323项、共享 Client 媒体回归7项、`docker compose config --quiet`、OpenAPI 唯一键/1366个本地引用/媒体鉴权及错误契约、`git diff --check`。最新四端浏览器整组77项通过，0失败/0跳过；最后三处原文件链接改动另完成 Studio/Admin 构建和3项实际路由复验。四档宽度及实际微软雅黑/数字排版沿用当前构建验收，新增私有画布和富文本原地址/账号切换已检查。视觉核对产物为 `studio-editor-private-media-mobile.png`、`admin-cms-private-rich-editor.png` 和现有媒体预览截图。

真实 PostgreSQL 与 HTTP 覆盖上传、待审核作者读取、素材/作品审批、匿名读取、撤回拒绝、退出拒绝、管理员当前角色、成员停用/班级移出、外来媒体自授权拒绝和事务故障。首次隔离连接使用超级用户，暴露仅靠 RLS 的不足，已将同一可见性规则加入显式查询，并重新通过针对性、完整与 race 回归；未放宽生产边界。前端测试夹具补齐取消和媒体观察能力后，页面回归全部通过。

继续未完成：聚合 Service 的全部直接领域命令、其余统计、存证/实体书、正式视频音轨/产物和剩余外部副作用。真实对象存储、模型、资金、短信、税务联调与用户业务库迁移未覆盖；浏览器使用隔离 API，真实业务失败由 PostgreSQL/HTTP回归单独证明。本组未启动开发服务器、修改运行业务表、发送真实消息或创建Git提交。

## 第三十二组：视频卡牌关系仓储与原主题历史

- 视频与卡牌详细读取迁入领域仓储，作品详情和专用接口在同一作者事务读取完整结构，旧进程缓存不再补入当前 SQL 资料。原镜头数组顺序、精确时长、协议时间、套组/卡面字段和主题启停/版本完整往返；未知镜头列表与显式空列表分别保留。
- `000055` 在兼容事务同步创作结构，镜头/卡面重排使用延迟唯一约束，子记录失败一起回滚作品、套组和卡面；既有卡牌标识不能迁移到其他套组或作者。回收站不可从创作入口读取，恢复保留原结构；删除先移除子记录，主题历史独立保留。首次回填遗漏已有 SQL 行或差异冲突拒绝，原精度/顺序/历史不能有损降级，空数据 Up/Down 可往返。
- 主题目录按当前启停读取，停用主题仍可供已有套组查看；平台读取核对当前 SQL 角色，伪造或旧权限不能读取主题历史。SQL 历史图片在缓存裁剪后仍保护素材和生成文件，文件进程只取得读取权限；未公开发布历史也补齐文件进程只读检查。
- 新卡牌发布快照和阅读器缺省字体统一为 Microsoft YaHei，已有作者快照的自选字体保留。真实应用回归覆盖卡牌发布/审批后原快照读取及默认字体。

本组文件：`video/repository.go`、`cards/repository.go`、`content/repository.go`；`database/{creative,creative_projection,creative_test,content,projection_versions,projection_fields,source_timestamps,media_projection,generated_files}.go`、`000055_creative_repository.sql` 及 `000054` 文件只读策略；`app/{creative_repository,creative_postgres_test,works,video,cards,service,persistence}.go`；作品/视频/卡牌 HTTP 入口与真实路由回归；Site `BookCanvas.vue` 缺省字体；OpenAPI、校验和产品/架构/数据库文档。

验证通过：`go test ./... -count=1 -timeout=480s`（独立 PostgreSQL 16 测试连接）、`go vet ./...`、`go test -race ./internal/content ./internal/video ./internal/cards ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestCreative|^TestPostgresCreative|^TestPostgresHTTPCreative|^TestCommunityRLS|^TestCommunityMigrationEmpty|^TestPostgresFileCleanup' -count=1 -timeout=240s`、`pnpm typecheck`、`pnpm build:web`、四端 `test:pages` 共323项、`docker compose config --quiet`、OpenAPI唯一键/1296个本地引用/创作读取鉴权与错误契约、`git diff --check`。四应用当前构建浏览器共76项通过，0失败/0跳过，覆盖四档布局与实际微软雅黑/数字排版。

首次重排测试暴露原表触发器自动修改更新时间，现使用仓储提交触发器保留明确保存的时间；素材夹具原使用不存在的 approved 状态，改为实际 ready 后历史保护通过。HTTP 归属拒绝沿用实际403，夹具已按原契约修正。测试仅使用隔离 schema 和临时资源；浏览器使用隔离 API，真实创作/发布/失败由应用和HTTP PostgreSQL回归单独覆盖。

未完成：聚合 Service 的全部直接领域命令、其余平台/机构统计、存证/实体书、完整私有媒体及正式视频音轨/产物继续推进；真实模型/资金/短信/税务联调和用户业务库迁移未覆盖。没有启动开发服务器、修改运行业务表或创建Git提交。

## 第三十一组：发布社区仓储、中文检索与全站复验

- 接续原聊天中断的发布/社区迁移，补齐真实应用与 HTTP 的发布、审核、旧实例读取、互动、阅读位置、失败回滚和下架验证。发布/撤回、批准/驳回及举报处置自行标记待提交，原正文、页序、字体与版本保持不变，后续草稿不改变公开阅读。
- 修正中文标题片段查询不能命中较长标题的问题，内存与 SQL 共用相邻字索引；中英文和数字分段，独立字段不串词。真实 HTTP 使用“社区真实路由”命中“社区真实路由星页”，保留总数、末页与公开状态约束。
- 旧点赞/收藏的未知时间保存为原零值，避免把已有互动静默丢弃；后续保存与移除可以区分未知时间和不存在记录。作品/发布/页面/互动删除同事务，独立举报与阅读历史保留；已有新数据禁止有损降级，空数据 Up/Down 可往返。
- HTTP 夹具最初让运营员执行审批，服务正确拒绝为 403；回归保留此拒绝，并新增审核员完成审批。公开 SQL 读取故障返回 503，不用旧缓存、空列表或内部存储错误正文冒充结果。

本组文件：`community/{catalog,repository,search}.go` 与领域回归；`database/{community,community_projection,community_test,domain_read,projection_versions,state,source_timestamps}.go`、迁移 `000054`；`app/{community,community_repository,cms_repository,editor,admin,persistence}.go` 和 `community_postgres_test.go`；公共/平台 HTTP 处理器与 `httpserver/community_postgres_test.go`；OpenAPI、契约校验、功能清单、代码地图和数据库/重构文档。

验证通过：`go test ./... -count=1 -timeout=420s`（独立 PostgreSQL 16 测试连接）、`go vet ./...`、`go test -race ./internal/community ./internal/app ./internal/platform/database ./internal/platform/httpserver -run '^TestSearchTokens|^TestCommunity|^TestPostgresCommunity|^TestPostgresHTTPCommunity' -count=1 -timeout=240s`、`pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages`（54/112/93/64，共323项）、`docker compose config --quiet`、`git diff --check`。`python api/openapi/verify_contracts.py` 通过唯一键、1256 个本地引用及新增社区读取错误/鉴权契约。

四应用当前构建的全部浏览器入口共76项（含路由子测试）通过，0跳过；核对1440/1024/768/390四档宽度、实际 Microsoft YaHei、等高等宽数字、旧名称清理、作者原字体和失败恢复。阅读器移动端及审核队列桌面截图另作视觉核对，未发现裁切；截图为 `site-read-fixture-publication-390.png`、`admin-reviews-desktop.png` 及各应用现有验收产物。

边界：浏览器使用隔离 API，真实发布/审核/阅读和失败路径由 PostgreSQL 应用/HTTP 回归单独证明；不把模拟网络的页面验收写成真实业务全链路。后端仍需全部直接领域命令、视频/卡牌/存证/实体书仓储及完整私有媒体访问。测试只运行随机 schema 和临时资源，没有修改用户业务表、发送真实消息、启动开发服务器或创建 Git 提交。

## 第三十组：正式文档导出、原请求恢复与本地文件清理

- 文档任务冻结原版本和导出选项，Chromium 根据结构化文档渲染；等待期间仍能保存和取消，完成不会覆盖后续编辑。字体缺失、素材损坏或输出不完整明确失败，任务释放原预扣；产物提交故障不先结算或开放下载。
- Studio 导出刷新后恢复原请求，只查询原任务，展示文件使用的版本；请求响应未确认时不能重新生成。HTTP 非安全上下文也能创建标准请求标识，存储只包含账号/作品隔离的请求和任务标识。
- 文件创建先登记意图和原哈希，再在受保护的路径内写入；清理与写入互斥，重复写入不能覆盖已改变的磁盘内容。上传补齐待提交标记，SQL 元信息故障会传播并留下可核对的孤立文件。
- 清理核对正文和 SQL 历史引用，包括其他作者仅在 SQL 中的历史；清理进程只能读取历史，不能修改它。哈希不符和删除失败保留重试，旧租约不能确认新认领；已清理路径不能重新写入。过期任务下载回执保持不变，其他输入和输出仍保护文件，无创建记录的文件不会被扫描删除。

本组文件：`editor/render.go`、`media/{artifact_repository,generated_files,local_files}.go`；`platform/renderer`、`renderer/src/render-document.mjs` 和 Worker 回归；`database/{export_projection,artifacts,generated_files}.go`、迁移 `000052`/`000053`；`app/{document_export,artifact_repository,generated_file_cleanup,persistence,media,tts}.go`、对应应用/数据库回归；Studio `EditorView.vue`、请求标识及页面/构建回归；环境示例、OpenAPI、功能清单和架构/数据库文档。

验证通过：`go test ./...`（独立 PostgreSQL 测试连接）、`go vet ./...`、`go test -race ./internal/app ./internal/platform/database ./internal/media -run '^TestGeneratedFile|^TestLocalFiles|^TestPostgresFileCleanup|^TestPostgresUploadRollbackRegisters|^TestPostgresDocumentExport|^TestPostgresMediaDelete' -count=1`、`pnpm typecheck`、`pnpm build:web`、`pnpm -r --if-present test:pages`（Site 54 / Studio 112 / Admin 93 / Org Admin 64，共323项）、`docker compose config --quiet`、`git diff --check`。OpenAPI 唯一键和 1237 个本地引用及现有机构/创作契约通过。

Studio 最新构建浏览器整组47项（含路由子测试）全部通过。导出恢复单独核对1440/1024/768/390四档宽度、实际微软雅黑、等高等宽数字及原任务查询。新增用例首次失败是将基于 `role="dialog"` 的弹窗误查为原生 `dialog` 标签，诊断证明预估与按钮状态正常；使用实际弹窗定位后，针对性及整组回归通过。

真实 renderer 的 Go 回归与 Node 两项回归通过；实际 PDF 经 Poppler 转为两页 PNG 检查，首末页比例、图片/形状位置和文字无裁切；PDF 提取的字体为 Microsoft YaHei 和 KaiTi，作者楷体保持不变。截图为 `document-layout.png`、`document-author-font.png`、`document-pdf-1.png`、`document-pdf-2.png` 和 `studio-editor-export-original-{desktop,mobile}.png`。

未完成/未覆盖：全后端的直接 SQL 命令和剩余领域仓储、完整私有媒体访问、其余对象存储/视频/卡牌生命周期、发票与归档外部提交，以及真实模型、资金、短信和税务文件联调。Windows Chromium 的成品核验不证明部署环境已安装所有作者字体；缺失字体会明确失败。所有数据库测试使用随机隔离 schema 和临时文件，未运行用户业务库迁移、启动开发服务器或创建 Git 提交。

## 第二十九组：运营仓储、通知 Outbox 与原时间版本

- 接续身份、订单、CMS 和教育仓储，补齐运营配置、通知/模板、审计/活动事件、机构请求和导出列表的关系表读取及投影。通知历史与外部意图同事务提交，原业务请求重放不重复站内消息或外部投递；联系资料在认领时读取。
- 外部通知改为持久租约认领，旧租约、确认故障、有限重试、终态回执、损坏载荷和停用收件人均有明确结果。无数据库开发模式也保留尝试/终态，保存失败不先投递，外部等待期间可以继续保存；HTTP/SMTP 取消有实际连接验证。
- 原纳秒时间通过 `000051` 的 Schema 1 行内原值保留，查询后可以条件保存，旧版本及同微秒的不同版本仍拒绝。新修改按 PostgreSQL 微秒精度推进，旧精度信息不遮盖独立 SQL 更新；回填冲突和降级丢失精度有保护。
- 后台通知列表分别显示站内写入、外部入队、等待/已交付/失败/跳过，并在可见分区串行刷新。旧历史没有可追溯外部结果时如实显示未提供。桌面与移动截图检查了状态数字，移动端按原表格交互横向滚动查看统计。
- 真实订单冒烟补齐下单提交标记、优惠 `applied` 状态及支付时的渠道结算输出。跨实例下单重放、支付故障回滚、积分单次发放、优惠单次使用、结算后渠道不可改写和内部退款负数账本通过；CMS 的发布正文/原版本、保存回滚、草稿私有和后台权限也通过。

本组文件：`internal/admin/operations_repository.go`、`cms/{notification_model,notification_repository,outbox,delivery}.go`、`orgadmin/operation_repository.go`；`database/{operations,operations_projection,outbox,source_timestamps}.go` 与身份/财务/通用领域接线；`app/{operations_repository,external_notifications,timestamp_postgres_test,notification_outbox_test,commerce_postgres_test,cms_postgres_test}.go` 及相邻保存入口；`platform/timestamp`、对应真实领域/数据库/HTTP回归；迁移 `000047`–`000051`、后台 `SystemView.vue`/类型/浏览器回归、环境示例、OpenAPI及架构/数据库文档。

验证通过：`go test ./...`（设置隔离 PostgreSQL 测试连接）、`go vet ./...`、`go test -race ./internal/app ./internal/platform/database ./internal/platform/httpserver ./internal/cms ./internal/education ./internal/identity ./internal/billing ./internal/platform/upstream`、`pnpm typecheck`、`pnpm build:web`、`pnpm --filter @starpage/admin test:pages`（93 项）、`docker compose config --quiet`、`git diff --check`。OpenAPI 唯一 YAML 键和 1232 个本地引用及现有机构/创作契约通过。后台系统实际构建浏览器回归通过 44 个页面/弹窗宽度组合、实际 Microsoft YaHei、投递计数刷新、权限/未知结果和导出，运行错误为零。

全量首次回归发现旧测试夹具缺少本机通道白名单，以及通过删除模拟旧库会碰到追加历史保护。夹具显式设置隔离端点白名单，在核对随机测试 schema 后重新初始化全部投影，针对性和末次全量回归通过。订单首次真实冒烟发现下单用例未标记待提交，修复后增加优惠/渠道及退款一起验证。上述失败没有通过放宽生产权限或删除业务历史来处理。

未完成/未覆盖：全部直接领域 SQL 命令与剩余统计/发布/社区/视频/卡牌/存证/实体书仓储，正式导出、私有媒体完整访问、生成文件的提交后清理、发票/归档的外部副作用、真实供应商成本/完整尝试历史及真实资金/短信/税务文件联调。通知 Outbox 不等同跨系统恰好一次。所有数据库测试使用随机 schema 和独立测试实例，没有运行已有业务 schema 的迁移、发送真实消息、启动开发服务器或创建 Git 提交。

## 第二十八组：生成原请求恢复、共享请求与任务积分事务

- 工具页携带原请求键，提交结果未确认或返回缺少任务 ID 时保留标识；只查询原任务，查不到不能返回编辑重发。刷新恢复同一请求，查到后转为任务观察；换工具或账号不回填旧输入、结果或存储标识，sessionStorage 不保存提示词。
- 共享 API Client 的写请求固定原请求 ID 和正文，认证刷新不能重放请求期间的后续编辑；传输中断、响应结构缺失或不完整的服务错误明确表示未确认，编码失败在发送前拒绝。原请求 ID 随后台任务、队列和供应商传递，其他生成入口按请求和目标派生去重键。
- 后端任务/账户/账本已接入关系表，预扣、队列、结果和释放同事务；同租约重复开始、迟到旧尝试和目标已修改的结果拒绝。供应商等待不挡住保存和取消，不同页面可以独立提交；输出失败有限重试，最终释放原预扣。数据库模式的本地与独立 Worker 统一持久队列，重启恢复及失败确认不先结束账务。

本组文件：Studio `ToolView.vue`、任务类型与页面/构建测试；共享 API Client 和 `tests/request-trace.test.cjs`；`ai/{request,execution,gateway,speech,repository}.go`、`billing/{reservation,repository}.go`、数据库生成/队列/租约实现、`app/generation_plan.go`、`local_worker.go` 与相邻入口；HTTP 原请求与 Worker 接口、迁移 `000045`、OpenAPI、架构与数据库文档。

验证通过：`go test ./...`、`go vet ./...`、四端 `pnpm typecheck` / `pnpm build:web`、`docker compose config --quiet`、OpenAPI 1223 个本地引用及唯一键/机构/创作版本契约、`git diff --check`。Site 54 / Studio 110 / Admin 93 / Org Admin 64，共321项页面回归，以及共享 Client 四项请求追踪回归通过。最新四端构建的浏览器复验为 Site 8 / Studio 46 / Admin 9 / Org Admin 12，共75项含路由子测试全部通过；四档排版、实际 Microsoft YaHei、等高等宽数字和未确认恢复已检查。

真实 PostgreSQL/HTTP 已覆盖请求重放、任务/积分/队列回滚、账本不可改写、租约、供应商等待期间保存/取消、不同页合并、失败退回及本地重启恢复。数据库、AI、积分、应用、HTTP、Worker 和上游客户端相关包的完整 race 回归通过；数据库分页夹具补充有效的另一位作者后单独确认，并重新完成数据库包完整 race。迁移与故障注入只针对随机测试 schema，未修改正在运行的业务表。

未覆盖：真实供应商/支付资金/短信、正式视频和音轨、专有涂抹/录音克隆、私有媒体完整访问、生成文件未确认提交后的清理、通知 Outbox 与全部直接 SQL 命令仓储。浏览器使用真实构建及隔离 API，数据库与 HTTP 用随机测试 schema，未启动开发服务器或修改运行业务表。

## 页面清单

| 应用 | 页面 | 当前进度 |
|---|---|---|
| 全站 | 字体、品牌名称与数值 | 四端共享微软雅黑与等高等宽数字；实际构建路由浏览器检查通过，作品字体保留，远程字体失败降级已验 |
| Studio | 导航壳、工作台首页 | 源码、交互回归及四档实际字体/布局/移动导航验收通过；真实服务联调继续待验 |
| Studio | 我的作品、系列、回收站 | 源码、搜索分页/错误回归及四档构建验收通过，修复手机工具栏整页溢出；系列/实体书全业务联调仍待验 |
| Studio | 开始创作、故事、角色、分镜 | 四步向导及创建页面、保存/生成/导入/忙碌回归与四档构建验收通过；供应商和跨设备恢复仍待验 |
| Studio | 编辑器、图层、音频、预览、发布、导出 | 实际路由字体、画布两轴边缘、图层键盘、比例预览及1504副作用拦截验收通过；正式导出/生成文件质量和音频联调待验 |
| Studio | 视频创作、卡牌工坊 | 保存与生成/导出失败回归、已保存项目及四档构建验收通过；正式视频音轨和完整成片仍待实现 |
| Studio | AI 工具目录、各工具页 | 目录及通用页实际路由和轮询恢复验收通过；涂抹、录音克隆等专有控件与供应商仍待完成 |
| Studio | 角色库、收藏、素材、音频 | 源码及引用/复用回归、全部路由四档构建验收通过；真实素材存储/媒体资源生命周期仍待验 |
| Studio | 任务中心、积分会员、个人中心 | 分区失败、任务详情、订单原请求核对和资料草稿浏览器验收通过；真实支付/多实例事务仍待验 |
| Studio | 登录、注册、学习空间、作业 | 四档构建字体及零分/作业锁/学习未知结果/匿名入口验收通过；真实短信与机构学习联调继续待验 |
| Site | 导航、首页、广场、专题 | 真实 Nuxt SSR 四档布局/字体、导航/筛选及失败恢复通过 |
| Site | 阅读、系列、存证验真 | 真实 SSR 与阅读翻页/缩放、作者字体保留、远程字体失败、进度及留言举报核对通过 |
| Site | 博客列表与文章、活动列表与详情 | 实际路由、报名/投稿与课时深链接、表单/弹窗四档构建验收通过；真实业务联调待验 |
| Site | 会员、教育、课程列表与详情、儿童首页 | 真实 SSR、咨询同键重试、会员原订单与金额核对、课程进度回归通过；真实供应商/支付未联调 |
| Site | 登录、关于、条款、隐私 | 实际路由及注册/找回入口四档字体、账号字段校验通过；真实协议运营生命周期待验 |
| Admin | 导航、登录、仪表盘、用户 | 源码及交互回归完成；Chrome 构建页面的字体、四档宽度、权限显示、弹窗与失败恢复验收通过，实际服务端到端链路待验收 |
| Admin | 管理员账号 | 搜索筛选、权限详情、创建/编辑/密码重置及失败核对已优化；Vue/HTTP/领域回归和四档宽度浏览器验收通过，真实服务链路待验收 |
| Admin | 作品、发布/素材审核、举报 | 源码及领域/HTTP/Vue 回归完成，准确快照与四档宽度浏览器验收通过；真实服务媒体及处置链路仍待验收 |
| Admin | AI 配置、生成任务 | 五个配置分区与任务页源码优化完成；37 项累计 Vue 回归和浏览器分区验收通过，真实供应商/入队联调及多进程事务待完成 |
| Admin | 计费、订单、退款、发票、套餐价格、优惠渠道、对账邀请 | 九分区源码已优化；44 项累计 Vue 回归及浏览器金额/时间/状态验收通过，真实渠道资金与税务文件未接通 |
| Admin | 课程与学情 | 课程编辑/课时预览/来源边界/独立状态操作已优化；49 项累计 Vue 回归、HTTP/领域与浏览器检查通过，真实机构学习链路待验收 |
| Admin | CMS、活动名单与赛事评审 | 九分区、富文本、编排、反馈导出及恢复已优化；79 项累计 Vue 回归、领域/HTTP 和八组浏览器回归通过，真实服务联调仍待验收 |
| Admin | 系统、审计、组织与咨询 | 七分区、配置/灰度/消息/机构与导出已优化；93 项累计 Vue 回归、领域/HTTP、九组浏览器回归通过，真实服务和跨进程事务仍待验收 |
| Org Admin | 导航、登录、概览与学情 | 源码、14 项 Vue 回归、领域/HTTP 与两组浏览器回归通过，四档宽度和实际微软雅黑已复验；真实机构服务链路待验收 |
| Org Admin | 成员、课程与班级 | 完整字段、独立分区、原请求/版本恢复及实际字体/四档浏览器验收通过；成员、班级、课程和模板已通过真实 PostgreSQL/RLS 与 HTTP 事务恢复 |
| Org Admin | 作品、配额、设置 | 真实结构化草稿预览、展映编排、配额请求核对、设置冲突和审计范围验收通过；展映与配额已通过真实 PostgreSQL/RLS 与 HTTP 原请求恢复 |

本阶段默认开发端口未发现前端服务，未自行启动。后台新增不监听端口的浏览器回归：Chrome 直接接收构建资源与测试 API，已能验证页面实际渲染与交互；真实业务服务链路及尚未覆盖页面仍待验收，不据此缩小全站目标。

## 第二十七组：全站复验与作者系列条件保存

- 从上一聊天的 PostgreSQL 文档提交断点继续，完成跨实例刷新、可取消入口、历史提交回执、初次回填冲突保护与后台提交步骤。真实文档、作品、历史和作者字体通过隔离 PostgreSQL/HTTP 验证；迁移与事务细节见 `BACKEND_REFACTOR.md` 第二、三阶段。
- 四端重新通过类型检查与构建；Site 54 项、Studio 102 项、Admin 93 项、Org Admin 64 项原有交互回归全部通过。Site 8 项、Studio 44 项含路由子测试、Admin 9 项、Org 12 项完整浏览器复验通过，桌面/平板/手机标题、数值和正文实际使用微软雅黑，四档宽度无整页溢出。
- 系列管理改为读取本作者完整系列，不能仅用当前作品页/类型/分页中的作品顺序。资料与顺序一次 PATCH，初次读取失败不提交空顺序，提交锁定输入及关闭；409/1504 后先查询，查询保留本页编辑并可选择已保存资料或显式保存当前输入。创作向导传原更新时间，逐次保存和新增角色推进条件版本；冲突停止重放，查询不替换本地故事。
- 新增五项 Studio 交互回归，覆盖创建角色版本衔接、创作冲突核对、完整系列/单请求保存、查询失败锁定与迟到详情隔离。新增系列浏览器回归覆盖超过一页的完整作品、合并保存、四档弹窗/实际字体、字段与关闭锁、冲突后的查询和保留输入。Studio 107 项页面测试与45项浏览器含路由子测试通过。

本组文件：`WorksView.vue`、`BookCreateView.vue`、Studio `pages.test.cjs`、`studio.browser.cjs`、`studio-fixtures.cjs`；`content/work.go`、`book.go`、`repository.go`、作者系列 GET、作品删除/复制和相邻 API/Schema；数据库文档/内容/素材仓储、迁移 `000040`–`000044` 与真实领域/应用/HTTP 回归；OpenAPI、功能清单、代码地图和数据库/后端重构记录。

未覆盖或仍在推进：外部供应商/支付资金/短信、正式视频成片与音轨、专有涂抹/录音控件、媒体私有访问和全领域直接 SQL 命令仓储。UI 构建回归使用隔离 API，真实业务数据库/HTTP 验证单独执行；没有启动开发服务器、发送真实消息、提交 Git 或修改用户运行业务表。

## 第二十六组：机构剩余页面与全站浏览器验收

- 成员页完整保留教师/学生、职务、班级、家长、启停与 CSV 导入。姓名/电话/初始密码/班级完整校验，CSV 支持引号和逐行失败；已成功行移出重试，未知行查询原请求。启停和家长资料保留原值校验，旧身份、卸载及跨详情响应不回填。
- 课程页保留班级、课程、教学模板、作业和点评四分区，独立失败恢复及分页；课时正文/视频和 ID 完整保存，公共课只读，发布与班级课程检查清楚。创建查询原请求，编辑检查原版本；另一个操作更新版本不被当成自己的保存成功。点评保留合法零分与原提交/原点评时间，学生作品使用真实结构化草稿预览。
- 校内作品保留作品、推荐、跨班展映和教学素材四分区。预览按准确作品读取星页文档、视频分镜和卡牌正背面，保留作者字体，支持媒体失败重试；展映起止时间保留精度、写入锁定和原版本核对。教师仅返回负责班级有效成员的作品与素材。
- 配额页显示真实机构/教师范围与去重成员余额，分配使用可查询原请求；404 不解锁或重发。设置页资料与审计独立加载，策略和原时间版本保留，未知保存只查询，冲突后显式选择新资料或保留草稿。存储配额只读，不显示虚构学生/班级示例或安全运行状态。
- 公共站使用真实 Nuxt `localFetch` SSR 渲染并将资源交给 Chrome，工作台及机构端使用真实 Vite 构建；全部使用隔离 API，不监听开发端口。Site 完整八组回归包含 19 主路由及注册/找回入口、34 次 SSR、148 个页面/弹窗宽度组合及 26 项实际字体验收。Studio 完整 44 项浏览器回归包含 32 已登录路由子测试、匿名入口与 184 个宽度组合，验证 HTTP 请求键、画布、错误恢复与提交锁。
- 浏览器发现并修正三处真实问题：Site 咨询/会员及 Studio 下单/新增分镜的 `randomUUID` 在 HTTP 环境不可用，改用共享随机源回退；Studio 手机作品工具栏整页溢出，改为完整窄屏重排；编辑器远程字体错误会阻断路由且放大后画布底部不可达，改为挂载后非阻塞字体加载及明确 `minmax(0,1fr)` 画布网格高度。

本组文件：机构五个剩余 `views/*.vue` 及 `views/members`、`courses`、`works`、`quota`、`settings` 页面私有目录；机构 `tests/members.*`、`curriculum.*`、`works.*`、`account-operations.*` 与浏览器 helper；`identity/org_member.go`、`org_settings.go`，`education/institution.go`、`template.go`、`exhibition.go`，`app/org_class_members.go`、`org_curriculum.go`、`org_operations.go`、`org_work_preview.go` 和相邻教育/媒体/快照/审计实现；OpenAPI、`000038`、`000039`、数据库与重构文档。公共站及工作台新增浏览器 helper/test/fixtures，共享 `api-client.createRequestKey`、`ui/document-fonts.ts`、四端画布字体入口和 Studio 作品/编辑器 CSS；各应用测试脚本及现有 Playwright 依赖。

验证通过：`go test ./...`、`go vet ./...`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`、OpenAPI 1198 个本地引用/唯一键/机构操作契约。机构 64 项 Vue 回归与 12 项浏览器回归全部通过，累计 136 个页面/弹窗四档宽度组合，真实标题和统计数值使用 Microsoft YaHei；`go test -race ./internal/identity ./internal/education ./internal/orgadmin ./internal/app ./internal/platform/httpserver` 通过。公共站 54 项 Vue 回归、八项浏览器回归及 Studio 请求标识/字体加载失败单测通过；Studio 现有状态测试与全部实际路由浏览器回归通过。

迁移仅在 PostgreSQL 16 隔离验证 schema 内执行 Up/Down、默认值、状态/唯一性和真实非超级用户 RLS 测试，最后回滚全部 schema/临时角色，未修改运行业务表。浏览器证据仅证明当前构建和隔离 API 下的页面行为；真实支付资金、短信/AI供应商、机构全链路、媒体访问生命周期、跨进程事务、正式视频成片以及专有蒙版/录音克隆仍待实现或联调，后端领域 PostgreSQL 仓储工作继续推进。

## 第二十五组：机构登录、导航、概览与学情

- 登录使用独立机构令牌和资料恢复页，不预填凭据。并发恢复共用请求，资料失败关闭权限并保留可恢复凭据；登录、资料更新和退出的迟到响应不能覆盖新会话。权限菜单、安全返回路径与无权限落点共用规则，移动导航及弹窗维护焦点循环、滚动锁和关闭后的焦点恢复。
- 概览与学情 CSV 共用 `orgadmin.BuildOverview`。仅统计身份、角色和机构一致的有效成员并按用户去重；教师限制在负责班级，学生课程按实际分配及当前有效课时去重。公开作品读取可见快照；过去活动才参与活跃统计，旧课时与跨租户引用排除。内部成员资料不进入概览 JSON。
- 页面显示当前范围及统计时间，零配额不显示虚构百分比；读取失败保留旧统计并说明状态，筛选重置分页。CSV 使用独立导出权限，失败可重试，卸载后迟到响应不触发下载，文本按字面值防止公式执行。

本组文件：机构 `src/stores/session.ts`、`lib/api.ts`、`lib/navigation.ts`、`router/index.ts`、`layouts/OrgLayout.vue`、`components/OrgModal.vue`、`views/LoginView.vue`、`SessionView.vue`、`AccessView.vue`、`DashboardView.vue`、`views/dashboard/overview.css`、全局样式、类型及测试；`internal/orgadmin/overview.go`、`overview_test.go`、`app/org_access.go`、`org_overview.go`、`org_overview_test.go`、机构鉴权相邻实现、HTTP `org_entry_test.go`、OpenAPI、功能清单和代码地图。

接续复验通过：`node --test web/apps/org-admin/tests/entry.test.cjs`（14 项）、`go test ./internal/orgadmin ./internal/app ./internal/platform/httpserver`、相关文件 `gofmt -l`、`pnpm --filter @starpage/org-admin build`、两组 `entry.browser.cjs` 浏览器回归、OpenAPI 1153 个本地引用与唯一键检查、`docker compose config --quiet`。浏览器覆盖概览、登录、资料恢复、无权限页和移动导航共 20 个四档宽度组合，实际标题与统计数字均为 Microsoft YaHei；导航最后改动已重新构建复验。前一聊天最后一次 `go test ./...`、`go vet ./...`、`pnpm typecheck` 均已退出成功，后续新增改动仍须阶段全量检查。

未覆盖：真实机构账号登录、完整学生学习与 CSV 业务链路、跨进程会话撤销、真实数据库提交故障和领域 PostgreSQL 仓储。浏览器使用真实构建及隔离 API，HTTP 使用真实路由及隔离内存状态，不修改运行中的机构数据。机构成员、课程、作品、配额与设置，以及 Site/Studio 完整浏览器验收和全后端仓储继续按原目标推进。

## 第二十四组：后台系统、审计、机构与通知

- 系统页面保留审计、灰度、配置、通知、机构、咨询，并将数据导出作为独立分区。各分区按真实权限独立读取，故障不阻断其他分区，分页与筛选明确使用当前已读取数据；删除固定“平台服务正常/队列与渲染健康”和 Demo 状态，环境读取运行配置。正文、字段、数值及弹窗继续使用微软雅黑，列表与详情在四档宽度可用。
- 站点配置以已保存内容和更新时间展示，编辑使用独立确认弹窗。保留全部客服、备案、协议、上传、积分、注册、维护、支付与分享字段；完整校验后一次保存，不静默截断。当前管理员权限与可选 `expectedUpdatedAt` 在服务端核对，返回数组与保存状态独立。
- 功能开关保留真实零灰度，关闭后不清空策略，重新打开不隐式扩大比例。租户与环境名单先校验；编辑使用原版本，保存期间固定开关目标。机构目录失败保留选择，重试后再提交。
- 机构创建先校验完整字段、唯一编码及账号，账号密码只进入哈希存储，不返回或写审计。编辑先制作独立副本，额度/套餐等后项失败不先改变状态；低于已用额度拒绝，原套餐保存不自动续期，空套餐真正解除绑定。更新时间复用现有 `organizations.updated_at`；批量最多 100 行，支持 CSV 引号与逗号，逐行失败完整展示，明确结果后只保留失败行继续处理。
- 通知补齐全部/最近 30 天登录/会员/指定用户、站内/短信/邮件/微信、模板创建/编辑/删除、未来排期及取消。有效用户和站内路径在服务端核对；到点失败记录原因和新状态。创建通知与模板携带操作者隔离的请求标识，重复请求不产生第二次发送/创建；模板和取消操作使用可选条件版本。保留完整已保存历史，已排队不描述为已送达或已读。
- 导出统一通过 API Client 下载，JSON 如实描述为用户、订单、积分流水和审计基础数据。当前 `data.export` 在创建、生成、读取和下载时校验；同操作者、同请求标识的导出返回原任务，不同范围冲突。生成及归档失败有明确状态，产物到期或不完整拒绝下载，错误不返回内部地址。页面轮询串行、切换/隐藏/卸载停止，未知结果只恢复标识并查询，不重发。
- 所有修改有确认、忙碌锁、未保存关闭保护和未知结果核对；恢复只存管理员隔离的分区、记录与请求标识，不存正文、联系人或密码。换账号清除旧表单和旧查询结果。实际浏览器发现数字输入自动转换导致字符串校验报错，系统与 CMS 相同入口已改为明确转换，CMS 浏览器补充修改名额后的实际提交验证。

本组改动文件：

- `web/apps/admin/src/views/SystemView.vue`、`views/system/schema.ts`、`csv.ts`、`console.css`
- `web/apps/admin/src/lib/download.ts`、`src/types.ts`、`package.json`
- `web/apps/admin/tests/system-console.test.cjs`、`system-console.browser.test.cjs`；CMS 页面与浏览器回归中的数字名额校验
- `internal/admin/settings.go`、`request.go`、`model.go`，`internal/identity/organization.go`、`model.go`，`internal/cms/notifications.go`
- `internal/app/settings.go`、`feature_flags.go`、`admin.go`、`admin_organizations.go`、`admin_export_jobs.go`、`notifications_admin.go`、`system_console_test.go`
- `internal/platform/httpserver/handlers_admin.go`、`system_console_test.go`
- `db/migrations/000036_admin_export_request.sql`、`000037_notification_operations.sql`、数据库说明、OpenAPI、功能清单、代码地图和后端重构记录

验证通过：`go test ./...`、`go vet ./...`、`go test -race ./internal/admin ./internal/identity ./internal/cms ./internal/app ./internal/platform/httpserver`；`pnpm typecheck`、`pnpm build:web`、`pnpm --filter @starpage/admin test:pages` 累计 93 项；构建后的五个后台浏览器测试文件共九组通过，累计 152 个页面/分区宽度组合。本组七分区 × 四档宽度共 28 个组合，连同编辑/详情弹窗执行 44 项宽度检查，覆盖编辑数字、实际版本、模板及定向排期、批量失败保留、只读权限、导出下载、未知结果刷新恢复。标题及统计实际字体为 Microsoft YaHei，桌面配置与手机导出截图已检查。OpenAPI 1135 个引用、唯一键及系统版本/请求契约、`docker compose config --quiet`、`git diff --check` 通过。

迁移在 PostgreSQL 16 临时表事务中验证 Up/Down、旧数据空默认值、按操作者隔离的请求唯一性和通知状态约束，随后回滚；业务表没有执行迁移。浏览器使用真实构建与隔离 API，HTTP 测试使用真实路由与隔离内存状态，不发送真实消息、不操作运行机构或真实导出文件。

未覆盖：真实通知供应商最终送达、真实机构登录及套餐/额度联调、真实归档存储、跨进程请求去重与权限变更、多实例调度和领域 PostgreSQL 事务。当前规范化表继续预留，运行持久化仍是聚合快照；协议正文/同意记录与配置版本的完整运营同步仍待验收。机构后台、Site/Studio 的完整浏览器验收、专有工具控件和全后端仓储工作继续保持待办。

## 第二十三组：后台 CMS、活动名单与赛事评审

- 九个分区分别读取、重试和按权限显示；状态筛选对应当前内容类型，表格保留系列作品数、标签引用数、排序及推荐信息。文章与活动保留完整本地时间，未改动时间原样回传精度。字体与数字沿用微软雅黑；移动端可点击名称查看详情，列表提供横向滚动提示。
- 富文本保留标题、正文、加粗、斜体、列表、引用、链接、图片和视频；工具栏及插入弹窗保留键盘选区。HTML 源码输入不在每次按键时改写，应用、切换或保存时净化；外部重置与自身输入回传分别处理。保存时禁用编辑、模式切换及插入操作，预览保持空 sandbox 和内容策略，媒体按配置 API 来源解析，失败可重载。SEO 摘要与标签继续提供真实编辑入口。
- 文章保存和审核原样回传 `expectedUpdatedAt`；错误 ID 不创建记录，短链接不区分大小写唯一。运营可提交审核及未来排期，审核通过后发布；撤回或驳回取消排期。发布时间由服务端维护，正文编辑不接受客户端改写既有发布时间。文章 12 个标签完整保存，系列超出 8 个标签或 300 字说明明确拒绝，失败不部分修改。
- 专题保留作品顺序与已有选择，启用标签推荐追加结果；目录、推荐和编辑目标分别隔离迟到响应。表单只转换声明的布尔字段，标题中的 `true`/`false` 保持文本。写入前保存管理员隔离的记录标识，冲突或未知结果只查询核对；刷新恢复查询目标，不保存正文、反馈内容或联系方式，不自动重发。
- 活动名单首次打开即读取，筛选、换活动、关闭及换账号隔离旧结果。报名审核意见保存在 `reviewNote`，作者 `note` 保留；整场 CSV 包含两种说明、当前权限及审计。赛事操作读取投稿指定的准确快照，校验快照/作品/作者一致，媒体失败重试后重新确认；仅当前管理员的评分被更新，`0` 为有效分数，遗漏或 null 评分返回 400。保存和未知结果核对锁定父页目标及路由。
- 反馈详情保留附件、最近回复与完整已记录历史；回复使用当前处理人、实际前后状态，CSV 正确显示首条与最近回复，旧记录不导出空的最近回复。CSV 使用实际 `/export.csv` 路由，ZIP 按状态归档；归档只包含提交人自有附件，读取失败或尺寸不完整返回错误，不生成成功归档审计。

本组改动文件：

- `web/apps/admin/src/views/CmsView.vue`、`views/cms/schema.ts`、`console.css`、`rich-text.ts`、`ActivityRoster.vue`、`components/CmsRichEditor.vue`
- `web/apps/admin/src/types.ts`、`web/apps/site/app/types.ts`、`web/apps/admin/package.json`
- `web/apps/admin/tests/cms-console.test.cjs`、`cms-roster.test.cjs`、`cms-console.browser.test.cjs`、`cms-rich.browser.test.cjs`、`cms-roster.browser.test.cjs`
- `internal/cms/editorial.go`、`editorial_test.go`、`model.go`
- `internal/app/cms.go`、`activities.go`、`activity_competition.go`、`tag_catalog.go`、`admin.go`、`feedback_archive.go`、`editorial_test.go`
- `internal/platform/httpserver/handlers_admin.go`、`cms_console_test.go`
- `db/migrations/000035_signup_review_note.sql`、`db/README.md`、OpenAPI、功能清单、代码地图和重构记录

验证通过：`go test ./...`、`go vet ./...`、`go test -race ./internal/cms ./internal/app ./internal/platform/httpserver`；`pnpm typecheck`、`pnpm build:web` 和最终后台构建；`pnpm --filter @starpage/admin test:pages` 累计 79 项。构建后执行四个后台浏览器测试文件，八组回归全部通过，累计 124 个页面/分区宽度组合；本组九分区 × 四档宽度共 36 个组合，列表及编辑/详情弹窗执行 72 项宽度检查，另验收名单窄屏、精确快照、零分、未知结果刷新恢复与只读权限。Chrome 实际字体报告确认标题和统计数值为 Microsoft YaHei；桌面、手机、富文本与快照预览截图已检查。OpenAPI 1091 个引用、唯一键与 CMS 条件版本/标签契约、`docker compose config --quiet`、`git diff --check` 通过。

迁移在 PostgreSQL 16 临时表事务验证 Up/Down、空默认值、非空约束及作者说明不变，随后回滚。业务表没有执行迁移。浏览器使用真实构建和隔离 API，HTTP 测试使用真实路由及隔离内存服务，均不能代替真实服务端到端验收。

未覆盖：真实媒体跨域及视频播放、公开站与运营审核/定时发布联调、跨进程名额与评分冲突、CMS 请求回放和领域数据库事务、旧内容历史版本迁移。后台系统/审计/组织/咨询、机构后台、Site/Studio 的完整浏览器验收和剩余后端仓储工作继续保留在全站目标中。

## 第二十二组：后台课程与学情

- 课程页面：扩大正文、说明和操作字号，公共课程与机构课程分别统计，不将校内课程描述为匿名可见；来源筛选增加“仅公共课程”，机构记录缺失不伪装公共来源。课程、机构列表和学情独立读取及失败重试，列表搜索/分页和迟到响应隔离。
- 编辑：保留全部课时，空标题不再被静默丢弃；支持课时上移/下移、时长、正文和视频 URL。保存前确认来源、状态及课时内容，未保存关闭需确认；记录存在引用时服务器拒绝跨来源迁移或删除。课时排序保留 ID，已有学习记录的课时删除受保护。
- 发布和恢复：状态变更使用独立 endpoint，只传状态及版本，不把列表里的旧课时全部回写。保存/状态冲突或未知结果先查询核对，重复点击不产生并发写入。公开课程提供配置来源的精确课程链接，机构课程不给出公共阅读入口。
- 预览和导出：按课时选择真实正文/视频，视频失败可识别，关闭弹窗时卸载媒体。导出使用统一 API Client 的鉴权下载，独立导出权限控制按钮和服务端；下载后清理临时 URL，文件时点与页面说明一致。
- 学情：有效机构与身份一致的有效师生去重；只用学生实际分配的已发布可学习课程，课程/课时去重，排除跨机构、草稿、教师及已删除课时的进度。平台平均按有课程学生加权，不被空机构拉低；近 30 日活跃采用天数。作业提交按有效学生和匹配班级/作业校验。

本组改动文件：

- `web/apps/admin/src/views/CoursesView.vue`、`views/courses/catalog.css`、`lib/download.ts`
- `web/apps/admin/tests/console.test.cjs`、`tests/browser.test.cjs`
- `internal/education/course.go`、`course_test.go`
- `internal/app/admin_courses.go`、`admin_courses_test.go`、`admin_learning.go`
- `internal/identity/permission.go`
- `internal/platform/httpserver/router.go`、`handlers_admin.go`、`admin_console_test.go`
- `api/openapi/openapi.yaml`、功能清单、代码地图、后端重构记录、本记录

验证通过：`pnpm --filter @starpage/admin test:pages` 累计 49 项；新增 Chrome 浏览器回归检查课程页 1440/1024/768/390px、标题与数字实际微软雅黑、公开/校内预览、媒体失败和关闭、空课时拒绝、重排 ID 保留、视频字段提交、冲突查询、状态独立请求、删除标题确认和鉴权 CSV 下载。截图已检查桌面列表、手机列表和课时编辑。`go test ./...`、`go vet ./...`、`go test -race ./internal/education ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`、OpenAPI 1056 个引用与课程契约、`git diff --check` 通过。最终构建 `node --test web/apps/admin/tests/browser.test.cjs` 的 5 组回归全部通过，累计覆盖 88 个页面或分区宽度组合。

未覆盖：真实服务连机构账号的创建→分配→学习→学情链路、真实课程媒体跨域与私有权限、跨进程版本冲突及课程学习历史归档。没有改动业务数据库或启动开发服务；本组不新增迁移。CMS 富文本、活动报名/赛事、其余运营内容与系统页继续留在全站清单中，下一阶段继续处理。

已读取的 CMS 后续检查点：`CmsView.vue` 将十类接口合并加载，一项失败会中断整体回填；定时文章用 UTC 字符串填本地时间控件，活动编辑只保留日期；多种写操作使用浏览器原生提示框且缺少提交互斥/未知结果核对。保留富文本格式工具、媒体插入与预览、专题作品排序与标签推荐、活动报名和投稿评分、反馈回复历史及导出，不能在优化中删掉这些能力。相关后端主要在 `cms.go`、`activities.go`、`activity_competition.go`、`tag_catalog.go`，应继续逐项核对当前权限和版本边界。

## 第二十一组：后台计费与订单

- 九个分区分别读取和重试，搜索/状态筛选与分页不互相覆盖；金额汇总明确对应当前筛选。单个分区失败不使其他记录消失。详情列出订单金额、交易号、退款阶段、发票/物流记录等，积分对账可打开用户原始账本分页。
- 金额按元输入，最多两位小数，严格换算到分，拒绝静默四舍五入。优惠券时间按浏览器本地时区回填并转换为带时区时间提交，空日期传 null；百分比明确表示减免比例。套餐权益保留完整逐行文案，不再当作短标签处理。
- 价格编辑与历史恢复包含标准/会员、模型和分辨率覆盖，空覆盖显式清除；提交携带当前版本。退款审批携带打开时阶段，同人复核在前后端均拒绝；旧状态或未知结果只查询核对，不自动重放。待确认操作只保存管理员隔离的记录标识，刷新后可继续查询。
- 资金与文件状态：直接退款、复核与补单明确是内部处理结果，真实渠道到账需另行核对。发票开具/交付页面如实展示登记能力；已作废发票不可再开具，不再生成指向不存在接口的下载地址。税务开票与真实文件仍待实现，不因 UI 优化宣称完成。
- 后端：财务写入验证当前管理员，完整字段先校验后写入；退款最终结算检查发票与实体书生产，实体生产检查支付状态。发票交付并发拦截，相同已登记交付不重复发送，交付中禁止作废。邀请奖励验证双方有效、非同人及数值范围后写入，失败不先发一方。
- 对账：零金额的积分结算通过冻结变化计入消耗，同时兼容旧负金额结算；概览采用同一口径，退款回收显示正数。新增只读账本查询，原账本不被改写。

本组改动文件：

- `web/apps/admin/src/views/BillingView.vue`、`views/billing/schema.ts`、`values.ts`、`console.css`、`types.ts`
- `web/apps/admin/tests/console.test.cjs`、`tests/browser.test.cjs`
- `internal/billing/administration.go`、`administration_test.go`
- `internal/app/admin_billing.go`、`admin_billing_test.go`、`admin.go`、`billing.go`、`quotas.go`、`print.go`、`invites.go`、`service.go`、`billing_checkout_test.go`
- `internal/platform/httpserver/router.go`、`handlers_admin.go`、`admin_console_test.go`
- `api/openapi/openapi.yaml`、功能清单、代码地图、后端重构记录、本记录

验证通过：`pnpm --filter @starpage/admin test:pages` 累计 44 项；实际 Chrome 构建页面的九分区在 1440/1024/768/390px 共 36 个组合通过，标题使用 Microsoft YaHei。新增浏览器验证金额多余小数拒绝、东八区优惠券回填与提交、完整历史价格恢复、同人退款复核拦截、退款未知结果刷新恢复、套餐完整权益保存、发货及发票交付登记、用户账本、只读权限与分区失败恢复。测试使用隔离 API，不访问业务数据。

阶段命令：`go test ./...`、`go vet ./...`、`go test -race ./internal/billing ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet` 通过。OpenAPI 1044 个引用及账本/审批/价格/日期约束校验、`git diff --check` 通过。最终构建的 `node --test web/apps/admin/tests/browser.test.cjs` 累计 4 组全部通过，共覆盖 84 个页面或分区宽度组合。

未覆盖：真实支付收退款、税务开票与文件下载、真实邮件/快递最终送达、跨进程幂等和数据库事务、会员退款权益回收。管理员发起退款的发票/生产前置检查与渠道已退款后的记账分离，保留回调既有行为并增加回归。浏览器与本地 HTTP 测试只证明页面及当前用例行为。运行数据库未修改，无新迁移，未启动开发服务；后台 CMS、课程、系统和机构端继续待办。

## 第二十组：AI 配置与生成任务

- AI 页面：供应商/模型、音色音乐风格、提示词模板和卡牌主题保留独立功能，增加搜索、启用筛选、分页、详情、明确保存/删除确认及未保存输入保护；各分区独立加载/失败/重试，旧供应商响应不能覆盖模型页的新数据。音乐读取 `copyrightStatus`，保存映射到 `copyright`，修复旧页面空版权字段覆盖问题。上游成本使用最多 6 位小数的元输入并换算整数微元。
- 供应商：刷新按钮改为读取配置，不伪称健康检测；展示已保存路由状态和运行观测，容量明确为配置值。重置熔断默认关闭，仅明确选择时才清除失败/冷却；普通编辑不伪造最近健康时间。
- 模型与目录：完整字段验证后提交独立模型副本，移除能力和停用均保护最后一个启用模型；更新同步供应商模型列表。AI 目录与主题应用入口验证当前管理员权限，版权地址限定无嵌入凭据的 HTTP(S)，超长主要字段拒绝。供应商容量、真实上游联调和目录跨客户端版本控制仍保持待办。
- 任务：服务端分页读取全部历史匹配任务和准确 total，按 ID 详情不依赖当前筛选；任务能力补齐文本/卡牌/审核。每 5 秒串行刷新，隐藏页面、待确认操作和卸载停止后续计时器；刷新失败显示明确提示，不伪装空队列。
- 重试与取消：`jobs.write` 与读取分开，运营及超级管理员可以写，审核员/审计员仅查看。重试先预估当前费用和原模型可用性，提交时再检查费用与限制；同一请求键只创建/预扣一次，费用变化返回冲突。取消已取消任务不重复释放，操作均记录原因。待确认任务仅保存管理员隔离的任务/请求标识，刷新后查询恢复，不自动重建。
- 浏览器修复：HTTP 测试来源没有 `crypto.randomUUID` 时使用 `getRandomValues` 生成随机请求键，保证本地 HTTP 场景可操作。两页标题实际使用 Microsoft YaHei；五个 AI 分区和任务页在 1440/1024/768/390px 均无整页溢出。

本组改动文件：

- `web/apps/admin/src/views/AiView.vue`、`JobsView.vue`、`views/ai/operations.css`、`types.ts`
- `web/apps/admin/tests/console.test.cjs`、`tests/browser.test.cjs`
- `internal/ai/configuration.go`、`configuration_test.go`、`model.go`
- `internal/identity/permission.go`
- `internal/app/admin.go`、`admin_jobs.go`、`admin_ai_jobs_test.go`、`jobs.go`、`catalog.go`、`catalog_validation.go`、`cards.go`
- `internal/platform/httpserver/router.go`、`handlers_admin.go`、`admin_console_test.go`
- `db/migrations/000034_admin_job_retry.sql`、`api/openapi/openapi.yaml`
- 功能清单、代码地图、数据库字段说明、后端重构记录、本记录

验证通过：后台 `pnpm --filter @starpage/admin test:pages` 累计 37 项；构建后 `node --test web/apps/admin/tests/browser.test.cjs` 累计 3 组，新增五个 AI 分区及任务的 24 个宽度组合，连同已有页面共 48 个页面/分区宽度组合。实际浏览器覆盖成本精度、音乐版权、配置失败恢复、放弃草稿、任务分页/费用确认、未知重试刷新恢复、取消和只读权限。`go test ./...`、`go vet ./...`、`go test -race ./internal/ai ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`、OpenAPI 1023 个引用及任务/模型契约检查、`git diff --check` 通过。并发重试/单次预扣、持久化失败重放、取消单次释放、账号/模型不可用拒绝均有应用测试。迁移在 PostgreSQL 16 临时表事务验证 Up/Down、旧记录默认值和非空请求唯一约束后回滚。

未覆盖：真实供应商、实际跨进程任务队列及账单联调，任务入队与持久化事务、全局容量治理、多实例幂等。AI 配置创建与修改仍缺少完整请求回放/乐观版本；模板/主题的真实媒体生成和供应商音色资源需进一步验收。数据库业务表未执行迁移，未启动开发服务器或提交代码。剩余后台计费、CMS、课程、系统以及机构端继续按原目标推进。

## 第十九组：作品管理与审核举报

- 作品列表：搜索、类型/状态与回收站分别管理加载、无结果和失败；每页 20 条，批量选择最多 50 个且目标在操作时固定。详情请求互不覆盖，分类保存携带修改版本，系列仅显示同作者数据，读取失败不会将系列默认为空后保存。
- 预览：查看结构化创作页面、视频镜头与卡牌资料，或最新发布快照；审核/举报读取记录指定的快照 ID，公开入口直达对应阅读地址。`ContentPreview.vue` 处理页面比例、对象层级/旋转、文字、图片、形状、图标、旁白和音频，提供翻页与文字检查。作品字体异步加载，不阻塞后台路由；资源失败时系统字体降级。
- 操作：上下架、恢复草稿、分类及永久删除采用明确弹窗，危险删除需完整标题确认。提交互斥，未知结果或状态冲突先查询，批量结果保留全部失败明细。回收站恢复不直接公开，公开恢复由服务器重新验证曾经审核通过的快照。
- 审核：发布、素材、举报三队列按权限独立读取，失败不会伪装为空。审核通过/驳回不预填结论，提交需填写说明并确认；发布审批前先读取相应快照。素材支持图片/音频/视频检查，举报展示证据和处理说明，处理中举报可继续解决、驳回或下架，批量最多 100 条。
- 后端：分类在完整校验后提交；快照审批拒绝已撤回、替代、归属不符及已删除作品，审批时复查素材，批准后旧公开版本停止公开。恢复只选曾审核通过的撤回快照；下架/举报处置停止所有公开和待审版本，并取消待审记录。作者重新提交、撤回、删除同步维护审核队列。权限由服务端当前管理员身份校验，预览与资料、举报与审核分别限定。
- 删除保护：管理员彻底删除拒绝实体订单、存证及进行中任务引用，保留素材与审计，不再误按作品 ID 删除订单。该保护未宣称已统一所有作者端删除行为。

本组改动文件：

- `web/apps/admin/src/views/WorksView.vue`、`ReviewsView.vue`、`views/content/operations.css`、`components/ContentPreview.vue`、`types.ts`
- `web/apps/admin/package.json`、`pnpm-lock.yaml`（复用已有 document-schema 工作区包）、`tests/console.test.cjs`、`tests/browser.test.cjs`
- `internal/content/curation.go`、`curation_test.go`
- `internal/app/admin.go`、`admin_publications.go`、`admin_publications_test.go`、`editor.go`、`works.go`
- `internal/platform/httpserver/router.go`、`handlers_admin.go`、`admin_console_test.go`
- `api/openapi/openapi.yaml`、功能清单、代码地图、后端重构记录、本记录

验证通过：`pnpm --filter @starpage/admin test:pages` 累计 29 项；四端构建后 `node --test web/apps/admin/tests/browser.test.cjs` 累计 2 组、6 个路由 × 4 档宽度（24 组合）。新增作品/审核页桌面与手机截图、快照翻页、精确阅读链接、同作者系列、永久删除确认、素材及举报证据、未知结果不重放、只读权限均已检查。浏览器直接加载实际构建文件并使用隔离 API，阻断远程字体请求也不影响页面使用。`go test ./...`、`go vet ./...`、`go test -race ./internal/content ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet` 通过；OpenAPI 1005 个引用及内容操作约束、`git diff --check` 通过。

未覆盖：连接真实服务的完整登录→创作→发布→审核→公开阅读链路、真实媒体播放/失效权限、所有作品字体及复杂卡牌/视频排版。素材索引、外部审核与发布版本绑定、数据库事务和多进程幂等继续待办；本轮不改变数据库表结构或运行数据，不启动开发服务。

## 第十八组：管理员账号与会话失效

- 页面：统一可读字号，增加账号数、启用数和超管数，支持姓名/账号/ID 搜索、角色及状态筛选、每页 20 条；初次加载、失败、无数据和筛选无结果分别显示。详情列出服务端实际权限与登录信息，范围备注明确不影响数据或租户授权。
- 操作：创建、资料编辑和密码重置各有明确用途。账号管理员不能操作超级管理员，当前账号及最后一个启用超管的角色/状态在界面受限，服务端再次校验。提交前列出变更、填写原因并确认；两次密码一致且长度合规才可提交。忙碌时禁止关闭，未保存草稿可显式放弃，成功/未知结果/关闭时清除密码。
- 恢复：旧请求不覆盖新列表，冲突或未确认写入只查询核对，不重放密码；查询失败不能确认完成。自助改密或修改验证码设置成功后退出登录，修改本人姓名立即更新会话显示，迟到的会话读取不覆盖新资料。
- 服务端：新增 identity 账号规范化与完整 patch 校验，在副本上准备全部字段；当前操作者权限、超管保护和 `expectedUpdatedAt` 检查通过后统一提交。修复先改角色后报错的部分写入，以及账号管理员可重置超级管理员密码的越权路径。审计保存前后资料和安全变更布尔标记，不含密码或哈希。
- 会话：角色、状态、验证码配置或密码变化会递增 `sessionVersion`，访问及刷新时都核对版本。停用后恢复不会复活旧令牌；版本进入真实应用快照，重新构建服务后仍拒绝旧会话。旧快照和令牌默认版本 0；账号修改时间不随登录变化，旧零值时间可作为首次更新条件。

本组改动文件：

- `web/apps/admin/src/views/AdminsView.vue`、`views/admins/accounts.css`、`stores/session.ts`、`types.ts`
- `web/apps/admin/tests/console.test.cjs`、`tests/browser.test.cjs`
- `internal/identity/admin_account.go`、`admin_account_test.go`、`model.go`、`token.go`
- `internal/app/admin_accounts.go`、`admin_accounts_test.go`、`admin.go`、`service.go`
- `internal/platform/httpserver/admin_console_test.go`
- `db/migrations/000033_admin_session_version.sql`、`api/openapi/openapi.yaml`
- 功能清单、代码地图、数据库字段说明 `PROJECT_STRUCTURE.md`、后端重构记录、本记录

验证通过：后台 `pnpm --filter @starpage/admin test:pages` 累计 21 项；`pnpm build:web` 后执行 `node --test web/apps/admin/tests/browser.test.cjs`，累计 4 路由 × 4 档宽度共 16 个组合通过。新增浏览器流程覆盖账号创建、超管保护入口、本人角色/状态禁用、放弃草稿、密码冲突查询、列表失败重试和只读状态；新增弹窗桌面/手机截图已检查，标题与统计数值的实际字体为 Microsoft YaHei。全量 `go test ./...`、`go vet ./...`、`go test -race ./internal/identity ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、四端构建、`docker compose config --quiet` 通过；OpenAPI 968 个引用与账号约束、`git diff --check` 通过。迁移在 PostgreSQL 16 临时表事务中验证默认 0、负值拒绝、Up/Down 并回滚。

仍待完成：浏览器当前使用隔离 API，实际登录/跨设备改密/服务重启/持久化故障的完整业务服务联调未验证；未直接执行业务库迁移。多进程会话版本同步、强制全客户端条件更新、创建幂等回放、领域仓储事务和完整 TOTP/挑战认证继续待办。其余 Admin、Org 页面及全站剩余浏览器验收继续推进，未启动开发服务或创建提交。

## 第十七组：平台后台导航、登录、概览与用户

- 接续中断补丁：完成新增测试、HTTP 冒烟、契约和文档收尾。修正弹窗测试中的属性传递方式，新增忙碌与禁止关闭的断言。
- 导航与登录：根据当前权限显示菜单，无权限转到访问页；返回路径限制在已授权页面，环境标签读取公开配置。登录移除演示预填凭据，校验验证码、拦截重复提交、清理成功后的敏感输入；会话恢复请求合并，暂时故障不开放权限，退出后迟到响应不能恢复旧身份。
- 概览：成功率仅以成功和失败任务为分母；排队、执行中及取消分别计数。收入与趋势统一按当前已支付订单统计，积分消耗显示已结算扣减的正数。主数据和分析独立失败重试，服务端裁剪财务、任务及审计明细，TypeScript/OpenAPI 的可选字段与权限保持一致。
- 用户管理：列表分页、批量选择、详情和会话加载分别管理状态；旧响应不覆盖新筛选或账号。处置前显示目标快照、内容和原因，并需显式确认；未知结果保留查询核对入口，积分写入不自动重放，批量部分失败完整展示。
- 后端：处置校验下沉到 identity，应用入口验证 `users.write`；原因统一为去除首尾空白后的 1–200 字符。停用撤销旧会话，恢复不复活旧令牌，已注销账号不能恢复。积分调整使用明确的 Actor 类型，拒绝余额不足、零值及整数溢出，成功追加账本与含请求标识的前后值审计。读取账户视图的路径使用写锁，避免积分批次压缩时的数据竞争。
- 浏览器发现与修复：390px 下概览表格曾把网格撑至 568px，现显式允许列和子项收缩，表格只在自身容器内滚动。登录验证码说明被旧高优先级规则压成 6px，现修正为 12px 并加入实际字号断言。原生弹窗补齐 Tab/Shift+Tab 循环；嵌套弹窗分别管理滚动锁，关闭后恢复触发控件焦点。

本组改动文件：

- `web/apps/admin/src/layouts/AdminLayout.vue`、`components/AdminModal.vue`、`views/LoginView.vue`、`DashboardView.vue`、`UsersView.vue`、`AccessView.vue`
- `web/apps/admin/src/lib/navigation.ts`、`lib/api.ts`、`stores/session.ts`、`router/index.ts`、`styles/console.css`、`main.ts`、`types.ts`
- `web/apps/admin/package.json`、`tests/console.test.cjs`、`tests/browser.test.cjs`、`pnpm-lock.yaml`（新增浏览器回归所需的 `playwright-core`）
- `internal/admin/model.go`、`dashboard.go`、`dashboard_test.go`
- `internal/identity/administration.go`、`administration_test.go`
- `internal/app/admin.go`、`billing.go`、`admin_console_test.go`
- `internal/platform/httpserver/handlers_admin.go`、`admin_console_test.go`
- `api/openapi/openapi.yaml`、功能清单、代码地图、后端重构记录、本记录

验证范围：后台 14 项 Vue 状态回归；浏览器回归加载实际构建的 `/dashboard`、`/users`、`/login`，检查 1440/1024/768/390px 共 12 个路由宽度组合、移动导航、只读权限、无权限落点、错误重试、会话读取失败、嵌套弹窗、忙碌关闭拦截、未知积分结果只查询一次。Chrome 的实际字体报告确认概览标题与数字均为 Microsoft YaHei，数字样式为等高等宽；页面无运行时异常。浏览器使用测试 API，不能据此声明真实登录、数据持久化或业务全链路完成。

验证通过：`pnpm --filter @starpage/admin test:pages`（14 项）、`pnpm --filter @starpage/admin test:browser`（1 组实际浏览器回归）、`go test ./...`、`go vet ./...`、`go test -race ./internal/admin ./internal/identity ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`；OpenAPI YAML 的 956 个引用及用户处置约束检查、`git diff --check` 通过。后续仅对最后的样式修正重建后台并重复浏览器回归。

仍待完成：管理员账号及其他 Admin/Org 页面；全站其余路由的浏览器验收；真实后台登录、权限变更、持久化失败和跨设备操作链路。积分调整仍无服务端请求幂等键，刷新或离开页面后的恢复、跨进程提交去重与领域数据库事务继续纳入后端重构。验证码当前使用服务端配置码，完整 TOTP/挑战流程未实现。未改变业务数据库和运行数据，未启动开发服务。

## 第十六组：其余公共页面与验真

- 公共登录：清除演示凭据入口、默认协议勾选与固定注册奖励承诺。登录/注册/密码恢复统一可读表单，手机号/密码/数字验证码校验，提交中锁定输入和模式切换；注册/重置未知结果先引导登录核对，不重复提交。验证码用途独立倒计时，卸载后迟到响应不产生计时器，成功重置清理敏感输入；返回路径只接受有效站内路径。
- 儿童首页：移除“访问即安全模式”的虚假状态和作品占位，展示账号实际儿童模式；提供星页/画图/视频/作品/活动入口，儿童主题推荐搜索、公开课程和启用基础工具，链接使用运行配置。监护设置与会员说明面向家长入口清楚；访问页面不更改账号设置。
- 关于/条款/隐私：增大正文、目录、辅助文字，统一留白和窄屏布局，目录锚点避开固定导航；关于页增加教育/反馈入口，条款隐私交叉链接。未改协议核心正文内容，不自动升级条款版本。
- 存证页：新增编号输入与错误重试、编号/哈希复制反馈；分别显示有效状态、签名、快照读取、哈希、作品与作者标识校验。无效证书不提供阅读入口，有效历史证书但作品未公开显示独立说明；算法和证书用途边界如实展示。
- 后端：儿童目录公开约束、短信用途与未配置通道反馈、注册昵称长度、撤销证书无效及签名校验结果；同时修复管理端活动草稿被公开过滤隐藏的相邻问题。

本组改动文件：

- `web/apps/site/app/pages/login.vue`、`kids/index.vue`、`about.vue`、`terms.vue`、`privacy.vue`、`notary/[certificateNo].vue`
- `web/apps/site/app/assets/css/information-refresh.css`、`utils/public-navigation.ts`、`types.ts`、`nuxt.config.ts`
- `web/apps/site/tests/public.test.cjs`、`remaining-public-tests.cjs`
- `internal/notary/verification.go`、`verification_test.go`、`model.go`
- `internal/app/notary.go`、`cms.go`、`auth.go`、`public_remaining_test.go`
- `internal/platform/httpserver/handlers_auth.go`、`auth_sms_test.go`
- `api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`、`docs/architecture/CODE_MAP.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：公共站 `pnpm --filter @starpage/site test:pages` 累计 54 项、Studio `test:pages` 98 项；`go test ./...`、`go vet ./...`、`go test -race ./internal/notary ./internal/app ./internal/platform/httpserver`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。OpenAPI YAML、935 个引用和认证/验真字段检查、`git diff --check` 通过。新增测试覆盖短信用途 HTTP 边界、无真实通道时不伪报送达、儿童目录、管理员草稿列表、撤销/缺失快照/元数据不符与最新证书；前端继续使用实际 Vue setup 和模拟网络，非真实浏览器验收。

未覆盖：真实浏览器字体/数字、响应式、键盘和表单验收，实际登录/短信与存证下载业务链路。儿童文本筛选并非全面适龄审核；存证仍是服务端快照签名机制。Site 主路由完成源码优化并不表示全站验收完成，Admin/Org 和已有专有功能缺口继续待办。本轮未启动开发服务或修改运行数据。

## 第十五组：公共会员、教育与课程

- 会员：套餐/周期/FAQ/账户/订单分区读取，真实配置生成对比表，不再写死额外权益矩阵或假自动续费。零价体验套餐引导查看账号权益，不伪造在线领取。购买需登录，先生成订单核对实付和优惠，再显式付款；配置失败不默认模拟支付，原订单可恢复/查询/继续，付款成功后的账户刷新失败单独显示。
- 购买恢复：Site 按账号保存小型购买请求及订单 ID，重试沿用原标识；二维码串行查询、12 秒请求超时、失败上限、关闭和卸载清理，账号变化隔离迟到结果。Cookie 会话与 Studio 独立。
- 教育：移除固定学生数、学校案例、课时长度与试用承诺，保留课程/班级/作品教学流程、真实公开课程和学校咨询入口。咨询字段校验、显式沟通用途同意、提交互斥；未知结果保留原输入，用同一请求核对回执。
- 课程列表：关键词、年级、分类、排序和页码由 URL 驱动，支持返回恢复，空结果与错误可区分。课程卡片使用实际有效课时统计与讲师信息。
- 课程详情：显示真实简介与课时目录，图文/视频、视频失败重试、学习进度和完成/取消操作。未成功读取进度前不修改，未知结果先查询；课程或账号变化后旧响应不更新当前页。移除假课程导览播放位、固定课程介绍与配套资源承诺。
- 页面继续使用微软雅黑和等高等宽数字，主要文字 14–17px，窄屏重排表单、课程卡片、课时目录与会员卡；CSS 通过 Nuxt 配置加载。

本组改动文件：

- `web/apps/site/app/pages/membership.vue`、`edu/index.vue`、`edu/courses/index.vue`、`edu/courses/[id].vue`
- `web/apps/site/app/components/CourseCard.vue`、`composables/useMembershipPurchase.ts`、`useCourseStudy.ts`、`utils/course-query.ts`
- `web/apps/site/app/assets/css/academy-refresh.css`、`app/types.ts`、`nuxt.config.ts`、`tests/public.test.cjs`、`tests/academy-tests.cjs`
- `internal/education/consultation.go`、`consultation_test.go`、`learning.go`、`model.go`
- `internal/app/cms.go`、`education.go`、`student_learning.go`、`consultation_test.go`
- `db/migrations/000032_consultation_request_key.sql`、`api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`、`docs/architecture/CODE_MAP.md`、`PROJECT_STRUCTURE.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：公共站 `pnpm --filter @starpage/site test:pages` 累计 46 项、Studio `test:pages` 98 项；`go test ./...`、`go vet ./...`、`go test -race ./internal/education ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。OpenAPI YAML、931 个引用和教育字段检查、`git diff --check` 通过。迁移 000032 在 PostgreSQL 16 临时表事务验证旧行默认值、非空唯一键、Up/Down 并回滚。测试包含实际应用快照失败后的原请求重放；前端使用真实 Vue setup 与模拟网络，不替代浏览器验收。

未覆盖：真实浏览器会员/咨询/课程布局与键盘操作、微信真实付款回调及退款、真实媒体播放、跨设备课时状态与数据库事务。会员文案来自现有套餐配置，其全部权益发放仍需业务核验；公开页优化不代表账务/订阅后端重构完成。本轮未启动开发服务、未付款或提交真实咨询，迁移未改业务表。

## 第十四组：博客与活动页面

- 博客列表：分类、关键词与分页由 URL 驱动，返回时恢复条件；当前分页窗口、空结果与读取错误区分，正文摘要/日期/标签使用真实数据。文章页重排正文宽度、字号与图片/表格/代码块，目录来自正文标题；展示实际署名，移除固定“带走一件事”。
- 活动列表：名称/地点关键词、级别、日期阶段筛选，明确未开始/进行中/已结束及人数不限；移除固定赛事宣传卡和自动参赛承诺。活动介绍、参赛规则和时间均从活动数据展示。
- 活动详情：报名状态、赛事结果与作品选择分别加载和失败提示；名额满时明确候补，结束后停止新增报名和投稿。排行榜真实零分正常展示，作品链接可打开阅读；报名与投稿为独立状态。
- 报名与投稿：弹窗内保存草稿，失败保留输入，提交中锁定关闭和重复操作。未知报名先读本人记录；未知投稿或 409 冲突先读取服务器记录，显式选择采用服务器内容/保留本地，再允许重提。投稿作品使用服务端搜索分页，不自动选中第一项，翻页保留已选择项目；更新已有投稿需确认清除评审影响。
- 分享：文章和活动共用配置读取、设备分享/复制反馈；用户取消不会自动复制，配置错误可重试。页面与弹窗均使用微软雅黑和可读字号，窄屏重排表单和列表。
- 后端：公开状态修正，报名规范化、投稿重复与乐观校验、可见排行榜、活动配置整体校验。审核备注独立字段同步 Admin 显示，零分在管理表也不当作空值；数据库临时表事务验证迁移后回滚。

本组改动文件：

- `web/apps/site/app/pages/blog/index.vue`、`blog/[slug].vue`、`activities/index.vue`、`activities/[id].vue`
- `web/apps/site/app/components/ContentShare.vue`、`composables/useActivityParticipation.ts`、`utils/editorial.ts`
- `web/apps/site/app/assets/css/editorial-refresh.css`、`app/types.ts`、`nuxt.config.ts`、`tests/public.test.cjs`、`tests/editorial-tests.cjs`
- `web/apps/admin/src/types.ts`、`views/CmsView.vue`
- `internal/cms/participation.go`、`participation_test.go`、`model.go`
- `internal/app/cms.go`、`activities.go`、`activity_competition.go`、`editorial_test.go`
- `db/migrations/000031_activity_submission_review_note.sql`、`api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`、`docs/architecture/CODE_MAP.md`、`PROJECT_STRUCTURE.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：公共站 `pnpm --filter @starpage/site test:pages` 累计 36 项、Studio `test:pages` 98 项；`go test ./...`、`go vet ./...`、`go test -race ./internal/cms ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。OpenAPI YAML、928 个引用及活动字段检查、`git diff --check` 通过。迁移 000031 在现有 PostgreSQL 16 的临时表事务中验证 Up、默认值、创作说明不变和 Down 后回滚；未操作业务表。前端测试使用真实 Vue setup 和模拟 API/Nuxt 数据层，不代替浏览器验收。

未覆盖：真实浏览器排版/目录滚动/弹窗焦点，真实报名和投稿发布/审核链路；数据库多实例名额与投稿并发。未启动开发服务，没有报名真实活动或发布作品，迁移未改业务表。

## 第十三组：阅读器、系列与专题

- 阅读画布：与编辑器共用各比例设计尺寸，修正横屏/竖页/方形文字位置差异，保留作者选择的字体、字重、字距、竖排；按可用宽高适配并支持 125/150/200% 放大滚动。页码选择、上一/下一页、缩略图和键盘入口清楚，快捷键避开表单/弹窗；全屏状态由浏览器事件确认。
- 配音与连续阅读：优先播放快照中的 audioUrl，没有配音时使用设备朗读，支持暂停/继续/停止；静默页停留后翻页，末页结束关闭连续播放。手动翻页、关闭弹窗、页面隐藏和卸载会取消旧播放/定时器，失败就地反馈。
- 阅读位置：按账号与作品隔离本机记录，较新位置优先；远端恢复不能覆盖已手动翻页，初次登录也不拉回正在阅读的访客。写入串行，10 秒请求超时，失败保留本地并提供查询/核对/重试，离开前提交待保存位置。
- 留言/举报：原生 dialog 提供滚动和焦点管理，提交期间禁止关闭；评论区分公开与待审核，本人可以查询待审核内容。失败不清空输入；不确定结果先查询后显式决定重提。证据上传格式、大小、数量校验，部分上传成功保留，举报可查询本人处理记录。
- 分享：配置失败不默认放开，复制失败显示可手动复制链接，用户取消设备分享不自动复制。系列/专题进入阅读后可返回原合集；直接打开阅读页可回广场并恢复保存筛选。
- 合集：系列/专题共用介绍、公开计数、顺序列表、搜索/类型筛选与分页，编号保留原编排序。后端同一作品选择最新可读快照，专题内容一致读取并去重。

本组改动文件：

- `web/apps/site/app/pages/read/[id].vue`、`pages/series/[id].vue`、`pages/topics/[id].vue`
- `web/apps/site/app/components/BookCanvas.vue`、`SiteDialog.vue`、`CollectionContent.vue`
- `web/apps/site/app/composables/useReaderAudio.ts`、`useReadingPosition.ts`、`useSiteApi.ts`
- `web/apps/site/app/assets/css/reading-refresh.css`、`app/types.ts`、`nuxt.config.ts`
- `web/apps/site/tests/public.test.cjs`、`reader-tests.cjs`
- `internal/community/reading.go`、`reading_test.go`、`internal/app/reading_test.go`
- `internal/app/community.go`、`public_catalog.go`、`cms.go`
- `internal/platform/httpserver/handlers_public.go`、`router.go`
- `api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`、`docs/architecture/CODE_MAP.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：公共站 `pnpm --filter @starpage/site test:pages` 累计 26 项、Studio `test:pages` 98 项；`go test ./...`、`go vet ./...`、`go test -race ./internal/community ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。OpenAPI YAML、919 个引用与阅读/举报鉴权契约检查、`git diff --check` 通过。页面测试运行真实 Vue setup 与进度/朗读状态代码，媒体、定时器、网络和 Nuxt 数据层使用测试替身。

未覆盖：真实浏览器各比例画布、配音/设备朗读、全屏和 dialog 的实际行为；真实网络的跨设备进度、证据上传与审核；评论/举报服务端请求幂等与数据库领域事务。视频当前公开产物只有分镜，页面明确为分镜阅读，未冒充完整视频播放。本轮未启动开发服务或写入真实用户内容。

## 第十二组：公共导航、首页与作品广场

- 导航/页脚：字号、点击尺寸和对比度调整，应用入口读取运行配置，当前路由标识和跳到正文入口；移动导航/帮助复用原生 dialog，用户菜单支持外部关闭和 Escape。移除假备案号、无效社交入口、演示二维码与无依据客服时段；联系方式来自公开配置，保留反馈/教程/教育合作入口。
- 首页：重排创作/教育双入口、四步创作、视频/卡牌/工具入口、作品、教育、会员与文章/活动推荐。公开统计仅显示真实 API 值，移除虚构学校/满意度/创作者数字及作品占位；读取失败提供重试，空内容不伪造成作品。
- 广场：URL 统一驱动关键词/类型/主题/系列/排序/页码，支持卡牌与音频；浏览器前进后退和返回阅读保存的筛选/滚动恢复一致。分页窗口跟随当前页，提供首页/末页；查询失败、加载、无匹配分别展示。
- 作品卡：真实链接进入阅读，喜欢/收藏为独立可键盘操作按钮，提供名称/按下状态和计数；图片失败提供可辨认占位，统计类型不再把视频一律显示为页数。每作品互动互斥，断网/1504 后查询最新状态再允许切换。
- 账号与通知：Nuxt app 内共享 API Client 和认证查询，避免并发刷新轮换；短暂网络错误保留凭据和重试入口，退出后迟到读取不能恢复用户。通知失败保留已有记录并展示错误，工作台通知跳到配置的 Studio 地址。
- 后端：公开系列不暴露内部未公开集数/作品顺序，统一已发布且未删除作品范围；稳定排序、页码限幅、专题编号与首页统计范围同步修复。

本组改动文件：

- `web/apps/site/app/layouts/default.vue`、`pages/index.vue`、`pages/square.vue`
- `web/apps/site/app/components/PublicationCard.vue`、`SiteDialog.vue`、`SiteNotifications.vue`
- `web/apps/site/app/composables/useSiteApi.ts`、`useSquareState.ts`、`usePublicationActions.ts`
- `web/apps/site/app/utils/public-navigation.ts`、`square-query.ts`、`assets/css/public-refresh.css`、`types.ts`
- `web/apps/site/package.json`、`nuxt.config.ts`、`tests/public.test.cjs`
- `internal/app/public_catalog.go`、`public_catalog_test.go`、`community.go`、`cms.go`
- `internal/community/pagination.go`、`pagination_test.go`
- `api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`、`docs/architecture/CODE_MAP.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：公共站 `pnpm --filter @starpage/site test:pages` 11 项，Studio `test:pages` 98 项；`go test ./...`、`go vet ./...`、`go test -race ./internal/community ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。构建发现新增样式无法内联的警告后，改由 Nuxt 全局 CSS 配置加载并重新构建 Site，无该警告。OpenAPI YAML、916 个引用和广场参数检查通过。

未覆盖：实际浏览器的排版、原生 dialog 键盘行为和滚动恢复，多浏览器图片/视频、真实登录与网络中断；当前 Vue 回归使用无界面 renderer 和 Nuxt 数据工具替身，不能代替浏览器验收。未启动开发服务或改动运行中的用户数据。

## 第十一组：学生学习空间与作业

- 学习空间：课程、作业、近期作品、发布总数独立加载；不再取前四门课/八个作品冒充累计数据。班级课程优先，课程搜索/状态筛选/分页，待交作业直达详情；成长记录从实际总数与可访问课程进度汇总。
- 课时学习：在 Studio 内打开课程图文/视频，选择课时、完成/取消标记，不依赖另一个应用的登录态。视频失败可重试，进度未确认时先读取当前状态；跨课程迟到响应不会覆盖新课，权限撤销后清除详情。
- 作业：学生角色入口、状态/关键词筛选、清晰截止时间、班级/课程上下文、点评与零分展示。关闭作业只读，逾期未关闭可以补交；作品选择使用服务端搜索和分页，支持星页/视频/卡牌等本人作品，打开时按实际作品类型路由。
- 提交：弹窗关闭保留本页草稿，提交期间锁定操作，失败保留输入；改变已点评内容需明确确认。未确认结果或 409 冲突先查询并显式核对，成功后才清理草稿；未选择作品时可独立提交文字说明。离开有未提交内容的页面会提示。
- 字号与布局：正文 14–16px、辅助文字 12–13px，继续使用微软雅黑与等高等宽数字；课程/作业/课时目录按窄屏重排，进度用原生 progress，操作提供焦点与状态反馈。
- 后端：公共课程排除校本内容，学生接口按真实机构班级授权；课程进度归纳与作业准备逻辑进入教育领域。提交重放保留已有点评，修改提交时检查原时间，关闭作业和非法作品在写入前拒绝。

本组改动文件：

- `web/apps/studio/src/views/LearningView.vue`、`AssignmentsView.vue`、`src/App.vue`、`src/types.ts`
- `web/apps/studio/src/views/education/CourseStudyModal.vue`、`learning.ts`、`education.css`
- `web/apps/studio/tests/pages.test.cjs`、`education-tests.cjs`
- `internal/education/learning.go`、`learning_test.go`、`model.go`
- `internal/app/student_learning.go`、`student_learning_test.go`、`education.go`
- `internal/platform/httpserver/handlers_works.go`、`router.go`
- `api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`、`PROJECT_STRUCTURE.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：`pnpm --filter @starpage/studio test:pages` 累计 98 项、`go test ./...`、`go vet ./...`、`go test -race ./internal/education ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。初次全量测试发现时钟精度使提交时间重复的问题，修复后确定性用例与提交相关测试连续 30 次通过。OpenAPI YAML、917 个引用及本组课程路径参数检查通过；`git diff --check` 通过。

未覆盖：实际浏览器的课时媒体播放、键盘与断网布局验收，真实机构/学生全链路，数据库事务及多进程提交冲突。未启动开发服务、未创建真实课程或提交学生作业，原有运行数据未修改。

## 第十组：积分、会员与购买恢复

- 积分页重排余额卡、账本、套餐、订单、发票、邀请与价格目录；保留微软雅黑等高等宽数字，主要文字 14–16px，辅助文字至少 12px。账户/目录/支付配置/订单等分别加载和失败重试。
- 账本按类型筛选，明确最近 100 条范围与预扣/结算区别；订单提供名称/ID/状态筛选和每页 10 条的本地分页。累计消耗、下次领取时间、会员价格取真实字段，移除无功能的年付优惠按钮。
- 购买改为生成订单、核对实际优惠和金额、显式付款；支付配置必须成功读取并明确启用，配置失败不会回退模拟付款。已有订单可继续付款，关闭弹窗不会丢弃订单。
- 小型购买请求按用户存入 sessionStorage；创建或付款结果不确定时先查询原订单，相同请求重试沿用原标识，不新建同一次购买。二维码轮询串行，单次读取 12 秒超时，连续四次失败或达到观察上限后提供手动恢复，关闭/卸载/页面隐藏取消计时与在途读取；返回可见时继续查询。
- 发票只选择未开票的已支付订单，提交期间锁定字段，失败保留输入；退款和发票的不确定提交均提供显式查询。作废票隐藏下载，文件通过受保护下载流程读取。邀请复制等待浏览器结果，链接指向 Studio 注册页并读取邀请码。
- 后端同步订单请求标识、共用积分包目录、结算前校验和退款账本修复；订单幂等仅为当前单进程与快照保证，未宣称数据库事务已迁移。

本组改动文件：

- `web/apps/studio/src/views/BillingView.vue`、`RegisterView.vue`
- `web/apps/studio/src/views/billing/checkout.ts`、`billing.css`
- `web/apps/studio/src/types.ts`、`tests/pages.test.cjs`、`tests/billing-tests.cjs`
- `internal/billing/checkout.go`、`checkout_test.go`、`model.go`
- `internal/app/billing.go`、`billing_checkout_test.go`、`admin.go`、`wechat_pay.go`（`auth.go` 注释按账户视图真实行为更正）
- `internal/platform/httpserver/handlers_billing.go`、`router.go`
- `api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`、`PROJECT_STRUCTURE.md`、`BACKEND_REFACTOR.md`、本记录

验证通过：`pnpm --filter @starpage/studio test:pages` 累计 86 项、`go test ./...`、`go vet ./...`、`go test -race ./internal/billing ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。OpenAPI YAML 和 901 个内部引用检查通过，`git diff --check` 通过。前端回归执行实际页面 setup 与购买状态代码，网络、计时器和存储为可控替身；不代替浏览器及真实支付验收。

未覆盖：实际路由的浏览器视觉验收、真实微信扫码付款与回调/退款、数据库/多实例并发、订单过期与自动释放优惠名额、会员退款权益回收；公共站会员页的购买流程仍待同步优化。没有发起真实支付，也没有启动开发服务或修改运行数据。

## 第九组：登录、注册与个人中心

- 登录/注册表单统一可读字号、控件高度与窄屏布局，移除正常页面预填的演示凭据、虚构创作数量和固定积分承诺。协议默认不勾选，协议链接指向配置的公共站；密码显示按钮提供可访问名称。
- 手机号、数字验证码和密码长度校验；登录后仅接受安全的站内返回路径。验证码请求与倒计时清理覆盖页面卸载；发送和提交期间禁用重复操作，重置/注册结果未确认时引导先登录核对，不重复提交。
- 个人资料、通知、协议、设备、注销与监护授权独立载入，区分数据未加载与空数据；路由 tab 校验并响应变化。导航、表单、统计、说明与操作字号提升到可阅读尺寸。
- 资料保存提交独立快照，保存响应只回填期间没有再编辑的字段；签到、协议确认、设备操作不会覆盖未保存草稿。保存未确认时保留输入，查询服务器资料并显式选择采用服务器值或保留本地编辑后才恢复提交。
- 通知标记、反馈、注销、监护授权与设备下线增加重复提交防护和分区错误反馈；反馈响应不清空后续输入。注销/监护授权未确认时先查询状态，未获取数据前不展示可提交的空表单。移除无依据的会话地域及处理时限。
- 后端资料更新整体校验，账户读取写锁、密码恢复错误次数与旧会话撤销、损坏密码哈希拒绝同步完成，详见后端重构记录。

本组改动文件：

- `web/apps/studio/src/views/LoginView.vue`、`RegisterView.vue`、`ProfileView.vue`
- `web/apps/studio/src/views/account/auth.css`、`profile.css`
- `web/apps/studio/src/types.ts`、`web/apps/studio/tests/pages.test.cjs`
- `internal/identity/profile.go`、`profile_test.go`、`password.go`、`password_test.go`
- `internal/app/auth.go`、`profile_test.go`
- `api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`、`BACKEND_REFACTOR.md`、本记录

验证：累计 74 项前端回归、`go test ./...`、`go vet ./...`、`go test -race ./internal/identity ./internal/app`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet` 通过。账户测试使用实际 Vue setup、模拟 API 与无界面 renderer，后端测试使用独立内存实例，没有注册真实账号或修改运行数据。

未覆盖：真实浏览器可视布局和焦点流程、真实短信、实际登录会话/注销冷静期的端到端操作、数据库提交故障。积分会员页仍需支付配置、已有订单复用、轮询清理与失败恢复优化；个人中心头像上传、手机号换绑仍沿用当前功能边界。

## 第一组改动与验证

- 工作台：账户卡、六个创作入口、可聚焦的最近作品卡片；排队/运行任务分别查询，作品、任务和已发布作品独立记录失败状态，提供重试。
- 我的作品：24 项分页、筛选摘要、一键清除、网格/列表、持久化显示偏好；旧请求不覆盖新条件，末页数据减少时回退；区分空列表、无匹配和失败，回收站只显示恢复/彻底删除操作；菜单可用键盘打开/Escape 关闭，菜单不再受卡片裁切。
- 开始创作：四步说明、可阅读的主题表单与比例选项、1500 字上限、就地必填提示、失败保留输入，提交中禁用重复操作。
- 导航壳：提高辅助文字可读性，加入跳到正文入口，隐藏的移动导航不参与键盘焦点；删除未实现的快捷键提示。

本组修改文件：

- `web/apps/studio/src/App.vue`
- `web/apps/studio/src/styles/main.css`
- `web/apps/studio/src/views/HomeView.vue`
- `web/apps/studio/src/views/WorksView.vue`
- `web/apps/studio/src/views/BookCreateView.vue`
- `web/apps/studio/package.json`
- `web/apps/studio/tests/pages.test.cjs`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/verification/UI_OPTIMIZATION.md`

验证命令：`pnpm --filter @starpage/studio test:pages`（5 个交互回归通过）、`pnpm typecheck`、`pnpm build:web`、`go test ./...`、`go vet ./...`、`docker compose config --quiet`、`git diff --check`。Go 包当前无测试文件，只证明编译/静态检查通过。交互测试编译真实 Vue SFC，在无界面 renderer 中运行 setup、watch 和生命周期；不证明 CSS 布局或浏览器渲染效果。

未覆盖：真实登录后的桌面/平板/手机排版、菜单与页面焦点的浏览器表现、真实 API 写入、系列/导出/实体书弹窗的业务冒烟。其余页面保留在上方清单继续推进。

## 第二组改动与验证

- 故事页：正文 16px，参数与操作 14px、说明 12px；补充自己写故事入口，保留空白正文编辑区域，导入明确只支持 TXT/Markdown 且不超过 2 MB；读取失败或空文件保留原文。
- 角色页：加大形象预览、角色说明与编辑操作，提供角色风格和参考图字段；角色保存失败保留弹窗，创建后补存失败时重试更新同一个角色。
- 分镜页：镜头卡片分区、叙事阶段选择、上移/下移/移除、空列表手动添加入口，排序保留 ID 并同步序号。
- 向导保存：串行提交独立快照；请求期间的输入继续补存，跳转等待最后一次提交；失败显示持久提示与重试入口，路由离开和关闭浏览器时保护未保存内容。跨窗口乐观锁仍属于 API 后续工作，本轮未改变 BookPatch 契约。
- 生成：故事/分镜/角色统一展示服务端积分预估与覆盖范围；预估失败或不能运行时禁止确认；提交与生成期间锁定编辑，失败保留原有内容；参数变更后的旧预估不覆盖新结果。
- 共享弹窗：对话框初始焦点、Tab/Shift+Tab 循环、Escape 仅关闭最上层、忙碌时禁止关闭、关闭后归还焦点、叠层和页面滚动锁定。
- 路由加载：Studio 所有业务页面按路由动态导入。最终构建的入口脚本为约 145.60 kB（gzip 55.21 kB），编辑器约 58.41 kB（gzip 18.42 kB）按需下载，消除了本轮出现的单块超过 500 kB 提示；这些是构建体积数据，不是网络性能实测。

本组修改文件：

- `web/apps/studio/src/views/BookCreateView.vue`
- `web/apps/studio/src/components/AppModal.vue`
- `web/apps/studio/src/styles/main.css`
- `web/apps/studio/src/router/index.ts`
- `web/apps/studio/package.json`
- `web/apps/studio/tests/pages.test.cjs`
- `web/apps/studio/tests/modal.test.cjs`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/verification/UI_OPTIMIZATION.md`

验证结果：`pnpm --filter @starpage/studio test:pages` 共 13 项通过，覆盖保存中继续输入、退出等待、失败重试、过期预估、生成失败、角色重试去重、导入失败、镜头排序以及弹窗键盘/叠层逻辑；`pnpm typecheck`、`pnpm build:web`、`go test ./...`、`go vet ./...`、`docker compose config --quiet` 通过。最后的弹窗层级与路由拆分变更另通过 Studio 构建（含 typecheck）。`git diff --check` 通过。

未覆盖：真实浏览器对 fieldset 禁用、弹窗焦点、路由切换加载和各断点的呈现；真实生成供应商、服务端写入与积分结算冒烟；重新打开向导时恢复生成任务的完整流程。当前仍没有启动开发服务，全站目标继续保持未完成。

## 第三组：编辑器与文档保存后端

- 编辑器：工具栏、页面缩略图、属性、图层和声音面板统一可读字号；页面/属性面板可收起，平板以侧面板展示；画布适配同时考虑宽高，放大后使用可滚动舞台保留边缘访问。
- 图层：选择、可见性和锁定使用独立键盘按钮，支持命名；锁定对象不能删除、移动或修改几何；复制页遵守页数限制。图片替换保留原对象 ID、位置和尺寸。
- 保存：一个文档只发出一个保存请求，继续输入后补存；保存失败或 409 冲突不会继续发布/导出/生成/离开；版本相同但内容不同的本地草稿仍可恢复。
- 音频与任务：声音目录故障不阻断画布载入；生成、发布、上传期间锁定编辑；旁白完成后刷新服务端文档和 revision。场景/旁白/导出使用服务端积分预估。
- 预览与交付：作品预览复用全屏弹窗与焦点管理，按宽高适应横竖页，贴纸和形状随比例缩放；用页码选择代替大量圆点。导出、版本、素材选择分别显示失败与重试，缺少下载文件不会显示导出成功。
- 后端：文档保存校验和规范化迁入 `internal/editor`，应用服务保留权限及一次性状态提交。详细范围和后续阶段见后端重构文档。

本组修改文件：

- `web/apps/studio/src/views/EditorView.vue`
- `web/apps/studio/src/views/editor/editor.css`
- `web/apps/studio/src/components/AppModal.vue`
- `web/apps/studio/src/styles/main.css`
- `web/apps/studio/tests/pages.test.cjs`
- `internal/editor/save.go`
- `internal/editor/save_test.go`
- `internal/app/editor.go`
- `internal/app/editor_test.go`
- `api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/architecture/BACKEND_REFACTOR.md`
- `docs/verification/UI_OPTIMIZATION.md`

验证：`pnpm --filter @starpage/studio test:pages` 累计 21 项通过，新增编辑器串行保存、失败阻断发布/导出、独立声音目录、宽高缩放、图片替换失败、锁定/弹窗快捷键隔离、本地草稿恢复、旁白版本同步及缺失导出文件；`go test ./...`、`go vet ./...`、`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet` 通过。后续旁白同步与私有样式收尾再通过 Studio 构建及 21 项回归。`git diff --check` 通过。

未覆盖：浏览器可视验收、真实生成/支付/导出文件质量、数据库持久化故障、跨进程并发、预览音频播放的真实浏览器兼容性。没有启动开发服务器，也没有修改现有运行数据。

## 第四组：任务中心与提交结果未确认

- 任务列表改为每页 20 条的服务端筛选分页，可查找较早任务；统计明确当前页范围，增加按任务 ID 直接查询。
- 标题/筛选/状态/操作字号及留白调整，按桌面与窄屏布局；任务 ID、耗时、创建时间、预扣/结算/释放状态可辨认；详细参数默认折叠，优先展示创作输入与结果。
- 轮询按请求结束后重新安排，页面不可见时停止；刷新失败保留旧数据和错误提示，列表/详情请求丢弃过期结果。视频、卡牌跳到各自编辑器，过期附件不再提供可点击下载。
- 重试先读取积分预估并确认，提交期间禁用重复点击；任务取消/重试得到持久化未确认响应后，在主动查询成功前禁用再次提交。账户刷新失败不误报任务操作失败。
- 编辑器与向导停止重放未确认保存；向导查询服务器正文并与保留的本地编辑并列，核对后才能显式重新保存。
- 后端写响应等待持久化，存储异常返回 503/1504；快照与任务入队适配器拆开；任务重试规则归入 AI 领域，并保留原工具与计价参数。

本组改动文件：

- `internal/platform/httpserver/mutation_response.go`
- `internal/platform/httpserver/mutation_response_test.go`
- `internal/platform/httpserver/middleware.go`
- `internal/platform/httpserver/response.go`
- `internal/platform/apperr/error.go`
- `internal/app/service.go`
- `internal/app/persistence.go`
- `internal/app/persistence_test.go`
- `internal/app/external_jobs.go`
- `internal/app/jobs.go`
- `internal/app/admin.go`
- `internal/ai/retry.go`
- `internal/ai/retry_test.go`
- `web/packages/api-client/src/index.ts`
- `web/apps/studio/src/views/JobsView.vue`
- `web/apps/studio/src/views/EditorView.vue`
- `web/apps/studio/src/views/BookCreateView.vue`
- `web/apps/studio/tests/pages.test.cjs`
- `api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/architecture/BACKEND_REFACTOR.md`
- `docs/verification/UI_OPTIMIZATION.md`

本组尚未覆盖实际浏览器布局与操作、真实数据库故障和请求幂等。接口故障测试使用注入持久化回调，快照测试调用真实应用状态编码流程并注入存储故障；这些不等价于数据库事务验收。

验证通过：`pnpm --filter @starpage/studio test:pages` 累计 29 项；`go test ./...`、`go vet ./...`、`go test -race ./internal/app ./internal/ai ./internal/platform/httpserver`；`pnpm typecheck`、`pnpm build:web`、`docker compose config --quiet`。OpenAPI YAML 解析和内部 `$ref` 校验通过，`git diff --check` 无问题。

## 第五组：AI 工具与任务连接恢复

- 工具目录：名称/用途搜索、分类与无结果状态，启用工具过滤，账户适用的目录价格，实际消耗以服务端预估为准；目录和历史请求独立处理失败。移除装饰性虚假生成进度，最近结果可进入准确任务详情。
- 通用工具页：字号和双栏工作区重排、窄屏单栏、独立目录/预估/历史错误提示，参考图必填工具不能缺图提交；抠图/扩图提供默认操作描述。图片可放大，音频和文本结果可复用，视频 URL 存在时使用播放器。
- 生成状态：价格预估失败或不可运行时禁用提交，参数修改立即清除过期价格；生成期间锁定输入并保留上次结果。提交结果未确认时先查历史，进度连接中断时重连同一任务；sessionStorage 只保存按用户和工具区分的任务 ID，刷新可恢复。
- 聊天：中文输入法 Enter 不误提交，示例先填入再发送，回复通过响应式数组更新，新对话保留为明确操作。
- 共享任务监听：首条消息后断线、损坏消息、错误任务 ID 或 12 秒无进度时转为串行轮询；读取失败最多四次退避重试；终态 progress 即可结束，不依赖第二条 done；取消页面观察会中止在途读取、定时器与事件流。
- 后端：`ai.BindToolInput` 统一工具启用与能力边界，预估/提交/重试均接入；扣分前重新检查配置；积分预估读余额涉及到期结算，因此改用写锁。

本组修改文件：

- `web/apps/studio/src/views/ToolsView.vue`
- `web/apps/studio/src/views/ToolView.vue`
- `web/apps/studio/src/views/tools/workspace.css`
- `web/apps/studio/src/lib/jobs.ts`
- `web/apps/studio/package.json`
- `web/apps/studio/tests/jobs.test.cjs`
- `web/apps/studio/tests/pages.test.cjs`
- `internal/ai/tool_input.go`
- `internal/ai/tool_input_test.go`
- `internal/app/job_inputs.go`
- `internal/app/job_inputs_test.go`
- `internal/app/jobs.go`
- `api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/architecture/BACKEND_REFACTOR.md`
- `docs/verification/UI_OPTIMIZATION.md`

未完成/未验证：真实浏览器版式、SSE 网络断连与刷新恢复、供应商生成质量、多轮模型上下文、多图与区域蒙版/涂鸦画布、录音授权与克隆流程。现有语音克隆接口实际进入通用 TTS，页面已明确标为尚未接入并禁止冒用普通合成提交；该能力仍在全站待办内。工具入口和通用表单完成不代表专有工具功能已经完成。

验证通过：`pnpm --filter @starpage/studio test:pages` 累计 41 项（含 6 项独立任务监听测试），`pnpm typecheck`、`pnpm build:web`、`go test ./...`、`go vet ./...`、`go test -race ./internal/ai ./internal/app`、`docker compose config --quiet`。末次图片预览及迟到请求保护调整另通过 Studio 构建和 41 项回归。OpenAPI YAML/引用检查及 `git diff --check` 通过。测试使用模拟网络/时钟与无界面 Vue renderer，不代替真实浏览器验收。

## 第六组：素材、音频与收藏

- 素材库：名称/格式搜索、类型与审核状态筛选、清除条件、图片区分预览与管理操作；数字与辅助文字统一可读字号；上传仅展示当前服务端支持的文件格式。新增图片、音视频预览弹窗，文件加载和下载失败在弹窗内可见。
- 素材与音频共用列表/上传/删除请求状态，拦截重复操作，过期列表不能覆盖新上传；引用冲突保留项目，未确认写入先刷新查询，不自动重复收藏切换。
- 音频库：搜索/状态筛选、MP3/WAV/M4A 和 10 MB 限制、单条播放、筛选及卸载停止播放、播放错误重试；只统计已读取文件的时长并展示分母，不冒充全部总时长。
- 收藏：公开作品与素材分别加载，单个接口失败仍展示另一类；增加卡牌筛选，阅读入口可键盘访问，视频在预览后才加载；取消收藏使用服务端 active 结果，上传时间不再标成收藏时间。
- 下载：统一 API Client `assetBlob`，拒绝非 HTTP(S) 与带账号的地址；外部素材请求不发送令牌/Cookie，API 文件支持一次会话刷新，API 重定向不自动携带凭证跳转。
- 后端：删除检查覆盖历史文档、角色参考图/版本、视频镜头、卡牌主题历史与嵌套任务输入/输出；文件查询参数和片段不改变其引用身份。机构列表同时限制成员机构与资产机构。素材 GET/HEAD 支持 Range，音频拖动可以分段读取。

本组修改文件：

- `web/apps/studio/src/views/AssetsView.vue`
- `web/apps/studio/src/views/AudioView.vue`
- `web/apps/studio/src/views/FavoritesView.vue`
- `web/apps/studio/src/views/media/library.css`
- `web/apps/studio/src/components/AssetPreview.vue`
- `web/apps/studio/src/lib/media-library.ts`
- `web/apps/studio/src/lib/api.ts`
- `web/packages/api-client/src/index.ts`
- `web/apps/studio/package.json`
- `web/apps/studio/tests/pages.test.cjs`
- `web/apps/studio/tests/asset-download.test.cjs`
- `internal/media/references.go`
- `internal/media/references_test.go`
- `internal/app/media.go`
- `internal/app/media_test.go`
- `internal/platform/httpserver/handlers_media.go`
- `internal/platform/httpserver/router.go`
- `internal/platform/httpserver/media_content_test.go`
- `api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/architecture/BACKEND_REFACTOR.md`
- `docs/verification/UI_OPTIMIZATION.md`

未覆盖：真实浏览器排版/播放器兼容性、跨域 CDN 下载、真实对象存储删除失败及数据库回滚；素材读取的公开/私有边界尚沿用原有实现，待下一阶段治理。媒体列表 API 当前仍返回完整数组，超大素材库的服务端分页仍待实现。本组不改数据库结构或运行数据。

验证通过：`pnpm --filter @starpage/studio test:pages` 累计 49 项（含下载凭证隔离、过期会话刷新、非法 URL、上传校验/竞态、音频单条播放、收藏部分失败）；`pnpm typecheck`、`pnpm build:web`、`go test ./...`、`go vet ./...`、`go test -race ./internal/media ./internal/app ./internal/platform/httpserver`、`docker compose config --quiet`。OpenAPI YAML/引用/HEAD 契约及 `git diff --check` 通过。后端测试使用临时文件验证引用冲突不删文件、越权拒绝、未引用文件可删和跨机构隔离；Range/HEAD 使用 HTTP 测试响应验证。

## 第七组：角色库与跨作品复用

- 角色目录/编辑/版本/生成确认/加入作品弹窗统一可读字号与响应式布局，卡片图像可放大；类别、名称/外观搜索和有无形象分别筛选。
- 角色列表、动作目录、版本历史和目标作品分别展示错误；作品仅查询本人星页，支持搜索与分页；表单保存失败保留输入和自定义类别/风格，动作表情明确四项上限。
- 生成先展示服务端价格，断线保留原图并提供任务重连；未确认写操作禁止重复提交，需刷新核对。版本列表展示历史图像，恢复和复制有独立忙碌状态。
- 后端加入作品改用来源明确的复用接口，在同一写锁内幂等；生成成功追加形象历史，复制保留原图，删除检查实际作品引用及运行任务，拒绝不存在或越权的生成目标。

本组文件：`web/apps/studio/src/views/RolesView.vue`、`web/apps/studio/src/views/roles/library.css`、`web/apps/studio/tests/pages.test.cjs`、`web/packages/document-schema/src/index.ts`、`internal/content/model.go`、`internal/content/character.go`、`internal/content/character_test.go`、`internal/app/characters.go`、`internal/app/characters_test.go`、`internal/app/works.go`、`internal/app/jobs.go`、`internal/platform/httpserver/handlers_works.go`、`internal/platform/httpserver/router.go`、`db/migrations/000030_character_library_source.sql`、`api/openapi/openapi.yaml`、`docs/product/FEATURE_CATALOG.md`、`docs/architecture/CODE_MAP.md`、`docs/architecture/PROJECT_STRUCTURE.md`、`docs/architecture/BACKEND_REFACTOR.md`、`docs/verification/UI_OPTIMIZATION.md`。

验证：前端累计 55 项交互回归通过；`pnpm typecheck`、`pnpm build:web`、`go test ./...`、`go vet ./...`、`go test -race ./internal/content ./internal/app`、`docker compose config --quiet` 通过。迁移使用 PostgreSQL 16 临时表验证升级/默认值/来源唯一性/降级后回滚。未覆盖：真实路由视觉验收、角色生图供应商、刷新后的角色生成恢复、业务 schema 升级和关系表仓储；旧版复制出来的角色无法推断来源。全站及后端重构仍在继续。

## 第八组：视频与卡牌工坊

- 视频：创建、故事、镜头、封面字幕、预览步骤重排可读字号与布局，补齐加载/资料/保存错误；字幕字号保留实际设置值。生成前单独确认积分和覆盖范围，提交期间锁定编辑，断线后重连原任务。
- 视频保存：标题与项目串行保存，请求期间新编辑补存，不用旧响应覆盖正文/镜头；切步和退出等待保存，503/1504 后停止重试并提示核对服务器版本。
- 视频播放/导出：暂停释放待完成播放循环；全部镜头有图才允许导出，后端也拒绝静默略过空镜头。录制器启动失败/错误/取消/卸载释放媒体轨道，图像读取增加超时。页面明确当前下载只有画面和字幕，不包含旁白/BGM。
- 卡牌：主题、套组、卡牌/卡背/属性表单提高字号，卡牌按钮支持键盘；生成前预估积分，发布前确认，满 24 张不能再添加，最后一张不能删除。
- 卡牌保存：套组和各卡牌分别记录已提交快照，保存所有有改动的卡牌并串行补存；不使用套组旧响应覆盖卡面。失败保留编辑，不继续切换、生成或导出。
- 后端：视频和卡牌 patch 提交前做整次校验，视频在独立副本上规范化后提交；无效协议/步骤/名称/重复镜头/非有限时长不会造成部分修改。镜头清空同步作品数量归零。

本组修改文件：

- `web/apps/studio/src/views/VideoCreateView.vue`
- `web/apps/studio/src/views/video/workspace.css`
- `web/apps/studio/src/views/CardWorkshopView.vue`
- `web/apps/studio/src/views/cards/workshop.css`
- `web/apps/studio/tests/pages.test.cjs`
- `internal/video/validation.go`
- `internal/video/validation_test.go`
- `internal/cards/validation.go`
- `internal/cards/validation_test.go`
- `internal/app/video.go`
- `internal/app/cards.go`
- `internal/app/creative_patch_test.go`
- `api/openapi/openapi.yaml`
- `docs/product/FEATURE_CATALOG.md`
- `docs/architecture/CODE_MAP.md`
- `docs/architecture/BACKEND_REFACTOR.md`
- `docs/verification/UI_OPTIMIZATION.md`

未覆盖：浏览器实际版式、字幕与卡面溢出、MediaRecorder 成品播放质量、真实供应商、跨窗口版本冲突、正式音轨合成、失败/取消后的免费导出额度返还。视频标题/项目仍是两个请求，卡组多个卡牌也仍是多个请求，串行补存不是跨请求事务。录制仅支持本地浏览器，服务端正式视频渲染仍待完成。

验证通过：`pnpm --filter @starpage/studio test:pages` 累计 63 项，新增套组/卡面保存隔离、全部修改补存、保存失败阻断后续操作、视频新输入保留、播放暂停释放、缺镜头禁导出、录制失败资源清理及切换项目失败隔离；`pnpm typecheck`、`pnpm build:web`、`go test ./...`、`go vet ./...`、`go test -race ./internal/video ./internal/cards ./internal/app`、`docker compose config --quiet`。最后的项目切换保护另通过 Studio 构建和 63 项回归；OpenAPI YAML/内部引用和 `git diff --check` 通过。未启动开发服务器，尚无本组真实浏览器视觉验收证据。
