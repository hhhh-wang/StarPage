# 星页代码地图

> 版本：v1.0  
> 目标：把功能 ID 映射到前端入口、API、Go 包、数据库、异步任务和后台页面。  
> 原则：单仓库、前后端同仓、按运行时分层，不建立顶层 `frontend/`、`backend/` 目录。

> 第五十组将 Go、Web 与渲染器的测试文件移至仓库外。此前各组列出的测试路径、命令与结果是当时的验收记录。当前复核入口见[开发文档](../README.md)。

## 身份与第六阶段仓储补充

订单读取由 `billing.CommerceRepository → database/commerce.go` 提供，`billing_projection.go` 同事务同步订单、发票、订阅、价格、优惠、渠道和支付回执，迁移为 `000047`。CMS 读取由 `cms.Repository → database/cms.go` 提供，投影为 `cms_projection.go`、迁移 `000048`；教育读取由 `education.Repository → database/education.go` 提供，投影为 `education_projection.go`、迁移 `000049`。应用入口分别位于 `app/commerce_repository.go`、`cms_repository.go`、`education_repository.go`，HTTP 使用请求上下文和现有权限边界。

运营由 `admin/operations_repository.go`、`cms/notification_repository.go`、`orgadmin/operation_repository.go` 定义读取端口，`database/operations.go` 校验当前平台/机构身份，`operations_projection.go` 与快照事务同步配置、审计、活动事件、通知、模板、导出列表和机构请求，迁移 `000050`。通知投递意图也在该事务写入 `outbox_events`；`database/outbox.go` 负责租约、重试与终态回执，`app/external_notifications.go` 在提交后调用 `cms/delivery.go` 的 HTTP/SMTP 适配器。后台 `SystemView.vue` 独立展示等待、已交付、失败和跳过。

`000051_source_timestamps.sql` 保存版本化原时间；`database/source_timestamps.go` 校验一次性回填和恢复行内精度，身份 JSON 与通用领域读取共用。`platform/timestamp` 保持原版本精确比较，并让新更新时间按 PostgreSQL 微秒精度单调推进。相关真实回归为 `database/operations_test.go`、`source_timestamps_test.go`、`app/notification_outbox_test.go`、`timestamp_postgres_test.go`、`commerce_postgres_test.go`、`cms_postgres_test.go`，适配器回归为 `cms/delivery_test.go`。当前写命令仍通过兼容快照事务协调；剩余仓储与副作用边界见 `BACKEND_REFACTOR.md` 第六阶段。

正式文档导出由 `editor/render.go` 定义结构化输入和页面布局，`app/document_export.go` 冻结原文档、准备素材并在状态入口之外等待；`platform/renderer/{document,handler,validation}.go` 和 `renderer/src/render-document.mjs` 使用 Chromium 渲染、核对所选字体、图片、页数、顺序及尺寸，替代已移除的原 HTML 接口和简化 PDF 降级。`database/export_projection.go`、`artifacts.go` 与 `media/artifact_repository.go` 保存不可变导出源及已提交产物，并区分用户和平台下载；迁移 `000052`。

`media/generated_files.go` 定义文件登记、受保护写入和清理端口，`database/generated_files.go` 通过文件行锁及清理租约协调，迁移 `000053`。上传、缩略图、旁白及导出文件共用 `app/generated_file_cleanup.go` 和 `media/local_files.go`，本地读写删除由 `os.Root` 限定目录；业务提交后确认归属，未提交文件和过期下载在核对正文/SQL 历史后清理。对应真实回归为 `app/generated_file_cleanup_test.go`、`document_export_postgres_test.go`、`database/generated_files_test.go`、`media/local_files_test.go` 和 renderer 回归；Studio 导出仅保存账号/作品隔离的原请求标识供刷新查询，不保存原文或自动重发。

发布/社区读取由 `community.Repository → database/community.go` 提供，`app/community_repository.go` 将公共、用户和平台 HTTP 入口接入带当前身份的重复读事务；`app/cms_repository.go` 的首页同时读取已提交的公共目录统计。迁移 `000054` 与 `community_projection.go` 保存原发布快照、页面、互动、举报、审核和阅读位置，原内容及字体由哈希和触发器保护；审批/撤回等用例自行标记待提交。`community/search.go` 共用于内存与 SQL 索引，中文按相邻字匹配标题片段，中英数字分段；`community/catalog.go` 负责公开系列裁剪及推荐计算。回归为 `community/catalog_test.go`、`database/community_test.go`、`app/community_postgres_test.go`、`httpserver/community_postgres_test.go`，包括旧实例、失败回滚、非超级用户 RLS、未知原时间、删除顺序及迁移往返。

视频和卡牌的读取端口分别为 `video.Repository` / `cards.Repository`，`database/creative.go` 在作者或当前平台权限的重复读事务读取完整项目、镜头、套组、卡面、主题及不可变历史。`content.WorkState` 同时返回视频/卡牌结构，`app/works.go` 的 `GetWorkContext` 不再拼接 SQL 与旧缓存；各专用 HTTP 入口调用 `app/creative_repository.go`。`000055` 与 `creative_projection.go` 保留原时长、镜头位置、原时间、主题版本/启停、历史与作者 RLS；镜头/卡面重排延迟检查唯一约束。素材引用与生成文件清理额外核对 SQL 主题历史，`000054` 的文件进程只读权限也覆盖未公开发布历史。

媒体读取由 `media.AccessRepository → database/media_access.go` 提供，`media/access.go` 只从实际媒体字段构造公开、作者、平台和机构引用，`media_access_projection.go` 在兼容事务同步资源和引用并补 SQL 历史。迁移 `000056` 的权限函数同时用于查询和 RLS；平台权限、登记会话、机构成员和教师班级在读取事务核对。`app/media_access.go` 在受保护目录读取正文/缩略图/图片、核对哈希并再次确认权限；`handlers_media.go` 按 `/api/v1/media`、`/api/admin/v1/media`、`/api/org/v1/media` 分区，旧 `/api/public/v1/assets` 和 `/artworks` 仅接受实际公开引用。

四端媒体通过共享 API Client 的 `mediaSource` 和 `ui/media.ts` 的 Vue 指令加载；原数据继续保存规范 URL，认证仅在对应 API 来源的 Header 中传递，外部来源不带凭据。图片、画布背景、音轨、视频、只读 HTML/srcdoc 和媒体链接共用可取消加载与临时地址释放；三类会话独立清理缓存。阅读器及视频录制的手动加载也使用统一客户端。CMS 富文本编辑区显示临时媒体，序列化前恢复原 URL，保持选区和保存正文的契约。

存证和实体书读取端口为 `notary.Repository` / `print.Repository`，`database/delivery.go` 使用当前作者或平台权限的事务读取原证书、印刷规格、地址、报价和订单；`app/delivery_repository.go` 接入请求上下文。迁移 `000057` 与 `delivery_projection.go` 随兼容事务保存原签名快照、纳秒时间、冻结订单和原请求键，证书和订单历史不能改写或删除。旧地址簿已丢失时只保留订单现有收货快照，不补造原手机号；新订单必须检查真实地址归属，后续地址删除保留历史。平台读取额外重新核对登记会话，作者读取排除已注销主体。

`notary/snapshot.go` 保留旧签名的 JSON 字段顺序及原发布时间；验真核对冻结源和当前不可变正文，撤回或改草稿不改变历史证书。`print/{order,address,lifecycle}.go` 承接整数报价、地址校验、原请求和生产/物流/取消规则。证书下载产物通过新 POST 创建或复用；旧 GET 在独立状态入口确认提交后返回。Studio `works/print-order.ts` 保留账号/作品隔离的请求键和订单 ID，未知结果只查询；`WorksView.vue` 核对原订单再通过付款链接进入 `BillingView.vue`，使用当前支付配置和服务器状态。存证显示实际验真结果，下载通过受保护产物入口。相关回归为 `database/delivery_test.go`、`app/delivery_postgres_test.go`、`httpserver/delivery_postgres_test.go`、Studio `delivery-tests.cjs` 及构建浏览器验收。

平台概览、转化留存、成本和平台/机构学情由 `admin.StatisticsRepository` / `orgadmin.StatisticsRepository → database/statistics.go` 提供；`admin/{statistics,learning}.go` 与 `orgadmin/overview.go` 共用可追溯的领域口径，`billing/ledger_totals.go` 按追加顺序计算已结算消耗。`app/{statistics,admin_learning,org_overview}.go` 的请求入口核对当前 SQL 身份及登记会话，CSV 审计提交后才返回。概览最近任务和审计使用明确的摘要模型，不再直接序列化完整任务/载荷。

迁移 `000058` 与 `database/statistics_timestamps.go` 在兼容事务保留任务、账本、订单、活动事件、审计及课时完成的 Schema 1 原时间，已追加历史不可改写。统计 RLS 区分平台、运行指标和当前机构主体；教师主体由实际成员及负责班级解析。运行指标由 `admin/runtime_metrics.go`、`database/runtime_metrics.go` 和 `app/runtime_metrics.go` 提供，旧 `app/metrics.go` 已移除，HTTP `/metrics` 在只读事务读取持久队列和聚合关系记录。

Admin `DashboardView.vue` 按 `d1Ready` / `d7Ready` 和 `durationSamples` 展示待观察、无样本或实际值；账号及财务权限变化清理旧统计。相关回归为 `admin/statistics_test.go`、`runtime_metrics_test.go`、`billing/ledger_totals_test.go`、`database/statistics_test.go`、`app/statistics_postgres_test.go` 和 `httpserver/statistics_postgres_test.go`，页面及构建浏览器回归在 Admin 测试目录。后续仍需剩余平台/机构查询和直接领域写命令，不将关系读取完成等同于聚合协调全部迁出。

平台身份目录由 `admin.DirectoryRepository → database/directory.go` 读取用户/账户/订阅、用户有效会话、管理员账号和机构；`content.AdministrationRepository → database/content_directory.go` 读取作品、回收站、系列和当前权限内的原稿。迁移 `000059_platform_directory.sql` 为身份/内容目录提供只读 RLS，草稿表额外要求预览上下文；现有字段和原时间由已接入的领域读取器复用，目录查询不创建积分账户。`billing/account_view.go` 在副本计算到期摘要，避免原批次数组和指针被查询修改。

`app/directory_repository.go` 与 HTTP 管理入口通过当前角色/登记会话的重复读事务返回数据，不混用旧用户名称和新作品。作品的 `works.read` 与 `works.preview` 在仓储中分开，没预览权限只返回元信息和兼容发布摘要；视频/卡牌回收站原稿继续保留精确顺序、时长和字体。用户和系列公开计数依据实际可读快照，失败返回既有 503/code 1507，敏感目录禁止缓存。相关回归为 `billing/account_view_test.go`、`database/directory_test.go`、`app/directory_repository_test.go`、`directory_postgres_test.go` 和 `httpserver/directory_postgres_test.go`。

机构作品/精选/原稿与配额由 `orgadmin.LibraryRepository → database/school_library.go` 提供，平台任务数组/分页/详情由 `ai.AdministrationRepository → database/admin_jobs.go` 提供；应用入口是 `app/org_library_repository.go` / `admin_generation_repository.go`。`database/school_scope.go` 统一有效成员和教师任课班级，教学、成员、学情与媒体读取共用成员班级和 `classes.teacher_id` 关系，教师只看本人及负责班级学生，排除其他教师和已注销成员。

`000060_school_library_jobs.sql` 为机构原稿/账户及平台任务增加只读策略；编辑器归属通过作品关联核对，不猜测不存在的文档作者列。原重试键索引改为 `(retry_admin_id, retry_request_key)`，当前操作者恢复只查询本人，降级遇到跨操作者同键拒绝。任务分页在当前 SQL 微秒相符时用原纳秒排序，保留完整 total 和旧数组200条上限。相关回归为 `database/{school_library_test,school_jobs_rls_test,admin_jobs_test}.go`、`app/admin_generation_repository_test.go` 和 `httpserver/school_jobs_postgres_test.go`；机构配额与预览、平台任务使用当前身份和登记会话，读取失败沿用1507且禁止缓存。

## 配置、账本、邀请与审核目录仓储

`ai.ConfigurationRepository → database/ai_configuration.go` 读取当前供应商/模型、音色/音乐/画风及官方/个人预设；业务类型和顺序规则在 `ai/catalog.go`。`database/ai_configuration_projection.go` 与兼容事务同步创作目录和预设，`000061` / `000064` 提供强制 RLS、回填标记及原时间。`app/ai_configuration_repository.go` 和 AI/创作目录 HTTP 入口使用当前身份与登记会话，用户仅读取启用目录及本人/官方预设，平台官方列表不包含个人提示词；供应商私有配置只在内部表保留。

`billing.CommerceRepository → database/account_activity.go` 读取本人最近100条账本、平台50条账本分页、邀请摘要/审核目录和原价格历史。`billing/account_activity.go` 定义分页与邀请视图及奖励汇总；`database/account_activity_projection.go` 在兼容事务保留邀请/价格原精度，`000062` 分离平台只读与写策略，价格历史只允许原内容不变的首次时间补齐。`app/commerce_repository.go` 和账务 HTTP 入口不创建缺失账户、不修改余额，不用旧快照补齐读取失败。`app/auth.go` 为注册用户分配独立邀请码并记录实际邀请人，来源码与本人码分开；既有账号不重写。

