# Deployment Notes

- 生产部署建议拆分为 `api`、`worker`、`renderer`、`site`、`studio`、`admin`。
- `admin` 使用独立域名或子域，并增加 IP 白名单、2FA 和独立审计。
- `site` 可使用 Nuxt SSR，静态资源走 CDN。
- 对象存储使用腾讯云 COS，私有桶通过签名 URL 下发。
- 所有服务必须通过健康检查和请求 ID 追踪。
