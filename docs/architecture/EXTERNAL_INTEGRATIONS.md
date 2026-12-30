# 外部集成边界

本文记录 StarPage 可配置外部服务的接口边界。所有地址和凭据只从服务端环境变量读取，生产环境
必须使用 HTTPS、独立密钥和网络白名单。

## 对象存储代理

配置：

- `OBJECT_STORAGE_BROKER_URL`
- `OBJECT_STORAGE_BROKER_TOKEN`

接口：

- `POST /v1/direct-uploads`：请求对象键、文件名、MIME、大小、用户/租户；返回
  `uploadUrl`、`method`、`headers`、`expiresAt`。前端直接上传到对象存储。
- `GET /v1/objects?key=...`：服务端按对象键读取已上传文件，用于审核、缩略图和公开内容代理。
- `DELETE /v1/objects?key=...`：素材删除、隐私匿名化或审核阻断时清理对象。

## AI 网关

配置：

- `AI_GATEWAY_URL`
- `AI_GATEWAY_TOKEN`
- `AI_UPSTREAM_PRIVATE_HOSTS`：需要内部模型服务时使用逗号分隔的准确主机名或 IP；默认不允许私网/本机上游，不支持通配符、URL 或端口形式

接口：`POST /v1/generate`

请求包含 `capability`、`prompt`、`provider`、`model`、`workId`、`parameters`，并可携带 `jobId` 和 `requestId`。`X-Request-ID` 传递原任务请求，`Idempotency-Key` 按任务和输入生成。网关需按键重放同一结果。按能力返回非空 `text`、`story`、有效 `shots` 或 `images/imageUrl`。空对象、与能力不符的结果和无效地址都计入上游失败。支持本地生成的普通任务可以降级，供应商观测仍记录失败。

涂鸦、消除、重绘和扩图提交本人的图片素材地址。服务端校验文件和尺寸，执行时把原图写入 `parameters.referenceBase64` 和 `referenceMimeType`。除涂鸦外另附 `maskBase64` 和 `maskMimeType`，区域图使用同尺寸 PNG，白色修改，黑色保留。扩图时原图已补齐透明边缘。返回 1、2 或 4 张结果图，取决于选择的数量。任务历史只保留素材引用。非生产环境未配置网关时提供免费本地预览。生产环境缺少通道时拒绝提交，已配置通道的画布任务失败后按重试及积分释放流程处理。

网关 JSON 可返回非负整数 `costMicros` 或 `usage.costMicros`，单位为人民币微元，顶层值优先。显式 0 表示上游回传零费用。成功响应缺少有效金额时使用执行计划中的模型估价。每次尝试区分 `reported`、`estimated`、`local` 和 `fallback`，同一任务合计含多个来源时为 `mixed`。费用与用户积分分开统计，渠道账单仍需独立核对。

## TTS

配置：

- `TTS_PROVIDER_URL`
- `TTS_PROVIDER_TOKEN`

接口：`POST TTS_PROVIDER_URL`，请求 `text`、`voice`、`speed`、`format`。响应可直接是
`audio/wav`、`audio/mpeg`、`audio/mp4`，也可为 `{ "audioBase64", "mimeType" }`。 JSON 沿用网关费用字段，二进制音频可通过 `X-Cost-Micros` 回传同单位费用。

TTS 同样使用上述私网主机白名单和禁止跨来源重定向的客户端，附带原请求 ID 与输入去重键。未提供 MIME 的旧 JSON 音频按 WAV 保持兼容，不支持的 MIME 和损坏 base64 拒绝。网络等待不占用应用共享锁。

## 个人音色

在服务端配置 `VOICE_CLONE_PROVIDER_URL`、`VOICE_CLONE_PROVIDER_TOKEN` 及可识别同一音色的 TTS 通道。生产使用 HTTPS，沿用 `AI_UPSTREAM_PRIVATE_HOSTS`。客户端通过 `GET /api/v1/voice-clones` 获取开放状态、协议与本人音色。录音需主动同意，使用 16 kHz、16 位单声道 PCM WAV，时长 5 至 30 秒。未成年人还需有效的声音授权、数据处理同意和允许录音的学校策略。

服务端向克隆地址发送带 Bearer 凭据的 JSON POST。两种动作都带 `action`、`jobId`、`requestId`、`X-Request-ID` 和按动作及任务区分的 `Idempotency-Key`。

- `clone` 另含 `agreementVersion`、`mimeType`、`audioBase64`。成功应返回 `voiceId`，费用可填 `costMicros`。个人音色的合成必须返回有效音频。
- `revoke` 在已有回执时另含 `voiceId`。供应商须支持仅按原任务 ID 撤销，包括取消后迟到的结果。HTTP 2xx 确认删除。撤销先在平台停用，后台保留重试进度。更换地址时只向原克隆通道发送清理请求。

