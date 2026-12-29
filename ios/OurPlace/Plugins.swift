import Foundation
import SwiftUI

enum PluginScope: String, Codable, CaseIterable {
    case personal
    case couple
    var tabLimit: Int { self == .personal ? 3 : 4 }
}
struct PluginPreference: Codable, Identifiable { var id: String; var enabled: Bool }
@MainActor final class PluginStore: ObservableObject {
    let scope: PluginScope
    @Published var preferences: [PluginPreference]
    @Published var version: Int64 = 0
    @Published var error = ""
    @Published var busy = false
    @Published var loaded = false
    init(scope: PluginScope = .personal) {
        self.scope = scope
        preferences = SpaceFeature.registry(for: scope).map { PluginPreference(id: $0.id, enabled: true) }
    }
    private var query: [URLQueryItem] { [URLQueryItem(name: "scope", value: scope.rawValue)] }
    private func apply(_ response: APIResponse) throws {
        guard let values = response.plugins, let revision = response.preferenceVersion,
              (response.scope ?? "personal") == scope.rawValue, valid(values) else {
            throw ClientError(message: "插件设置不完整或空间不匹配")
        }
        preferences = values
        version = revision
        loaded = true
        error = ""
    }
    func load(_ model: SpaceModel) async {
        guard !busy else { return }; busy = true; defer { busy = false }
        do {
            let result = try await model.dataRequest("api/plugins", query: query)
            try apply(result)
        } catch { self.error = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
    func save(_ model: SpaceModel, _ values: [PluginPreference]) async -> Bool {
        guard loaded, !busy else { return false }; busy = true; defer { busy = false }
        do {
            guard valid(values) else { throw ClientError(message: "插件设置不完整或空间不匹配") }
            let payload = try JSONEncoder().encode(PluginUpdate(plugins: values, version: version))
            let result = try await model.dataRequest("api/plugins", method: "PUT", payload: payload, query: query)
            try apply(result)
            return true
        } catch { self.error = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) }; return false }
    }
    func features(gender: String?) -> [SpaceFeature] {
        let registry = SpaceFeature.registry(for: scope)
        return preferences.filter { preference in
            guard preference.enabled else { return false }
            if scope == .personal && preference.id == "periods" && gender != "female" { return false }
            return true
        }.compactMap { preference in registry.first { $0.id == preference.id } }
    }
    private func valid(_ values: [PluginPreference]) -> Bool {
        let expected = Set(SpaceFeature.registry(for: scope).map(\.id))
        let actual = values.map(\.id)
        return actual.count == expected.count && Set(actual).count == actual.count && Set(actual) == expected
    }
    private struct PluginUpdate: Encodable { let plugins: [PluginPreference]; let version: Int64 }
}
extension SpaceFeature {
    static func registry(for scope: PluginScope) -> [SpaceFeature] {
        scope == .personal ? personal : couple
    }
}
struct FeatureLibrary: View {
    @EnvironmentObject private var model: SpaceModel
    @EnvironmentObject private var plugins: PluginStore
    private var couple: Bool { plugins.scope == .couple }
    private var features: [SpaceFeature] { plugins.features(gender: model.user?.gender) }
    var body: some View {
        List {
            if couple && model.user?.couple.isPaired != true {
                NavigationLink { InvitationPage() } label: { Label("连接另一半", systemImage: "link") }
                    .accessibilityIdentifier("library.invite")
            }
            if couple, let members = model.user?.couple.members, !members.isEmpty {
                Section("情侣成员") {
                    ForEach(members) { member in LabeledContent(member.name + (member.id == model.user?.id ? "（我）" : ""), value: MemberProfilePage.label(member.gender)) }
                }
            }
            Section(couple ? "情侣空间插件" : "我的插件") {
                ForEach(features) { feature in
                    NavigationLink { FeaturePage(feature: feature, couple: couple) } label: {
                        Label { VStack(alignment: .leading, spacing: 4) { Text(feature.title); Text(feature.detail).font(.caption).foregroundStyle(.secondary) } } icon: { Image(systemName: feature.symbol) }
                    }.accessibilityIdentifier("feature." + feature.id)
                }
                if features.isEmpty { Text("还没有启用插件，前往插件管理选择。") }
            }
            Section {
                NavigationLink { PluginManagement() } label: { Label("插件管理", systemImage: "slider.horizontal.3") }.accessibilityIdentifier("plugins.manage")
                Text(couple ? "仅调整我的入口，伴侣的布局和两人的记录不受影响。前四个启用项显示在底栏。" : "停用只隐藏入口，保留全部数据。前三项作为常用标签，其余在功能库打开。").font(.caption).foregroundStyle(.secondary)
            }
            StatusNotice(message: plugins.error)
            Section {
                NavigationLink { MemberProfilePage() } label: { Label(couple ? "我们的成员资料" : "我的成员标记", systemImage: "person.2") }.accessibilityIdentifier("profile.open")
            }
        }.navigationTitle("功能库")
    }
}
struct PluginManagement: View {
    @EnvironmentObject private var model: SpaceModel
    @EnvironmentObject private var plugins: PluginStore
    @Environment(\.dismiss) private var dismiss
    @State private var draft: [PluginPreference] = []
    private var isCouple: Bool { plugins.scope == .couple }
    private var registry: [SpaceFeature] { SpaceFeature.registry(for: plugins.scope) }
    var body: some View {
        List {
            Section {
                ForEach($draft) { $preference in
                    Toggle(isOn: $preference.enabled) { Text(registry.first { $0.id == preference.id }?.title ?? preference.id) }
                        .accessibilityIdentifier("plugin." + preference.id)
                }.onMove { draft.move(fromOffsets: $0, toOffset: $1) }
                .disabled(plugins.busy || !plugins.loaded)
            } header: { Text(isCouple ? "情侣空间插件" : "个人空间插件") } footer: {
                Text(isCouple ? "点「编辑」拖动排序。停用只隐藏我的入口，保留两人的记录。前四个启用项显示在底栏。" : "点「编辑」拖动排序。停用不会删除数据。前三个启用项显示在底栏。经期入口在本人标记为女生时显示，历史始终私有。")
            }
            StatusNotice(message: plugins.error)
            Button("重新载入设置") { Task { await plugins.load(model); draft = plugins.preferences } }.disabled(plugins.busy)
        }.navigationTitle("插件管理").toolbar {
            EditButton()
            Button("保存") { Task { if await plugins.save(model, draft) { dismiss() } } }.disabled(!plugins.loaded || plugins.busy).accessibilityIdentifier("plugins.save")
        }.task {
            if !plugins.loaded { await plugins.load(model) }
            draft = plugins.preferences
        }.onChange(of: plugins.loaded) { loaded in
            if loaded { draft = plugins.preferences }
        }
    }
}
struct FeaturePage: View {
    let feature: SpaceFeature
    let couple: Bool
    @EnvironmentObject private var model: SpaceModel
    var body: some View {
        Group {
            if couple && model.user?.couple.isPaired != true {
                ScrollView { VStack(spacing: 24) {
                    SectionHeading(title: feature.title, subtitle: "连接另一半后开启两人的空间")
                    PlaceCard { EmptyPlace(symbol: "heart.circle", title: "另一半，还在路上", detail: "创建或接受邀请，开始共同记录。") }
                    NavigationLink { InvitationPage() } label: { Label("连接另一半", systemImage: "link") }.buttonStyle(PrimaryAction()).accessibilityIdentifier("couple.invite")
                }.padding(22) }.background(PlaceBackdrop()).navigationTitle(feature.title)
            } else if feature.id == "dates" { DateCalculator() }
            else if feature.id == "periods" { CyclePage() }
            else if ["inventory", "memories", "meals"].contains(feature.id) { ModulePage(kind: feature.id, title: feature.title) }
            else { EntriesPage(kind: feature.id, title: feature.title, shared: couple && feature.id != "records") }
        }
    }
}
struct MemberProfilePage: View {
    @EnvironmentObject private var model: SpaceModel
    @State private var gender = "unspecified"
    @State private var version: Int64 = 0
    @State private var error = ""
    @State private var busy = false
    @State private var loaded = false
    static func label(_ gender: String) -> String { gender == "male" ? "男生" : gender == "female" ? "女生" : "未设置" }
    var body: some View {
        Form {
            Section("我的标记") {
                Picker("成员标记", selection: $gender) { Text("未设置").tag("unspecified"); Text("男生").tag("male"); Text("女生").tag("female") }.accessibilityIdentifier("profile.gender")
                Text("由本人选择，可随时更改。配对成员可以看到此标记，经期记录始终仅本人可见。").font(.caption)
                Button("保存我的标记") { Task { await save() } }.disabled(busy || !loaded).accessibilityIdentifier("profile.save")
            }
            if let members = model.user?.couple.members, !members.isEmpty {
                Section("情侣成员") { ForEach(members) { member in LabeledContent(member.name + (member.id == model.user?.id ? "（我）" : ""), value: Self.label(member.gender)) } }
            }
            StatusNotice(message: error)
            Button("刷新") { Task { await load() } }.disabled(busy)
        }.navigationTitle("成员资料").task { await load() }
    }
    private func load() async {
        busy = true; defer { busy = false }
        do { let r = try await model.dataRequest("api/profile"); gender = r.gender ?? "unspecified"; version = r.preferenceVersion ?? 0; loaded = true; error = ""; await model.refresh() }
        catch { self.error = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
    private func save() async {
        busy = true; defer { busy = false }
        do { let payload = try JSONSerialization.data(withJSONObject: ["gender": gender, "version": version]); let r = try await model.dataRequest("api/profile", method: "PUT", payload: payload); version = r.preferenceVersion ?? version; await model.refresh(); error = "已保存" }
        catch { self.error = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
}
