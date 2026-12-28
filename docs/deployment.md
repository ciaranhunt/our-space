# 部署与配置

仓库只保留可公开的模板和示例值，不包含真实域名、NAS 路径、生产账号、数据库、签名证书或密钥。

## 后端

本地开发可使用 `server/.env.example`，Docker Compose 使用根目录 `.env.example`。复制为 `.env` 后再填写本地值，`.env` 已被 `.gitignore` 忽略。

主要配置项：

| 配置 | 说明 |
| --- | --- |
| `APP_ENV` | `production` 或 `development` |
| `HOST` / `PORT` | API 监听地址与端口 |
| `DATABASE_PATH` | SQLite 数据库路径 |
| `MEDIA_DIRECTORY` | 私有媒体目录，不能由 Web 静态公开 |
| `WECHAT_APP_ID` / `WECHAT_APP_SECRET` | 微信小程序登录凭证 |
| `SMTP_HOST` / `SMTP_FROM` / `EMAIL_CODE_SECRET` | 可选的邮箱验证码发送配置 |
| `SMTP_PORT` / `SMTP_USERNAME` / `SMTP_PASSWORD` | SMTP 端口与可选认证信息 |

`ops/ourplace-api.service` 是 systemd 模板，部署前必须替换 `@SERVICE_USER@`、`@APP_DIR@`、`@BIND_HOST@`、`@DATABASE_PATH@`、`@MEDIA_DIRECTORY@`、`@BINARY_PATH@` 和 `@DATA_DIR@`。生产环境建议只监听本机或私网地址，并放在 HTTPS 反向代理后面。

## iOS

`ios/scripts/generate-project.py` 读取 `OURPLACE_API_BASE_URL`，默认值为 `https://api.example.com`。仓库提交的 Xcode 工程也使用该示例值。

```sh
export OURPLACE_API_BASE_URL='https://api.example.com'
python3 ios/scripts/generate-project.py
bash ios/scripts/unsigned.sh
```

GitHub Actions 的 unsigned 和 Ad Hoc 任务从仓库/Environment Variable `OURPLACE_API_BASE_URL` 读取真实 HTTPS 地址。Ad Hoc 还需要 `IOS_CERTIFICATE_P12_BASE64`、`IOS_CERTIFICATE_PASSWORD`、`IOS_PROFILE_BASE64`、`IOS_TEAM_ID` 和 `IOS_BUNDLE_ID`，详细信息见 [iOS 构建说明](../ios/README.md)。

## 小程序

`miniprogram/config/env.js` 中的 `https://api.example.com` 是公开示例。发布前替换为本地的正式 HTTPS API 地址，并确保域名已加入微信小程序后台的 request 合法域名；不要在仓库中提交真实凭证或环境值。

## 数据库与私有媒体

升级前暂停写入，使用 SQLite backup API 或 `sqlite3 .backup` 生成一致性副本，再复制整个 `MEDIA_DIRECTORY`（如已启用 v8 媒体功能）并保存 SHA-256 清单。迁移后检查 `PRAGMA integrity_check`、`foreign_key_check` 以及旧账号、空间、会话和内容是否保留。恢复时必须使用同版本的数据库与媒体备份，禁止直接修改 `user_version` 绕过迁移。
