# 项目结构说明

## 目录原则

- 根目录是唯一代码入口，不再建立互相独立的 `frontend/`、`backend/`。
- Go 业务代码放在根目录的 `cmd/`、`internal/`。
- 前端代码统一放在 `web/`，但按应用拆分，避免管理端和用户端共享权限边界。
- `renderer/` 提供 Chromium 页面渲染脚本，`internal/platform/renderer/` 负责本地或远程渲染和 FFmpeg 合成。队列通过 API 执行导出。
- 文档、迁移、OpenAPI 契约和部署文件保持在根目录，便于统一版本管理。

## 应用划分

| 应用 | 路径 | 目标 |
|---|---|---|
| 公共站 | `web/apps/site` | SEO、广场、阅读、博客、会员、教育公开页 |
| 创作台 | `web/apps/studio` | 工作台、绘本、视频、卡牌、AI 工具 |
| 平台后台 | `web/apps/admin` | 审核、财务、模型、CMS、用户和系统管理 |
| 机构后台 | `web/apps/org-admin` | 学校/机构师生、课程、配额和学情，独立构建与独立令牌 |

## 后端进程与执行入口

| 进程或能力 | 入口 | 职责 |
|---|---|---|
| API | `cmd/api` | HTTP API、认证、查询与业务执行；`EXTERNAL_WORKER=true` 时关闭进程内 AI 任务执行器 |
| Worker | `cmd/worker` | 从 PostgreSQL 任务表认领任务，通过内部鉴权调用 API 执行业务；支持租约、重试和死信 |
| Renderer | `cmd/renderer` | 结构化文档、素材及字体校验，Chromium 逐页 PNG 和 PDF 渲染 |
| 视频合成 | `internal/video/render.go`、`internal/app/video_export.go`、`internal/platform/renderer/video.go` | 冻结视频项目与音轨引用，渲染画面后由 API 调用 FFmpeg 生成 MP4 |
| 提交后投递 | `internal/app/dispatch.go`、`internal/platform/database/business_dispatch.go` | 发票通知和后台 CSV 生成、归档、回执恢复 |
| Backup | `cmd/backup` | `pg_dump`/`pg_restore`、上传目录归档、校验和可选对象存储签名 URL 传输 |
| Migration | `cmd/migrate` | 按领域执行 `db/migrations`，记录 `schema_migrations` |

## 开发边界

- 启用 `EXTERNAL_WORKER=true` 后，外部 Worker 通过租约认领任务，API 通过内部请求执行本次业务步骤和结算。
- Worker 不直接暴露公网 HTTP。
- Renderer 只接受内部鉴权请求，不持有用户会话、计费或业务数据。
- 管理后台 API 与用户 API 分路由、分权限、分日志。
- 机构后台 API 必须带租户上下文，所有查询自动按 `organization_id` 约束。
- 公开阅读页只读已发布快照，不读草稿表。

补充说明：

- `web/apps/org-admin` 现已具备可运行的 Vite 应用，本地端口 `5182`。
- PostgreSQL 的关系仓储、直接命令和兼容快照共同运行。最新边界见 [代码地图](CODE_MAP.md) 与 [数据库迁移说明](../../db/README.md)。

以下是迁移引入时的历史记录。当前角色库、机构教学操作、管理员会话和任务尝试等的关系表覆盖范围见[后端重构记录](BACKEND_REFACTOR.md)及[迁移说明](../../db/README.md)。

## 角色来源数据

- `book_characters.source_library_id` 由迁移 `000030_character_library_source.sql` 添加，对应 `content.Character.SourceLibraryID` / Web `Character.sourceLibraryId`。
- 空字符串保留旧数据兼容性；新复用角色记录来源，`(work_id, source_library_id)` 的非空唯一索引确保同一作品最多复用一次同一来源。
- 该阶段运行以 `application_state` 快照存储该字段；关系表约束供领域仓储迁移使用。临时表中已验证 Up/Down、旧行默认值和唯一性，业务 schema 未在本轮直接迁移。

## 购买请求标识

- `billing.Order.IdempotencyKey` / Web `Order.idempotencyKey` 对应迁移 `000004_ai_billing.sql` 已预留的 `orders.idempotency_key`（可空、全局唯一）。本轮不新增表或修改约束。
- 新 Studio 购买发送 UUID；同一标识、同一用户且参数相同返回原订单，参数改变或跨用户标识冲突返回 409。旧客户端不传标识时保留原有行为。
- 该阶段字段通过 `application_state` JSON 保存并恢复；测试覆盖实际应用快照提交失败后重放及后续成功保存。领域表唯一约束尚未参与运行中的订单写入，多实例幂等与 PostgreSQL 事务仍待仓储迁移。

