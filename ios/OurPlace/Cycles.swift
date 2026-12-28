import SwiftUI

struct CycleEstimate: Equatable {
    let start: String
    let end: String
}
enum CyclePrediction {
    static func estimate(_ starts: [String], reference: Int) -> CycleEstimate? {
        let values = Array(Set(starts)).sorted()
        guard values.count >= 3 else { return nil }
        let recent = Array(values.suffix(7))
        let gaps = zip(recent, recent.dropFirst()).compactMap { PlaceDates.distance($0.1, today: $0.0) }
        guard gaps.count >= 2, gaps.allSatisfy({ (14...90).contains($0) }), let last = recent.last,
              let date = PlaceDates.date(last), (14...90).contains(reference) else { return nil }
        let sorted = gaps.sorted(); let middle = sorted[sorted.count / 2]
        let low = min(gaps.min()!, middle - 2, reference)
        let high = max(gaps.max()!, middle + 2, reference)
        var calendar = Calendar(identifier: .gregorian); calendar.timeZone = TimeZone(identifier: "Asia/Shanghai")!
        guard let lower = calendar.date(byAdding: .day, value: low, to: date), let upper = calendar.date(byAdding: .day, value: high, to: date) else { return nil }
        return CycleEstimate(start: PlaceDates.day(lower), end: PlaceDates.day(upper))
    }
}
struct CyclePage: View {
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var store = ModuleStore()
    @State private var draft: ModuleDraft?
    @State private var days = 28
    @State private var version: Int64 = 0
    @State private var settingsLoaded = false
    @State private var settingsBusy = false
    @State private var message = ""
    private var estimate: CycleEstimate? { store.next == nil ? CyclePrediction.estimate(store.items.map { $0.data.date }, reference: days) : nil }
    var body: some View {
        List {
            Section {
                Label("仅本人可见", systemImage: "lock.fill")
                Text("经期记录与设置不会显示给伴侣。预测只是估算，不能作为避孕依据或用于诊断。").font(.caption).foregroundStyle(.secondary)
            }
            Section("预计下次开始范围") {
                if let estimate {
                    Text(estimate.start + " 至 " + estimate.end).font(.headline).accessibilityIdentifier("cycle.estimate")
                    Text("依据最近最多6个历史周期的范围、典型周期设置，并至少保留中心前后2天；不是概率区间。").font(.caption)
                    if estimate.end < PlaceDates.day(Date()) { Text("此估算范围已过，请补充实际记录。不会自动推算下一周期。").foregroundStyle(.secondary) }
                } else { Text(store.next != nil ? "请载入完整历史后查看估算。" : "数据不足或周期间隔差异较大，暂不估算。至少记录3次开始日期，且相邻间隔均在14至90天内。").foregroundStyle(.secondary).accessibilityIdentifier("cycle.insufficient") }
            }
            Section("周期设置") {
                Stepper("典型周期：\(days) 天", value: $days, in: 14...90)
                Text("用于扩展估算参考范围。14至90天是可输入范围，不代表医学正常范围。").font(.caption)
                Button("保存周期设置") { Task { await saveSettings() } }.disabled(!settingsLoaded || settingsBusy)
                StatusNotice(message: message)
            }
            Section("历史记录 · 上海日历日") {
                ForEach(store.items.sorted { $0.data.date > $1.data.date }) { item in
                    NavigationLink { CycleDetail(item: item, store: store, edit: { draft = ModuleDraft(item: $0) }) } label: {
                        VStack(alignment: .leading, spacing: 5) { Text(item.data.date); Text(item.data.endDate.isEmpty ? "尚未记录结束日期" : "结束于 " + item.data.endDate).font(.caption).foregroundStyle(.secondary) }
                    }
                }
                if store.loaded && store.items.isEmpty { Text("从一次真实记录开始。") }
                if store.next != nil { Button("载入更早历史") { Task { await store.load(model, kind: "periods", more: true) } }.disabled(store.busy) }
            }
            StatusNotice(message: store.error)
            Button("刷新记录与设置") { Task { await load() } }.disabled(store.busy || settingsBusy)
            Section("了解估算局限") {
                Link("Apple：经期跟踪说明", destination: URL(string: "https://support.apple.com/en-us/120356")!)
                Link("NHS：经期与周期差异", destination: URL(string: "https://www.nhs.uk/conditions/periods/")!)
            }
        }.navigationTitle("经期记录").navigationBarTitleDisplayMode(.inline)
        .toolbar { Button { draft = ModuleDraft(item: nil) } label: { Image(systemName: "plus") }.accessibilityLabel("新增经期").accessibilityIdentifier("cycle.add").disabled(store.busy) }
        .task { await load() }.refreshable { await load() }
        .sheet(item: $draft) { CycleEditor(initial: $0.item, store: store) }
    }
    private func load() async {
        await store.load(model, kind: "periods")
        settingsBusy = true; defer { settingsBusy = false }
        do { let r = try await model.dataRequest("api/cycle-settings"); days = r.cycleDays ?? 28; version = r.preferenceVersion ?? 0; settingsLoaded = true; message = "" }
        catch { message = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
    private func saveSettings() async {
        settingsBusy = true; defer { settingsBusy = false }
        do { let payload = try JSONSerialization.data(withJSONObject: ["days": days, "version": version]); let r = try await model.dataRequest("api/cycle-settings", method: "PUT", payload: payload); version = r.preferenceVersion ?? version; message = "已保存" }
        catch { message = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
}
struct CycleDetail: View {
    let item: ModuleItem
    @ObservedObject var store: ModuleStore
    let edit: (ModuleItem) -> Void
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.dismiss) private var dismiss
    @State private var deleting = false
    private var current: ModuleItem? { store.items.first { $0.id == item.id } }
    var body: some View {
        Form {
            if let current {
                LabeledContent("开始", value: current.data.date)
                LabeledContent("结束", value: current.data.endDate.isEmpty ? "未记录" : current.data.endDate)
                Text("仅本人可见").font(.caption)
                Button("编辑") { edit(current) }.disabled(store.busy)
                Button("删除", role: .destructive) { deleting = true }.disabled(store.busy)
                StatusNotice(message: store.error)
            } else { Text("记录已删除") }
        }.navigationTitle("经期详情").alert("删除这次经期记录？", isPresented: $deleting) {
            Button("删除", role: .destructive) { if let current { Task { if await store.mutate(model, kind: "periods", item: current, data: current.data, delete: true) { dismiss() } } } }
            Button("取消", role: .cancel) { }
        }
    }
}
struct CycleEditor: View {
    let initial: ModuleItem?
    @ObservedObject var store: ModuleStore
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.dismiss) private var dismiss
    @State private var start = Date()
    @State private var end = Date()
    @State private var hasEnd = false
    var body: some View {
        NavigationStack {
            Form {
                Section("实际日期 · 上海日历日") {
                    DatePicker("开始日期", selection: $start, in: ...Date(), displayedComponents: .date).accessibilityIdentifier("cycle.start")
                    Toggle("记录结束日期", isOn: $hasEnd)
                    if hasEnd { DatePicker("结束日期", selection: $end, in: ...Date(), displayedComponents: .date) }
                }
                Text("仅本人可见，不会向伴侣展示或分享。").font(.caption)
                StatusNotice(message: store.error)
            }.disabled(store.busy).navigationTitle(initial == nil ? "新增经期" : "编辑经期")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("取消") { dismiss() }.disabled(store.busy) }
                ToolbarItem(placement: .confirmationAction) { Button("保存") { Task {
                    var data = ModuleData(); data.date = PlaceDates.day(start); data.endDate = hasEnd ? PlaceDates.day(end) : ""
                    if await store.mutate(model, kind: "periods", item: initial, data: data) { dismiss() }
                } }.disabled(store.busy).accessibilityIdentifier("cycle.save") }
            }.interactiveDismissDisabled(store.busy)
            .task { if let initial { start = PlaceDates.date(initial.data.date) ?? Date(); end = PlaceDates.date(initial.data.endDate) ?? start; hasEnd = !initial.data.endDate.isEmpty } }
        }.environment(\.timeZone, TimeZone(identifier: "Asia/Shanghai")!)
    }
}
