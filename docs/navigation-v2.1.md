# 2.1 导航设计与验收

仅客户端导航变更，后端v7不迁移、不部署。左上角品牌图标和小箭头打开原生Menu，是唯一空间切换入口；当前空间标题、菜单勾选和VoiceOver值指明当前状态。取消原顶部胶囊，不重复提供切换控件。

个人原生TabView：待办、随手记、日期计算。情侣原生TabView：记录、共同待办、纪念日、心情。每标签有独立NavigationStack/path，两个空间的TabView一直保留，隐藏空间禁止点击/辅助焦点；空间切换保留标签、内容和导航路径。编辑仍使用模态sheet，打开编辑时菜单及标签栏不接收点击，用户需先保存或取消，防止切换丢草稿；请求中禁止关闭。未配对情侣各标签根显示邀请空态，可进入专用邀请页面，配对后展示真实列表。账户入口保留。

采用系统TabView/tabItem，不自绘底栏，不覆盖系统材质或安全区域；iOS26系统提供真实Liquid Glass，iOS17+采用相应原生tab bar，系统处理透明度/动态字体/选中反馈和键盘避让。参考 [Apple tab navigation](https://developer.apple.com/documentation/swiftui/enhancing-your-app-content-with-tab-navigation) 与 [新设计说明](https://developer.apple.com/videos/play/wwdc2025/323/)。核对 [Xcode支持](https://developer.apple.com/xcode/system-requirements/)：Xcode27需要macOS26.6及以上；[本runner清单](https://github.com/actions/runner-images/blob/main/images/macos/macos-15-Readme.md)只有26.2/26.3等，保留固定26.2，不引入27专属API或宣称27验收。

UI测试保留真实注册、Keychain关闭重启恢复、原生强密码面板处理、配对、各标签与空间独立详情路径、新增修改笔记、共同待办新增完成、纪念日及心情、原生退出alert取消/确认与真实重登。截图含七标签、图标空间菜单、暗色和大字体；最终必须实际下载查看。设备API/AppIcon/ARM64/版本/无签名与ZIP核验后才替换旧交付unsigned包。

首次导航UI run52032815894编译及15项契约测试通过，真实注册恢复、个人标签、笔记新增编辑已执行；首个失败是测试假定点击TextEditor后光标在末尾。实际AX保存内容为updatedA note worth keeping，故修正为读取用户实际编辑后的草稿（校验原文保留且有修改），保存后精确比对，并以同值验证跨标签/空间导航保持。补编辑模态内空间菜单和tab不可点击断言；不跳过新增修改行为。
