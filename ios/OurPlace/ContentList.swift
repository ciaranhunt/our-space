import SwiftUI

struct ContentItem: Codable, Identifiable, Hashable {
    let id: Int64
    let date: String?
    let authorId: String
    var text: String
    var done: Bool
    let version: Int64
    let createdAt: Double
    let updatedAt: Double
}
@MainActor final class EntriesStore: ObservableObject {
    @Published var items: [ContentItem] = []
    @Published var next: Int64?
    @Published var loading = false
    @Published var loaded = false
    @Published var error = ""
    @Published var today = PlaceDates.day(Date())
    func load(_ model: SpaceModel, path: String, more: Bool = false, moods: Bool = false) async {
        guard !loading else { return }; loading = true; defer { loading = false }
        do {
            var query: [URLQueryItem] = []
            if more, let next { query.append(URLQueryItem(name: "before", value: String(next))) }
            if moods { let current = try await model.dataRequest("api/overview"); today = current.today ?? today; query.append(URLQueryItem(name: "day", value: today)) }
            let result = try await model.dataRequest(path, query: query)
            let page = result.items ?? []
            items = more ? items + page.filter { item in !items.contains { $0.id == item.id } } : page
            next = result.nextBefore; today = result.today ?? today; loaded = true; error = ""
        } catch { await failure(error, model: model) }
    }
    func mutate(_ model: SpaceModel, path: String, method: String, item: ContentItem?, body: [String: Any]) async -> Bool {
        guard !loading else { return false }; loading = true; error = ""; defer { loading = false }
        do {
            let data = try JSONSerialization.data(withJSONObject: body)
            let result = try await model.dataRequest(path + (item.map { "/\($0.id)" } ?? ""), method: method, payload: data)
            if method == "DELETE", let item { items.removeAll { $0.id == item.id } }
            else {
                guard let updated = result.item else { throw ClientError(message: "服务响应缺少内容") }
                if let index = items.firstIndex(where: { $0.id == updated.id }) { items[index] = updated } else { items.insert(updated, at: 0) }
            }
            today = result.today ?? today
            return true
        } catch { await failure(error, model: model); return false }
    }
    private func failure(_ failure: Error, model: SpaceModel) async {
        error = failure.localizedDescription
        if let failure = failure as? ClientError, failure.status == 401 { items = []; next = nil; await model.logout(localOnly: true) }
    }
}
struct ContentList: View {
    let kind: String
    let title: String
    var body: some View { EntriesPage(kind: kind, title: title, shared: false) }
}
struct CoupleCollection: View {
    let kind: String
    let title: String
    var body: some View { EntriesPage(kind: kind, title: title, shared: true) }
}
struct EntryDraft: Identifiable { let id = UUID(); var item: ContentItem? }
struct EntriesPage: View {
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var store = EntriesStore()
    let kind: String
    let title: String
    let shared: Bool
    @State private var draft: EntryDraft?
    @State private var deleting: ContentItem?
    @Environment(\.scenePhase) private var phase
    private var path: String { "api/\(shared ? "couple" : "content")/\(kind)" }
    private var symbol: String { kind == "todos" ? "checklist" : kind == "anniversaries" ? "calendar.badge.heart" : kind == "moods" ? "face.smiling" : "square.and.pencil" }
    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 18) {
                SectionHeading(title: title, subtitle: subtitle)
                if store.loading { ProgressView("正在处理…") }
                StatusNotice(message: store.error)
                if store.loaded && store.items.isEmpty { PlaceCard { EmptyPlace(symbol: symbol, title: "从第一条开始", detail: kind == "moods" ? "每天留一点时间，告诉彼此今天的感受。" : "点击右上角新增，让这里慢慢有故事。") } }
                ForEach(store.items) { item in
                    NavigationLink {
                        EntryDetail(id: item.id, kind: kind, shared: shared, store: store, path: path, edit: { draft = EntryDraft(item: $0) }, remove: { deleting = $0 })
                    } label: {
                        PlaceCard { HStack(alignment: .top, spacing: 14) {
                            Image(systemName: icon(item)).font(.title2).foregroundStyle(item.done ? PlaceStyle.sage : PlaceStyle.rose)
                            VStack(alignment: .leading, spacing: 9) {
                                Text(label(item)).font(.headline).strikethrough(kind == "todos" && item.done).foregroundStyle(.primary).lineLimit(3)
                                if let date = item.date, !date.isEmpty { Text(kind == "anniversaries" ? "\(date) · \(PlaceDates.caption(date, today: store.today))" : date).font(.subheadline).foregroundStyle(PlaceStyle.rose) }
                                timestamp(item.updatedAt)
                            }
                            Spacer(minLength: 0); Image(systemName: "chevron.right").font(.caption).foregroundStyle(.tertiary)
                        } }
                    }.buttonStyle(.plain)
                }
                if store.next != nil { Button("加载更早内容") { Task { await store.load(model, path: path, more: true, moods: kind == "moods") } }.disabled(store.loading) }
                Button("刷新") { Task { await store.load(model, path: path, moods: kind == "moods") } }.font(.footnote).disabled(store.loading)
            }.padding(22).frame(maxWidth: 760).frame(maxWidth: .infinity)
        }.background(PlaceBackdrop()).navigationTitle(title).navigationBarTitleDisplayMode(.inline).toolbar(.visible, for: .navigationBar)
        .toolbar { Button { draft = EntryDraft(item: nil) } label: { Image(systemName: "plus") }.accessibilityLabel("新增" + title).accessibilityIdentifier("entry.add").disabled(store.loading) }
        .task { await store.load(model, path: path, moods: kind == "moods") }
        .refreshable { await store.load(model, path: path, moods: kind == "moods") }
        .onChange(of: phase) { value in if value == .active { Task { await store.load(model, path: path, moods: kind == "moods") } } }
        .sheet(item: $draft) { value in EntryEditor(initial: value.item, kind: kind, shared: shared, path: path, store: store) }
        .confirmationDialog("删除后无法恢复，确定删除？", isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } })) {
            if let item = deleting { Button("删除", role: .destructive) { Task { _ = await store.mutate(model, path: path, method: "DELETE", item: item, body: ["version": item.version]); deleting = nil } } }
        }
    }
    private var subtitle: String {
        if kind == "moods" { return "\(store.today) · 上海时区 00:00 换日，每人每天一条，仅本人可改" }
        if shared && kind == "todos" { return "双方都能完成，编辑和删除仅限作者" }
        return shared || kind == "records" ? "两人可见，编辑和删除仅限作者" : "只对自己开放的小小空间"
    }
    private func label(_ item: ContentItem) -> String { kind == "moods" ? MoodOption.value(item.text).title : item.text }
    private func icon(_ item: ContentItem) -> String { kind == "moods" ? MoodOption.value(item.text).symbol : kind == "todos" ? (item.done ? "checkmark.circle.fill" : "circle") : symbol }
}
struct EntryDetail: View {
    @EnvironmentObject private var model: SpaceModel
    let id: Int64
    let kind: String
    let shared: Bool
    @ObservedObject var store: EntriesStore
    let path: String
    let edit: (ContentItem) -> Void
    let remove: (ContentItem) -> Void
    var body: some View {
        ScrollView { VStack(alignment: .leading, spacing: 20) {
            if let item = store.items.first(where: { $0.id == id }) {
                PlaceCard { VStack(alignment: .leading, spacing: 20) {
                    Label(item.authorId == model.user?.id ? "我写下的" : "另一半写下的", systemImage: "person.circle").font(.caption).foregroundStyle(.secondary)
                    if kind == "moods" { Label(MoodOption.value(item.text).title, systemImage: MoodOption.value(item.text).symbol).font(.largeTitle.bold()) }
                    else { Text(item.text).font(kind == "anniversaries" ? .title2.bold() : .body).lineSpacing(7).textSelection(.enabled) }
                    if let date = item.date, !date.isEmpty {
                        Text(date).font(.headline)
                        if kind == "anniversaries" { Text(PlaceDates.caption(date, today: store.today)).font(.largeTitle.bold()).foregroundStyle(PlaceStyle.rose) }
                    }
                    timestamp(item.updatedAt)
                } }
                if kind == "todos" && (shared || item.authorId == model.user?.id) {
                    Button(item.done ? "标为未完成" : "完成这件事") {
                        Task {
                            let body: [String: Any] = shared ? ["done": !item.done, "version": item.version] : ["text": item.text, "done": !item.done, "version": item.version]
                            _ = await store.mutate(model, path: path, method: shared ? "PATCH" : "PUT", item: item, body: body)
                        }
                    }.buttonStyle(PrimaryAction()).disabled(store.loading)
                }
                if item.authorId == model.user?.id {
                    HStack { Button("编辑") { edit(item) }; Spacer(); Button("删除", role: .destructive) { remove(item) } }.buttonStyle(.bordered).disabled(store.loading)
                } else { Text("编辑和删除由作者操作。").font(.caption).foregroundStyle(.secondary) }
            } else { EmptyPlace(symbol: "checkmark.circle", title: "这条内容已移除", detail: "返回列表，继续记录新的日常。") }
            StatusNotice(message: store.error)
        }.padding(22).frame(maxWidth: 760).frame(maxWidth: .infinity) }.background(PlaceBackdrop()).navigationTitle("内容详情").navigationBarTitleDisplayMode(.inline).toolbar(.visible, for: .navigationBar)
    }
}
struct EntryEditor: View {
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.dismiss) private var dismiss
    let initial: ContentItem?
    let kind: String
    let shared: Bool
    let path: String
    @ObservedObject var store: EntriesStore
    @State private var text: String
    @State private var date: Date
    init(initial: ContentItem?, kind: String, shared: Bool, path: String, store: EntriesStore) {
        self.initial = initial; self.kind = kind; self.shared = shared; self.path = path; self.store = store
        _text = State(initialValue: initial?.text ?? (kind == "moods" ? "happy" : ""))
        _date = State(initialValue: initial.flatMap { $0.date }.flatMap { PlaceDates.date($0) } ?? Date())
    }
    private var limit: Int { shared || kind == "todos" ? 200 : 5000 }
    var body: some View {
        NavigationStack {
            ScrollView { VStack(alignment: .leading, spacing: 20) {
                SectionHeading(title: initial == nil ? "留下一点今天" : "修改这条记录", subtitle: kind == "moods" ? "每人每日一条 · 上海时区" : "不必特别，真实就很好")
                PlaceCard {
                    if kind == "moods" {
                        VStack(spacing: 10) { ForEach(MoodOption.all) { mood in
                            Button { text = mood.id } label: { HStack { Label(mood.title, systemImage: mood.symbol); Spacer(); if text == mood.id { Image(systemName: "checkmark.circle.fill") } }.padding(12).background(text == mood.id ? PlaceStyle.rose.opacity(0.12) : .clear, in: RoundedRectangle(cornerRadius: 12)) }.buttonStyle(.plain)
                        } }
                    } else {
                        VStack(alignment: .leading, spacing: 12) {
                            Text(kind == "anniversaries" ? "日子的名字" : "写点什么…").font(.caption).foregroundStyle(.secondary)
                            TextEditor(text: $text).frame(minHeight: 180).scrollContentBackground(.hidden).accessibilityIdentifier("entry.text")
                            Text("\(text.unicodeScalars.count) / \(limit) 字").font(.caption).foregroundStyle(.secondary)
                            if kind == "anniversaries" {
                                DatePicker("纪念日期", selection: $date, in: PlaceDates.date("1900-01-01")!...PlaceDates.date("2100-12-31")!, displayedComponents: .date)
                                    .environment(\.calendar, PlaceDates.calendar).environment(\.timeZone, PlaceDates.calendar.timeZone)
                            }
                        }
                    }
                }
                StatusNotice(message: store.error)
                Button(store.loading ? "保存中…" : "保存") { Task { await save() } }.buttonStyle(PrimaryAction()).disabled(store.loading).accessibilityIdentifier("entry.save")
                Text("若另一端已修改，服务器会提示冲突。草稿保留，可取消后刷新再编辑。").font(.caption).foregroundStyle(.secondary)
            }.padding(22) }.background(PlaceBackdrop()).navigationTitle(initial == nil ? "新增" : "编辑").navigationBarTitleDisplayMode(.inline)
                .toolbar { Button("取消") { dismiss() }.disabled(store.loading) }.interactiveDismissDisabled(store.loading)
        }
    }
    private func save() async {
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty, text.unicodeScalars.count <= limit else { store.error = "请输入1–\(limit)字内容"; return }
        var body: [String: Any] = ["text": text, "done": initial?.done ?? false, "version": initial?.version ?? 0]
        if kind == "anniversaries" { body["date"] = PlaceDates.day(date) }
        if kind == "moods" { body["date"] = store.today }
        if await store.mutate(model, path: path, method: initial == nil ? "POST" : "PUT", item: initial, body: body) { dismiss() }
    }
}
extension SpaceModel {
    func contentRequest(kind: String, method: String, id: Int64? = nil, before: Int64? = nil, payload: Data? = nil) async throws -> APIResponse {
        try await dataRequest("api/content/\(kind)" + (id.map { "/\($0)" } ?? ""), method: method, payload: payload, query: before.map { [URLQueryItem(name: "before", value: String($0))] } ?? [])
    }
}
enum CivilDays {
    static func difference(from start: Date, to end: Date, timeZone: TimeZone = .current) -> Int {
        var calendar = Calendar(identifier: .gregorian); calendar.timeZone = timeZone
        return calendar.dateComponents([.day], from: calendar.startOfDay(for: start), to: calendar.startOfDay(for: end)).day ?? 0
    }
}
struct DateCalculator: View {
    @State private var start = Date()
    @State private var end = Date()
    var body: some View {
        ScrollView { VStack(alignment: .leading, spacing: 22) {
            SectionHeading(title: "数一数，日子之间", subtitle: "同日为0，反向为负，不额外包含起始日")
            PlaceCard { VStack(spacing: 22) { DatePicker("开始日期", selection: $start, displayedComponents: .date); Divider(); DatePicker("结束日期", selection: $end, displayedComponents: .date) } }
            PlaceCard { VStack(alignment: .leading, spacing: 8) { Text("相差自然日").foregroundStyle(.secondary); Text("\(CivilDays.difference(from: start, to: end)) 天").font(.system(.largeTitle, design: .rounded).bold()).foregroundStyle(PlaceStyle.rose) } }
            Text("按本机时区的公历日期计算，不保存所选日期。").font(.caption).foregroundStyle(.secondary)
        }.padding(22) }.background(PlaceBackdrop()).navigationTitle("日期计算").navigationBarTitleDisplayMode(.inline).toolbar(.visible, for: .navigationBar)
    }
}
