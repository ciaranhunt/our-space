# Our Place 2.0 页面与数据设计

当前范围包含之前灰按钮修复；不交付中间1.3.1。保留全部原账号、邀请、文字记录、个人工具，新增恰好三个情侣功能，不增加上传/聊天/推送。

## 页面与交互

- 登录注册：品牌主视觉、分段模式、卡片输入、实时具体校验、可点击提交，只有请求中禁用。注册保持原安全规则，登录不复用注册最短长度/确认；超时、失败、取消均释放busy。
- 主壳：顶部明确的“个人空间/情侣空间”胶囊，各自独立NavigationStack与path；切换保留导航与滚动状态，隐藏空间不接收点击或无障碍焦点。切换时刷新对应数据，退出账号清空上下文。
- 个人首页：真实未完成待办数、笔记总数，三个工具入口、最近笔记；卡片列表→详情→编辑/确认删除，待办完成切换，日期工具原规则保留。
- 情侣首页：未连接显示邀请空态；连接后显示上海日期、双方今日心情、共同待办/纪念日真实数量、最近记录和纪念日卡。没有样例数值冒充用户数据。下拉/返回前台/切换空间刷新，错误可重试。
- 邀请：独立完整页面，创建、复制、到期说明、撤销确认、接受与刷新配对状态。
- 账户设置：独立sheet，真实用户名/邮箱/账号状态、旧身份绑定用户名密码、网络隐私说明、刷新、正常退出及明确的离线清除。

组件：Design.swift 的语义色、卡片、按钮、状态/空态与玻璃控制容器，Homes.swift 的真实摘要模型，EntriesStore/EntriesPage/EntryDetail/EntryEditor 复用内容交互。所有字体用动态TextStyle；浅深色系统背景与语义文本，深色增强品牌文字对比。无障碍标识覆盖主要路径，尊重减少透明与减少动态效果；长内容和大字体可滚动。

## 设计与SDK依据（核对2026-12-27）