`admin.OperationsRepository → database/catalog_moderation.go` 读取素材审核、标签目录/引用计数和实际可读作品建议；`database/catalog_moderation_projection.go` 与 `000063` 同步审核/标签的原字段、时间和归属，审核与 CMS 目录分别设置只读范围。推荐使用实际可读发布快照与当前互动计数，撤回/删除即时排除；删除素材退出待审队列，已确认历史保留。应用入口在 `app/operations_repository.go`，HTTP 位于 `handlers_admin.go`。

相关真实回归：`database/{ai_catalog_test,ai_configuration_test,account_activity_test,catalog_moderation_test}.go` 与 `httpserver/{ai_configuration,account_activity,catalog_moderation}_postgres_test.go`。配置/预设、账本分页、奖励、价格历史、标签推荐、素材归属、注销/退出、RLS 和失败回滚分开验证；完整检查与浏览器证据见 `UI_OPTIMIZATION.md` 第三十八组。积分对账、免费配额、剩余账号/活动查询及全部直接领域写命令继续迁移，不将这些关系读取等同于聚合 `Service` 已退出。

## 账户状态、对账与活动参与读取

`billing.CommerceRepository → database/account_reads.go` 提供当前每日免费配额和积分对账，规则移入 `billing/free_quota.go` / `reconciliation.go`；对账按原追加顺序处理负金额与 held-only 结算，账户差异和汇总溢出有领域回归。`identity.Repository` 增加本人当前注销请求及有效监护授权读取，`database/account_read_projection.go` 将原请求/授权/每日领取与兼容事务同步；迁移 `000065` 提供当前标记、原时间和只读 RLS，不在 GET 时创建账户或发积分。

`cms.Repository → database/activity_participation.go` 读取本人报名及公开赛事/本人投稿，视图类型为 `cms/competition.go`；公开榜单只读仍可公开的同作者发布快照与未删除作品，零分保留，私有说明及逐评委点评只返回本人。当前会话与数据在同一事务核对，读取失败延续1507。应用入口在 `commerce_repository.go`、`identity_repository.go`、`cms_repository.go`，HTTP入口为配额、账号隐私、监护及公开活动处理器；关联验证为 `billing/reconciliation_test.go`、`database/account_reads_test.go` 和 `httpserver/account_reads_postgres_test.go`。

## 管理员动态验证与身份直接命令

`identity.AdminAuthenticationCommands` 定义登录、刷新、退出、本人资料、验证状态及绑定/确认/关闭端口。`identity/admin_auth_policy.go` 规范化原请求并校验当前账号、原绑定和设备验证；`totp.go` 实现6位SHA1 TOTP、30秒步长及相邻±1窗口，已消费时间窗口不得再次使用；`mfa_cipher.go` 以账号ID绑定AES-GCM认证加密，并为原输入回执派生独立HMAC密钥。`app/admin_authentication.go` 将应用入口接入领域端口，受限登录的自定义JSON严格只输出 `{mfaSetup}`，普通会话保留原结构。

`database/admin_auth_{commands,receipts,sessions,write}.go` 与 `admin_mfa_{access,commands,reads,receipts,state}.go` 在当前SQL身份事务中维护因子、消费记录、绑定失败次数、原输入回执、会话撤销和审计，并以精确字段补丁维护兼容快照。刷新/退出成对撤销同一登记会话；绑定成功递增会话版本并撤销全部旧登录，原绑定凭据只允许核对本次状态，不能进入后台或刷新。`000070_admin_mfa_commands.sql` 新增强制RLS的因子、绑定和两类不可变回执；初次回填核对已有SQL证据，有损降级拒绝。既有legacy配置码仅使原账号进入受限迁移，新账号不继承该码或他人因子。

生产配置由 `platform/config/config.go` 校验独立的 `ADMIN_MFA_ENCRYPTION_KEY`（至少32字节、不同于三端签名密钥），启动通过 `RequireAdminMFA` 保存强制要求；未绑定账号不能沿用旧后台会话。`ADMIN_2FA_CODE` 只用于显式legacy迁移，生产没有默认码。`httpserver/handlers_admin_mfa.go`、认证处理器及 `router.go` 暴露独立路径，认证响应在鉴权、限流和事务错误之前设置private/no-store；绑定token仅用于下表中的原绑定读取和确认。

初始超级管理员密码由服务端显式`ADMIN_BOOTSTRAP_PASSWORD`配置（`Config.BootstrapAdminPassword`），仅首次seed创建账号时使用，不修改已有数据库账号或改变MFA门禁。新seed明确写入`enrollment`模式及`required=true`、`legacy=false`因子，首次登录直接进入本人动态绑定，不要求已弃用共享码；真正旧快照的空模式回填才按legacy迁移处理。这是服务初始化配置，不属于普通用户流程。

| API | 凭据与用途 | 返回数据 |
|---|---|---|
| `/api/admin/v1/auth/login` | 密码与适用验证码，原请求按账号隔离 | 普通会话或严格仅有`mfaSetup` |
| `/api/admin/v1/auth/refresh`、`/api/admin/v1/auth/logout`、`/api/admin/v1/auth/me` | 普通登记管理员刷新/访问凭据 | 会话、退出结果或当前本人资料 |
| `/api/admin/v1/auth/mfa/status`、`/api/admin/v1/auth/mfa/begin`、`/api/admin/v1/auth/mfa/disable` | 当前本人访问凭据；写操作重新验证密码及适用动态码 | 状态或受限`mfaSetup` |
| `/api/admin/v1/auth/mfa/enrollments/{enrollmentID}`、`/api/admin/v1/auth/mfa/enrollments/{enrollmentID}/confirm` | 独立原绑定凭据，仅限该ID | 无密钥的原绑定状态 |

Admin的 `views/LoginView.vue`、`views/SecurityView.vue` 与 `components/AdminMfaEnrollment.vue` 提供受限首次绑定、本人设备轮换及可选关闭；独立应用路由 `/security` 对所有已登录管理员开放，不借用`admins.write`。`lib/admin-mfa.ts` 使用共享API Client的短期内存实例，密钥/token/密码/验证码不进入持久存储或日志。Confirm的401/429及未知提交先GET原绑定核对，pending后才允许显式输入下一码和新请求标识；canceled结束，GET401才清理失效凭据，刷新不自动确认。状态和当前构建浏览器回归在 `tests/mfa-console{,.browser}.test.cjs`，截图先清空密码/码并遮盖密钥。隔离数据库、HTTP、迁移/RLS及当前构建浏览器已通过，本轮证据见 `UI_OPTIMIZATION.md` 第四十四组；其他领域直接命令仍在迁移，不据此宣布全后端重构或生产升级完成。

新seed显式初始密码、无legacy迁移码首次绑定及初次回填补充专项已通过，证据见`UI_OPTIMIZATION.md`第四十四组；旧内存pending绑定的授权纪元与SQL不匹配时拒绝继续原确认，须重新开始绑定。主加密密钥版本轮换和账号恢复尚未完成，全后端目标继续进行。

共享 `web/packages/api-client/src/index.ts` 仅对精确的管理员MFA begin/disable POST将401视为本人重新验证失败，不自动刷新、重放或退出合法会话；Security清空本次凭据后要求显式只读核对。GET验证状态和普通业务401保留原会话刷新策略，端点/方法范围及无自动写入的回归位于 `api-client/tests/request-trace.test.cjs` 和Admin专项测试。

## 机构成员、教学与内容直接命令

`identity.OrgMemberCommands` / `OrgMemberCommandResults` 定义成员创建、逐行导入、状态、监护资料和原结果读取。`identity/org_member_commands.go` 保留原用户/成员字段、初始密码更改要求、原状态和监护三字段条件；`database/org_member_commands{,_state}.go` 同事务写用户、密码哈希、全局用户/教师机构登录别名、零账户、`org_members`、`org_member_classes`与`class_members`、有效人数、会话撤销、审计及原回执。创建原请求读取当前SQL原资源且不重置密码；状态/监护请求冻结原`MemberProfile`，后续修改不会使旧请求再次执行。批量业务4xx以保存点保留行号，SQL失败整体回滚。HTTP和无上下文兼容入口均优先当前领域命令，不能只在页面路径接入。

`education.InstitutionCommands` 位于 `education/institution_commands.go`，由 `database/org_class_commands.go`、`org_education_commands.go`、`org_learning_commands.go` 和 `org_featured_commands.go` 实现班级创建、作业创建、课时完成/取消、学生提交、教师点评、机构精选和设置。班级保留原`createdAt`与课程顺序，不新增班级PATCH/修改版本。作业省略期限仅首次按当前时间加7天，原请求保留原期限；点评保留零分、提交/点评条件时间和冻结原结果。学生进度/提交使用用户会话、真实学生班级以及同目标状态/同内容和原版本幂等，机构凭据不会扩展到用户学习接口。精选/设置只改目标字段，不改作者草稿或公开审核。

共享 `database/org_command_scope.go` 在调用方事务重验机构、当前操作员或教师、登记会话和授权版本；教师任课同时遵守成员班级及`classes.teacher_id`关系。各命令仍按业务边界重验当前授权，积分成功回执的历史目标关系变化不阻断冻结回执恢复。`org_command_receipts.go` 维护主体隔离原输入摘要、冻结结果与机构审计；`org_command_projection.go` 保护一次性源时间和原回执回填，普通兼容保存不能丢弃或改写结果。迁移 `000071_institution_commands.sql` 复用已有`org_operation_requests`并新增可选结果/原时间、班级课程顺序和初始化标记；旧迁移缺列通过能力检测保持兼容，初次差异/额外SQL证据及有损降级拒绝。应用入口在 `app/institution_commands{,_memory}.go`，HTTP为机构处理器及`handlers_content_commands.go`的原成员结果读取。

`content.CommandRepository` 在 `content/commands.go` 定义准备、直接执行和原结果读取；第四十五组接入创建/修改/删除/恢复/彻底删除/复制作品、创建/修改/重排系列、保存创作设定、新增/删除/复用角色13种，当前引擎已扩展至29种，扩展范围见下表。`content/{work_commands,character_commands}.go`及原书本规则负责规范化，`database/content_commands*.go`、`book_commands.go`读取锁定当前SQL作品、文档、角色、系列和权益，写目标结构、原作者字体、不可变历史、引用、审计及回执；不接收缓存整站候选。新封面通过受保护生成文件登记准备，提交后才能关联；失败文件按既有清理意图处理。合法彻底删除检查任务/实体订单/存证/作业/投稿/展映引用，并清理目标及相关原回执，不删除无关业务。

`000072_content_commands.sql` 保存按主体/原请求唯一的`content_command_receipts`、输入摘要、资源清理索引和冻结结构结果，强制RLS及不可变保护；`contentCommands`兼容字段须完整保存，初次额外证据/差异或有损降级拒绝，合法作品/主体清理才删除相关结果。`app/content_commands{,_memory}.go` 接入当前请求事务；`handlers_works.go`复用原typed路由并接受可选requestKey/原版本，无body删除入口兼容。`GET /api/v1/content-commands/{requestKey}`只返回当前用户原结果或null，不返回内部主体/摘要；平台对应`GET /api/admin/v1/content-commands/{requestKey}`重新核对当前管理员、MFA和逐操作权限。`GET /api/org/v1/member-commands/{requestKey}`在当前members.write下返回创建资源或冻结成员结果，`GET /operations`继续只返元信息。原结果读取成功响应private/no-store，缺失不证明原写入没执行，失败不返回部分结果或回退旧缓存。

Studio `lib/content-operations.ts` 与 `components/ContentRecovery.vue` 供作品页和 `BookCreateView.vue` 查询原请求；sessionStorage仅保存用户隔离的键、操作、路径、目标、条件版本和字段名，不存正文。GET成功返回null后才开放同键/原版本显式重试，刷新用普通表单重填，重试409/429保留标识，放弃仅清除本地恢复。向导创建/角色未知时阻断新写入，保存保留串行flight和后续输入；原回执先核对，再读当前版本，显式保存新稿。账号和会话世代变化清空旧输入、列表与封面资料并隔离迟到回复。机构成员页面逐原键查询结果，保留原目标/条件，不自动重放导入或状态。专项证据入口为 `database/org_*commands*_test.go`、`org_command_backfill_test.go`、`content_commands_test.go`、应用/HTTP本组测试、Studio内容/向导/重试测试及机构成员当前构建测试；第四十五组整仓Go、386项页面回归和96项实际浏览器已通过。第四十六组当前结果见下文，其他领域继续迁移，不以历史阶段结果代表当前全部检查。

### 内容命令扩展与第四十六组已验收范围

当前`content/command_actor.go`及共享引擎包含29种操作：创作者可用25种，平台专用整理和主题维护4种。管理员可共用的旧操作限`patch_work`、`restore_work`、`purge_work`，其余遵守下面的领域权限；客户端提供的角色不参与授权。

| 范围 | 操作 | 规则与仓储入口 |
|---|---|---|
| 原作品、系列、创作设定与书内角色 | 原13种 | `content/{work_commands,character_commands}.go`、`database/content_commands*.go`、`book_commands.go` |
| 角色库 | 创建、修改、删除、恢复历史、复制5种 | `content/library_commands.go`、`database/content_library_commands.go`、`content_library_projection.go`、`app/library_commands.go` |
| 视频 | 创建、修改2种 | `video/commands.go`、`content/creative_commands.go`、`database/creative_commands.go`、`app/creative_commands{,_memory}.go` |
| 卡牌 | 创建/修改套组、修改/新增/删除卡牌5种 | `cards/commands.go`、`database/creative_commands_cards.go`，套组、卡牌、作品和当前来源一起核对 |
| 平台内容整理 | 作品分类、系列整理2种 | `content/curation_commands.go`、`database/content_curation_commands.go`，要求当前`works.write`，不改写创作正文或画布 |
| 平台卡牌主题 | 新建/修改、删除2种 | `database/creative_commands_themes.go`、`creative_commands_media.go`，要求当前`ai.write`，全局资源不伪造用户归属 |

