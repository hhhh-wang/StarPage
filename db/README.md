# Database

- 数据库：PostgreSQL 16
- 迁移工具：goose
- 迁移目录：`db/migrations`
- 生成物、临时 SQL 和手工修改不进入版本控制

后续业务表按领域拆分迁移，禁止在一个超大迁移中一次性创建全部业务表。
