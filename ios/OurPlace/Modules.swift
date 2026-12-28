import SwiftUI
import PhotosUI
import ImageIO

struct ModuleData: Codable, Hashable {
    var name = ""
    var category = ""
    var quantity = 0
    var location = ""
    var notes = ""
    var date = ""
    var endDate = ""
    var rating = 0
    var mediaId = ""
}
struct ModuleItem: Codable, Hashable, Identifiable {
    let id: Int64
    let authorId: String
    let data: ModuleData
    let version: Int64
    let createdAt: Double
    let updatedAt: Double
}
struct ModuleMutation: Encodable { let data: ModuleData; let version: Int64 }
struct ModuleDraft: Identifiable { let id = UUID(); let item: ModuleItem? }
@MainActor final class ModuleStore: ObservableObject {
    @Published var items: [ModuleItem] = []
    @Published var next: Int64?
    @Published var busy = false
    @Published var error = ""
    @Published var loaded = false
    func load(_ model: SpaceModel, kind: String, query: [URLQueryItem] = [], more: Bool = false) async {
        guard !busy else { return }; busy = true; defer { busy = false }
        do {
            var q = query; if more, let next { q.append(URLQueryItem(name: "before", value: String(next))) }
            let result = try await model.dataRequest("api/modules/" + kind, query: q)
            guard let page = result.entries else { throw ClientError(message: "记录响应不完整") }
            items = more ? items + page.filter { row in !items.contains { $0.id == row.id } } : page
            next = result.nextBefore; loaded = true; error = ""
        } catch { await failure(error, model) }
    }
    func mutate(_ model: SpaceModel, kind: String, item: ModuleItem?, data: ModuleData, delete: Bool = false) async -> Bool {
        guard !busy else { return false }; busy = true; defer { busy = false }
        do {
            let payload = try JSONEncoder().encode(ModuleMutation(data: data, version: item?.version ?? 0))
            let result = try await model.dataRequest("api/modules/" + kind + (item.map { "/\($0.id)" } ?? ""), method: delete ? "DELETE" : item == nil ? "POST" : "PUT", payload: payload)
            if delete, let item { items.removeAll { $0.id == item.id } }
            else { guard let updated = result.entry else { throw ClientError(message: "保存响应不完整") }; if let i = items.firstIndex(where: { $0.id == updated.id }) { items[i] = updated } else { items.insert(updated, at: 0) } }
            error = ""; return true
        } catch { await failure(error, model); return false }
    }
    private func failure(_ error: Error, _ model: SpaceModel) async {
        self.error = error.localizedDescription
        if (error as? ClientError)?.status == 401 { items = []; await model.logout(localOnly: true) }
    }
}
struct ModulePage: View {
    let kind: String
    let title: String
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var store = ModuleStore()
    @State private var draft: ModuleDraft?
    @State private var keyword = ""
    @State private var location = ""
    @State private var category = ""
    @State private var start = Date()
    @State private var end = Date()
    @State private var filterDates = false
    @State private var showFilters = false
    @State private var applied: [URLQueryItem] = []
    @Environment(\.scenePhase) private var phase
    var body: some View {
        List {
            if kind == "memories" { Text("回忆日期按上海日历日保存；可在详情中编辑日期和地点。").font(.caption).foregroundStyle(.secondary) }
            if showFilters {
                Section("组合筛选") {
                    TextField("关键词", text: $keyword).accessibilityIdentifier("filter.keyword")
                    TextField("位置 / 地点包含", text: $location).accessibilityIdentifier("filter.location")
                    if kind == "inventory" { Picker("类别", selection: $category) { Text("全部").tag(""); ForEach(Self.categories, id: \.self) { Text($0).tag($0) } } }
                    if kind != "inventory" {
                        Toggle("限定日期范围（含两端）", isOn: $filterDates).accessibilityIdentifier("filter.dates")
                        if filterDates { DatePicker("开始", selection: $start, displayedComponents: .date); DatePicker("结束", selection: $end, displayedComponents: .date) }
                    }
                    Button("应用筛选") { applied = query; Task { await store.load(model, kind: kind, query: applied) } }.accessibilityIdentifier("filter.apply")
                    Button("清除筛选") { keyword = ""; location = ""; category = ""; filterDates = false; applied = []; Task { await store.load(model, kind: kind) } }
                }
            }
            StatusNotice(message: store.error)
            if store.busy { ProgressView("正在处理…") }
            if store.loaded && store.items.isEmpty { ContentUnavailableView("还没有匹配记录", systemImage: kind == "inventory" ? "cabinet" : "photo", description: Text("新增一条记录，或调整筛选条件。")) }
            ForEach(store.items) { item in
                NavigationLink { ModuleDetail(id: item.id, kind: kind, store: store, edit: { draft = ModuleDraft(item: $0) }) } label: {
                    HStack(alignment: .top, spacing: 12) {
                        if !item.data.mediaId.isEmpty { PrivatePhoto(id: item.data.mediaId).frame(width: 72, height: 72).clipped().clipShape(RoundedRectangle(cornerRadius: 12)) }
                        VStack(alignment: .leading, spacing: 6) {
                            Text(item.data.name).font(.headline)
                            if kind == "inventory" { Text("\(item.data.category) · \(item.data.quantity) 件").font(.subheadline) }
                            else { Text(item.data.date).font(.subheadline) }
                            if !item.data.location.isEmpty { Label(item.data.location, systemImage: "mappin").font(.caption).foregroundStyle(.secondary) }
                        }
                    }
                }
            }
            if store.next != nil { Button("加载更多") { Task { await store.load(model, kind: kind, query: applied, more: true) } }.disabled(store.busy) }
            Button("刷新") { Task { await store.load(model, kind: kind, query: applied) } }.disabled(store.busy)
        }.navigationTitle(title).navigationBarTitleDisplayMode(.inline)
        .toolbar {
            Button { showFilters.toggle() } label: { Image(systemName: "line.3.horizontal.decrease") }.accessibilityLabel("筛选").accessibilityIdentifier("module.filter")
            Button { draft = ModuleDraft(item: nil) } label: { Image(systemName: "plus") }.accessibilityLabel("新增" + title).accessibilityIdentifier("module.add").disabled(store.busy)
        }
        .task { await store.load(model, kind: kind, query: applied) }
        .refreshable { await store.load(model, kind: kind, query: applied) }
        .onChange(of: phase) { value in if value == .active { Task { await store.load(model, kind: kind, query: applied) } } }
        .sheet(item: $draft, onDismiss: { Task { await store.load(model, kind: kind, query: applied) } }) { ModuleEditor(kind: kind, initial: $0.item, store: store) }
        .environment(\.timeZone, TimeZone(identifier: "Asia/Shanghai")!)
    }
    static let categories = ["衣物", "日用品", "电子设备", "书籍", "其他"]
    private var query: [URLQueryItem] {
        var q = [URLQueryItem(name: "q", value: keyword), URLQueryItem(name: "location", value: location)]
        if kind == "inventory" { q.append(URLQueryItem(name: "category", value: category)) }
        if filterDates && kind != "inventory" { q += [URLQueryItem(name: "start", value: PlaceDates.day(start)), URLQueryItem(name: "end", value: PlaceDates.day(end))] }
        return q
    }
}
struct ModuleDetail: View {
    let id: Int64
    let kind: String
    @ObservedObject var store: ModuleStore
    let edit: (ModuleItem) -> Void
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.dismiss) private var dismiss
    @State private var deleting = false
    var body: some View {
        Group {
            if let item = store.items.first(where: { $0.id == id }) {
                List {
                    if !item.data.mediaId.isEmpty { PrivatePhoto(id: item.data.mediaId).frame(maxWidth: .infinity).frame(height: 290) }
                    Section { Text(item.data.name).font(.title2.bold())
                        if kind == "inventory" { LabeledContent("类别", value: item.data.category); LabeledContent("数量", value: String(item.data.quantity)) }
                        else { LabeledContent("日期（上海）", value: item.data.date) }
                        LabeledContent(kind == "inventory" ? "存放位置" : "地点", value: item.data.location.isEmpty ? "未填写" : item.data.location)
                        if kind == "meals" { LabeledContent("评分", value: item.data.rating == 0 ? "未评分" : "\(item.data.rating) / 5") }
                        if !item.data.notes.isEmpty { Text(item.data.notes).textSelection(.enabled) }
                    }
                    if item.authorId == model.user?.id { Section {
                        Button("编辑") { edit(item) }.disabled(store.busy).accessibilityIdentifier("module.edit")
                        Button("删除", role: .destructive) { deleting = true }.disabled(store.busy).accessibilityIdentifier("module.delete")
                    } }
                    StatusNotice(message: store.error)
                }.alert("删除这条记录？", isPresented: $deleting) {
                    Button("删除", role: .destructive) { Task { if await store.mutate(model, kind: kind, item: item, data: item.data, delete: true) { dismiss() } } }.accessibilityIdentifier("module.delete.confirm")
                    Button("取消", role: .cancel) { }
                } message: { Text("关联照片也将删除，此操作无法撤销。") }
            } else { ContentUnavailableView("记录已移除或不在当前筛选范围", systemImage: "tray") }
        }.navigationTitle("记录详情").navigationBarTitleDisplayMode(.inline)
    }
}
struct ModuleEditor: View {
    let kind: String
    let initial: ModuleItem?
    @ObservedObject var store: ModuleStore
    @EnvironmentObject private var model: SpaceModel
    @Environment(\.dismiss) private var dismiss
    @State private var data = ModuleData()
    @State private var date = Date()
    @State private var selection: PhotosPickerItem?
    @State private var imageData: Data?
    @State private var imageKey = UUID().uuidString
    @State private var uploading = false
    @State private var preparing = false
    @State private var error = ""
    private var busy: Bool { store.busy || uploading || preparing }
    var body: some View {
        NavigationStack {
            Form {
                Section(kind == "inventory" ? "物品信息" : kind == "memories" ? "这个瞬间" : "美味档案") {
                    TextField(kind == "meals" ? "菜品 / 美食名称" : "名称", text: $data.name).accessibilityIdentifier("module.name")
                    if kind == "inventory" {
                        Picker("类别", selection: $data.category) { ForEach(ModulePage.categories, id: \.self) { Text($0).tag($0) } }
                        Stepper("数量：\(data.quantity)", value: $data.quantity, in: 1...100000)
                        TextField("位置，如卧室 / 衣柜 / 第二层抽屉", text: $data.location).accessibilityIdentifier("module.location")
                    } else {
                        DatePicker("日期（上海）", selection: $date, displayedComponents: .date).accessibilityIdentifier("module.date")
                        TextField(kind == "meals" ? "餐厅 / 地点" : "地点（可手工修正）", text: $data.location).accessibilityIdentifier("module.location")
                        if kind == "meals" { Picker("评分", selection: $data.rating) { Text("未评分").tag(0); ForEach(1...5, id: \.self) { Text("\($0) 星").tag($0) } } }
                        if kind == "memories" { Text("默认今天，不读取照片元数据。请确认或修改回忆日期和地点。").font(.caption).foregroundStyle(.secondary) }
                    }
                }
                Section("照片") {
                    if let imageData, let image = UIImage(data: imageData) { Image(uiImage: image).resizable().scaledToFit().frame(maxHeight: 220).accessibilityLabel("已选照片预览").accessibilityIdentifier("module.photo.preview") }
                    else if !data.mediaId.isEmpty { PrivatePhoto(id: data.mediaId).frame(height: 220) }
                    PhotosPicker(selection: $selection, matching: .images, photoLibrary: .shared()) { Label(data.mediaId.isEmpty && imageData == nil ? "选择照片" : "替换照片", systemImage: "photo") }.accessibilityIdentifier("module.photo")
                    if kind != "memories" && (!data.mediaId.isEmpty || imageData != nil) { Button("移除照片", role: .destructive) { selection = nil; imageData = nil; data.mediaId = "" } }
                    Text(kind == "memories" ? "回忆需一张照片。仅上传你选取的照片；保存时上传，支持失败后重试。" : "可选一张照片。保存时上传，支持失败后重试。").font(.caption)
                }
                Section("备注") { TextEditor(text: $data.notes).frame(minHeight: 100).accessibilityIdentifier("module.notes") }
                StatusNotice(message: error.isEmpty ? store.error : error)
                if busy { ProgressView(preparing ? "正在准备照片…" : "正在保存…") }
            }.disabled(busy).navigationTitle(initial == nil ? "新增记录" : "编辑记录").toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("取消") { dismiss() }.disabled(busy) }
                ToolbarItem(placement: .confirmationAction) { Button("保存") { Task { await save() } }.disabled(busy).accessibilityIdentifier("module.save") }
            }.interactiveDismissDisabled(busy)
            .task {
                if let initial { data = initial.data; date = PlaceDates.date(data.date) ?? Date() }
                else if kind == "inventory" { data.quantity = 1; data.category = "衣物" }
            }
            .task(id: selection) {
                guard let selected = selection else { return }; preparing = true; defer { preparing = false }
                do {
                    guard let raw = try await selected.loadTransferable(type: Data.self) else { throw ClientError(message: "无法读取所选照片") }
                    let prepared = try PhotoPreparation.jpeg(raw)
                    try Task.checkCancellation()
                    imageData = prepared; imageKey = UUID().uuidString; data.mediaId = ""; error = ""
                } catch is CancellationError { } catch { self.error = error.localizedDescription }
            }
        }.environment(\.timeZone, TimeZone(identifier: "Asia/Shanghai")!)
    }
    private func save() async {
        data.name = data.name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !data.name.isEmpty, data.name.count <= 200, data.notes.count <= 5000 else { error = "请填写名称（最多200字），备注最多5000字"; return }
        guard kind != "inventory" || !data.location.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { error = "请填写存放位置"; return }
        guard kind != "memories" || imageData != nil || !data.mediaId.isEmpty else { error = "请选择回忆照片"; return }
        if kind != "inventory" { data.date = PlaceDates.day(date) }
        uploading = true; defer { uploading = false }
        do {
            if let imageData, data.mediaId.isEmpty { data.mediaId = try await model.uploadPhoto(imageData, kind: kind, key: imageKey) }
            if await store.mutate(model, kind: kind, item: initial, data: data) { dismiss() }
        } catch { self.error = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
}
enum PhotoPreparation {
    static func jpeg(_ data: Data) throws -> Data {
        guard data.count <= 40 * 1024 * 1024, let source = CGImageSourceCreateWithData(data as CFData, nil),
              let image = CGImageSourceCreateThumbnailAtIndex(source, 0, [kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true, kCGImageSourceThumbnailMaxPixelSize: 2400] as CFDictionary),
              let result = UIImage(cgImage: image).jpegData(compressionQuality: 0.86), result.count <= 8 * 1024 * 1024 else { throw ClientError(message: "照片无法处理，请选择小于40MB的有效图片") }
        return result
    }
}
@MainActor final class PrivatePhotoState: ObservableObject {
    @Published var image: UIImage?
    @Published var error = ""
    private var loadedID: String?
    private var requestID: UUID?
    func load(id: String, fetch: (String) async throws -> Data) async throws {
        guard loadedID != id || image == nil else { return }
        let request = UUID(); requestID = request
        image = nil; error = ""
        let data = try await fetch(id)
        try Task.checkCancellation()
        guard requestID == request else { return }
        guard let image = UIImage(data: data) else { throw ClientError(message: "照片无法显示") }
        self.image = image; loadedID = id
    }
}
struct PrivatePhoto: View {
    let id: String
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var state = PrivatePhotoState()
    var body: some View {
        // A stable container keeps .task alive while progress becomes an image.
        ZStack {
            if let image = state.image { Image(uiImage: image).resizable().scaledToFit().accessibilityLabel("已载入的记录照片").accessibilityIdentifier("media.loaded") }
            else if !state.error.isEmpty { VStack { Image(systemName: "photo.badge.exclamationmark"); Text(state.error).font(.caption); Button("重试") { Task { await load() } } } }
            else { ProgressView("读取照片…") }
        }.task(id: id) { await load() }.accessibilityElement(children: .contain).accessibilityLabel("记录照片")
    }
    private func load() async {
        do { try await state.load(id: id) { try await model.photoData($0) } }
        catch is CancellationError { }
        catch { state.error = error.localizedDescription; if (error as? ClientError)?.status == 401 { await model.logout(localOnly: true) } }
    }
}
extension SpaceModel {
    func uploadPhoto(_ data: Data, kind: String, key: String) async throws -> String {
        let response = try await mediaTransfer(path: "api/media", kind: kind, data: data, key: key)
        let result = try JSONDecoder().decode(APIResponse.self, from: response)
        guard let id = result.mediaId else { throw ClientError(message: "上传响应缺少照片编号") }; return id
    }
    func photoData(_ id: String) async throws -> Data {
        guard id.range(of: "^[a-f0-9]{32}$", options: .regularExpression) != nil else { throw ClientError(message: "照片编号无效") }
        return try await mediaTransfer(path: "api/media/" + id)
    }
    private func mediaTransfer(path: String, kind: String? = nil, data: Data? = nil, key: String? = nil) async throws -> Data {
        guard let session, session.isValid(), session.server == server else { throw ClientError(message: "登录已过期", status: 401) }
        var parts = URLComponents(url: try Input.server(server).appendingPathComponent(path), resolvingAgainstBaseURL: false)!
        if let kind { parts.queryItems = [URLQueryItem(name: "kind", value: kind)] }
        var request = URLRequest(url: parts.url!); request.httpMethod = data == nil ? "GET" : "POST"; request.httpBody = data; request.timeoutInterval = 45
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.setValue("Bearer " + session.token, forHTTPHeaderField: "Authorization")
        request.setValue("image/jpeg", forHTTPHeaderField: "Content-Type"); request.setValue(key, forHTTPHeaderField: "Idempotency-Key")
        let transport = URLSession(configuration: .ephemeral, delegate: NoRedirect(), delegateQueue: nil); defer { transport.finishTasksAndInvalidate() }
        let (result, response) = try await transport.data(for: request)
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200..<300).contains(status) else { let result = try? JSONDecoder().decode(APIResponse.self, from: result); throw ClientError(message: result?.message ?? "照片请求失败（\(status)）", status: status) }
        guard self.session?.token == session.token else { throw CancellationError() }
        return result
    }
}
