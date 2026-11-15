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

请求包含 `capability`、`prompt`、`provider`、`model`、`workId`、`parameters`，并可携带 `jobId` / `requestId`。`X-Request-ID` 传递原任务请求，`Idempotency-Key` 按任务和输入生成；网关需支持该键的重放协议。响应按能力提供
`text`、`story/synopsis/moral/characters/shots` 或 `images/imageUrl`。未配置网关的本地演示可以使用确定性生成器；
已配置网关的请求失败按任务重试/失败路径处理并释放原预扣，不能将失败上游伪记为生成成功。

## TTS

配置：

- `TTS_PROVIDER_URL`
- `TTS_PROVIDER_TOKEN`

接口：`POST TTS_PROVIDER_URL`，请求 `text`、`voice`、`speed`、`format`。响应可直接是
`audio/wav`、`audio/mpeg`、`audio/mp4`，也可为 `{ "audioBase64", "mimeType" }`。

TTS 同样使用上述私网主机白名单和禁止跨来源重定向的客户端，附带原请求 ID 与输入去重键。未提供 MIME 的旧 JSON 音频按 WAV 保持兼容，不支持的 MIME 和损坏 base64 拒绝。网络等待不占用应用共享锁。

## 运营通知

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
当前 Outbox 覆盖运营群发通知，发票交付和导出归档的全部外部提交边界仍待完成。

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

## Chromium Renderer

- `RENDERER_URL` / `RENDERER_TOKEN`：API 侧配置。
- `RENDERER_UPSTREAM_PRIVATE_HOSTS`：显式允许内部 renderer 地址，默认拒绝本机和私网。
- `RENDERER_ADDR` / `RENDERER_TOKEN` / `CHROME_PATH`：renderer 进程配置。
- `RENDERER_NODE_PATH` / `RENDERER_WORKER_PATH`：本地 Worker 的 Node 和 `renderer/src/render-document.mjs` 路径。
- `RENDERER_FONT_DIRECTORY`：可选字体目录，以 `manifest.json` 将字体名称映射到目录内文件，供浏览器和服务端作品字体一致性配置使用。

接口：`POST /render/document` 返回逐页 PNG 及需要的 PDF；`POST /render/pdf` 保留 PDF 响应入口。输入是版本化结构化文档、导出选项和已经读取的素材，拒绝原 HTML 请求；renderer 不持有用户认证或计费状态。缺失作品字体、损坏图片、尺寸或输出不完整时返回失败，不能静默使用简化 PDF 声称成功。原请求 ID 与任务去重标识随内部调用传递，输出必须通过页数、顺序和尺寸校验后才提交产物。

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
