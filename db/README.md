# Database

- 数据库：PostgreSQL 16（本地验证集群可使用 PostgreSQL 17 兼容运行）
- 迁移入口：`cmd/migrate`
- 迁移目录：`db/migrations`
- 兼容标记：`-- +goose Up` / `-- +goose Down`
- 生成物、临时 SQL 和手工修改不进入版本控制

迁移按领域拆分：

- `000001_enable_extensions.sql`：扩展
- `000002_identity.sql`：用户、管理员、机构、会话、通知
- `000003_content_editor_media.sql`：作品、绘本、编辑器、版本、媒体
- `000004_ai_billing.sql`：AI 供应商、任务、积分账本、套餐、订单、发票
- `000005_community_cms_admin_education.sql`：发布快照、社区、CMS、审计、教育、租户配额
- `000006_application_state.sql`：版本化应用状态快照（重启恢复过渡层）
- `000007_video.sql`：视频项目、镜头与导出权益记录
- `000008_account_lifecycle.sql`：账号注销冷静期与处理记录
- `000009_guardian_consents.sql`：儿童监护授权、作用域与撤销记录
- `000010_asset_moderation.sql`：上传素材人工审核、风险、结论与审核人记录
- `000011_cards.sql`：卡牌主题、套组、双面卡牌定义
- `000012_notary_records.sql`：作品发布快照数字存证、哈希与签名记录
- `000013_print_orders.sql`：实体书印刷规格、收货地址、订单、生产与物流
- `000014_admin_management.sql`：管理员账号角色扩展与管理权限
- `000015_invite_risk_activity_signup_review.sql`：邀请设备/IP/风险与审核字段，活动报名姓名、备注与更新时间
- `000016_invoice_delivery_void.sql`：发票邮件/快递交付、运单号、作废原因与时间
- `000017_feature_flag_targeting.sql`：功能开关租户白名单与环境白名单
- `000018_asset_favorites.sql`：图片/视频素材独立收藏
- `000019_org_templates.sql`：机构教学内容模板、状态、标签与复用次数
- `000020_org_plan_binding.sql`：机构套餐、套餐名称与到期时间
- `000021_refund_multilevel.sql`：退款申请/初审/复核字段与订单状态约束
- `000022_admin_export_jobs.sql`：后台异步导出任务、状态、产物与失败信息
- `000023_point_expiry_lots.sql`：积分批次、剩余额度与即将到期提示
- `000024_activity_competitions.sql`：赛事征稿、参赛作品审核与多评委评分
- `000025_user_activity_events.sql`：登录、阅读、互动、创作、生成、发布与付费活动事件
- `000026_tag_taxonomy.sql`：平台标签分类、颜色、启停与排序
- `000027_org_exhibitions.sql`：机构跨班展映、作品引用、档期与发布状态
- `000028_tenant_force_rls.sql`：机构相关表与课程/班级/提交关联表启用强制行级安全策略，租户 ID 只从 `app.organization_id` 会话变量读取
- `000029_async_worker_tasks.sql`：独立 Worker 的任务租约、重试、状态与心跳字段

过渡期说明：`application_state` 快照目前还承载角色/卡牌主题版本、课程与阅读进度、
优惠券与渠道分销、任务死信等新增领域状态；这些能力尚未切换到独立领域仓储，
因此当前快照与迁移中的规范化表需要同时保留，后续拆表时再补数据回填任务。

租户数据访问约束：

- 生产迁移角色与应用运行角色分离；应用角色必须为 `NOSUPERUSER NOBYPASSRLS`。
- 机构查询只能在事务内通过 `set_config('app.organization_id', <tenant>, true)` 设置租户上下文；
  Go 侧可使用 `internal/platform/database.WithTenant`。
- 超级管理员跨租户查询必须使用独立平台仓储，不得临时关闭 RLS 或复用机构连接。

执行：

```bash
DATABASE_URL="postgres://starpage:starpage_dev_password@localhost:5432/starpage?sslmode=disable" \
  go run ./cmd/migrate
```

验证某个迁移但不使用业务 schema：

```bash
go run ./cmd/migrate \
  -database-url "postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" \
  -schema starpage_validation
```

重复执行会跳过已记录文件。迁移文件必须可重放验证，但不允许在业务库手工修改后不补迁移。