参考 [Apple HIG](https://developer.apple.com/design/human-interface-guidelines)、[SwiftUI Liquid Glass](https://developer.apple.com/documentation/swiftui/applying-liquid-glass-to-custom-views)、[Apple SDK要求](https://developer.apple.com/xcode/system-requirements) 和 [macOS15 ARM runner清单](https://github.com/actions/runner-images/blob/main/images/macos/macos-15-arm64-Readme.md)。官方SDK表当前列iOS27/Xcode27，但要求更新macOS；本项目固定且已验证的runner为macOS15/Xcode26.2，不能因此假定提供SDK27。保留该环境，以已可用的现代原生SwiftUI体系实现：iOS26+切换控件使用真正glassEffect，iOS17–25使用ultraThinMaterial，减少透明时使用不透明语义表面。Glass限于控制层，内容卡片保留清晰可读背景；没有声称使用27专属API或已在27真机验收。没有转WebView或引入无必要依赖。

## 共享API与SQLite v7

新增couple_entries，与原content分表，外键关联原space_id/user_id。新增 `/api/couple/todos|anniversaries|moods`：GET分页50条、POST新增、PUT版本更新、DELETE版本删除。共同待办另有PATCH，只接收done/version，双方可完成/取消完成，文字编辑和删除仅作者。纪念日标题200字，日期1900–2100有效公历，双方读、作者写，不自动假定每年重复；首页显示相对原始日期的倒计时/已过天数。

每日心情是固定枚举happy/loved/calm/tired/low。固定Asia/Shanghai（UTC+08，无夏令时）日历日，服务端下发today；每空间/作者/日期唯一索引，今天每人最多一条，可本人修改/删除，历史仅查看；日期不接受客户端越界伪造。GET可传day查看指定有效日期，当前iOS入口展示今天。中途跨午夜写旧日返回明确冲突，刷新后重试。

所有路由均需会话及当前情侣成员关系，其他空间内容不可访问；作者编辑删除，version检测过时/并发修改。`GET /api/overview` 只返回本人个人空间与已加入情侣空间的真实聚合计数。原个人内容隔离、微信/邮箱/密码身份、会话及邀请语义不变。迁移增量建表/索引，保留原表及数据。

## 验证计划及交付标准

本机Go回归覆盖成员权限、作者规则、共享完成、隔离、无效日期、闰日、上海午夜切日、今日重复及并发唯一、版本冲突、迁移保留。保留账号和业务原回归，补灰按钮form/异步复位XCTest与日期测试。

macOS 新增真实 UI 测试 target，在隔离的 Go API + SQLite 上运行注册、错误提交、个人/情侣切换、未配对、邀请、另一端配对、共同待办新增、各空间导航保留、账户退出。测试实例通过一次性 localhost HTTPS 证书和模拟器信任根连接，未关闭 ATS，不访问真实账号；Release 设备包使用部署配置的 HTTPS 地址构建。导出 XCTest 截图，并运行模拟器截图浅/深色和动态字体后人工检查；截图只包含隔离测试数据。

部署前使用 SQLite backup API 做一致性备份并验证，再升级到 schema v7；真实 HTTPS 使用标记测试账号验收并清理。unsigned 设备 IPA 应核验图标、实际 API 地址、ARM64 与版本后保存到受控目录；用户签名包、证书和备份不进入仓库。

### 模拟器 Keychain 回归

run 52000339119 的真实注册 UI 测试在保存会话时返回 Security -34018：测试命令禁用了所有签名，模拟器缺少应用身份权限。按 [Apple 权限诊断](https://developer.apple.com/forums/thread/114456)，改为模拟器本地 ad hoc 签名，并仅在 iphonesimulator SDK 使用 Simulator.entitlements；该身份仅用于模拟器，不代表 Apple 设备签名资格。设备 unsigned 构建仍禁用签名、不携带这些模拟器权限。UI 测试继续使用真实 Keychain，并新增关闭后恢复会话和退出后重登断言，不以内存存储替代。

run 52003969692 的模拟器已生成正确的 simulated entitlements，但注册 UI 输入被 iOS 原生“Use Strong Password”面板拦截，实际仅输入1字符，未到会话保存。测试改为正常关闭该系统建议后输入自己的测试密码，提交前只检查掩码长度；保留生产 AutoFill 语义，不改成 OTP、不禁用密码系统功能。另用独立随机 account 测试真实 Keychain 新增/更新/读取/删除，避免覆盖开发者已有模拟器会话。新增 UI 操作覆盖共同待办完成、纪念日新增、今日心情打卡与对应截图，仍需云端实际执行验收。

run 52007328598 通过真实 Keychain 独立读写、UI 注册与关闭重启恢复、配对及三项情侣功能操作；首个失败推进至退出确认。原测试用同名按钮数组顺序选确认，命中不可见位置；账户页还在同一视图连续附加两个 confirmationDialog，改为单一原生确认呈现状态区分联网退出/离线清除，避免对话框呈现冲突。入口及确认分别设独立无障碍标识；UI 必须确认按钮可见可点击、退出回到账号入口再真实重登，失败导出对应截图，不移除断言。

run 52010731666 继续通过注册/恢复/三项情侣 UI，退出确认 exists 但 isHittable=false。实际失败截图显示原生 confirmationDialog 呈现为账户页顶部的单按钮浮层，无法完成点击；不能当作退出成功。该二选一操作改用原生 alert，标题、影响说明、退出和取消明确完整，不依赖滚动视图的浮层锚点；测试限定原生 alert 控件，等待可点击，并新增先取消保留登录、再次确认退出后重登。继续保留关键断言，失败额外导出 AX 层级用于诊断。

run 52014038468 的原生 alert 已正确呈现。AX 明确显示每个原生操作有同标识、同矩形的父 Button 和子 Button；XCTest 单元素查询因 Multiple matching elements 拒绝点击取消，尚未退出。测试按该真实树使用 firstMatch 选外层操作，继续检查可点击性，并新增取消后 alert 必须消失、会话仍保留；之后必须真实确认退出及重新登录，不用坐标点击或删除行为断言。
