# 用户名密码账号（1.3.0）

当前普通 iOS 入口为用户名+密码注册/登录，注册另有确认密码，不依赖邮件、验证码或 SMTP。用户名去除首尾空白并统一小写，3–32 个 ASCII 字符，以字母开头，其余为字母、数字、下划线；密码严格为 12–72 UTF-8 字节，不截断、不 trim、不允许 NUL。中文通常每字 3 字节，界面明确说明。注册后即建立个人空间并登录。

接口：POST `/api/auth/password/register`、`/login`、`/bind`。JSON 为 username/password，register 和 bind 还需 confirmation。注册原子创建 users（openid NULL）、个人空间、成员、password_accounts 与 session；用户名唯一和每人一个密码身份由数据库约束。登录失败对不存在与错误密码均为 401 同一提示，并对不存在用户名执行相同成本的虚拟哈希比较。注册重复返回 409，不创建孤立用户，不合并账号。bind 必须已有有效 Bearer 会话，仅给当前身份设置用户名密码，保留其微信/邮箱和所有空间；不覆盖已设置的身份。

使用 `golang.org/x/crypto v0.46.0` bcrypt，cost=12，库为每个密码生成随机盐，数据库仅保存 bcrypt hash。没有自造密码算法、明文/可逆密码存储、静默截断、密码日志或网络上传凭据。每 IP 20 次/分钟、每规范用户名 8 次/5分钟，复用持久限流；最多 2 个并行 bcrypt 工作，超出返回 503，认证请求体上限 4KiB。参数依据 [Go bcrypt 文档](https://pkg.go.dev/golang.org/x/crypto/bcrypt) 和 [OWASP Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)（bcrypt至少cost10、最大72字节），不引入额外密码找回/修改功能。

SQLite v6 新增 password_accounts；既有微信/邮箱 user_id、内容与会话不变，不伪造 OpenID。原邮箱接口保留兼容，普通用户名密码登录无需 SMTP；已登录旧账号可在个人空间“设置用户名与密码”绑定。新装而无可用旧身份认证凭据时，不允许凭一个用户名认领或合并旧账号。

API 地址由部署配置提供，并在构建时通过 `OURPLACE_API_BASE_URL` 注入 iOS 包；仓库默认的 `https://api.example.com` 仅为示例。应用不提供普通用户编辑地址入口，也未全局放开 ATS。Keychain 会话、启动恢复、过期返回登录、退出和账号状态延续。

App 图标为项目原创 SVG（房屋+两人+心形），温和奶油/灰绿/玫瑰色，不仿品牌。原图 `ios/artwork/our-place-icon.svg`，使用独立临时 Python 图形库渲染，1024主图与18个iPhone/iPad/marketing槽位均为RGB PNG，无alpha或透明元数据。`Assets.xcassets` 已接入资源阶段，`ASSETCATALOG_COMPILER_APPICON_NAME=AppIcon`；工程生成器保留引用。工具脚本为 `ios/scripts/render-icon.py`，构建不依赖渲染库，只使用提交的 PNG。

项目使用 Go 1.25.5 或兼容版本，密码哈希与认证行为由 Go、Swift 和 HTTP 回归覆盖。部署者应使用自己的 HTTPS 域名完成配置后，再执行注册、登录、会话恢复和真机验收。