共享准备与执行重验当前SQL用户/管理员、登记会话、组织成员与角色及目标版本。平台整理先用既有只读目录RLS查询实际作者，再派生该作者和机构写上下文，以`id + owner_id`重新查询并锁定目标；只读目录范围不会变成任意业务写权限。视频/卡牌准备捕获作品和项目、套组、卡牌或主题的精确条件，执行再次核对；原回执优先返回冻结结果，跨输入/操作复用冲突。新封面分为受保护文件准备和SQL登记关联，失败不把未提交产物装入业务记录。

`000073_library_character_commands.sql` 为库角色与历史补充原时间及初始化标记，旧迁移缺列由能力检测兼容。只对与原SQL时间相符的历史恢复纳秒，未在兼容20条中的更早SQL历史保留已有微秒，不能猜造其外层精度；历史快照继续保持不可变。库删除检查真实书内来源/同ID引用和queued/running角色任务，清理精确目标的旧冻结库结果并保留删除请求；独立副本回执及仍使用的媒体继续保留。完整用户注销仅在SQL已记录该用户删除且处于兼容投影事务时允许继续清理。库JSON读取统一UTC，旧公元1年零时间不会经历史时区秒级偏移产生非法时间；正常更新时间按已知原精度读取。

`000074_creative_commands.sql` 增加创作命令标记、视频/镜头/套组/卡牌/主题身份不可变保护及主题历史保护，套组来源主题和模式不能借PATCH替换。全局主题回执允许无用户owner，并由精确操作/资源条件约束；有套组使用的主题不能删除，历史和受保护引用不能任意改写。旧主题历史`{}`到已知时间元数据的真实PG回填专项已通过，快照和SQL时间保持原样，普通UPDATE/DELETE明确因不可变约束拒绝。

`000075_creative_generation_source.sql` 保存视频/卡牌新任务的`creative_source_stamp`，来源在创建时从当前创作资料捕获，独立于客户端参数和原请求摘要。开始执行及运行期间分别核对来源，内容变更后不应用过期结果；重试通过新创建流程重新捕获。既有空stamp任务保留原开始时捕获和运行CAS兼容行为，不以当前内容推导旧排队历史；非空证据不得改写或降为空，也不能有损降级。

原13种内容公开方法与新增库/创作方法均进入Context命令入口；无持久仓储时仅内部`*Memory`方法复用原实现，避免在命令分派器重新调用公开包装器或重入事务门。成功命令可以读取SQL已提交的兼容快照刷新本地缓存，不能把返回对象或旧缓存当作候选回写；HTTP直接命令不另存整站状态，混合旧写仍须自行标记dirty，失败响应只保存已发生的必要失败状态。

Studio恢复扩展到`RolesView.vue`、`VideoCreateView.vue`、`CardWorkshopView.vue`。角色库查询原键，视频按作品/项目版本串行保存且保留在途后的文案与镜头；核对原结果后读取当前版本并暂停自动写，下一步手动保存。已有同scope保存flight可等待，失败/未知仍阻止离开。刷新通过普通表单/镜头/卡面重填，原键和条件版本不变；账号、会话世代及路由变化隔离迟到读取、上传、任务和导出回复。Admin使用独立`lib/content-operations.ts`与`components/ContentRecovery.vue`恢复作品/系列整理及主题命令，沿平台凭据与当前权限核对，不共享Studio存储。`router.go`的`adminResponseNoStore`在鉴权前为全部`/api/admin/v1/*`响应设置private/no-store和no-cache，成功、拒绝和未知结果均不会缓存。

旧调用夹具同样使用真实请求上下文：`school_jobs_postgres_test.go`在`BeginStateMutationContext`返回的上下文内调用`CreateWorkContext`，不在外层兼容事务持锁时重入公开无上下文包装器。角色库与视频最新构建的3项实际浏览器专项已通过，覆盖断网后原键/版本/正文重试、双击单flight、后续稿保留及390宽度字体数字验收；这项专项结果不代表整仓终态。

证据入口包括`database/content_library*_test.go`、`creative_commands*_test.go`、`content_curation_commands_test.go`、应用/HTTP专项，Studio`library-content-operations`、`video-content-operations`、`card-content-operations`状态/浏览器测试及Admin内容命令专项。第四十六组领域、真实PG/RLS、事务及当前构建专项通过，最新整仓Go测试通过（623.930秒），四端typecheck/build、408项页面回归、107项实际浏览器、2089项OpenAPI契约检查及Compose检查均通过；具体命令和截图由`UI_OPTIMIZATION.md`统一登记。

生成租约替换诊断窗现为10秒，最近完整app观测约5.606秒完成，仍保留租约、输出和单次结算断言。完整本地Worker重启恢复测试使用20秒宽裕诊断窗，实际约5.66秒完成，并保留单次尝试、原 request ID、积分释放和单次结算断言。未取得此前超时的具体故障阶段；已确认旧图片Body在dirty持久化时仍逐文件核对并经过两个文件事务，但没有证据将超时归因为该开销或本组生产实现，也不据此声称修复生产租约故障。

第四十六组结束时，兼容快照桥、部分直接写命令、视频成片与发票和归档外部提交仍在计划中。后两项的实现和限制详见第四十八组。

## 机构课程、模板、展映与积分直接命令（第四十七组已验收）

`education.InstitutionCurriculumCommands`、`InstitutionExhibitionCommands` 与 `billing.OrgQuotaCommandRepository` 分别实现于 `database/org_curriculum_commands*.go`、`org_exhibition_commands*.go` 和 `org_quota_commands.go`。课程完整课时、模板内容与使用次数、展映编排、机构配额或教师 FIFO 转分都由目标关系行直接提交；当前机构、登记会话、角色/班级范围、作品成员关系、原版本和原请求摘要在同一事务核对，不接收整站候选快照。回执优先返回原请求冻结结果，查询仍核对当前主体授权；目标成员及教师班级关系只约束首次积分分配，后续停用、删除或调班不阻断原回执。管理员原积分回执在后续教师转分后仍保持原余额事实，当前配额视图单独返回。

`000076_org_curriculum_commands.sql` 为课程、课时和模板增加命令环境、身份不可变及初始化/兼容投影保护，并扩展模板使用次数精度；`000077_org_exhibition_commands.sql` 保护展映原身份、原时间、当前租户作品成员和命令边界；`000078_org_quota_commands.sql` 建立账本顺序状态、追加/回填守卫、RLS 和与兼容账本逐项一致性约束，拒绝跳号、截断和普通更新/删除；`000079_org_course_teacher_media.sql` 让课程媒体 RLS 与课程投影共同承认`classes.teacher_id`任课教师，并幂等回填当前 active 师生的课程`user`引用。`billing.ValidateOrgQuotaCommandReceipt` 统一内存与数据库回执形状：legacy 不含余额，机构管理员回执只含成员、剩余和池已用额度，教师回执只含成员、剩余和教师余额。

HTTP 写入口要求有效`requestKey`，课程/模板、展映、积分恢复分别使用`GET /api/org/v1/curriculum-commands/{requestKey}`、`GET /api/org/v1/exhibition-commands/{requestKey}`、`GET /api/org/v1/quota/commands/{requestKey}`；全部`/api/org/v1/*`响应在路由最外层设置`private, no-store`和`no-cache`，包括健康检查、登录、刷新及鉴权/业务失败。Org Admin 课程、作品/展映、配额页面只持久化机构与操作者隔离的请求元数据，刷新不保存正文、封面或作品 ID；明确 409 直接读取最新列表或保留编辑，未知结果只查询原回执，普通表单或当前实例内存支持用户显式恢复。

## 第四十八组业务写入、投递与合成

| 功能 | 调用链与数据 | 失败和重试 |
|---|---|---|
| ADMIN-019 发票通知 | `internal/billing/invoice_delivery.go` 校验交付登记，`internal/app/invoice_delivery.go` 执行渠道通知。迁移 `000080` 维护 `invoices.delivery_notice` 和 `invoice.delivery` 事件 | 事务提交后发送，重复登记复用结果。渠道未配置时显示跳过，通知待处理期间禁止作废 |
| ADMIN-039 平台导出 | `internal/app/admin_export_jobs.go` 复核 `data.export` 并保存原 CSV，`export_archive.go` 可选归档。与发票共用 `app/dispatch.go` 和 `database/business_dispatch.go` | `admin.export` 按任务 ID 去重。保存渠道回执后中断可恢复业务确认，外部接收至本地记录之间依赖渠道去重 |
| VIDEO-009/012/013 与 EXPORT-007 | Studio `views/video/exports.ts` 调用 `GET /api/v1/works/{workID}/video/export-options` 和 `POST /api/v1/exports`。`internal/app/video_export.go`、`internal/video/render.go` 和 `internal/platform/renderer/video.go` 处理冻结项目、字幕、Chromium 画面和 FFmpeg 合成。迁移 `000082` 保存 `video_exports.project_snapshot` | `GET /api/v1/jobs` 按 `requestKey` 核对，失败或取消释放免费占位，成功后经 `/api/v1/artifacts/{artifactID}/download` 下载。浏览器 `recording.ts` 使用 `video/export-ticket` 和 `video/export-ticket/{ticketID}/complete`。首个编码结果为空时可复用原票据更换编码，文件生成后确认一次 |
| ORG-005/006 机构课程 | `web/apps/org-admin/src/views/CoursesView.vue` 通过 `GET /api/org/v1/operations/{requestKey}` 核对创建班级、发布作业和点评，点评使用 `assignment.review` | 仅原回执明确缺失时允许二次确认解除本地锁定，后续列表加载失败仍保留恢复信息 |
| COMM-008/009/020 互动 | `internal/community/interaction.go` 规范输入，`internal/app/community_interactions.go` 调用 `internal/platform/database/community_interactions.go`。关系、计数、活动、回执及兼容补丁同事务提交 | 广场、阅读页和 Studio 收藏携带 `Idempotency-Key`。点赞、收藏分别记录重试标识，切换账号清空待确认状态。同用户同键保留 7 天，改参数返回 409，已下架作品拒绝重放 |
| SYS-021 与 ADMIN-027 | `internal/ai/cost.go`、`internal/app/generation_plan.go` 和 `internal/platform/database/generation_attempts.go`。迁移 `000081` 保存尝试、上游用量及费用来源，Admin `/jobs` 获取详情 | 每次重试独立入账。租约接管结束上次执行，过期结果拒绝结算。自动发布审核另走原审核流程 |

任务进度保存按文件 ID、归属、URL 和摘要核对已有画稿与产物，事务确认后才记为已登记。旧画稿通过 `database/generated_files.go` 和 `media_access_resources` 补录缺失归属。横屏、竖屏、方形尺寸和字幕回退由 `video.Project` 统一处理。配置及渠道协议见[外部集成](EXTERNAL_INTEGRATIONS.md)，实际验收见[逐页验收记录](../verification/UI_OPTIMIZATION.md)。

## 第四十九组　全站界面、作品画布与示例插画

| 范围 | 实现入口 | 约束与核验 |
|---|---|---|
| 共享品牌 | `web/packages/ui/src/tokens.css`、`typography.css`、`app-head.ts`、`starpage.png`、`art/` | 三个 SPA 在 `main.ts` 注册路由标题，公共站由 Nuxt 的 `app.vue` 和 `error.vue` 设置页签。插图按页面导入，常用小图提供窄屏版本 |
| 媒体读取 | `web/packages/ui/src/media.ts` 调用 `web/packages/api-client/src/index.ts` 的 `mediaSource` | 授权的延迟图片和按需播放器接近视口后读取。背景、图片和视频封面需解码，封面与片源分开标记。释放失败的对象地址，切换会话重新解析。富文本正文逐张补齐授权资源 |
| 作品呈现 | `web/packages/ui/src/canvas.ts`、`document-fonts.ts`、`web/packages/document-schema`、`internal/editor/render.go` | 公共阅读 `BookCanvas.vue`、创作 `EditorView.vue`、平台 `ContentPreview.vue`、机构 `works/BookPreview.vue` 共用图层坐标、文字、图片适配、形状与贴纸样式。`observeCanvasWidth` 跟踪画布内容宽度。机构校验及预览共用 `RATIO_SIZES`。编辑器以容器实际宽高适配画布，横屏时将工具移到侧栏 |
| Studio | `src/App.vue` 为全屏编辑器独立挂载主区域。`src/styles/views.css` 提供共用布局，`views/home/dashboard.css`、`works/library.css`、`book/wizard.css`、`jobs/history.css` 及各页面私有样式随路由加载 | `views/tools/ToolArtwork.vue` 映射工具与插图。示例填入创作参数，生成和计费由原业务流程确认。`views/editor/editor.css` 在横屏低窗口下将页列改为纵向。`EditorView.vue` 处理方向键及页首页尾切换。卡牌空图、损坏重读和重新生成分开处理 |
| 两套后台 | 平台 `admin/src/views/dashboard/overview.css`、`lib/selection-table.ts` 和机构 `org-admin/src/layouts/OrgLayout.vue`、`views/works/WorkPreview.vue` | 平台作品与审核列表按批量操作栏高度定位，窄屏保留字段名、勾选与翻页。机构预览沿用当前租户的媒体权限，登录、恢复、会话与退出独立处理 |
| 示例原画 | `internal/app/seed_artwork.go` 嵌入 `seedart/*.webp`，`seed.go`、`catalog.go` 调用 `seedIllustration` | 解析 WebP 原始尺寸后嵌入 SVG 画稿，`artwork.go` 分配独立媒体记录。公开快照、草稿和课程复用现有媒体引用及鉴权，四个范围共用 `artworks/{filename}` 契约，文件名为画稿 ID 加 `.svg` |
| 旧存档兼容 | `internal/app/persistence.go`、`media.go`、`media_access.go`、`creative_commands_memory.go` | 启动时先恢复历史画稿，再初始化缺失的创作目录。历史作品与发布快照继续按原媒体 ID 读取。覆盖初始化、重启、归属、导出及失败路径的入口见 `seed_artwork_test.go` 和[第四十九组验收记录](../verification/UI_OPTIMIZATION.md) |
| 多页导出 | `internal/editor/render.go`、`renderer/src/render-document.mjs` 和 `internal/platform/renderer/document_test.go` | 每页截图完成后隐藏已完成页，让下一页直接排到视口顶部，减少长文档滚动时的未绘制白带。普通 PDF 导出前恢复各页，骑马钉按印刷页序拼接已生成的 PNG |