## 学生课程与提交记录

- 当前 `education.Course.SchoolID` 对应运行模型中的机构 ID；公共课程为空。学生入口通过用户机构、有效学生成员和同机构班级的 `CourseIDs` 校验校本课程权限，公共入口不返回校本内容。
- `StudentCourseView`、班级/课程显示名称是查询响应模型，不新增持久字段。提交的可选 `expectedSubmittedAt` 直接比较原记录 `SubmittedAt`，沿用既有 `(assignment_id, student_id)` 唯一关系，无新增迁移。
- 该阶段运行状态存于聚合快照；领域关系表的学校/机构字段映射、`submissions` 的 graded/reviewed 命名与评论字段映射，仍需在完整教育仓储迁移时统一，不把本组访问控制当成数据库仓储迁移已完成。

## 活动参赛审核备注

- `cms.ActivitySubmission.ReviewNote` / Web `reviewNote` 与作者 `note` 独立，迁移 `000031_activity_submission_review_note.sql` 为 `activity_submissions` 增加非空文本 `review_note`，旧行默认空字符串。
- 旧实现曾把审核意见覆盖到作者说明中，无法可靠区分旧数据来源，因此本迁移不推断或改写历史 note；后续新审核只更新 review_note。
- 该阶段运行以 `application_state` 保存字段；迁移已在 PostgreSQL 16 临时表事务中验证 Up、默认值、作者说明保留与 Down，并回滚。未对业务 schema 执行迁移；领域表接入仍需后续仓储工作。

## 教育咨询请求标识

- `education.Consultation.RequestKey` / JSON `requestKey` 记录同一次咨询请求的唯一标识；旧客户端不传时保留原行为，Site 新表单提交 UUID。完整规范化输入相同才可重放，键相同内容不同返回冲突。
- 迁移 `000032_consultation_request_key.sql` 增加 `consultations.request_key` 文本列（默认空）及非空部分唯一索引，旧记录允许保留空键。已在 PostgreSQL 16 临时表事务验证 Up、旧记录默认值、重复键拒绝与 Down 后回滚。
- 该阶段由 `application_state` 聚合快照持久化该字段，已覆盖真实快照存储故障后重放；未直接迁移业务 schema，领域表事务与多进程去重仍待仓储改造。

## 管理员账号版本

- `identity.Admin.SessionVersion` / JSON `sessionVersion` 对应迁移 `000033_admin_session_version.sql` 的 `admin_users.session_version`，默认 0，约束为非负 bigint。账号密码、角色、状态或验证码设置变化时递增，访问和刷新令牌的 `sv` 必须与当前账号一致。
- 旧快照与旧令牌没有该字段时默认 0；账号发生敏感变更后，旧访问及刷新令牌均不能继续使用，即使停用后恢复或重新载入快照。应用测试覆盖实际序列化、持久化及重建服务后的验证。
- `identity.Admin.UpdatedAt` / `updatedAt` 对应既有 `admin_users.updated_at`，是账号资料变更版本，不随登录改变；客户端原样回传 `expectedUpdatedAt` 进行乐观校验。旧快照中该时间为零值，首次修改后获得单调递增时间。
- 本轮迁移在 PostgreSQL 16 临时表事务验证旧记录默认值、负值拒绝和 Up/Down 后回滚；未直接更改业务表。当时通过聚合快照持久化，多实例即时失效与领域仓储事务未在本轮实现。

## 管理员任务重试标识

- `ai.Job.RetryOf`、`RetryRequestKey`、`RetryAdminID` 对应迁移 `000034_admin_job_retry.sql` 的 `generation_jobs.retry_of`、`retry_request_key`、`retry_admin_id`；旧任务默认空字符串，不推测历史重试关系。非空请求标识有全局唯一索引。
- 新后台重试在同一次应用写锁中查询原标识、核对费用、预扣并创建任务，重复请求返回首次任务。字段进入真实应用快照，已验证提交故障后原请求重放和快照恢复不重复扣费；当时关系表唯一索引尚未参与运行写入，不能宣称多进程数据库幂等已完成。
- PostgreSQL 临时表事务已验证 Up、旧记录默认值、重复标识拒绝及 Down，随后回滚；本轮没有直接迁移业务表。请求标识不包含密码或供应商密钥。
