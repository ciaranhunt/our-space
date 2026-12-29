# 2.3 插件与媒体运维与验收边界

本说明适用于 v9 部署。设备产物名 `OurPlace-2.3.0-UNSIGNED-device.ipa`；无签名，不代表可直接安装或已完成真机验收。

## API 和兼容

- `GET/PUT /api/plugins?scope=personal|couple`：按当前账号与空间独立保存顺序/启停。省略 `scope` 默认为个人空间，兼容旧客户端。情侣配置只影响本人入口，允许配对前配置。v8 → v9 事务迁移保留原个人设置与版本号，情侣配置首次读取时使用默认顺序。提交完整列表，`plugins:[{id,enabled}], version`。首次版本0，写入递增，冲突409。停用不删除任何业务行。
- `GET/PUT /api/profile`：仅本人 `gender:unspecified|male|female,version`。成员公开标记与名字在原 `/api/me` 的可选新增字段 `user.gender`、`user.couple.members`，旧解码器可忽略。不接受目标userId。
- `GET/PUT /api/cycle-settings`：本人 `days:14...90,version`。不进入成员/摘要响应。
- `GET/POST /api/modules/inventory|memories|meals|periods`；单条 `GET/PUT/DELETE /api/modules/{kind}/{id}`。响应字段 `entries/entry` 与原 `items/item` 分开。写入 `{data:{...},version}`；DELETE可只提交version。个人模块绑定个人space，情侣模块绑定当前couple；情侣双方可读，只有作者可编辑删除。
- 查询 `q/location/category/start/end/before`，start/end为严格YYYY-MM-DD，包含两端，起始不得晚于结束。返回50项及nextBefore，不用UTC转换日历日。所有日期语义Asia/Shanghai；日期1900–2100，经期不得未来/结束早于开始/已知区间重叠。
- `POST /api/media?kind=inventory|memories|meals`：原始JPEG/PNG数据，Bearer和16–64位字母数字横线Idempotency-Key；响应mediaId。客户端保存成功前不换重试键，重复同内容返回同ID，变更内容/用途/已清理键返回409。GET `/api/media/{id}` 不接受客户端路径；每次鉴权，pending仅上传者、attached为当前空间成员、garbage不可读。媒体响应no-store，不生成公共URL。

## 媒体与备份

服务进程使用 `MEDIA_DIRECTORY`，默认与 `DATABASE_PATH` 同级的 `private-media`。部署时设置应用专属私有持久路径，确认 service 用户可读写、目录不被 HTTP 静态映射、私有权限 0700、文件 0600。Compose 默认让 SQLite 与媒体同属 data 持久 volume；systemd 若增加 `ReadWritePaths`，仅加入此应用目录。

服务端最大8MiB、JPEG/PNG真实解码、最大边8192/总像素1600万，统一JPEG重编码去元数据；客户端PhotosPicker下采样2400px并校正方向。照片记录一张必选、其他一张可选。照片日期默认今日，用户手工确认；不读取EXIF/自动定位，不需全相册或定位授权。

文件先fsync与目录sync再登记pending，记录事务验证同作者/空间/用途且不可被多条记录复用。替换删除将旧文件标成garbage，失败不回滚已提交的业务删除，清理失败保留行供下次请求或进程启动重试；pending24小时后清理，崩溃未登记的随机JPG孤儿同样24小时宽限后清理。垃圾行作为幂等墓碑保留，防止旧请求重新创建已删除照片。启动/模块/媒体请求触发恢复，不额外安装后台服务。

部署前暂停此应用写入（最好停应用服务，不能仅暂停单个客户端），以 SQLite backup API 或 `sqlite3 .backup` 做一致性副本，再复制整个媒体目录（含目录结构和元数据）并保存 SHA-256 清单与时间戳；验证备份库 `foreign_key_check`、`integrity_check` 与全部 attached 引用文件存在。复制迁移前的 v7 或 v8 库到隔离位置先做迁移测试，确认旧会话/密码身份/邀请/原内容保留。回滚必须恢复匹配版本数据库与媒体备份；旧版二进制应拒绝 v9 库，不能强改 `user_version`。日常一致性备份需同样暂停写入，避免 DB 备份之后删除文件造成缺图。恢复到隔离实例验证鉴权与媒体解码，禁止用生产登录测试。

## 私密与估算

经期本轮完全不支持伴侣分享，无分享设置、伴侣摘要、周期推送或诊断问卷。即使用户把成员标记改回未设置/男生，已存经期仍私有保留；女生标记显示入口。设置输入范围只用于产品边界，不声明医学正常范围；实际估算是透明启发式，不是Apple算法或医学模型，官方依据与范围见方案。数据不足不显示日期；历史不足/间隔超出范围不自动用28天编造预测；已过范围只提示补记录。

## 验证记录

测试使用隔离 Go 1.25.5 和临时缓存，不触碰生产数据或签名材料。回归涵盖 v7 副本迁移、原会话内容与配对保留、本人设置/成员读作者写/个人及经期隔离、摘要不含周期、并发版本冲突、闰日与组合日期边界、JPEG/PNG 真实类型/尺寸/大小、幂等重试、错误用途绑定事务回滚、替换/删除/过期/磁盘故障恢复/孤儿清理。

macOS 工作流保留 Xcode 26.2、真实 Keychain 与隔离 HTTPS API；真实输入 UI 覆盖插件启停且笔记保留、物品查找/编辑、本人女生标记/私密经期记录及伴侣 API 读隔离、系统照片选择与上传/地点筛选/编辑删除、美食含照片 CRUD，并保留注册/恢复/配对/退出/重登与暗色大字体截图。CI 执行、截图下载人工查看和设备包核验均须实际完成；真机签名安装与目标网络上传体验由部署者验收。
