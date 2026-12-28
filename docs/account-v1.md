# 已被用户名密码入口替代（保留邮箱接口兼容说明）

当前普通用户入口见 [用户名密码账号](password-accounts.md)，不再依赖 SMTP。以下为 1.2.0 邮箱流程历史设计。

# 邮箱账号与固定部署入口（1.2.0）

iOS 新安装默认显示“注册/登录”切换，不要求先微信绑定，也不显示 API 地址编辑。新邮箱验证注册时，原子创建内部 user_id、个人空间、邮箱身份和会话；已有邮箱验证后进入原账号，不重复创建或自动合并微信账号。原微信登录和邮箱绑定保留，已绑定邮箱继续使用原 user_id 和空间。

新增 POST `/api/auth/email/register/request` 与 `/api/auth/email/register`，输入同原邮箱登录。register/login/bind 用途隔离，bind 还绑定当前 user_id；10 分钟过期、5 次错误上限、原子消费、邮箱/IP 限流保留。注册与登录请求不在响应暴露邮箱是否存在；SMTP 未配置明确返回 503。

SQLite v5 将 users.openid 改为可空唯一列：邮箱用户为 NULL，绝不伪造 OpenID，微信用户保留原值。迁移仅在启动接收请求之前，事务重建 users 并保留所有 ID 和引用；提交前执行 foreign_key_check，迁移后恢复 foreign_keys=ON。原空间、内容、会话和身份保留。

API 根地址由部署配置提供：iOS 从 Xcode `OURPLACE_API_BASE_URL` 构建设置注入 `Info.plist` 的 `APIBaseURL`，小程序从 `miniprogram/config/env.js` 读取。仓库中的 `https://api.example.com` 只是配置示例，部署者需替换为实际 HTTPS 地址；应用未全局放开 ATS，正式微信合法域名也需在平台后台登记。

会话仍保存在 Keychain，启动/前台恢复、过期及 401 返回账号页、正常退出撤销会话；旧服务地址会话不会转发到新地址。保留中文入口、冷却、错误、加载和邮箱/空间状态。

## 尚需真实配置

SMTP 配置项为 `SMTP_HOST`、`SMTP_FROM`、`EMAIL_CODE_SECRET`，需要认证时还需 `SMTP_USERNAME`/`SMTP_PASSWORD`，`SMTP_PORT` 默认 465 隐式 TLS。只在服务端 `.env` 安全配置，不提交 Git 或在聊天发密码。未配置 SMTP 时邮箱验证码流程不可用；微信登录另需 `WECHAT_APP_ID`/`WECHAT_APP_SECRET`。

测试区分：handler 回归覆盖新注册、已有/微信邮箱原身份、用途隔离、重放、过期、5 次错误与并发原子消费；实际备份副本随机 loopback HTTP 测试使用假微信兑换与内存邮件。真实服务不能用这些模拟器或手工会话绕过认证。
