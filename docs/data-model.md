# 数据模型与权限

当前存储使用 SQLite，表结构由 `server/database.go` 自动创建并按 `user_version` 迁移。所有用户和邀请操作经由服务器 API 执行；客户端不直接连接数据库。

- `users`：服务器生成的内部用户 ID、唯一微信 OpenID 和创建时间。
- `spaces`：个人或情侣空间、创建者和时间。
- `space_members`：空间成员。数据库约束保证每个用户最多一个个人空间和一个情侣空间，每个情侣空间最多两名成员。
- `invites`：一次性邀请码、邀请人、状态、过期和接受时间。
- `sessions`：服务器会话 token 的 SHA-256 摘要、用户和过期时间。明文 token 只返回给当前小程序并保存在设备本地。
- `rate_limits`：按来源 IP 计数的分钟窗口限流状态。

## 身份与隐私

小程序通过 `wx.login` 获得一次性临时 code。服务器使用 AppID 和 AppSecret 调用微信 `jscode2session`，只保留 OpenID 用于识别用户；不会保存或返回微信 `session_key`。接口不接收客户端提交的 OpenID 或用户 ID 作为身份。

服务端会话有效期为 30 天，数据库只存 token 的 SHA-256 摘要。所有业务路由使用 Bearer token，并设置禁止缓存响应。微信凭证只能配置在服务器环境变量中。

## 邀请权限

邀请码由服务器生成 128 位随机值，有效 24 小时且只能消费一次。生成邀请、接受邀请与撤销邀请均在 `BEGIN IMMEDIATE` SQLite 事务中执行。数据库唯一约束和事务共同阻止一人加入多个情侣空间、空间出现第三名成员或邀请并发消费。

SQLite 部署为单机单实例；容器使用 named volume 持久化。需要多实例时迁移 PostgreSQL，并把限流存储迁移到 Redis。

## 业务内容 v4

`content` 按空间存储 records/todos/notes，成员读取权限、作者修改权限与 version 乐观锁由 API 事务验证。详见 [首版业务规则](content-v1.md)。
