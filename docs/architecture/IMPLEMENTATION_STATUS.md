# 工程实现状态

> 当前业务范围、明确待办和验收依据分别见 [功能清单](../product/FEATURE_CATALOG.md)、[后端重构记录](BACKEND_REFACTOR.md) 和 [逐页验收](../verification/UI_OPTIMIZATION.md)。下表是历史实现索引，涉及外部通道的条目以真实联调记录为准。 测试文件已移至仓库外，下表的测试文件名用于追溯验收记录。

## 1. 模块和验证入口

| 范围 | 已实现 | 验证入口 |
|---|---|---|
| 身份与会话 | 注册、密码登录、验证码登录、短信通道与用途隔离、教师学校编码+手机号机构登录、刷新轮换、真实会话登记、单设备下线/全部下线、资料、签到、通知、协议、邀请奖励与反作弊人工审核、个人数据导出、7 天注销冷静期与撤销、到期匿名化 | `cmd/api`, `router_sessions_test.go`, `router_activity_invite_test.go`, `sessions_test.go`, `router_org_teacher_workbench_test.go` |
| 作品管理 | 创建、列表、筛选、分页多选、批量移动系列与回收、逐项导出和请求恢复、详情、编辑、复制、软删除、系列、角色库（版本历史、恢复、复制）、封面裁剪（上传、素材库选图、拖拽缩放、比例预览、JPEG 保存）、我的收藏（公开作品 + 图片/视频素材，分类筛选与取消收藏）、独立音频库（上传/试听/时长/下载/引用保护删除）；后台支持批量下架/恢复、全选、二次确认与部分失败明细 | `/works`, `/audio`, `/favorites`, `/create/book`, `/roles`, admin `/works`, `AudioView.vue`, `CoverCropModal.vue`, `router_media_favorites_test.go`, `router_character_versions_test.go` |
| 绘本四步 | 故事生成、重新生成前自动版本快照、参数、角色抽取/生成、智能分镜、单页与一键批量场景生成、服务端成本预估、逐页预扣、失败退回、整批取消与冻结积分释放 | `/create/book/:id` |
| 编辑器 | 结构化文档、防抖自动保存、指数退避重试、409 冲突、本地草稿与当前页恢复、撤销重做、页面/对象/图层、批量生图确认和按批取消、个人音色、TTS、BGM、版本恢复与差异对比、多分辨率预览与重排提示 | `/editor/:id` |
| 视频创作 | 四步项目、协议、脚本与镜头生成、时间轴、字幕和预览。冻结项目后排队合成 720p/1080p MP4，可选旁白与配乐。浏览器兼容路径支持静音录制和完成回执 | `/create/video/:id`、`/jobs`、`video_export_postgres_test.go`、`video-content-operations.browser.cjs` |
| 卡牌工坊 | 文化主题、后台主题模板（标签/提示词/版本/启停/引用保护）、预设 6-16 张套组、自定义增删、角色/道具/场景、稀有度/定位、双面卡牌编辑、AI 卡面任务、ZIP 清单导出、卡组发布快照 | `/cards/:id`, `router_cards_test.go`, `router_card_themes_test.go` |
| 儿童保护 | 监护人手机验证码授权、作用域（发布/语音克隆/数据处理）、撤销、儿童生成/上传/发布门禁、电话/住址/学校信息拦截；机构可配置未成年人自助发布、上传、语音克隆与每日生成上限并在服务端实际执行；可配置供应商审核接口对提示词、发布正文和上传媒体做自动风险判定 | `/kids`, `/profile?tab=guardian`, `guardian_test.go`, `router_guardian_test.go`, `org_minor_policy_test.go`, `moderation_provider_test.go` |
| 发布阅读 | 不可变发布快照、审核、借用素材公开来源核对、系列封面引用、广场、系列、阅读器、点赞、收藏、评论、举报。三项互动写入支持原请求重放并复核发布状态 | `/square`、`/read/:id`、`community_interactions_postgres_test.go` |
| 素材审核 | 本地上传与对象存储代理预签名直传、单次签名凭证、账号/租户命名空间绑定、类型与大小上限；上传图片/音频/视频/文件进入审核队列，图片记录尺寸并生成 512px 缩略图（可转码 WebP/AVIF），风险与审核人留痕，驳回素材不可访问 | admin `/reviews` → 素材审核, `moderation_test.go`, `media_thumbnail_test.go`, `router_upload_ticket_test.go`, `direct_upload_test.go`, `router_direct_upload_test.go` |
| 导出 | 结构化文档经本地或独立 Chromium 生成 PDF、骑马钉 PDF 和逐页图片，支持 PNG ZIP、PPTX、剪映草稿、品牌水印、版本报价、后台继续、取消与原键恢复。后台 CSV 通过投递队列归档，支持重启恢复 | `POST /api/v1/exports`、`export_brand_test.go`、`export_renderer_test.go`、`dispatch_postgres_test.go` |
| 数字存证 | 已发布快照规范化 SHA-256、HMAC-SHA256 签名、作者证书下载、公开验真页面与重启恢复 | `/works` → 数字存证, `/notary/:certificateNo`, `notary_test.go` |
| 实体书 | 三种印刷规格、页数与数量报价、收货地址、支付、生产、物流、完成/退款；后台订单队列 | `/works` → 制作实体书, admin `/billing` → 实体书, `print_test.go` |
| AI 工具 | 工具注册表、画笔和蒙版、原图对比、录音授权与音色撤销、按供应商容量调度的任务队列、失败自动重试（最多 3 次，按权重与供应商健康度切换）、连续失败熔断与半开探测、耗尽重试进入死信队列、最终失败退回积分、任务中心、按工具聚合的历史结果（复用/下载/删除）、文生文/图/视频/配音目录；可配置 AI 网关覆盖文本、故事、分镜、图片、角色、卡牌与视频构图，旁白支持 TTS 供应商和本地降级音轨 | `/tools`, `/jobs`, `tts_test.go`, `ai_gateway_test.go`, `job_retry_test.go`, `router_tool_history_test.go` |
| 提示词预设 | 官方模板、用户预设、绑定工具或跨工具共享、最近使用排序、一键套用；私有预设不可被其他账号标记；平台后台可创建/编辑/删除官方模板 | `/tools/:key`, `preset_catalog_test.go`, `router_presets_test.go`, `router_prompt_templates_test.go` |
| 生成计价 | 能力、模型和分辨率决定积分预估、折扣和预扣。任务重试核对当前积分与适用的文档版号，按原任务和请求标识恢复。生成尝试独立记录供应商、模型、时限和费用来源，任务合计以人民币微元表示 | `POST /api/v1/jobs/estimate`、`pricing_dimensions_test.go`、`generation_plan_postgres_test.go`、Admin `/jobs` |
| 计费 | 账本、会员、套餐、订单、演示支付、微信支付 v3 Native 下单/RSA 签名/二维码/回调证书验签/AES-GCM 解密/退款回调、通用 HMAC 渠道回调、订单关单/补单、优惠券/兑换码与关单释放、渠道分销归因/佣金/退款回滚、用户退款申请与财务初审/独立复核两级审批、发票开具/交付登记/作废及事务提交后通知、价格目录与不可变版本历史/恢复、每日免费额度、积分批次/FIFO 消费与可配置到期回收、管理员积分对账；会员同等级顺延、升级立即生效、降级到期排队 | `/billing`, `/membership`, admin `/billing`, `wechat_pay_test.go`, `client_test.go`, `membership_renewal_test.go`, `points_expiry_test.go`, `router_payment_webhook_test.go`, `router_admin_billing_actions_test.go`, `router_refund_request_test.go` |
| 平台后台 | 独立登录 + 2FA、RBAC、管理员账号创建、停用、角色与密码变更的独立身份事务和原请求恢复、用户会话巡检与强制下线、用户创作限流/解除、用户批量停用/恢复、仪表盘与运营分析（事件级 D1/D7 留存、7 日活跃/事件量、转化漏斗、能力上游成本、收入、毛利）、用户、作品（下架/恢复/批量操作）、审核、举报（单条与批量处置、证据附件）、实体书、订单关单/补单、用户退款申请财务初审/独立复核、发票交付/作废、AI（供应商健康/容量、模型权重/启停/上游单价、自动熔断重置、官方提示词模板、卡牌主题、音色/音乐/风格目录）、任务与死信、CMS（富文本编辑与预览、独立审核、定时发布、文章/活动/专题、标签体系与自动推荐、报名名单与审核导出、赛事参赛审核与多评委评分、Banner、公告、FAQ）、反馈工单与附件 ZIP 归档、课程与课时管理、平台级学情汇总与 CSV 导出、机构套餐绑定与批量开通、系列运营排序、优惠券与渠道分销、邀请审核、通知模板/站内信及可选短信/邮件/微信多渠道群发/定时发送与取消、站点支付与分享配置、审计、功能开关（全局/会员/指定租户/指定环境与稳定灰度）、同步/异步 CSV 导出与脱敏 JSON | `localhost:5181`, `tag_catalog_test.go`, `analytics_events_test.go`, `router_activity_competition_test.go`, `router_admin_export_job_test.go`, `router_admin_courses_test.go`, `router_admin_learning_test.go`, `router_admin_organizations_test.go`, `router_admin_user_batch_test.go`, `router_cms_articles_test.go`, `router_card_themes_test.go`, `external_notifications_test.go`, `feedback_archive_test.go`, `feature_flags_test.go`, `router_feature_flag_test.go` |
| 机构后台 | 独立登录/令牌；管理员全校视图与教师班级视图共用独立边界；概览与学情（今日/7 日/30 日活跃、班级活跃、作业提交/点评、课程完成度、租户内 CSV 导出）、师生（含家长/监护人信息维护）、班级、校本课程、教学内容模板库、作业发布与班级分发、创建班级及发布作业中断后的回执恢复、作业提交名单、评分点评与学生通知、作品、跨班校内展映编排（作品范围、档期、状态与排序）、租户素材库、学校配额分配与教师个人课堂积分发放、设置、审计 | `localhost:5182`, `router_org_assignments_test.go`, `router_org_courses_test.go`, `router_org_members_guardian_test.go`, `router_org_teacher_workbench_test.go`, `org_exhibitions_test.go`, `router_org_exhibitions_test.go`, `media_org_test.go` |
| 学生学习空间 | Studio `/learning` 汇总作业状态、课程进度、最近作品、作品发布数与成长里程碑；作业提交仍走 `/assignments` | `web/apps/studio/src/views/LearningView.vue` |
| 公共站 | 首页、广场（含个性化“为你推荐”排序与中文 bigram 分词/倒排索引检索）、阅读、系列、人工专题、博客、活动列表与详情、在线报名、会员、教育、课程课时播放与账号隔离学习进度、儿童模式、协议；支付入口读取后台开放方式、提示与微信 Native 二维码，分享入口读取后台渠道/开关；阅读进度跨会话与跨设备恢复、广场筛选与滚动位置返回；全站公告条与 `/sitemap.xml` 读取后台 CMS | `localhost:3000`, `wechat_pay_test.go`, `recommendation_test.go`, `router_course_learning_test.go`, `router_reading_progress_test.go`, `search_index_test.go` |
| 数据库与恢复 | 身份、内容/编辑器/媒体、AI/计费、社区/CMS/教育、视频、邀请风控、活动报名与赛事、标签、用户事件、退款/积分/功能开关/素材收藏、机构模板/展映/套餐/导出任务；机构关联表强制 RLS；PostgreSQL 异步 Worker 任务表；版本化状态快照与重启恢复；`cmd/backup` 物理备份/恢复、校验、安全解包、对象存储签名 URL 上传下载 | `cmd/migrate`, `cmd/backup`, `persistence_db_test.go`, `backup_test.go`, `000028_tenant_force_rls.sql`, `000029_async_worker_tasks.sql` |
| 异步与渲染 | PostgreSQL 租约、过期回收、进程内或外部 Worker、终态重放、重试与死信。独立 Chromium 负责文档及画面，API 调用 FFmpeg 合成 MP4 | `cmd/worker`、`cmd/renderer`、`internal/platform/renderer`、`worker_postgres_test.go` |
| 限流风控 | 认证、刷新、公开读/写、上传、导出和生成任务分层限流；用户桶与 IP 桶分离，进程级全局 API 容量上限，过期桶自动清理；配置 `REDIS_URL` 后使用分布式原子计数桶，不可用时回退进程内桶 | `router_rate_limit_test.go`, `rate_limiter_test.go`, `redis_limiter_test.go` |
| 可观测性 | 结构化请求日志、`X-Trace-ID`、慢请求预警、5xx 错误日志、Prometheus 指标（任务状态/供应商/熔断/死信/队列/积分）、脱敏标签、可配置 5xx/慢请求告警 Webhook | `/metrics`, `metrics_test.go`, `router_metrics_test.go`, `alerts_test.go` |
| 用户处置 | 管理员可设置带到期时间的创作限流；生成、上传、导出实际拦截，阅读不受影响，到期自动恢复；限流/解除均通知用户并审计 | admin `/users`, `router_admin_user_rate_limit_test.go` |