原始录音使用私有临时文件。终态清理失败时后台重试，授权版本和操作凭据随业务状态保存。音色目录只向本人提供站内标识，协议、监护授权或通道变化后重新判断可用性。

## 账号验证码

配置 `SMS_PROVIDER_URL`、`SMS_PROVIDER_TOKEN` 和各 API 实例一致的 `SESSION_SECRET`。生产使用 HTTPS，内部短信服务按需配置 `NOTIFICATION_UPSTREAM_PRIVATE_HOSTS`。服务端以 5 秒超时发送 JSON POST，携带 Bearer 凭据、`X-Request-ID` 和 `Idempotency-Key`。请求体含 `phone`、`purpose`、`code`、`expiresIn`、`requestId`、`idempotencyKey`。用途取 `login`、`reset` 或 `guardian_consent`。通道应按键去重，返回 2xx 和 `{"accepted":true}`，若附带 `requestId` 则需与请求一致。

同一手机号和用途限制 60 秒内一次，验证码有效 5 分钟，最多错误 5 次，只能消费一次。请求去重窗口为 15 分钟。HTTP 503、业务码 `1504` 时保留原键核对，`1505` 表示服务暂不可用。开发和测试环境在两项通道配置均为空时仅首次发送返回随机 `devCode`。

## 运营通知

运营短信、微信通知通过独立 Webhook 发送。微信扫码登录与绑定另需开放平台接入。

配置为 `SMS_WEBHOOK_URL` / `SMS_WEBHOOK_TOKEN`、`WECHAT_WEBHOOK_URL` / `WECHAT_WEBHOOK_TOKEN`，
以及 `SMTP_ADDR` / `SMTP_USERNAME` / `SMTP_PASSWORD` / `SMTP_FROM`。
`NOTIFICATION_UPSTREAM_PRIVATE_HOSTS` 仅在确需内部通道时提供准确主机名或 IP，默认拒绝本机和私网；
不支持 URL、端口和通配符。HTTP 地址拒绝内嵌凭据、查询参数和跨来源重定向，生产通道使用 HTTPS。

运营消息先与站内通知、发送记录和兼容业务状态一起写入 Outbox，提交后认领。短信/微信请求传递
`X-Request-ID`、`Idempotency-Key`，正文包含相同的 `requestId` / `idempotencyKey`，重试不重建这些值。
通道应按去重标识返回原结果；其响应丢失时仍可能再收到同一请求。SMTP 使用稳定 Message-ID、TLS、
截止时间与取消，DATA 的成功响应表示已接收，QUIT 断线不改变已确认结果；SMTP 不保证业务去重。

最终状态区分等待、已交付、失败和跳过。收件账号在认领时重新核对，停用或缺少地址不伪记为送达；
错误记录不携带供应商响应正文、地址或凭据。旧发送历史没有外部投递证据时不推测送达结果。
### 发票与后台导出

PostgreSQL 模式下，发票交付登记和后台导出任务随业务事务写入投递队列，API 提交后认领。每次租约 2 分钟，最多尝试外部提交 5 次。已记录回执的任务恢复时直接确认业务结果。若上游已经接收而本地回执仍未写入，重试去重取决于通道实现。

- 发票邮件使用 SMTP，快递使用 `EXPRESS_WEBHOOK_URL` 和 `EXPRESS_WEBHOOK_TOKEN`。同一交付使用稳定的 `invoice.delivery.<发票 ID>`。交付登记时间与通知状态分别保存，通知为 `pending`、`sent`、`failed` 或 `skipped`。渠道接受通知和税务系统开票需要分别核验。
- `EXPORT_ARCHIVE_URL` 启用后台 CSV 归档，可选 `EXPORT_ARCHIVE_TOKEN`。归档服务以 multipart 接收 `jobId`、`table` 和 `file`。使用任务 ID 作为 `Idempotency-Key` 和 `X-Request-ID`。重试读取同一份已保存且校验通过的 CSV。内网服务按 `NOTIFICATION_UPSTREAM_PRIVATE_HOSTS` 配置。
- 归档成功需返回 2xx，提供 JSON 的 `url` 或响应头 `Location`。生产地址要求 HTTPS，地址中禁止凭据、查询参数和片段。后台下载还会校验操作权限、产物完整性与有效期。

## 内容审核

配置：

- `MODERATION_PROVIDER_URL`
- `MODERATION_PROVIDER_TOKEN`