### 第五十组　创作工具、任务与发布

| 功能 | 主要入口 | 业务边界 |
|---|---|---|
| 图像编辑 | Studio `views/tools/ImageWorkbench.vue`、`useDrawing.ts`、`image-canvas.ts`、`ImageComparison.vue` → `ToolView.vue` → `internal/app/image_edit.go`、`internal/ai/image_edit*.go` | 涂鸦、消除、重绘、扩图共用任务与素材接口。提交时查所属作者，执行时取图、校验区域并适配上游。未配置网关的非生产环境提供免费预览 |
| 本人录音与音色 | `VoiceRecorder.vue`、`useVoiceRecording.ts`、`PersonalVoices.vue` → `handlers_voice.go` → `app/voice_clone.go`、`voice_execution.go` → `ai/voice_clone.go`、`speech.go` | `POST /api/v1/tools/voice-clone/runs` 专用录音，`GET /api/v1/voice-clones` 查询本人授权及目录，`DELETE /api/v1/voice-clones/{voiceID}` 撤销。检查协议、监护和通道，任务终态清理临时录音，撤销异步重试 |
| 编辑器与批量生成 | `EditorView.vue`、`views/editor/usePageBatch.ts` → `handlers_works.go` → `app/batch_pages.go`、`generation_plan.go` | 作品下 `pages/generation-estimate`、`generate-all` 与 `generation-cancel`。校验价格与文档版号，以原请求标识和页码逐页追踪与取消。`database/generation_creative_source.go` 持久化书页、旁白和独立画布的生成来源 |
| 任务调度 | `app/jobs.go`、`worker_route.go`、`worker_capacity.go`、`ai_gateway.go`，`platform/database/tasks.go`、`worker_capacity.go`，`platform/worker/worker.go` | 按模型能力和供应商配置选择通道，租约核对并发，`database/generation_attempts.go` 按执行尝试记录渠道用量，成本和任务积分分别核对 |
| 验证码短信 | `handlers_auth.go`、`handlers_guardian.go` → `app/auth.go`、`guardian.go` → `identity/sms*.go` 与 `platform/database/sms.go` | 迁移 000084。按用途预留短期窗口，锁外发送，确认后单次消费。通道约定见[外部集成说明](EXTERNAL_INTEGRATIONS.md) |
| 文章与排期 | Admin `views/CmsView.vue`、`cms/schema.ts` → `app/cms_article.go`、`scheduler.go`、`cms/article.go`、`platform/database/cms*.go` | 迁移 000083。编辑和审核读取稿件，公开列表、详情和素材使用独立的 `article_publications`。按版号处理审核与到期发布 |
| 作品发布与素材 | `media/access.go`、`snapshot_references.go`、`platform/database/editor_document_media.go`、`publication_media.go`、`publication_moderation*.go` | 迁移 000085、000087。复用素材时核对公开来源，发布时维护实际引用，审核时核对来源摘要与认领尝试。`publication_status_commands.go` 与 `content_commands_series.go` 处理重新上架和系列封面引用 |
| 编辑器导出与任务恢复 | Studio `views/editor/useDocumentExport.ts`、`views/JobsView.vue`、`lib/api.ts` → `handlers_jobs.go` → `app/jobs.go`、`document_export.go`、`ai/request.go` | 通过 `/api/v1/jobs/estimate` 预估。文档导出按原请求键查询，任务重试按本次请求标识和 `retryOf` 查询。确认后核对价格、文档版号和任务来源，下载核对字节数与类型 |

### 第五十一组　账号与权限

| 功能 | 主要入口 | 业务边界 |
|---|---|---|
| 管理员账号 | Admin `views/AdminsView.vue`、`views/admins/commands.ts` → `handlers_admin_accounts.go` → `app/admin_accounts.go`、`identity/admin_account*.go`、`platform/database/admin_account*.go` | 迁移 000086。创建、编辑、变更角色、重置密码及冻结在身份事务内校验。通过 `GET /api/admin/v1/admins/commands/{requestKey}` 核对本人原操作 |
| 登录与找回 | Site `pages/login.vue`、Studio `views/LoginView.vue`、`views/account/useSmsCode.ts`、`stores/session.ts` → `web/packages/api-client/src/identity.ts` | 校验会话完整性，恢复发码倒计时与找回流程。仅暂存短期进度与请求标识 |
| 机构回执 | `platform/database/org_command_projection.go`、`operations_projection.go` | 按学校设置租户上下文，复核回执数量、归属和单条内容。跨机构重建后教师可继续登录 |

### 第五十二组　作品批量管理

| 功能 | 主要入口 | 业务边界 |
|---|---|---|
| 选择、移动和回收 | Studio `views/WorksView.vue`、`views/works/WorkBatchPanel.vue`、`useWorkBatch.ts`、`batch-commands.ts` | 当前页按作品 ID 选择，冻结原版本和逐项请求键。调用已有作品修改、软删除和命令回执接口，恢复记录按作者隔离 |
| 批量导出 | Studio `views/works/useBatchExport.ts`、`batch-commands.ts` | 每次最多 10 份文档，逐项预估、确认和提交 `POST /api/v1/exports`。以请求键核对任务，失败与未提交条目可分别处理 |

## 1. 顶层结构