## 2. 演示实现的边界

- PostgreSQL 已承接分域关系查询及部分直接事务写入。编辑器、内容、审核、管理员身份和部分机构操作有独立的命令与回执。其余写入仍使用兼容快照，迁移详情见 [数据库说明](../../db/README.md)。
- 正式文档导出使用结构化文档和 Chromium。缺少字体、素材或渲染失败会返回错误，详细入口见 [渲染器说明](../../renderer/README.md)。
- 默认演示环境不注入支付商户、短信/微信、对象存储、CDN、真实 AI 供应商和视频渲染凭据；
  演示闭环使用本地确定性生成、浏览器 TTS、本地合成音轨与模拟支付。微信支付、TTS、供应商审核、
  短信/微信 Webhook、SMTP、快递、对象存储、图片转码、AI 网关、Chromium renderer 与告警均可配置。
- `EXTERNAL_WORKER=true` 时 API 不再启动进程内任务执行器；`cmd/worker` 从 PostgreSQL 认领任务并通过
  内部凭证触发业务执行。`cmd/renderer` 独立监听渲染请求。两者上线前仍需按部署拓扑配置网络和密钥。
- 正式视频合成要求 API 配置 `FFMPEG_PATH`、配置本地或远程 Chromium 并启用 `export.video`。浏览器本地录制保留画面和字幕，文件只在当前设备保存。高级转场、小程序和平板 APP 仍延期。
- 发票交付登记和渠道通知状态分开记录。数据库可以恢复已登记回执，外部接收至本地回执持久化之间的中断仍取决于上游去重。税务开票、真实邮件、快递、归档与模型成本对账待渠道联调。
- 默认环境未注入儿童图片/音频/视频审核供应商凭据；本地严格策略、个人信息拦截与人工复核仍作为
  兜底，配置供应商后风险会自动回填并在儿童模式下执行阻断。
- 画布与个人音色已接入任务和积分流程。模型效果、录音删除和多媒体审核需复核真实供应商，主密钥轮换及账号恢复仍需开发。

## 3. 生产化前置条件

1. 用按领域拆分的 PostgreSQL repository 替换应用状态快照桥接，补齐多实例锁、事务和迁移数据回填。
2. 按部署拓扑启用 `EXTERNAL_WORKER`、`cmd/worker`、`cmd/renderer` 与认证/网络白名单。
3. 接入真实供应商前完成密钥管理、私网/白名单、限流、超时、熔断和成本核算。
4. 支付回调验签、幂等、退款和发票必须有渠道级集成测试。
5. 完成真实商户/供应商凭据下的支付、AI、审核、对象存储和渲染链路验收，并执行第三方渗透测试。
