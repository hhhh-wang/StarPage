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

接口：`POST /v1/generate`

请求包含 `capability`、`prompt`、`provider`、`model`、`workId` 和 `parameters`。响应按能力提供
`text`、`story/synopsis/moral/characters/shots` 或 `images/imageUrl`。网关失败时任务使用本地
确定性生成器降级，并记录告警。

## TTS

配置：

- `TTS_PROVIDER_URL`
- `TTS_PROVIDER_TOKEN`

接口：`POST TTS_PROVIDER_URL`，请求 `text`、`voice`、`speed`、`format`。响应可直接是
`audio/wav`、`audio/mpeg`、`audio/mp4`，也可为 `{ "audioBase64", "mimeType" }`。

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

Worker 从 `async_worker_tasks` 认领任务，使用 `X-Worker-Token` 调用
`POST /internal/jobs/{jobID}/process`。任务租约过期后可重新认领，终态任务不会重复结算。

## Chromium Renderer

- `RENDERER_URL` / `RENDERER_TOKEN`：API 侧配置。
- `RENDERER_ADDR` / `RENDERER_TOKEN` / `CHROME_PATH`：renderer 进程配置。

接口：`POST /render/pdf`。renderer 不持有用户认证、计费或业务数据。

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