```text
starpage/
├─ cmd/
│  ├─ api/                       Go API 进程入口
│  ├─ worker/                    Go 持久任务 Worker 进程入口
│  ├─ renderer/                  独立 Chromium 页面与 PDF 渲染进程入口
│  ├─ backup/                    数据库/上传目录备份恢复 CLI
│  └─ migrate/                   PostgreSQL 迁移执行器
├─ internal/
│  ├─ identity/                  账号、认证、角色、租户成员
│  ├─ app/                       应用用例、跨域协调和兼容状态
│  ├─ content/                   书本、作品、系列、页面元数据
│  ├─ editor/                    编辑器文档、保存、版本、发布快照
│  ├─ video/                     视频创作流程与镜头、合成时间轴与字幕
│  ├─ cards/                     卡牌主题、套组、卡牌
│  ├─ ai/                        模型能力、供应商、任务、提示词
│  ├─ media/                     本地文件、对象存储代理、图像处理、素材
│  ├─ community/                 广场、点赞、收藏、举报
│  ├─ billing/                   积分、会员、订单、支付、发票
│  ├─ notary/                    作品数字存证
│  ├─ print/                     实体书、地址、生产和物流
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
│  │  └─ org-admin/              学校/机构后台
│  └─ packages/
│     ├─ ui/                     共享设计令牌和组件
│     ├─ api-client/             统一请求、认证、错误与请求标识
│     └─ document-schema/        书本和画布的版本化 TypeScript 类型
├─ renderer/                     Node.js 与 Playwright 页面渲染脚本
├─ api/openapi/                  OpenAPI 契约
├─ db/migrations/                PostgreSQL 迁移
├─ docs/
│  ├─ README.md                  开发文档入口
│  ├─ product/                   产品功能清单
│  ├─ architecture/              代码地图、结构、实现状态与集成说明
│  └─ verification/              页面验收与字体规范
├─ deploy/                       部署说明
├─ Dockerfile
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
| `web/apps/org-admin` | 学校/机构管理员、教师 | 机构配置、班级、课程、配额、学情 | 独立 Vite SPA、机构认证和租户上下文 |

`web/apps/admin` 与 `web/apps/studio` 必须独立打包。它们可以共享 `web/packages/ui` 和 `web/packages/api-client`，但不能共享登录态存储策略或权限路由表。

四个应用的全局样式统一引入 `web/packages/ui/src/typography.css`，页面和组件通过 `--font-ui` 使用微软雅黑优先的字体栈及等高、等宽数字。作品画布在挂载后调用 `web/packages/ui/src/document-fonts.ts`，远程自选字体失败或超时不会阻断路由，保留作者字体设置及系统回退。页面名称使用“星页”，保留 `book` 类型、路由和文档契约以兼容已存作品。

共享 `api-client.createRequestKey` 在普通 HTTP 环境用 `crypto.getRandomValues` 生成标准 UUID，安全上下文优先原生 `randomUUID`；公开教育咨询、会员购买及 Studio 下单/新增分镜共用。请求标识初始化失败由页面显示错误，不让提交无反馈。`studio/tests/request-key.test.cjs` 覆盖随机源回退、唯一性与不可用路径，`document-fonts.test.cjs` 覆盖 SSR、字体失败和超时。

机构入口为 `org-admin/src/layouts/OrgLayout.vue`、`views/LoginView.vue`、`SessionView.vue`、`AccessView.vue` 和 `lib/navigation.ts`；`stores/session.ts` 合并并发资料请求并隔离登录、资料更新与退出的迟到响应。`OrgModal.vue` 使用原生对话框维护焦点循环、关闭恢复与滚动锁。`views/DashboardView.vue` 及私有 `views/dashboard/overview.css` 显示当前统计范围、筛选分页、零额度和独立导出错误。

`internal/orgadmin/overview.go` 的 `BuildOverview` 统一计算机构概览与学情 CSV；`app/org_overview.go` 校验当前机构操作者和 `dashboard.read` / `learning.export` 后调用，`org_access.go` 负责当前身份与退出撤销。统计排除重复/停用/跨租户成员、过期课时和未来活动时间，教师仅看负责班级；内部成员统计不进入概览 JSON。回归为 `orgadmin/overview_test.go`、`app/org_overview_test.go`、HTTP `org_entry_test.go` 及机构 `tests/entry.test.cjs`、`entry.browser.cjs`。浏览器通过 `tests/browser-helper.cjs` 加载真实构建和隔离 API，不监听开发端口；真实机构业务及领域数据库事务仍待验收。

机构成员页 `views/MembersView.vue`、私有 `views/members/model.ts` / `members.css` 和 `tests/members.*.cjs` 管理搜索分页、CSV 引号/逐行失败、监护资料与启停确认。`identity/org_member.go` 规范完整成员与监护输入；`app/education.go` 在密码哈希前后复核当前机构身份，并校验本机构班级及原状态/监护字段，`org_class_members.go` 按有效学生去重计算人数。教师职务复用已有 `org_members.title`，`000038_org_member_title.sql` 只增加新写入的长度约束，运行快照同步保存。

课程与班级页 `views/CoursesView.vue` / `views/courses/` 保留班级、课程、模板、作业及点评。`education/institution.go`、`template.go`、`exhibition.go` 提供完整输入/独立副本与时间规则；`app/org_curriculum.go` 复用 `PrepareCourse` 并检查原版本、跨课程课时 ID 和学习引用；`org_templates.go` 校验当前角色、模板内容版本和使用请求。`education.go` 校验作业班级及已分配课程，HTTP 必填评分区分缺失/null 和合法零分，点评原提交/原点评时间冲突返回 409。

`orgadmin/operation.go` 与 `app/org_operations.go` 定义当前机构及操作者隔离的成功请求记录。机构管理端写请求必须携带有效`requestKey`；`GET /api/org/v1/operations/{requestKey}`只返回当前权限下的成功请求元信息，404不代表原操作未执行。`000039_org_operation_requests.sql`的唯一约束和强制RLS已由`000071`扩展为直接机构命令回执。成员、班级、课程/课时、模板、作业、展映和配额分配均已直接提交SQL；课程/模板、展映、积分另提供各自强类型恢复入口，其他旧客户端仍可按既有权限读取通用元信息。快照另存API隐藏的账号改密要求、失败计数、锁定及注销时间，避免重启丢失安全状态。

校内作品 `GET /api/org/v1/works/{workID}/preview` 由 `app/org_work_preview.go` 返回真实结构化草稿及视频/卡牌项目；有效成员和教师班级范围与作品/素材列表共用。机构设置由 `identity/org_settings.go` 准备完整独立副本并推进既有更新时间。审计模型补齐既有数据库 `organization_id`，新记录按机构隔离，旧记录仅按可追溯主体归属回退。新增领域/应用回归为 `identity/org_member_test.go`、`org_settings_test.go`、`education/institution_test.go`、`app/org_console_test.go`，真实路由为 HTTP `org_console_test.go`；OpenAPI 引用及机构请求/版本校验通过 `api/openapi/verify_contracts.py` 执行。

平台后台导航与登录、概览、用户管理的布局位于 `admin/src/layouts/AdminLayout.vue`、`views/LoginView.vue`、`DashboardView.vue`、`UsersView.vue` 及 `styles/console.css`。`lib/navigation.ts` 共用权限菜单和安全返回路径，无页面权限时进入 `/access`；`stores/session.ts` 合并并发恢复请求并隔离退出后的迟到响应。`components/AdminModal.vue` 使用原生对话框和 Tab 循环，维护嵌套滚动锁与焦点恢复。用户变更遇到 1504/网络错误时查询核对，不自动重复积分写入。

后台概览 HTTP 通过 `internal/admin/dashboard.go` 的 `DashboardView` 按财务/任务/审计权限省略字段。用户处置的原因及注销账号状态校验位于 `internal/identity/administration.go`；应用服务仍在 `internal/app/admin.go`、`billing.go` 中实施角色检查、会话撤销、账本及审计。`internal/platform/httpserver/admin_console_test.go` 使用真实路由、隔离内存服务及临时目录验证权限和处置。`admin/tests/console.test.cjs` 覆盖 Vue 状态回归，`tests/browser.test.cjs` 通过 `playwright-core` 驱动本地 Chrome/Edge 加载构建文件和模拟 API，不启动服务器。执行 `pnpm --filter @starpage/admin test:browser` 会先构建；可用 `STARPAGE_BROWSER_EXECUTABLE` 指定浏览器、`STARPAGE_BROWSER_OUTPUT` 保存测试截图。当前数据库持久化方式未改变。

管理员账号页 `admin/src/views/AdminsView.vue` + `views/admins/accounts.css` 提供搜索/角色/状态筛选、分页、权限详情、创建、资料编辑和独立密码重置；未知结果或版本冲突后只查询核对，提交与未保存内容阻止意外离开。资料输入模型和完整校验位于 `internal/identity/admin_account.go`；`app/admin_accounts.go` 在当前操作者权限、超管保留及版本检查后提交独立副本，审计只记录资料前后值及密码是否重置。已要求或已绑定的动态验证不能通过资料`twoFactor=false`关闭，需本人重新验证；资料写命令仍经兼容事务协调，当前身份及因子读取以关系仓储为准，因子变更使用上述直接命令。`identity/token.go` 为管理员签发包含会话版本的访问/刷新令牌，`000033`及`000070`分别维护原会话版本和动态验证模式。相关测试为 `identity/admin_account_test.go`、`app/admin_accounts_test.go`、HTTP后台及MFA专项测试。

作品与审核入口为 `admin/src/views/WorksView.vue`、`ReviewsView.vue`，共享私有样式 `views/content/operations.css` 与 `components/ContentPreview.vue` 的结构化页面预览。后台新增 `/api/admin/v1/publications/{publicationID}`，按 `works.preview` 读取准确快照；作品详情在 `works.read` 下返回资料，额外内容按预览权限裁剪。举报读写分别使用 `reports.read` / `reports.write`，不再借用发布审核写权限。

`internal/content/curation.go` 准备独立分类副本并验证标签/风格/适龄；`app.AdminPatchWork` 检查同作者系列和可选版本后提交，分类仍经兼容事务协调。`app/admin_publications.go` 保留内存快照选择和相邻发布辅助；数据库发布/审核及后台公开状态处置使用下述直接社区命令。批准只操作当前有效pending快照，恢复只选曾公开且撤回的原快照；举报下架停止公开和待审版本及原机器任务。

AI 配置 `admin/src/views/AiView.vue` 按供应商/模型、创作目录、模板和主题独立加载，页面私有样式在 `views/ai/operations.css`，所有写入都有显式确认、错误恢复和只读限制。`ai/configuration.go` 提供完整模型 patch 校验；`app.UpdateModel` 在提交前检查原能力覆盖并刷新供应商模型列表。供应商配置只在 `resetCircuit=true` 时清除熔断，人工修改不更新运行观测时间。音乐读取字段 `copyrightStatus` 与写入字段 `copyright` 在页面正确映射。

任务页 `admin/src/views/JobsView.vue` 调用 `/api/admin/v1/jobs?page=…` 获取服务端分页，`app/admin_jobs.go` 提供准确总数、查询和按 ID 详情；无 page 仍兼容旧的 200 条数组响应。新增 `jobs.write` 限定运营/超级管理员执行取消或重试，读权限不再隐含写权限。重试先访问 `/{jobID}/retry-estimate`，POST 携带 `requestKey`、`expectedCost`、`reason`；`CreateJob` 核对当前管理员、请求去重及价格，预扣账本关联新任务 ID，任务保留原任务/请求/管理员。`000034` 的重试字段现随 `000045` 生成仓储投影写入关系表，与兼容快照/预扣/队列同事务提交；完整平台读取仓储继续迁移。页面串行刷新、隐藏暂停，未知结果只在 sessionStorage 保存管理员隔离的任务标识并查询恢复。

计费入口 `admin/src/views/BillingView.vue` 保留订单、实体书、发票、套餐、价格、优惠券、渠道、积分对账和邀请九个分区，页面私有 `views/billing/schema.ts` 定义字段与列表，`values.ts` 处理金额精度、日期本地化与价格维度，`console.css` 管理响应式。分区独立加载，变更确认后提交；未知结果只保留管理员隔离的记录标识并查询，历史价格恢复包含全部维度及条件版本。

`internal/billing/administration.go` 提供套餐完整校验及两种账本结算格式计算；`app/admin_billing.go` 的 `AdminLedger` 通过 `/api/admin/v1/points/users/{userID}/ledger` 返回账户和每页 50 条账本，要求 `billing.read`。财务写入验证当前有效管理员的 `billing.write`，邀请处置使用 `users.write`；退款阶段可校验 `expectedStatus`、价格可校验 `expectedVersion`，不新增持久字段。发票目前仅保存开具/交付/作废登记，真实税务文件未对接，不能返回不存在的下载地址。交付执行的瞬时互斥状态保存在 Service 内存中，不写入数据库。业务仍由聚合快照持久化，完整财务事务与渠道联调继续待办。

平台课程入口 `admin/src/views/CoursesView.vue` 与私有 `views/courses/catalog.css` 提供公共/机构来源筛选、课时排序、视频地址、正文预览、编辑确认及冲突核对；课程、机构、学情分别加载。`lib/download.ts` 通过统一 API Client 下载学情 CSV，不在页面手工处理令牌。独立 `courses.export` 仅授予运营与超级管理员，读取权限不自动授权导出。

`internal/education/course.go` 的 `PrepareCourse` 在独立副本上校验整门课程和课时，不丢弃空标题或截断内容；`app/admin_courses.go` 检查当前操作者、机构、课时 ID、引用及可选 `expectedUpdatedAt` 后提交。新增 `PATCH /api/admin/v1/courses/{courseID}/status` 只修改状态和更新时间，上架前验证课时有效，避免旧列表提交整份内容覆盖新编辑。课程的 `UpdatedAt` 和关系表已有字段继续复用，无新迁移。

学情 `app/admin_learning.go` 按有效机构与有效成员去重，学生的实际分配课程按 ID 去重，只计算可学习课程的当前课时进度，排除教师、跨机构课程、草稿课程和过期课时进度；平台完成率按有课程学生加权。作业统计校验成员与班级归属，导出重算相同口径并审计，CSV 中可触发公式的机构文本作为字面值输出。测试位于 `education/course_test.go`、`app/admin_courses_test.go`、后台 HTTP 测试及前端课程回归。

CMS 入口 `admin/src/views/CmsView.vue` 使用私有 `views/cms/schema.ts`、`console.css` 和 `rich-text.ts`，九分区分别读取及按权限呈现。`components/CmsRichEditor.vue` 提供可视化编辑、原始源码输入、媒体插入、选区恢复和沙箱预览；提交阶段冻结表单，文章保存调用 `cms.ArticleInput` 的条件版本接口。文章正文与标签不再复用作品的八标签截断规则；系列八标签上限及长说明在前后端明确报错。

系统入口 `admin/src/views/SystemView.vue` + 私有 `views/system/schema.ts`、`csv.ts`、`console.css` 提供审计、灰度、站点配置、通知、机构、咨询和数据导出。分区分别读取，弹窗固定操作快照，sessionStorage 仅保存管理员隔离的操作标识；未知结果先查询核对，账号切换清理旧状态。`lib/download.ts` 共用 Blob 保存，业务下载经 API Client；异步导出列表可见时串行刷新。Vue 回归位于 `tests/system-console.test.cjs`，构建路由及四档宽度浏览器回归为 `system-console.browser.test.cjs`，纳入后台脚本。

`internal/admin/settings.go` 定义配置输入与完整验证，`app/settings.go` 核对当前 `system.write` 和可选更新时间后提交；`admin.go`、`feature_flags.go` 维护零灰度及有效租户/环境策略。`identity/organization.go` 规范机构与账号输入，`app/admin_organizations.go` 在独立副本检查额度、状态、套餐及原版本，同套餐不续期，空套餐解绑；`Organization.UpdatedAt` 对应已有关系表字段。

`cms/notifications.go` 规范发送对象、路径、长度与时间；`app/notifications_admin.go` 校验当前 `cms.write`，按当前管理员和请求标识去重通知与模板，取消/模板编辑可携带原更新时间，调度重新核对有效目标。`app/admin_export_jobs.go` 与 `admin.go` 校验 `data.export`，维护导出请求去重、错误、过期及文件完整性。通知和导出在 `operations_projection.go` 同步关系记录，`outbox.go` 处理运营通知，`business_dispatch.go` 处理发票与后台导出。验证入口包括 `system_console_test.go` 与 `dispatch_postgres_test.go`，外部通道的实际接收和去重另行验收。

`views/cms/ActivityRoster.vue` 负责活动报名与赛事名单、准确发布快照、审核、本人评分及 CSV。组件向父页发送 busy，写入和未知结果核对期间禁止更换活动或离开。sessionStorage 的 CMS/名单恢复记录只包含管理员隔离的分区、活动、记录及操作标识，不包含正文、说明或个人资料；刷新只恢复查询。浏览器回归为 `tests/cms-console.browser.test.cjs`、`cms-rich.browser.test.cjs`、`cms-roster.browser.test.cjs`，Vue 状态回归为 `cms-console.test.cjs`、`cms-roster.test.cjs`，统一纳入后台测试脚本。

`internal/cms/editorial.go` 定义文章输入、URL/字段验证及文章标签规范化；`app/cms.go` 在当前管理员权限、短链接唯一性和 `expectedUpdatedAt` 校验后保存独立副本，维护服务端发布时间与审核排期。`app/activities.go` 报名审核使用独立 `reviewNote`，由 `000035_signup_review_note.sql` 预留关系表字段；投稿审核/评分位于 `activity_competition.go`，校验投稿精确快照和原更新时间，合法零分与缺失评分在 HTTP 解码处区分。`admin.go` 负责系列副本提交与反馈历史/CSV，`feedback_archive.go` 校验当前导出权限、提交人附件归属及读取完整性。相关验证为 `cms/editorial_test.go`、`app/editorial_test.go`、`httpserver/cms_console_test.go`。业务仍由 `application_state` 持久化，跨进程版本与领域仓储继续待办。

Studio 首批页面优化集中在 `src/App.vue`、`src/views/HomeView.vue`、`WorksView.vue` 与 `BookCreateView.vue`。页面私有视觉规则与 Vue 页面放在一起，共享字号/控件尺寸位于 `src/styles/main.css`。作品分页复用 `/api/v1/works` 的 `page/pageSize`，任务摘要分别读取 `running/queued`；`tests/pages.test.cjs` 使用真实 Vue setup 与生命周期、替换 API 验证请求竞态、分页回退、错误恢复和创建校验，通过 `pnpm --filter @starpage/studio test:pages` 执行。完整逐页进度见 `docs/verification/UI_OPTIMIZATION.md`。

创作向导的故事/角色/分镜步骤继续位于 `BookCreateView.vue`：串行保存快照并等待补存后跳转，生成确认复用 `/api/v1/jobs/estimate`，分镜排序保留原 ID。`components/AppModal.vue` 管理弹窗焦点循环、叠层顺序、滚动锁定和忙碌时禁止关闭，`tests/modal.test.cjs` 覆盖其键盘与叠层状态。Studio `router/index.ts` 对各页面使用动态导入，画布字体及页面私有样式随路由加载；不改鉴权守卫和路由契约。

编辑器优化由 `views/EditorView.vue` 与页面私有 `views/editor/editor.css` 承担：页面/属性面板开关、按视口宽高适配、键盘图层操作、串行保存、保存失败阻断副作用、预览、发布和导出状态。`AppModal.vue` 的全屏模式用于作品预览。相应交互回归继续位于 `tests/pages.test.cjs`。

历史恢复由 `EditorView.vue` 保存当前编辑后带 `expectedRevision` 和原 `requestKey` 调用；结果未确认时保留画布并锁定新恢复、保存及路由离开。恢复记录仅将作者/作品隔离的原请求、历史ID和原版本放入sessionStorage，刷新不自动写入；查询原结果或同请求显式重试后读取实际当前文档。恢复成功后的读取故障仍保留原请求，版本冲突可刷新已保存草稿后重新操作，账号/作品变化隔离迟到响应。浏览器本地增删页及撤销继续通过文档保存提交。证据在 `studio/tests/editor-restore-tests.cjs` 和 `studio.browser.cjs` 的历史恢复场景。

后端保存路径为 `httpserver.saveDocument → app.Service.SaveDocumentContext → editor.DocumentCommandRepository → database/editor_document_command.go → editor.PrepareSave`。`internal/editor/save.go` 负责 Schema/结构/ID/几何与版本校验、默认值和独立文档快照；直接命令锁定当前用户/登记会话、作品与文档，查询当前有效会员页数，`editor_document_media.go` 核对实际媒体权限并维护当前/历史引用。`database/domain_command.go` 同事务提交目标文档、作品元信息、不可变历史和原输入回执，通过 JSONB 补丁更新兼容状态并登记内部提交证据，不接收整站候选快照。确认前不推进自动保存缓存，确认后刷新；原输入重放不产生新提交。旧 `editor.Repository.SaveEditorState` 保留给自定义适配器及过渡路径。专用证据在 `database/editor_document_command_test.go`、`app/editor_command_test.go`、`httpserver/editor_command_postgres_test.go` 及相邻 PostgreSQL 回归；其他领域快照仍保留，后续仓储见 `docs/architecture/BACKEND_REFACTOR.md`。

`app/state_mutation.go` 协调请求、后台步骤和刷新，`BeginStateMutation` / `RefreshCommittedState` 等待可取消；`BeginStateMutationContext` 将当前请求持有的入口传给直接命令，已释放的上下文不能再次借用。`PersistStateMutation` 跳过没有额外待提交内容的直接命令，成功、失败或未知结果均不回退重放整站快照。普通 HTTP 写入仍在成功响应前提交，内部生成 Worker 按步骤自行提交。`000040` 及 `StateStore` 的条件版本拒绝过渡快照跨实例覆盖；`000041` 定义作者 RLS、同文档版本的多份历史与回填标记；`000042` 的 `application_state_commits` 保存提交 ID/版本/摘要，等待原事务结束后可核对未知 COMMIT；`000066` 增加直接保存所需的窄权限及历史/回执不可变保护，合法作品彻底删除使用明确作品上下文。迁移、初次回填、响应丢失及事务失败证据在 `database/*_test.go`、`app/editor_postgres_test.go`、`state_mutation_test.go` 与 HTTP `state_postgres_test.go`。

`editor.MutationRepository` 提供手动版本、历史恢复、服务端增删页和原请求查询；领域准备规则位于 `editor/commands.go`，应用 `editor_mutations.go` 复用可取消的直接提交协调，内存过渡路径也保存作者隔离的原请求结果。`database/editor_mutations.go` 读取当前文档和不可变SQL历史，`editor_command_write.go` 共用文档/历史/作品/引用写入，`editor_command_projection.go` 严格核对原回执与兼容来源；`000067` 新增强制RLS的 `editor_command_receipts`、不可变保护及回填标记。原请求优先返回原结果，跨操作/作品/参数复用拒绝；兼容状态中的 `editorCommands` 随普通写入保留，合法作品彻底删除才清理。HTTP查询路由为 `/api/v1/works/{workID}/editor/commands/{requestKey}`。证据在 `editor/commands_test.go`、`database/editor_mutations_test.go`、HTTP `editor_mutations_postgres_test.go` 及Studio恢复回归。

`editor.VersionDiffRepository → database/editor_version_diff.go` 在同一当前用户/会话只读事务读取SQL草稿与原历史，`editor/version_diff.go` 共用于SQL和过渡内存对比。元信息中文摘要继续截断并提示，页面新增/删除/修改使用一个60项预算，避免旧实现三类各60项的超量。`editor/version_diff_test.go` 和 `database/editor_version_diff_test.go` 验证总量、未入缓存的SQL历史、当前SQL版本和退出拒绝；HTTP对比处理器传递完整请求主体。

发布路径为 `httpserver.publishWork → app.PublishWorkContext → community.PublicationCommands → database/publication_commands.go`；`publication_source.go` 读取当前星页/视频/卡牌与监护/机构策略，`community/publication_command.go` 冻结原来源和本地风险规则。`publication_status_commands.go` 提供撤回/批准/驳回及原请求查询，`publication_review_state.go` 重新核对管理员、会话和最新快照，`publication_media.go` 检查实际权限/审核并维护快照引用，`publication_events.go` 同事务写入通知/事件/审计。`000068` 的原回执、机器字段和严格投影位于 `publication_receipts.go`，合法作品彻底删除共用清理上下文。

`publication_moderation.go` 同事务建立零创作积分的审核任务及持久队列，开始/结束按Worker租约和 `ai.Execution` 防止重放或迟到覆盖。`app/publication_commands.go` 在步骤提交之间释放写入口，外部请求经 `ai.ModerationProvider → ModerationGateway`；HTTP只返回原任务，不等待供应商。审核失败/撤回保持原状态，自动审核未成功不可批准，真实尝试起止写入 `job_attempts`。原请求只读路由为用户与后台的 `/works/{workID}/publication-commands/{requestKey}`。

Studio `lib/publication.ts` 和 `components/PublicationRecovery.vue` 共用于作品列表与编辑器，保留原请求/版本、未知结果、刷新查询和同请求显式恢复；成功后读取作品实际状态，不覆盖画布。`admin/ReviewsView.vue` 提交准确快照及管理员请求，显示机器状态、按实际状态禁批、查询原结果与当前队列；两端sessionStorage只包含主体隔离的标识/版本。专用数据库、应用、HTTP和前端证据在 `publication_commands*_test.go`、`publication-tests.cjs`、审核台状态回归及当前构建浏览器。

后台下架/恢复、举报及批量路径为 `httpserver → app/moderation_commands.go → community.ModerationCommands → database/moderation_commands.go`。领域 `community/moderation_commands.go` 规范原目标、条件版本、恢复快照和举报状态机；`moderation_work.go` 核对当前作者/监护/机构/素材/机器对象，`moderation_reports.go` 更新原举报和关联公开状态，`moderation_effects.go` 同事务保留通知及逐项/批量审计。保存点仅隔离逐项业务失败，数据库错误整体回滚；多举报的JSONB状态合并及审计追加保留全部决定。

`000069` 和 `moderation_receipts.go` 保存管理员隔离的原结果、摘要和清理索引，强制RLS/不可改写/严格初次回填及降级检查；查询 `/api/admin/v1/moderation-commands/{requestKey}` 只返回原操作/目标/结果和时间。`work_removal.go`、`privacy.go` 清理相关原回执，注销一并清理编辑器/发布原正文。`publication_review_state.go` 共用真实机器任务绑定，`publication_moderation.go` 取消运行尝试并保留迟到拒绝；内存路径在 `app/moderation_commands_memory.go` 复用领域规则和原请求结果。

Admin `lib/moderation.ts` 共用于 `WorksView.vue` / `ReviewsView.vue`，仅保存管理员隔离的原标识、目标、版本/快照和动作。刷新只查询，空回执继续锁定并允许填写原说明后显式同请求重试；成功后的读取失败保留原标识，账号/会话世代变化隔离迟到结果。证据在社区领域、数据库 `moderation_*_test.go`、应用/HTTP `moderation_commands_postgres_test.go`、管理端状态与当前构建浏览器回归。

作者作品、系列和创作设定读取由 `content.Repository → database/content.go` 提供，事务中的文档/设定/角色/分镜/系列详情保持同一快照。写入由 `content/work.go` / `book.go` 准备独立副本，经兼容提交的 `database/content_projection.go` 同步规范表，`000043` 补系列顺序、动作/表情及独立角色/历史的字段和作者 RLS。`app/series.go` 的 `GetSeries` 对应完整作者系列 GET，Studio 系列资料和排序一次 PATCH，向导用原更新时间和新增角色的 `bookUpdatedAt` 衔接。

素材读取由 `media.Repository → database/media.go` 提供；`media/snapshot_references.go` 与 `media_projection.go` 把结构/CMS/缩略图/ID/SQL历史引用写入 `asset_references`。`000044` 的 `asset_cleanup_jobs` 与素材删除同事务入队，`app/media_cleanup.go` 认领后清理上传目录内普通文件，失败重试且用租约令牌拒绝旧认领。作品彻底删除共用 `app/work_removal.go`，复制同步页面与来源角色映射；相关领域、应用、真实 PostgreSQL 和 HTTP 回归在新 `*_test.go` 文件。

生成、积分读取由 `ai.Repository` / `billing.Repository → database/generation.go` 提供，任务计数/筛选/分页以及账户与流水采用重复读事务。`generation_projection.go` 在兼容快照事务内同步供应商、模型、任务和只追加账本；`000045` 补原引用、请求 ID/键/摘要、私有执行哈希、账本顺序/不可改写/单次终态与作者 RLS。`ai/execution.go` 与 `billing/reservation.go` 分别准备状态转换和预扣/结算/释放，原请求、金额、已结束结果与流水不可改写。

持久生成队列由 `StateStore.EnableWorkerQueue` 与 `database.syncWorkerQueue` 同事务写入 `async_worker_tasks`，原独立 `app/external_jobs.go` 已移除。数据库模式本地 Worker 经 `app/local_worker.go` 的直接端口调用 `worker.Runner`；独立 Worker 使用 HTTP。认领随机租约、各步骤/提交前复核、同租约重复开始拒绝、旧完成/重排拒绝；缺失的未完成任务可恢复，有效租约与尝试次数不重置。重试耗尽通过 `/internal/jobs/{jobID}/fail` 先确认业务失败和积分退回，API 不可达时保留重排。相关真实回归为 `database/tasks_test.go`、`generation_test.go`、`app/generation*_postgres_test.go`、HTTP `worker_postgres_test.go` 及 Runner 测试。

供应商请求由 `app/generation_plan.go` 准备，等待发生在共享锁和提交入口之外，应用结果前核对目标版本；不同页/卡牌可以独立提交，目标已改变或取消时不应用迟到内容。`ai/gateway.go`、`speech.go` 定义生成/TTS 端口与 HTTP 适配，`platform/upstream` 固定 DNS 解析地址并拒绝默认私网及跨来源重定向；内部服务通过 `AI_UPSTREAM_PRIVATE_HOSTS` 显式指定。`app/ai_gateway.go` 只解析已准备好的响应，`tts.go` 只负责保存音频与本地波形，不再在锁内等待供应商。

写响应在 `httpserver/mutation_response.go` 中缓冲，`app.Service.Persist` 成功后发出；失败返回 503/1504，GET/SSE 透传。应用快照通过 `snapshotStore`（`app/persistence.go`）连接适配器，队列与领域表在同一提交中同步。用户/管理员任务重试通过 `ai.RetryInput` 保留工具计价上下文。任务中心 `JobsView.vue` 使用服务端分页/筛选、独立任务 ID 查询、可见页面串行轮询与积分预估；`ApiError.commitUnconfirmed` 也包含写请求传输中断及响应无法确认，编辑器、向导和任务页有专门恢复路径。

工具目录为 `ToolsView.vue`，通用工作区为 `ToolView.vue` 与私有样式 `views/tools/workspace.css`。`lib/jobs.ts` 统一 SSE 断线/超时降级、串行轮询、有限退避和观察取消。工具页按作者/工具在 sessionStorage 只保存请求键或任务 ID，刷新查询原请求而不重建；跨工具、账号及迟到响应隔离。`api-client` 写请求固定原 `X-Request-ID` 与正文，认证刷新不重建；`ai/request.go` 使用显式请求键或按请求/目标派生的键，同作者重放只创建一任务并预扣一次。`GET /api/v1/jobs?requestKey=…` / `requestId=…` 查询原任务；查不到仍不视为未执行。`app/job_inputs.go → ai.BindToolInput` 保留启用工具与能力绑定验证，相关共享 Client/Vue/真实构建回归分别位于新请求追踪测试、`pages.test.cjs` 与 `studio.browser.cjs`。

素材与音频页面 `AssetsView.vue`、`AudioView.vue` 共享 `lib/media-library.ts` 的列表与变更状态，`FavoritesView.vue` 分别加载作品和素材收藏。三页样式位于 `views/media/library.css`，素材预览复用 `components/AssetPreview.vue`。下载通过 API Client `assetBlob` 完成，登录令牌仅发给配置的 API 来源，外部文件不带会话；`tests/asset-download.test.cjs` 覆盖此边界。

删除素材的嵌套引用识别位于 `internal/media/references.go`，应用服务在写锁下检查草稿、文档/角色/卡牌主题历史、视频、任务输入与结果；相应测试位于 `internal/media/references_test.go`、`internal/app/media_test.go`。素材内容/缩略图的 GET 与 HEAD 通过 `httpserver.serveAssetBytes` 返回，支持 Range 和 416；`media_content_test.go` 验证读取行为。机构素材列表要求成员归属与资产 `organizationId` 同时匹配。

角色库页面 `RolesView.vue` 与私有样式 `views/roles/library.css` 提供搜索/形象筛选、编辑、预估生成、历史与分页选择目标作品。复用路由 `/api/v1/characters/{characterID}/use` 调用 `app.UseLibraryCharacter`；`internal/content/character.go` 负责独立角色快照与可编辑字段更新，`app/characters.go` 负责来源幂等、使用计数、生成目标归属和形象版本。迁移 `000030_character_library_source.sql` 为 `book_characters` 增加 `source_library_id` 及非空来源的作品内唯一索引；Go/Web/OpenAPI 都同步该可选字段。

视频与卡牌页面分别使用 `VideoCreateView.vue` + `views/video/workspace.css`、`CardWorkshopView.vue` + `views/cards/workshop.css`。前端按独立快照串行补存，切换/生成/导出等待保存，生成复用积分预估和任务监听；录制器和媒体轨道在失败/卸载时清理。后端 `internal/video/validation.go`、`internal/cards/validation.go` 在应用字段前验证整次 patch；`app/creative_patch_test.go` 验证失败不产生部分修改与缺画面导出不消耗额度。`000055` 的当前关系读取及完整源数据回归见上方仓储补充，视频录制方式仍保留原浏览器实现。

Studio 账户入口 `LoginView.vue`、`RegisterView.vue` 共用私有 `views/account/auth.css`；个人中心 `ProfileView.vue` + `views/account/profile.css` 分区管理加载/失败/提交状态。资料保存使用独立表单快照；未确认结果通过读取与显式核对恢复，通知/签到/设备操作不覆盖未保存输入。实际响应 `PATCH /api/v1/me` 为 `User`，协议版本字段同步到 Studio `types.ts`。

身份资料更新路径为 `app.UpdateProfile → identity.PrepareProfile`（`internal/identity/profile.go`），在独立用户值上校验昵称、简介、邮箱、语言和水印，再由应用服务提交。`identity.Repository` 由 `database/identity.go` 实现精确哈希别名登录、当前 SQL 身份/登记会话核验、用户设备和当前机构成员读取；`identity_projection.go` 与兼容快照一起同步完整身份字段、私有密码记录、三类会话、撤销、失败桶及成员班级。`000046` 保存敏感授权版本和会话 JTI 绑定，`identity/session.go` 维护三类边界，HTTP 核验使用请求上下文。`billing_projection.go` 的套餐锚点与 `education_projection.go` 的班级锚点先满足机构/成员外键。回归包括 `identity/session_test.go`、`database/identity_test.go`、`app/identity_postgres_test.go` 和 HTTP 同名真实 PostgreSQL 测试；未登记的历史管理端令牌要求重新登录，旧用户登记会话与 PBKDF2 原记录保留。

积分与会员页面 `BillingView.vue` 使用私有 `views/billing/billing.css`，账户、账本、积分包、套餐、订单、发票、邀请与支付配置分别读取；订单前端筛选分页、账本按类型读取最近 100 条。`views/billing/checkout.ts` 管理两步购买、请求标识、原订单恢复、二维码轮询与取消；只在当前用户的 sessionStorage 中保留小型购买参数和订单 ID，不缓存二维码或账户数据。

后端 `internal/billing/checkout.go` 负责购买/开票输入规范化、积分包目录和结算前校验，`app.CreateOrder` 在同一写锁内处理请求标识重放与优惠预留。新增 `GET /api/v1/billing/point-packages` 与下单共用目录。`Order.idempotencyKey` 与既有 `orders.idempotency_key` 全局唯一约束对齐，目前由聚合快照保存；无需新增迁移。直接退款、审批退款、渠道退款共用 `markOrderRefundedLocked`，校验失败不修改订单/渠道/账本。测试位于 `billing/checkout_test.go`、`app/billing_checkout_test.go`、Studio `tests/billing-tests.cjs`。

学生学习空间 `LearningView.vue` 与作业页 `AssignmentsView.vue` 使用私有 `views/education/education.css`；`learning.ts` 共用作业状态、时间与作品路由映射。学习空间按课程完整目录和作品服务端总数统计，课时弹窗 `CourseStudyModal.vue` 读取正文/视频、保存完成进度与查询未确认结果。作业页服务端分页查询可选作品，提交说明只在页面内存保存，冲突后通过显式查询/核对恢复。

学生课程入口为 `GET /api/v1/me/courses`、`GET /api/v1/me/courses/{courseID}`，由 `app/student_learning.go` 根据有效用户、机构、学生成员与实际班级关系授权；公共课程接口排除 `Course.SchoolID` 非空的校本内容。课时进度归纳与提交更新规则位于 `internal/education/learning.go`。`StudentSubmissionInput.expectedSubmittedAt` 为可选原提交时间校验，不增加数据库字段；相同内容重放保留点评，零分进入响应。对应测试在 `education/learning_test.go`、`app/student_learning_test.go` 和 Studio `tests/education-tests.cjs`。

公共站 `layouts/default.vue` 与 `pages/index.vue`、`pages/square.vue` 共享 `assets/css/main.css` 与 `public-refresh.css`。首页场景、创作入口和书架位于 `assets/css/home.css`，广场筛选和书目使用页面局部样式。首页与广场复用 `components/PublicationCard.vue`。`components/SiteDialog.vue` 用原生 dialog 管理移动导航/客服入口、焦点归还与滚动锁；通知面板保留独立错误及重试。`utils/public-navigation.ts` 统一可用链接和跨应用通知地址，运行入口读取 `runtimeConfig.public.studioBase`，联系信息读取公开配置。

广场查询由 `utils/square-query.ts` 规范化 URL 参数，Nuxt 动态数据 key 随查询和用户变化；`usePublicationActions.ts` 提供单作品互动互斥、未确认状态查询。`useSquareState.ts` 使用 Nuxt useState，避免 SSR 共享可变浏览状态；`useSiteApi.ts` 按 Nuxt app 缓存请求客户端与认证查询，网络失败保留登录凭据并允许重试。公共站回归由 `pnpm --filter @starpage/site test:pages` 执行。

`internal/app/public_catalog.go` 提供公开快照/系列可见视图；广场、阅读、收藏、系列、首页统计和专题入口复用公开作品约束。`internal/community/pagination.go` 在乘法前限制页码，列表排序以发布时间和 ID 打破同分，避免地图遍历顺序导致翻页不稳定。首页在单次锁内取得作品和计数；系列仅返回公开作品计数/排序，保留私有内部数据。

阅读器 `pages/read/[id].vue` 使用私有 `assets/css/reader.css`，由 `components/BookCanvas.vue` 按宽高适配画布。页面管理缩放、键盘、全屏与弹窗。`useReaderAudio.ts` 统一作品配音/设备朗读、暂停继续和连续翻页清理；`useReadingPosition.ts` 按账号与作品分隔本机记录，串行提交/读取超时及未确认恢复。`BookCanvas.vue` 共用 document-schema 的 RATIO_SIZES，保留作品字体、字重、字距和竖排。

系列/专题页动态读取路由数据，共用 `components/CollectionContent.vue` 的介绍、顺序列表、筛选分页与返回路径。服务端 `latestPublicationsLocked` 为目录/系列/专题选取每作品最新可读快照，专题一次锁内保持元信息与内容一致。`community/reading.go` 处理阅读页码与举报证据规范化；新增 `GET /api/v1/community/reports?publicationId=…` 仅查询本人举报，带登录态的阅读详情附本人待审核留言以核对未确认提交。前端新增 `tests/reader-tests.cjs`，后端 `community/reading_test.go`、`app/reading_test.go`。

博客与活动共用 `assets/css/editorial-refresh.css` 的标题、筛选、分页和详情布局，各自使用局部样式组织卡片和正文。列表页分别以 URL 驱动文章分类/关键词/页码和活动级别/时间筛选；`utils/editorial.ts` 规范化查询和日期，`ContentShare.vue` 管理读取分享开关、设备分享及复制反馈。文章目录从已净化正文标题产生，不添加固定结论。活动详情由 `useActivityParticipation.ts` 分别管理报名、赛事、作品分页、草稿和不确定结果查询，页面不把查询故障当成未报名。

后端 `cms/participation.go` 提供报名规范化、活动完整校验和参赛更新准备；`app/activities.go` 保留名额与账号检查，`app/activity_competition.go` 负责作品快照归属、相同内容重放、原更新时间冲突和排行榜公开范围。审核备注 `ActivitySubmission.reviewNote` 由 `000031_activity_submission_review_note.sql` 添加，Site/Admin 类型同步；校验和并发回归位于 `cms/participation_test.go`、`app/editorial_test.go`、Site `tests/editorial-tests.cjs`。

公共会员页 `pages/membership.vue` 分别读取套餐、FAQ、当前会员、订单和支付配置；`useMembershipPurchase.ts` 负责登录后选择套餐、原请求标识恢复、金额核对、支付/二维码观察和账号切换隔离，沿用已有订单接口与服务端幂等。Site 保留自己的 Cookie 会话与 sessionStorage 购买记录，不复用 Studio 登录存储。

教育公开页 `pages/edu/index.vue`、`edu/courses/index.vue`、`edu/courses/[id].vue`、`components/CourseCard.vue` 以及会员、儿童入口共享 `assets/css/academy-refresh.css` 的基础规则，课程封面、购买弹窗与学习状态按所在页面或组件维护。课程列表 URL 参数位于 `utils/course-query.ts`，详情通过 `useCourseStudy.ts` 管理进度读取、课时变更与未知结果查询；咨询表单通过 requestKey 重放同一次提交。`education.PublishedCourse` 统一公共与学生课程摘要/详情课时数、时长与排序；`education.NormalizeConsultation` 校验输入，应用服务在锁内处理重放。迁移 `000032_consultation_request_key.sql` 为咨询记录添加可选请求标识唯一索引。

公共登录、儿童首页、关于、条款/隐私和存证验真页面分别维护页面样式。关于、条款和隐私复用 `assets/css/pages.css`。`app/error.vue` 根据 HTTP 状态提供首页、广场和重新加载入口。公共登录在 `pages/login.vue` 中管理三种表单、用途独立验证码计时与未确认结果，返回路径由 `utils/public-navigation.ts` 校验；儿童首页通过 KidsHome 返回的真实基础工具摘要和公开课程展示，不使用普通用户私有工具接口，也不自动修改 kidMode。

`internal/notary/verification.go` 保留既有签名格式，统一验证有效状态、算法、签名、快照哈希与元数据，应用层负责读取快照和作品公开状态。`Verification` 新增 statusValid/snapshotAvailable/metadataMatches/publicationReadable，不改变数据库存储。存证查询和下载使用最新有效签发记录；测试位于 `notary/verification_test.go`、`app/public_remaining_test.go`。公开短信入口只允许 login/reset，监护验证码保留独立授权入口；真实短信未配置环境返回 503/1505，不伪报送达。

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

| 功能范围 | 前端入口与路由 | API | Go 包 | 主要数据表 | 处理流程与任务 |
|---|---|---|---|---|---|
| PUB-001~014 公共门户 | `site: /, /square, /blog, /activities, /membership, /about, /terms, /privacy`, `server/routes/sitemap.xml.ts` | `/api/public/v1/home`、`/api/public/v1/cms/*`、`/sitemap.xml` | `internal/cms` + `internal/content` | `site_settings`, `banners`, `articles`, `activities` | sitemap 动态生成 |
| AUTH-001~018 账号身份 | Site 和 Studio 账号，Admin 与 Org Admin 各自 `/login` | `/api/v1/auth/*`、`/api/v1/me/*`、`/api/admin/v1/auth/*`、`/api/org/v1/auth/*` | `internal/identity` | `users`, `identities`, `sessions`, `admin_users`, `organizations`, `org_members`, `account_deletion_requests` | 验证、会话管理和注销到期处理 |
| WORK-001~020 工作台 | `studio: /, /works, /favorites, /assets, /audio`，封面裁剪 `views/works/CoverCropModal.vue` | `/api/v1/works/*`, `/api/v1/media/*`, `/api/v1/media/favorites`, `/api/v1/media/assets/{assetID}/favorite`, `/api/v1/community/favorites` | `internal/content` + `internal/media` + `internal/community` | `works`, `editor_revisions`, `assets`, `asset_favorites`, `series`, `favorites` | 素材审核、缩略图、浏览器封面裁剪 |
| BOOK-001~020 绘本主线 | `studio: /create/book/:id?` | `/api/v1/works/{workID}/book`、`/api/v1/works/{workID}/story/generate`、`/api/v1/works/{workID}/storyboard/generate`、`/api/v1/works/{workID}/pages/*` | `internal/content` + `internal/editor` + `internal/ai` | `books`, `book_shots`, `book_characters`, `generation_jobs` | `story`、`storyboard`、`page_image` |
| EDIT-001~030 编辑器 | `studio: /editor/:id` | `/api/v1/works/{workID}/editor`、`/api/v1/works/{workID}/versions*`、`/api/v1/media/assets*` | `internal/editor` + `internal/media` | `editor_documents`, `editor_revisions`, `editor_save_receipts`, `page_audio` | 保存、版本差异对比、`tts`、预览与导出 |
| VIDEO-001~014 视频创作 | `studio: /create/video/:id?`、`/jobs` | `/api/v1/videos`、`/api/v1/works/{workID}/video*`、`/api/v1/exports` | `internal/video`、`internal/app`、`internal/ai`、`internal/platform/renderer` | `video_projects`, `video_shots`, `video_exports`, `generation_jobs`, `export_artifacts` | `video` 生成脚本、分镜与画面，`export` 合成 MP4，浏览器兼容录制 |
| ROLE-001~008 角色创作 | `studio: /roles` | `/api/v1/characters*`, `/api/v1/catalog/character-motion` | `internal/content` + `internal/ai` | `library_characters`, `library_character_versions`, `book_characters` | `character`、角色历史与复用 |
| CARD-001~011 卡牌工坊 | `studio: /cards/:id?`; `admin: /ai` | `/api/v1/cards/*`, `/api/v1/catalog/card-themes`, `/api/admin/v1/card-themes*` | `internal/cards` | `card_themes`, `card_theme_versions`, `card_sets`, `cards` | `card` 卡面生成、主题模板版本管理 |
| TOOL-001~018 AI 工具 | `studio: /tools, /tools/:key, /audio, /editor/:id` | `/api/v1/tools/*`, `/api/v1/jobs/estimate`, `/api/v1/works/{workID}/pages/{pageID}/tts` | `internal/ai` + `internal/media` | `generation_jobs`, `job_attempts`, `usage_records`, `assets`, `tool_presets` | `text`、`image`、`image_edit`、`video`、`tts`。供应商或降级音轨写入媒体资产 |
| EXPORT-001~012 导出交付 | `studio: /editor/:id, /create/video/:id, /jobs, /works`，`site: /notary/:certificateNo` | `/api/v1/exports`、`/api/v1/artifacts/{artifactID}/download`、`/api/v1/works/{workID}/notary*`、`/api/v1/print/*`、`/api/public/v1/notary/*`、`/render/document`、`/render/pdf` | `internal/editor`、`internal/video`、`internal/media`、`internal/notary`、`internal/print`、`internal/platform/renderer` | `document_export_requests`, `video_exports`, `export_artifacts`, `generated_file_intents`, `print_products`, `print_addresses`, `print_orders`, `notary_records` | Chromium 画面与 PDF、PNG ZIP、PPTX、骑马钉、剪映草稿、MP4、存证和实体书 |
| COMM-001~020 社区阅读 | `site: /square, /read/:id, /series/:id` | `/api/public/v1/community/*`、`/api/v1/community/*`、`/api/v1/me/reading-progress/*` | `internal/community`、`internal/app`、`internal/platform/database` | `publications`, `publication_pages`, `likes`, `favorites`, `comments`, `reports`, `publication_reading_progress`, `idempotency_keys` | 发布审核、互动事务、跨设备阅读进度与广场返回状态 |
| BILL-001~020 商业化 | `site: /membership`, `studio: /billing`, admin `/billing` | `/api/v1/billing/*`, `/api/v1/billing/orders/{orderID}/wechat-native`, `/api/admin/v1/points/reconciliation`, `/api/admin/v1/invites*`, `/api/admin/v1/coupons*`, `/api/admin/v1/channels*`, `/webhooks/payment`, `/webhooks/wechat-pay` | `internal/billing` + `internal/app` + `internal/platform/wechatpay` | `point_accounts`, `point_ledger`, `plans`, `subscriptions`, `pricing_versions`, `orders`, `payments`, `invoices`, `invites`, `coupons`, `coupon_redemptions`, `channels` | 微信 Native 下单/二维码/证书验签/AES-GCM 回调、积分发放、到期与对账、发票交付通知, 优惠券核销、渠道归因/佣金、邀请风控与人工补发 |
| CMS-001~013 内容运营 | `site: /blog, /blog/:slug, /activities, /activities/:id, /topics/:id`; `admin: /cms` | `/api/public/v1/cms/*`, `/api/v1/me/activity-signups`, `/api/admin/v1/activities/*`, `/api/admin/v1/activity-signups*`, `/api/admin/v1/activity-submissions*`, `/api/admin/v1/topics*`, `/api/admin/v1/banners*`, `/api/admin/v1/notices*`, `/api/admin/v1/faqs*`, `/api/admin/v1/feedback*` | `internal/cms` + `internal/app` + `internal/admin` | `articles`, `activities`, `activity_signups`, `activity_submissions`, `activity_judge_scores`, `topics`, `banners`, `notices`, `faqs`, `feedback`, `feedback_replies` | 内容发布, 报名审核, 赛事征稿/评审/排行榜, 人工专题编排, Banner/公告/FAQ 编辑, 反馈附件 ZIP 归档 |
| KID-001~009 儿童模式 | `site: /kids/*`; `studio: /profile?tab=guardian` | `/api/public/v1/kids/*`, `/api/v1/me/guardian-consent*` | `internal/identity` + `internal/content` + `internal/ai` | `guardian_consents`, `users`, `organizations` | 监护授权与儿童内容审核 |
| EDU-001~020 教育平台 | `site: /edu, /edu/courses, /edu/courses/:id, /read/:id`, `studio: /learning, /assignments`; `org-admin: /courses` | `/api/public/v1/edu/*`, `/api/v1/me/assignments*`, `/api/v1/me/course-progress/*`, `/api/v1/me/reading-progress/*`, `/api/org/v1/*`, `/api/org/v1/templates*` | `internal/education` + `internal/orgadmin` | `courses`, `lessons`, `org_templates`, `classes`, `class_members`, `course_lesson_progress`, `assignments`, `submissions`, `schools` | 学情统计、课时完成记录, 跨设备阅读进度 |
| ADMIN-001~040 平台后台 | `admin: /login, /access, /security, /dashboard, /admins, /users, /works, /reviews, /billing, /ai, /jobs, /cms, /courses, /system` | `/api/admin/v1/*`, `/api/admin/v1/works/batch/*`, `/api/admin/v1/users/batch/status`, `/api/admin/v1/admins*`, `/api/admin/v1/moderation*`, `/api/admin/v1/organizations*`, `/api/admin/v1/courses*`, `/api/admin/v1/tags*`, `/api/admin/v1/export-jobs*`, `/api/admin/v1/system/flags*` | `internal/app` + `internal/admin` 模型 | `admin_users`, `asset_moderation_items`, `courses`, `lessons`, `admin_tags`, `audit_logs`, `feature_flags`, `organizations`, `admin_export_jobs`, `outbox_events`, `job_attempts`, `user_activity_events` | 管理员账号、发布/素材审核、作品及用户批量操作、课程与课时管理、标签体系与专题推荐、机构套餐绑定/批量开通、模型上游成本/毛利、事件级留存分析、异步导出、任务重试、多渠道通知、站点支付/分享配置、审计、功能开关 |
| ORG-001~012 机构后台 | `org-admin: /login, /session, /access, /dashboard, /members, /courses, /works, /quota, /settings` | `/api/org/v1/*`, `/api/org/v1/assets`, `/api/org/v1/exhibitions*`, `/api/org/v1/templates*`, `/api/org/v1/assignments/{assignmentID}/submissions`, `/api/org/v1/submissions/{submissionID}/review` | `internal/app` + `internal/education` | `organizations`, `org_admins`, `org_members`, `classes`, `assignments`, `submissions`, `org_templates`, `org_exhibitions`, `org_operation_requests`, `org_quotas` | 成员导入、作业提交/点评、跨班展映、租户素材库、教学内容模板、审计 |
| SYS-001~022 平台基础 | 全站 | `/internal/jobs/{jobID}/process`, `/render/document`, `/render/pdf`, 对象存储代理 `/v1/direct-uploads` 与 `/v1/objects` | `internal/platform` + 各域 | `outbox_events`, `idempotency_keys`, `audit_logs`, `application_state`, `async_worker_tasks`，机构相关表强制 RLS | 持久任务租约/认领/重试/死信、独立 Worker、Chromium 与 FFmpeg、预签名直传、图片转码/CDN、备份恢复、限流（Redis 回退）与告警 |
| EXT-001~014 外部集成 | 全站 | `/webhooks/*` | `internal/platform/upstream`、`internal/platform/wechatpay`、`internal/ai`、`internal/cms` | `webhook_events`, `payment_event_receipts`, `outbox_events` | 支付回调、上游请求与通知投递 |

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
- 按积分计费的任务由 `billing` 预扣，成功结算，失败或取消释放。服务端 MP4 任务按会员与免费额度判断，使用成功计次。
- 所有公开作品从 `publications` 读取，不能直接读编辑器草稿。

## 6. 核心数据表分组

| 分组 | 表 |
|---|---|
| 身份 | `users`, `identities`, `sessions`, `identity_login_aliases`, `identity_revoked_tokens`, `organizations`, `org_members` |
| 管理员认证 | `admin_users`, `sessions`, `admin_mfa_factors`, `admin_mfa_enrollments`, `admin_authentication_receipts`, `admin_mfa_command_receipts` |
| 领域命令 | `org_operation_requests`, `content_command_receipts`, `editor_command_receipts`, `publication_command_receipts`, `content_moderation_command_receipts` |
| 内容 | `works`, `books`, `book_shots`, `book_characters`, `library_characters`, `library_character_versions`, `series` |
| 编辑器 | `editor_documents`, `editor_revisions`, `editor_save_receipts`, `page_audio`, `canvas_snapshots` |
| 导出 | `document_export_requests`, `export_artifacts`, `generated_file_intents`, `admin_export_jobs` |
| 视频 | `video_projects`, `video_shots`, `video_exports` |
| 卡牌 | `card_themes`, `card_theme_versions`, `card_sets`, `cards` |
| 媒体 | `assets`, `asset_favorites`, `asset_references`, `media_access_resources`, `media_access_references`, `asset_cleanup_jobs` |
| AI | `ai_providers`, `ai_models`, `prompt_templates`, `generation_jobs`, `job_attempts`, `usage_records` |
| 商业化 | `point_accounts`, `point_ledger`, `point_ledger_order_state`, `plans`, `pricing_versions`, `subscriptions`, `orders`, `payments`, `invoices`, `invites` |
| 社区 | `publications`, `publication_pages`, `likes`, `favorites`, `comments`, `reports`, `publication_reading_progress`, `view_events` |
| 教育 | `schools`, `courses`, `lessons`, `classes`, `class_members`, `class_courses`, `course_lesson_progress`, `org_templates`, `org_exhibitions`, `org_quotas`, `assignments`, `submissions` |
| 运营 | `articles`, `activities`, `banners`, `notices`, `faqs`, `feature_flags`, `notification_templates`, `notification_broadcasts`, `user_notifications` |
| 管理 | `admin_users`, `admin_tags`, `audit_logs`, `webhook_events` |
| 审核 | `asset_moderation_items`, `publication_reviews`, `reports`, `audit_logs` |
| 系统 | `application_state`, `application_state_commits`, `idempotency_keys`, `outbox_events`, `async_worker_tasks` |
| 存证 | `notary_records` |
| 实体书 | `print_products`, `print_addresses`, `print_orders` |

## 7. 管理后台路由

下表列出各独立应用内部的实际路径。平台和机构的部署前缀分别为 `/admin` 和 `/org` 时，访问地址需加上对应前缀。接口列为各自 API 根路径下的资源。

| 应用 | 应用内路径 | 页面 | 主要 API 资源 |
|---|---|---|---|
| Admin | `/login`、`/security` | 登录与动态验证 | `/api/admin/v1/auth/*` |
| Admin | `/dashboard` | 运营仪表盘 | `dashboard`、`analytics` |
| Admin | `/admins`、`/users` | 管理员、用户与会员 | `admins`、`users` |
| Admin | `/works`、`/reviews` | 作品、审核、举报 | `works`、`reviews`、`moderation`、`reports` |
| Admin | `/billing` | 积分、订单、退款、发票、套餐和定价 | `points`、`orders`、`invoices`、`plans`、`pricing` |
| Admin | `/ai`、`/jobs` | 模型、生成尝试、费用与重试 | `ai`、`jobs` |
| Admin | `/cms` | 内容、活动、报名与赛事 | `cms`、`activities`、`activity-signups`、`activity-submissions` |
| Admin | `/courses` | 课程、机构和学情 | `courses`、`organizations`、`learning-analytics` |
| Admin | `/system` | 配置、开关、审计、导出 | `system`、`audit`、`export-jobs` |
| Org Admin | `/login`、`/session` | 机构登录与会话 | `/api/org/v1/auth/*` |
| Org Admin | `/dashboard` | 机构概览 | `dashboard`、`learning` |
| Org Admin | `/members` | 教师、学生 | `members`、`member-commands` |
| Org Admin | `/courses` | 班级、课程、模板、作业、点评 | `classes`、`courses`、`templates`、`assignments`、`submissions`、`operations`、`curriculum-commands` |
| Org Admin | `/works` | 校内作品、推荐、展映与素材 | `works`、`exhibitions`、`exhibition-commands`、`assets` |
| Org Admin | `/quota` | 积分与配额 | `quota`、`quota/commands` |
| Org Admin | `/settings` | 机构设置与审计 | `settings`、`audit` |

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
| `cmd/renderer` | 独立 Chromium 渲染服务，提供结构化文档的逐页 PNG 和 PDF |
| `cmd/backup` | 物理数据库 dump、上传目录和脱敏配置归档，支持安全恢复与对象存储签名 URL 上传下载 |
| `cmd/migrate` | 执行 `db/migrations`，记录 `schema_migrations` |
| `internal/app` | 当前演示闭环的领域用例、种子数据、任务执行器、导出生成 |
| `internal/platform/httpserver` | 统一响应、鉴权、限流、路由与端到端路由测试 |
| `internal/platform/database` | PostgreSQL 迁移执行、`-- +goose Up` 解析、版本化状态快照、`WithTenant` RLS 上下文与 Worker 任务租约 |
| `internal/platform/worker` | 独立 Worker 的任务认领、API 调用、重试延期和终态回写 |
| `internal/platform/renderer` | Chromium 本地与远程调用、结果校验、音频探测及 FFmpeg MP4 合成 |
| `internal/platform/wechatpay` | 微信支付 v3 请求签名、Native 下单、回调证书验签与资源解密 |
| `internal/platform/backup` | `pg_dump`/`pg_restore`、tar.gz、校验、防穿越解包和对象存储传输 |
| `web/apps/site` | Nuxt 公共站、阅读器、博客、活动、会员、教育、儿童模式 |
| `web/apps/studio` | 创作台、四步向导、结构化编辑器、AI 工具、任务与计费 |
| `web/apps/admin` | 平台独立后台与 RBAC 页面 |
| `web/apps/org-admin` | 机构独立后台与租户页面 |

当前 `internal/<domain>` 子包负责结构化模型、校验、状态准备、统计计算与领域仓储端口；
`internal/platform/database` 实现已接入的关系仓储和事务，`internal/app` 协调身份及跨域用例。
兼容应用快照仍协调多数业务写入，剩余查询和直接命令继续拆分；当前边界见本文件仓储补充与 `BACKEND_REFACTOR.md`。
