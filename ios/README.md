# Our Place iOS

原生 SwiftUI，最低 iOS / iPadOS 17，无第三方运行时依赖。已实现邮箱验证码登录、60 秒发码冷却、错误反馈、Keychain 会话、自动恢复与过期退出、个人与情侣空间状态、邀请码创建/复制/撤销/接受、退出登录，以及自定义 HTTPS API 根地址。已增加情侣日常文字记录、个人待办/随手记及日期计算，见 [首版业务说明](../docs/content-v1.md)。

## 注册与登录（1.3.0）

新安装直接显示用户名密码注册/登录，注册需确认密码，不需要邮箱/验证码/SMTP或微信预绑定。用户名3–32位ASCII，以字母开头，字母/数字/下划线，大小写统一为小写；密码12–72 UTF-8字节，中文通常每字3字节，不静默截断。已有已认证微信/邮箱账号可在个人空间绑定用户名密码，不自动合并或覆盖身份。细节见 [账号说明](../docs/password-accounts.md)。

API 根地址通过 `OURPLACE_API_BASE_URL` 配置，仓库默认值为 `https://api.example.com`。可在本地环境或 GitHub Actions Variable 中提供真实 HTTPS 地址；设备包会将该值写入 `Info.plist`。应用不开放普通用户的 API 地址编辑，也没有全局关闭 ATS。Keychain 启动/前台恢复、过期与 401 返回账号页、退出撤销会话保留；App 使用原创不透明 AppIcon 资源。

## GitHub 自动构建（不需要本机 Mac）

工作流：`.github/workflows/ios.yml`。`push` / `pull_request` 自动执行 Go race 回归与 vet、小程序测试、签名配置单测、Xcode Simulator XCTest 与 analyzer，然后编译 ARM64 未签名设备包。无 Apple 证书也能走完验证路径。手动运行默认 `unsigned`；选择 `adhoc` 后，验证通过再尝试已签名 IPA，缺任一配置会明确失败，不会把无签名产物伪称为可安装包。

固定 `macos-26-intel`、`/Applications/Xcode_26.2.app`、iOS 26.2 模拟器；不跟随默认 Xcode。当前 runner 仍提供此版本；GitHub 托管镜像会更新，不是永久冻结的虚拟机，版本被移除时应根据官方清单更新固定值。Actions 使用 checkout / upload-artifact v6，关闭 checkout 凭证持久化，权限只有 `contents: read`。无 `pull_request_target`；签名只允许默认分支的 `workflow_dispatch`，PR（包括 fork）和 push 均不读取签名 Secrets。签名 job 绑定 `ios-signing` Environment，建议在 GitHub 设置默认分支限制和 required reviewers。

本目录包含提交用的 `OurPlace.xcodeproj` 和共享 Scheme；用 Python 3 运行 `python3 ios/scripts/generate-project.py` 可确定性重建，不需要 XcodeGen、CocoaPods 或 Swift Package 下载。CI 检查重建后没有差异。Mac 上可直接打开工程，或执行 `bash ios/scripts/simulator-test.sh`、`bash ios/scripts/unsigned.sh`。签名脚本仅用于隔离 macOS runner，不修改已有服务。构建目录被忽略。

## GitHub 配置

在仓库 Settings → Environments 创建 `ios-signing`，将以下项目设为该 Environment 的 Secrets / Variables（也支持仓库级，但 Environment 隔离更清晰）。只在准备 Ad Hoc 时需要，无签名构建不需要任何 Secrets。

| 类型 | 名称 | 值 |
| --- | --- | --- |
| Secret | `IOS_CERTIFICATE_P12_BASE64` | 含私钥的 Apple Distribution `.p12` 文件，单行 Base64 |
| Secret | `IOS_CERTIFICATE_PASSWORD` | 导出该 `.p12` 时设置的非空密码 |
| Secret | `IOS_PROFILE_BASE64` | Ad Hoc `.mobileprovision` 文件，单行 Base64；显式 App ID，包含所有目标设备 UDID |
| Variable | `IOS_TEAM_ID` | Apple Developer 团队的 10 位 ID |
| Variable | `IOS_BUNDLE_ID` | 与描述文件完全一致的 Bundle ID，例如自己注册的反向域名标识 |

