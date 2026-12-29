# 我们的空间

原生 SwiftUI iOS 客户端与微信小程序，共用 Go HTTP API + SQLite。支持用户名密码、微信与邮箱身份、双人邀请、情侣日常文字记录、个人待办和随手记、日期计算；iOS 2.3 提供独立个人/情侣空间、原生功能标签、插件管理、家庭物品、照片回忆、美食记录和私密经期记录。业务规则见 [首版功能说明](docs/content-v1.md)、[2.0设计说明](docs/redesign-v2.md) 与 [2.2功能说明](docs/plugins-memories-plan.md)。

## 目录

- `miniprogram/`：原生微信小程序，使用 `wx.login` 和 `wx.request`。
- `server/`：Go API、微信登录换取、SQLite 数据库和自动化测试。
- `ios/`：原生 SwiftUI iOS 客户端、可重建 Xcode 工程、构建与安装说明，见 [iOS 配置文档](ios/README.md)。
- `.github/workflows/ios.yml`：macOS 自动验证、无签名设备包与手动 Ad Hoc 打包。
- `compose.yaml`：单机 Docker 部署。
- `docs/data-model.md`：数据模型与权限边界。

## 本地运行

1. 在微信公众平台创建小程序并取得 AppID 与 AppSecret。AppSecret 只放服务器。
2. 在 `server/` 下复制 `.env.example` 为 `.env`。开发时可将 `APP_ENV` 设为 `development`；用户名密码注册登录不依赖微信或 SMTP，未配置微信凭证时仅微信登录接口提示缺少配置。
3. 在 `server/` 下运行 `go run .`。健康检查地址是 `http://127.0.0.1:3000/health`；SQLite 文件默认在 `server/data/our-space.sqlite`。
4. 开发者工具导入仓库根目录。复制 `miniprogram/config/env.js.example` 为本地配置文件并填入目标 API 地址；不要提交真实环境配置。真机调试时要使用手机可访问的地址。

## 微信配置和部署

微信正式环境要求 API 使用 HTTPS，且域名已加入小程序后台的 request 合法域名。将 `miniprogram/config/env.js` 中的示例地址替换为正式 HTTPS API 地址并重新上传小程序。建议 API 放在 Nginx/Caddy 等反向代理后面，应用只监听本机或私网；不要把 3000 端口直接暴露到公网。`Caddyfile.example` 是同机 Caddy 的配置起点。

复制根目录 `.env.example` 为 `.env`，填入微信凭证后，在根目录运行 `docker compose up -d --build`。Compose 将 API 绑定到本机 3000 端口，可由同机 HTTPS 反向代理转发。SQLite 放在持久化 Docker volume；定期做一致性备份。

此 SQLite 配置适合单机单实例。不要把 SQLite 放在 NFS/SMB 网络共享上或横向扩展多个容器。若后续需要多实例，应改用 PostgreSQL，并将限流也迁移到共享存储。

## 邮箱绑定与登录

当前 iOS 使用无需验证码的用户名密码注册登录；已登录的旧身份账号可在账户设置绑定用户名密码，保留原 user_id 和空间，见 [密码账号说明](docs/password-accounts.md)。邮箱认证 API 仍兼容已验证身份，不自动合并账号；微信用户仍可在小程序「个人空间 → 绑定邮箱」验证邮箱，每个账号绑定一个邮箱、每个邮箱只能绑定一个账号。已绑定邮箱出现在本人 API 响应的 `user.email` 字段中。真实邮件投递需另行配置 SMTP，不影响用户名密码入口。

在 Docker Compose 的根目录 `.env` 或本地运行用的 `server/.env` 中设置 `SMTP_HOST`、`SMTP_FROM` 和 `EMAIL_CODE_SECRET`。SMTP 使用隐式 TLS，端口默认 465。需要 SMTP 认证时，同时设置 `SMTP_USERNAME` 和 `SMTP_PASSWORD`。用 `openssl rand -hex 32` 生成独立的 `EMAIL_CODE_SECRET`。不配置邮箱时仍可使用微信登录。

## API

- `POST /api/auth/password/register`、`/api/auth/password/login`：用户名密码注册或登录；已认证的 `/api/auth/password/bind` 给当前账号绑定密码身份。
- `POST /api/auth/wechat`：接收 `wx.login` 临时 code，服务器调用微信 `jscode2session`，创建或读取用户与个人空间并发放 30 天会话。
- `POST /api/auth/email/bind/request`：已登录用户提交 `{"email":"name@example.com"}`，请求绑定验证码。
- `POST /api/auth/email/bind`：已登录用户提交 `{"email":"name@example.com","code":"012345"}`，验证并绑定。
- `POST /api/auth/email/login/request`：提交邮箱请求登录验证码，接口统一返回 202，只有已绑定邮箱会收到验证码。
- `POST /api/auth/email/login`：提交邮箱和验证码，获取当前设备的 30 天会话。
- `GET /api/me`：获取个人空间和情侣空间状态。
- `POST /api/invites`：生成 24 小时有效、32 位十六进制、一次性邀请码，30 秒冷却。
- `POST /api/invites/accept`：事务性消费邀请码并绑定两名成员。
- `DELETE /api/invites/current`：撤销当前用户的待处理邀请。
- `POST /api/auth/logout`：撤销当前会话。
- `GET /health`：健康检查。

除两种登录流程和健康检查以外的 API 要求 `Authorization: Bearer <session token>`。服务器只保存 token 的 SHA-256 摘要。微信 `session_key` 不会存入数据库或返回小程序。邮箱验证码为 6 位数字字符串，10 分钟内有效，最多可输错 5 次，验证成功后立即失效。

## 验证

进入 `server/` 后运行 `go test ./...`。测试用模拟微信响应，不需要 AppID、AppSecret 或开发者工具。

## 2.3 空间切换与插件管理

顶部「自己 / 我们」直接切换空间。个人和情侣空间均可在「功能库 → 插件管理」启停及排序。个人前三项、情侣前四项显示在底栏。每个成员单独设置入口，停用保留记录。页面与隐私默认见 [实现方案](docs/plugins-memories-plan.md)，v9 API、私有媒体目录、迁移和备份见 [运维说明](docs/plugins-memories-operations.md)。启用这些功能前需部署配套的 v9 服务并完成数据库与媒体目录备份。