接口：`POST MODERATION_PROVIDER_URL`，请求包含 `kind`、文本或 base64 内容、文件名和 MIME；
响应 `{ "risk": "low|medium|high|blocked", "reason": "..." }`。

## 图片转码与 CDN

配置：

- `IMAGE_TRANSCODER_URL`
- `IMAGE_TRANSCODER_TOKEN`
- `ASSET_CDN_BASE_URL`

转码接口接收 JPEG 请求体，返回 `image/webp`、`image/avif` 或 `image/jpeg`。CDN 地址用于改写
`/api/public/v1/` 下的公开素材 URL。

## 独立 Worker

API：

- `EXTERNAL_WORKER=true`
- `WORKER_TOKEN`

Worker：

- `DATABASE_URL`
- `DATABASE_SCHEMA`
- `WORKER_TOKEN`
- `WORKER_API_URL`

Worker 从 `async_worker_tasks` 认领任务，使用 `X-Worker-Token` 及该次认领返回的 `X-Worker-Lease` 调用
`POST /internal/jobs/{jobID}/process`。同租约重复开始、过期认领和迟到结果拒绝；终态重放不会重复结算。重试耗尽或队列载荷错误通过 `POST /internal/jobs/{jobID}/fail` 先确认业务失败及积分释放，再结束队列；API 不可达时保留重排。数据库模式的本地 Worker 使用相同队列和直接处理端口，不启动额外 HTTP 服务。

供应商容量由认领事务按有效租约核算。满载时保留原预扣，队列可继续认领其他通道的任务。重试、执行前路由变化和过期接管需要重新核对当前通道。独立发布审核与导出使用各自的执行路径。

## Chromium Renderer

- `RENDERER_URL` / `RENDERER_TOKEN`：API 侧配置。
- `RENDERER_UPSTREAM_PRIVATE_HOSTS`：显式允许内部 renderer 地址，默认拒绝本机和私网。
- `RENDERER_ADDR` / `RENDERER_TOKEN` / `CHROME_PATH`：renderer 进程配置。
- `RENDERER_NODE_PATH` / `RENDERER_WORKER_PATH`：本地 Worker 的 Node 和 `renderer/src/render-document.mjs` 路径。
- `RENDERER_FONT_DIRECTORY`：可选字体目录，以 `manifest.json` 将字体名称映射到目录内文件，供浏览器和服务端作品字体一致性配置使用。

接口：`POST /render/document` 返回逐页 PNG 及需要的 PDF；`POST /render/pdf` 保留 PDF 响应入口。输入是版本化结构化文档、导出选项和已经读取的素材，拒绝原 HTML 请求；renderer 不持有用户认证或计费状态。缺失作品字体、损坏图片、尺寸或输出不完整时返回失败，不能静默使用简化 PDF 声称成功。原请求 ID 与任务去重标识随内部调用传递，输出必须通过页数、顺序和尺寸校验后才提交产物。

## 视频合成

API 进程配置 `FFMPEG_PATH`，配合本地 Chromium 或 `RENDERER_URL`。平台开关 `export.video` 决定可用范围。独立 Worker 负责认领和回调，FFmpeg 由 API 执行。导出执行限时 120 秒，内部处理请求、写响应及 Worker 客户端的等待时限依次为 150、155、160 秒。

工作台经 `GET /api/v1/works/{workID}/video/export-options` 读取可用方式和本人已审核音轨。正式合成向 `POST /api/v1/exports` 提交 `format=mp4`、项目版本、请求标识、分辨率和所选音轨 ID。兼容录制需要新版客户端提交完成回执。环境配置、限制和回归入口见[渲染器说明](../../renderer/README.md)。

## 微信支付

配置：

- `WECHAT_PAY_MCH_ID`
- `WECHAT_PAY_APP_ID`
- `WECHAT_PAY_SERIAL_NO`
- `WECHAT_PAY_PRIVATE_KEY_PEM`
- `WECHAT_PAY_API_V3_KEY`
- `WECHAT_PAY_PLATFORM_CERT_PEM`
- `WECHAT_PAY_NOTIFY_URL`

回调：`POST /webhooks/wechat-pay`。服务端验证 5 分钟时间窗和平台证书签名，使用 AES-256-GCM
解密交易，再校验商户、应用、金额、币种和交易状态，按交易号幂等结算。

## 备份对象存储

`cmd/backup` 可对物理备份执行 HTTPS 签名 URL 上传与下载：

- `-upload-url` / `-upload-token`
- `-download-url` / `-download-token`

归档包含数据库 dump、上传目录、脱敏配置和 SHA-256 校验；恢复要求 `-confirm RESTORE`。