默认工程 Bundle ID `local.ourplace.app` 仅用于无签名编译；签名脚本用 Variable 覆盖。需要有效 Apple Developer Program 会员资格、匹配的证书与私钥、未过期且包含目标设备的 Ad Hoc 描述文件。不要将 `.p12`、描述文件、SMTP 密码或会话加入仓库；不要提供 Apple 账号密码给工作流或聊天。脚本临时创建钥匙串，导入证书并使用 `release-testing`（Xcode 当前的 Ad Hoc 导出方法），不启用自动申请描述文件；用 `trap` 和 `always()` 双重清理钥匙串、描述文件及解码文件。产物仅上传 IPA 和说明，不上传签名材料或包含设备列表的导出日志。

SMTP 由服务端部署环境设置，**不放入 iOS 应用，也不是本工作流的 GitHub Secrets**：

| 服务端变量 | 用途 |
| --- | --- |
| `SMTP_HOST`、`SMTP_FROM` | SMTP 主机和发件人，必须配置 |
| `SMTP_PORT` | 隐式 TLS，默认 465 |
| `SMTP_USERNAME`、`SMTP_PASSWORD` | SMTP 需要认证时成对配置 |
| `EMAIL_CODE_SECRET` | 独立随机密钥，用于验证码保护，至少 32 个字符（参见后端配置校验） |
| `WECHAT_APP_ID`、`WECHAT_APP_SECRET` | 现有微信登录凭证，仅在服务器设置 |

部署前还需在运行环境中配置 `OURPLACE_API_BASE_URL` 以及实际需要的微信、SMTP 和签名材料。不要把真实密钥或证书提交到仓库。

## 下载与安装

上传工作流后，到 GitHub → Actions → iOS validation and package → 对应运行 → Artifacts 下载（需要有仓库权限的 GitHub 登录）。无签名包保留 14 天，签名包 7 天，XCTest 证据 7 天。

- `OurPlace-2.3.0-UNSIGNED-device-<run>`：解压后 `OurPlace-2.3.0-UNSIGNED-device.ipa`，内含真实 `Payload/OurPlace.app`，供后续签名，**无法直接安装**。它不是模拟器包，也不是 App Store / TestFlight 构建。后续必须用有效证书和包含目标设备的描述文件重新签名全部代码，并嵌入描述文件。
- `OurPlace-AdHoc-SIGNED-<run>`：解压后 `OurPlace-AdHoc-SIGNED.ipa`，仅可用于描述文件内登记的设备，受证书与描述文件有效期限制。由有 Mac 的协作者用 Apple Configurator 有线安装；没有 Mac 时，可由部署者自建 HTTPS OTA 清单，或使用明确支持 Ad Hoc IPA 的设备管理工具。GitHub Artifacts 链接本身不能当 OTA 安装链接，iPhone 无法直接点 ZIP/IPA 完成安装。没有 Mac 仍可云端构建，但这不免除 Apple 签名和设备登记要求。

没有 Mac 时的可行安装路径是 Ad Hoc + HTTPS OTA：将已签名 IPA 放到自己控制的 HTTPS 下载地址（直接返回 IPA，手机可访问且不要求交互式登录）；运行 `python3 ios/scripts/ota-manifest.py --ipa-url '你的实际 HTTPS IPA 地址' --bundle-id '你的实际 Bundle ID' --output manifest.plist` 生成清单。将清单也放到有效 HTTPS 地址，再在 iPhone Safari 打开 `itms-services://?action=download-manifest&url=<经过 URL 编码的实际 HTTPS 清单地址>`。不要用 GitHub Artifacts 登录页代替直接文件地址；仅向目标测试者分享下载地址，并在不需要时撤下。OTA 不会绕过签名、设备 UDID、iOS 版本或证书有效期限制。本次不自动托管或公开分发产物。

## 验证边界

自动化覆盖用户名密码注册/登录、Keychain 会话恢复、个人与情侣空间隔离、邀请、内容 CRUD、插件启停与其他新增功能。无签名设备 IPA 只能作为后续签名输入，必须在具有有效证书和匹配描述文件的 macOS 或签名环境中处理后才能在登记设备上安装。真实 API 地址、微信、SMTP、Apple 签名材料、真机网络与设备安装需由部署者配置并验收。

## 官方依据

核对日期：2026-12-26。版本选择、签名清理与设备安装前提参考：

- [GitHub macOS 15 runner 软件与模拟器清单](https://github.com/actions/runner-images/blob/main/images/macos/macos-15-Readme.md)
- [Apple Xcode SDK 和系统要求](https://developer.apple.com/xcode/system-requirements)
- [GitHub：在 macOS runner 安装 Apple 证书及清理](https://docs.github.com/en/actions/how-tos/deploy/deploy-to-third-party-platforms/sign-xcode-applications)
- [Apple：将 App 分发到注册设备](https://developer.apple.com/documentation/xcode/distributing-your-app-to-registered-devices)
