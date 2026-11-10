# 机构后台

学校/机构后台的独立 Web 应用，使用自己的登录态存储与租户令牌。

- 前端路径：`web/apps/org-admin`
- 本地端口：`5182`
- API 前缀：`/api/org/v1`
- 后端模块：`internal/app`（机构用例），领域模型位于 `internal/identity`、`internal/education`
- 页面：机构概览、教师与学生、课程与班级、校内作品、积分与配额、设置与审计
- 演示账号：学校编码 `XHXX`，账号 `orgadmin`，密码 `Org@2026`

机构查询必须由服务端从令牌读取 `organization_id`，禁止信任 URL 中的租户参数。
