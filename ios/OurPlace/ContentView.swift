import SwiftUI
import UIKit

enum PlaceSpace: String, CaseIterable, Identifiable {
    case personal = "个人空间", couple = "情侣空间"
    var id: String { rawValue }
    var shortTitle: String { self == .personal ? "自己" : "我们" }
    var symbol: String { self == .personal ? "sun.max.fill" : "heart.fill" }
}
enum PlaceRoute: Hashable { case content(String, String), couple(String, String), invitation }
struct ContentView: View {
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var space: PlaceSpace = .personal
    @State private var account = false
    var body: some View {
        ZStack {
            PlaceBackdrop(space: space)
            if !model.ready {
                ProgressView("正在回到你的空间…")
            } else if model.session == nil { AccountEntryView() }
            else {
                VStack(spacing: 0) {
                    ZStack {
                        HStack(spacing: 12) {
                            Image("BrandMark").resizable().frame(width: 36, height: 36).clipShape(RoundedRectangle(cornerRadius: 11)).accessibilityHidden(true)
                            Spacer()
                            Button { account = true } label: {
                                Image(systemName: "person.crop.circle").font(.system(size: 22, weight: .medium)).frame(width: 44, height: 44).contentShape(Circle())
                            }.buttonStyle(.plain).modifier(PlaceGlass()).accessibilityLabel("账户与设置").accessibilityIdentifier("account.open")
                        }
                        SpaceSwitcher(space: $space).padding(.horizontal, 50)
                    }.padding(.horizontal, 18).frame(height: 62)
                    ZStack {
                        SpaceTabs(couple: false)
                            .opacity(space == .personal ? 1 : 0)
                            .scaleEffect(reduceMotion || space == .personal ? 1 : 0.985)
                            .offset(x: reduceMotion || space == .personal ? 0 : -18)
                            .allowsHitTesting(space == .personal)
                            .accessibilityHidden(space != .personal)
                        SpaceTabs(couple: true)
                            .opacity(space == .couple ? 1 : 0)
                            .scaleEffect(reduceMotion || space == .couple ? 1 : 0.985)
                            .offset(x: reduceMotion || space == .couple ? 0 : 18)
                            .allowsHitTesting(space == .couple)
                            .accessibilityHidden(space != .couple)
                    }.animation(reduceMotion ? nil : .spring(response: 0.52, dampingFraction: 0.86), value: space)
                }.id(model.user?.id).sheet(isPresented: $account) { NavigationStack { AccountSettings() } }
            }
        }.tint(PlaceStyle.rose)
        .onChange(of: model.session?.token) { _ in
            if reduceMotion { space = .personal }
            else { withAnimation(.easeInOut(duration: 0.35)) { space = .personal } }
        }
    }
}
struct SpaceSwitcher: View {
    @Binding var space: PlaceSpace
    @Namespace private var selection
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    var body: some View {
        HStack(spacing: 0) {
            ForEach(PlaceSpace.allCases) { value in
                let selected = space == value
                Button { choose(value) } label: {
                    HStack(spacing: 5) {
                        Image(systemName: value.symbol).font(.system(size: 13, weight: .semibold)).symbolEffect(.bounce, value: !reduceMotion && selected)
                        Text(value.shortTitle).font(.subheadline.weight(.semibold)).lineLimit(1).minimumScaleFactor(0.8)
                        if value == .couple && !reduceMotion {
                            Image(systemName: "sparkles").font(.system(size: 9, weight: .bold)).opacity(selected ? 0.9 : 0).scaleEffect(selected ? 1 : 0.35).frame(width: 9)
                        }
                    }
                    .foregroundStyle(selected ? Color.white : Color.primary.opacity(0.72))
                    .frame(maxWidth: .infinity, minHeight: 44)
                    .background {
                        if selected {
                            Capsule().fill(selectionGradient(value)).matchedGeometryEffect(id: "space-selection", in: selection)
                                .overlay(Capsule().strokeBorder(.white.opacity(0.24), lineWidth: 0.7))
                                .shadow(color: glow(value).opacity(0.34), radius: 10, y: 4)
                        }
                    }
                    .contentShape(Capsule())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(value.rawValue)
                .accessibilityHint("切换到" + value.rawValue)
                .accessibilityAddTraits(selected ? .isSelected : [])
                .accessibilityIdentifier(value == .personal ? "space.personal" : "space.couple")
            }
        }
        .padding(4)
        .frame(maxWidth: 198, minHeight: 52)
        .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
        .modifier(PlaceGlass())
        .overlay(Capsule().strokeBorder(Color.primary.opacity(0.07), lineWidth: 0.6))
        .sensoryFeedback(.selection, trigger: space)
    }
    private func choose(_ value: PlaceSpace) {
        guard space != value else { return }
        if reduceMotion { space = value }
        else { withAnimation(.spring(response: 0.46, dampingFraction: 0.78)) { space = value } }
    }
    private func selectionGradient(_ value: PlaceSpace) -> LinearGradient {
        if value == .personal {
            return LinearGradient(colors: [Color(red: 47.0 / 255.0, green: 93.0 / 255.0, blue: 75.0 / 255.0), Color(red: 68.0 / 255.0, green: 122.0 / 255.0, blue: 99.0 / 255.0)], startPoint: .topLeading, endPoint: .bottomTrailing)
        }
        return LinearGradient(colors: [Color(red: 139.0 / 255.0, green: 53.0 / 255.0, blue: 80.0 / 255.0), Color(red: 177.0 / 255.0, green: 74.0 / 255.0, blue: 101.0 / 255.0)], startPoint: .topLeading, endPoint: .bottomTrailing)
    }
    private func glow(_ value: PlaceSpace) -> Color {
        value == .personal ? PlaceStyle.sage : PlaceStyle.rose
    }
}
struct SpaceFeature: Identifiable {
    let id: String
    let title: String
    let symbol: String
    let detail: String
    static let personal = [
        SpaceFeature(id: "todos", title: "待办", symbol: "checklist", detail: "一步一步完成小事"),
        SpaceFeature(id: "notes", title: "随手记", symbol: "square.and.pencil", detail: "安放自己的念头"),
        SpaceFeature(id: "dates", title: "日期计算", symbol: "calendar", detail: "计算日历日之间的距离"),
        SpaceFeature(id: "inventory", title: "家庭物品", symbol: "cabinet", detail: "记下衣物和物品放在哪里"),
        SpaceFeature(id: "periods", title: "经期记录", symbol: "heart.text.clipboard", detail: "仅本人可见的记录与估算")]
    static let couple = [
        SpaceFeature(id: "records", title: "记录", symbol: "heart.text.square", detail: "共同的文字日常"),
        SpaceFeature(id: "todos", title: "共同待办", symbol: "checklist", detail: "一起完成"),
        SpaceFeature(id: "anniversaries", title: "纪念日", symbol: "calendar", detail: "值得记住的日子"),
        SpaceFeature(id: "moods", title: "心情", symbol: "face.smiling", detail: "分享今日心情"),
        SpaceFeature(id: "memories", title: "照片回忆", symbol: "photo.on.rectangle", detail: "按日期与地点找回瞬间"),
        SpaceFeature(id: "meals", title: "美食记录", symbol: "fork.knife", detail: "一起吃过的美味")]
}
struct SpaceTabs: View {
    let couple: Bool
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var plugins: PluginStore
    @State private var selection = ""
    @State private var libraryPath = NavigationPath()
    init(couple: Bool) {
        self.couple = couple
        _plugins = StateObject(wrappedValue: PluginStore(scope: couple ? .couple : .personal))
    }
    private var features: [SpaceFeature] { Array(plugins.features(gender: model.user?.gender).prefix(plugins.scope.tabLimit)) }
    var body: some View {
        TabView(selection: $selection) {
            ForEach(features) { feature in
                FeatureRoot(feature: feature, couple: couple)
                    .tabItem { Label(feature.title, systemImage: feature.symbol) }.tag(feature.id)
            }
            NavigationStack(path: $libraryPath) { FeatureLibrary() }
                .environmentObject(plugins)
                .tabItem { Label("功能库", systemImage: "square.grid.2x2") }.tag("library")
        }.task {
            await plugins.load(model)
            if selection.isEmpty { selection = features.first?.id ?? "library" }
        }
        .onChange(of: features.map(\.id)) { ids in if selection != "library" && !ids.contains(selection) { selection = ids.first ?? "library" } }
    }
}
struct FeatureRoot: View {
    let feature: SpaceFeature
    let couple: Bool
    @State private var path = NavigationPath()
    var body: some View {
        NavigationStack(path: $path) {
            FeaturePage(feature: feature, couple: couple)
                .navigationDestination(for: PlaceRoute.self) { route in if case .invitation = route { InvitationPage() } }
        }
    }
}
struct AccountEntryView: View {
    @EnvironmentObject private var model: SpaceModel
    @State private var form = PasswordForm()
    private var disablePasswordAutoFillForUITests: Bool {
        ProcessInfo.processInfo.arguments.contains("-ui-testing-no-password-autofill")
    }
    private func passwordContentType(registering: Bool) -> UITextContentType? {
        if disablePasswordAutoFillForUITests { return .oneTimeCode }
        return registering ? .newPassword : .password
    }
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 26) {
                HStack { Image("BrandMark").resizable().frame(width: 44, height: 44).clipShape(RoundedRectangle(cornerRadius: 14)); Text("OUR PLACE").font(.caption.weight(.bold)).tracking(3).foregroundStyle(.secondary) }.padding(.top, 20)
                VStack(alignment: .leading, spacing: 12) {
                    Text("照顾自己，\n也珍藏我们。").font(.system(.largeTitle, design: .rounded).bold())
                    Text("一个人的小事，两个人的日常。\n在这里慢慢安放。").font(.body).foregroundStyle(.secondary).lineSpacing(5)
                }
                PlaceCard {
                    VStack(alignment: .leading, spacing: 18) {
                        Picker("账号入口", selection: Binding(get: { form.registering }, set: { form.setMode($0); model.message = "" })) { Text("创建账号").tag(true); Text("欢迎回来").tag(false) }.pickerStyle(.segmented).accessibilityIdentifier("auth.mode")
                        Text(form.registering ? "开启你的空间" : "回到熟悉的日常").font(.title2.bold())
                        field("用户名", symbol: "person") { TextField("英文字母开头的用户名", text: $form.username).textContentType(.username).textInputAutocapitalization(.never).autocorrectionDisabled().accessibilityIdentifier("auth.username") }
                        field("密码", symbol: "lock") { SecureField(form.registering ? "设置密码" : "输入原密码", text: $form.password).textContentType(passwordContentType(registering: form.registering)).accessibilityIdentifier("auth.password") }
                        if form.registering { field("确认密码", symbol: "checkmark.shield") { SecureField("再次输入密码", text: $form.confirmation).textContentType(disablePasswordAutoFillForUITests ? UITextContentType.oneTimeCode : UITextContentType.newPassword).accessibilityIdentifier("auth.confirmation") } }
                        VStack(alignment: .leading, spacing: 6) { ForEach(form.issues, id: \.self) { Text($0).font(.caption).foregroundStyle(.secondary) } }.accessibilityIdentifier("auth.validation")
                        StatusNotice(message: model.message)
                        Button {
                            Task { await model.passwordLogin(username: form.username, password: form.password, confirmation: form.confirmation, registering: form.registering) }
                        } label: { HStack { if model.busy { ProgressView().tint(.white) }; Text(model.busy ? "正在连接…" : (form.registering ? "注册并进入空间" : "登录")); Image(systemName: "arrow.right") } }
                        .buttonStyle(PrimaryAction()).disabled(model.busy).accessibilityIdentifier("auth.submit")
                    }
                }
                Label("仅你可见的个人空间，和只属于两人的共同空间。", systemImage: "lock.shield").font(.caption).foregroundStyle(.secondary)
                Text(form.registering ? "用户名3–32位，统一小写，以英文字母开头，仅字母、数字、下划线。密码12–72 UTF-8字节（英文数字每字1字节，中文通常3字节）。" : "使用原用户名与密码；无需确认密码或验证码。登录不会用注册的最小密码长度禁用提交。")
                    .font(.caption).foregroundStyle(.secondary)
                Text("请确认当前网络可以访问管理员配置的服务地址。").font(.caption).foregroundStyle(.secondary)
            }.padding(24).frame(maxWidth: 580).frame(maxWidth: .infinity)
        }.scrollDismissesKeyboard(.interactively)
    }
    private func field<Content: View>(_ title: String, symbol: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).font(.caption.weight(.semibold)).foregroundStyle(.secondary)
            HStack(spacing: 12) { Image(systemName: symbol).foregroundStyle(PlaceStyle.rose).frame(width: 20); content() }.padding(15).background(PlaceStyle.background, in: RoundedRectangle(cornerRadius: 14))
        }.disabled(model.busy)
    }
}
struct AccountSettings: View {
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.dismiss) private var dismiss
    @State private var logout = false
    @State private var offline = false
    var body: some View {
        ScrollView {
            VStack(spacing: 22) {
                PlaceCard {
                    VStack(alignment: .leading, spacing: 14) {
                        Label(model.user?.username ?? "我的账号", systemImage: "person.crop.circle.fill").font(.title2.bold())
                        Text(model.user?.email ?? "未绑定邮箱 · 用户名密码可直接登录").font(.subheadline).foregroundStyle(.secondary)
                        if let id = model.user?.id { Text("账号 ID  " + id).font(.caption).foregroundStyle(.secondary).textSelection(.enabled) }
                        if model.user?.username == nil { NavigationLink("设置用户名与密码") { CredentialBindingView() } }
                    }
                }
                PlaceCard { VStack(alignment: .leading, spacing: 14) {
                    SectionHeading(title: "连接与隐私")
                    Label("通过管理员配置的 API 地址连接", systemImage: "network")
                    Text(model.server).font(.caption).foregroundStyle(.secondary).textSelection(.enabled)
                    Text("个人内容仅自己可见；情侣空间仅两位成员可见。会话安全保存在此设备钥匙串中。").font(.subheadline).foregroundStyle(.secondary)
                    Button("刷新账号状态") { Task { await model.refresh() } }.disabled(model.busy)
                } }
                StatusNotice(message: model.message)
                Button("退出登录", role: .destructive) { offline = false; logout = true }.buttonStyle(.bordered).disabled(model.busy).accessibilityIdentifier("account.logout.open")
                Button("离线清除本机登录", role: .destructive) { offline = true; logout = true }.font(.footnote).disabled(model.busy)
                Text("Our Place · " + (Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "")).font(.caption).foregroundStyle(.tertiary)
            }.padding(22).frame(maxWidth: 650).frame(maxWidth: .infinity)
        }.background(PlaceBackdrop()).navigationTitle("账户与设置")
        .toolbar { Button("完成") { dismiss() } }
        .alert(offline ? "清除本机登录？" : "退出登录？", isPresented: $logout) {
            Button(offline ? "清除本机登录" : "退出登录", role: .destructive) {
                Task { await model.logout(localOnly: offline); if model.session == nil { dismiss() } }
            }.accessibilityIdentifier("account.logout.confirm")
            Button("取消", role: .cancel) { }.accessibilityIdentifier("account.logout.cancel")
        } message: {
            Text(offline ? "仅删除本机会话，服务端会话将等待过期。" : "退出会撤销当前设备会话，之后可使用用户名与密码重新登录。")
        }
    }
}
struct CredentialBindingView: View {
    @EnvironmentObject private var model: SpaceModel
    @State private var form = PasswordForm()
    var body: some View {
        ScrollView { VStack(spacing: 18) {
            PlaceCard { VStack(alignment: .leading, spacing: 16) {
                if let username = model.user?.username { Text("已设置：" + username).font(.headline) }
                else {
                    SectionHeading(title: "给当前账号设置登录方式", subtitle: "保留原有微信、邮箱与空间数据")
                    TextField("用户名", text: $form.username).textInputAutocapitalization(.never).autocorrectionDisabled().textFieldStyle(.roundedBorder)
                    SecureField("密码", text: $form.password).textFieldStyle(.roundedBorder)
                    SecureField("确认密码", text: $form.confirmation).textFieldStyle(.roundedBorder)
                    ForEach(form.issues, id: \.self) { Text($0).font(.caption).foregroundStyle(.secondary) }
                    Button("绑定当前账号") { Task { await model.bindPassword(username: form.username, password: form.password, confirmation: form.confirmation); if model.user?.username != nil { form.clearSecrets() } } }.buttonStyle(PrimaryAction()).disabled(model.busy)
                }
            } }
            StatusNotice(message: model.message)
        }.padding(22) }.background(PlaceBackdrop()).navigationTitle("用户名与密码")
    }
}
