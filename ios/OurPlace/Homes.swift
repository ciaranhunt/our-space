import SwiftUI

@MainActor final class HomeState: ObservableObject {
    @Published var loading = false
    @Published var error = ""
    @Published var loaded = false
    @Published var stats: [String: Int] = [:]
    @Published var recent: [ContentItem] = []
    @Published var todos: [ContentItem] = []
    @Published var anniversaries: [ContentItem] = []
    @Published var moods: [ContentItem] = []
    @Published var today = PlaceDates.day(Date())
    func refresh(_ model: SpaceModel, couple: Bool) async {
        guard !loading else { return }; loading = true; defer { loading = false }
        do {
            let overview = try await model.dataRequest("api/overview")
            var newRecent: [ContentItem] = []; var newTodos: [ContentItem] = []; var newDates: [ContentItem] = []; var newMoods: [ContentItem] = []
            let day = overview.today ?? PlaceDates.day(Date())
            if couple && model.user?.couple.isPaired == true {
                newRecent = try await model.dataRequest("api/content/records").items ?? []
                newTodos = try await model.dataRequest("api/couple/todos").items ?? []
                newDates = try await model.dataRequest("api/couple/anniversaries").items ?? []
                newMoods = try await model.dataRequest("api/couple/moods", query: [URLQueryItem(name: "day", value: day)]).items ?? []
            } else if !couple {
                newRecent = try await model.dataRequest("api/content/notes").items ?? []
                newTodos = try await model.dataRequest("api/content/todos").items ?? []
            }
            guard let overviewStats = overview.stats else { throw ClientError(message: "空间摘要响应不完整，请重试") }
            stats = overviewStats; today = day; recent = newRecent; todos = newTodos; anniversaries = newDates; moods = newMoods; loaded = true; error = ""
        } catch {
            self.error = error.localizedDescription
            if let error = error as? ClientError, error.status == 401 { recent = []; todos = []; moods = []; anniversaries = []; await model.logout(localOnly: true) }
        }
    }
}
struct PersonalHome: View {
    var active = true
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var state = HomeState()
    @Environment(\.scenePhase) private var phase
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                VStack(alignment: .leading, spacing: 10) {
                    Text(Date().formatted(.dateTime.month(.wide).day().weekday(.wide))).font(.subheadline).foregroundStyle(.secondary)
                    Text("你好，\(model.user?.username ?? "朋友")").font(.system(.largeTitle, design: .rounded).bold()).accessibilityIdentifier("home.personal")
                    Text("留一点时间，给自己的节奏。").foregroundStyle(.secondary)
                }.padding(.top, 12)
                PlaceCard {
                    VStack(alignment: .leading, spacing: 16) {
                        Label("今天，从一件小事开始", systemImage: "sparkles").font(.headline)
                        HStack(spacing: 28) {
                            metric(state.loaded ? String(state.stats["personalOpenTodos"] ?? 0) : "—", "待完成")
                            metric(state.loaded ? String(state.stats["personalNotes"] ?? 0) : "—", "篇随手记")
                            Spacer()
                            Image(systemName: "leaf").font(.system(size: 42, weight: .ultraLight)).foregroundStyle(PlaceStyle.sage)
                        }
                        NavigationLink(value: PlaceRoute.content("todos", "待办清单")) { Label("安排一件小事", systemImage: "plus.circle.fill").font(.subheadline.bold()) }
                    }
                }
                if state.loading { ProgressView("正在刷新你的日常…") }
                StatusNotice(message: state.error)
                SectionHeading(title: "我的小工具", subtitle: "只对自己开放")
                PlaceCard { VStack(spacing: 12) {
                    NavigationLink(value: PlaceRoute.content("todos", "待办清单")) { ToolRow(title: "待办清单", detail: "一步一步，把小事完成", symbol: "checklist", tint: PlaceStyle.sage) }
                    Divider()
                    NavigationLink(value: PlaceRoute.content("notes", "随手记")) { ToolRow(title: "随手记", detail: "让灵感和念头有地方停留", symbol: "square.and.pencil") }
                    Divider()
                    NavigationLink { DateCalculator() } label: { ToolRow(title: "日期计算", detail: "数一数日子之间的距离", symbol: "calendar", tint: .indigo) }
                } }.buttonStyle(.plain)
                SectionHeading(title: "最近的念头")
                if state.loaded && state.recent.isEmpty {
                    PlaceCard { EmptyPlace(symbol: "pencil.line", title: "这里还很安静", detail: "写下第一条随手记，留住一个念头。") }
                }
                ForEach(state.recent.prefix(3)) { item in
                    NavigationLink(value: PlaceRoute.content("notes", "随手记")) { PlaceCard { VStack(alignment: .leading, spacing: 10) { Text(item.text).lineLimit(3).foregroundStyle(.primary); timestamp(item.updatedAt) } } }.buttonStyle(.plain)
                }
                Button("刷新内容") { Task { await state.refresh(model, couple: false) } }.font(.footnote).disabled(state.loading)
            }.padding(22).frame(maxWidth: 760).frame(maxWidth: .infinity)
        }.background(PlaceBackdrop()).toolbar(.hidden, for: .navigationBar)
        .refreshable { await model.refresh(); await state.refresh(model, couple: false) }
        .task { if active { await state.refresh(model, couple: false) } }
        .onChange(of: active) { value in if value { Task { await state.refresh(model, couple: false) } } }
        .onChange(of: phase) { value in if value == .active { Task { await state.refresh(model, couple: false) } } }
    }
    private func metric(_ number: String, _ caption: String) -> some View { VStack(alignment: .leading, spacing: 4) { Text(number).font(.system(.largeTitle, design: .rounded).bold()); Text(caption).font(.caption).foregroundStyle(.secondary) } }
}
struct CoupleHome: View {
    var active = true
    @EnvironmentObject private var model: SpaceModel
    @StateObject private var state = HomeState()
    @Environment(\.scenePhase) private var phase
    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                VStack(alignment: .leading, spacing: 10) {
                    Text("BETTER TOGETHER").font(.caption.weight(.semibold)).tracking(2).foregroundStyle(PlaceStyle.rose)
                    Text("把日常，过成我们。").font(.system(.largeTitle, design: .rounded).bold()).accessibilityIdentifier("home.couple")
                    Text(model.user?.couple.isPaired == true ? "分享小小心情，也一起期待明天。" : "邀请喜欢的人，一起开启两人的小宇宙。").foregroundStyle(.secondary)
                }.padding(.top, 12)
                if model.user?.couple.isPaired != true {
                    PlaceCard { VStack(spacing: 18) {
                        EmptyPlace(symbol: "heart.circle", title: "另一半，还在路上", detail: "创建邀请码或接受对方邀请，连接后才能一起记录与打卡。")
                        NavigationLink(value: PlaceRoute.invitation) { Label("连接另一半", systemImage: "link") }.buttonStyle(PrimaryAction()).accessibilityIdentifier("couple.invite")
                    } }
                } else {
                    PlaceCard { VStack(alignment: .leading, spacing: 18) {
                        HStack { Label("今天的我们", systemImage: "heart.fill").font(.headline); Spacer(); Text(state.today).font(.caption).foregroundStyle(.secondary) }
                        HStack(alignment: .top, spacing: 16) {
                            moodCard(mine: true)
                            Divider()
                            moodCard(mine: false)
                        }
                        NavigationLink(value: PlaceRoute.couple("moods", "每日心情")) { Text("记录或修改今天的心情").font(.subheadline.bold()) }
                    } }
                    HStack(spacing: 14) {
                        NavigationLink(value: PlaceRoute.couple("todos", "共同待办")) { quickCard("共同待办", number: state.loaded ? String(state.stats["sharedOpenTodos"] ?? 0) : "—", detail: "件等待一起完成", symbol: "checkmark.circle") }
                        NavigationLink(value: PlaceRoute.couple("anniversaries", "纪念日")) { quickCard("纪念日", number: state.loaded ? String(state.stats["anniversaries"] ?? 0) : "—", detail: "个值得记住的日子", symbol: "calendar.badge.heart") }
                    }.buttonStyle(.plain)
                    if let next = state.anniversaries.sorted(by: { abs(PlaceDates.distance($0.date ?? "", today: state.today) ?? Int.max) < abs(PlaceDates.distance($1.date ?? "", today: state.today) ?? Int.max) }).first {
                        NavigationLink(value: PlaceRoute.couple("anniversaries", "纪念日")) { PlaceCard { HStack { VStack(alignment: .leading, spacing: 8) { Text(next.text).font(.headline); Text(next.date ?? "").font(.caption).foregroundStyle(.secondary) }; Spacer(); Text(PlaceDates.caption(next.date ?? "", today: state.today)).font(.title3.bold()).foregroundStyle(PlaceStyle.rose) } } }.buttonStyle(.plain)
                    }
                    SectionHeading(title: "我们的动态", subtitle: "记录那些平凡又特别的瞬间")
                    NavigationLink(value: PlaceRoute.content("records", "我们的日常")) { Label("写下今天 / 查看全部", systemImage: "square.and.pencil").font(.subheadline.bold()) }.accessibilityIdentifier("couple.records")
                    if state.loaded && state.recent.isEmpty { PlaceCard { EmptyPlace(symbol: "heart.text.square", title: "从第一篇开始", detail: "一顿晚餐、一场散步，或一句想说的话。") } }
                    ForEach(state.recent.prefix(3)) { item in
                        NavigationLink(value: PlaceRoute.content("records", "我们的日常")) { PlaceCard { VStack(alignment: .leading, spacing: 10) {
                            Label(item.authorId == model.user?.id ? "我留下的瞬间" : "另一半留下的瞬间", systemImage: "heart").font(.caption).foregroundStyle(PlaceStyle.rose)
                            Text(item.text).lineLimit(4).foregroundStyle(.primary); timestamp(item.updatedAt)
                        } } }.buttonStyle(.plain)
                    }
                }
                if state.loading { ProgressView("正在刷新两人的日常…") }
                StatusNotice(message: state.error)
                Button("刷新空间状态") { Task { await model.refresh(); await state.refresh(model, couple: true) } }.font(.footnote).disabled(state.loading)
            }.padding(22).frame(maxWidth: 760).frame(maxWidth: .infinity)
        }.background(PlaceBackdrop()).toolbar(.hidden, for: .navigationBar)
        .refreshable { await model.refresh(); await state.refresh(model, couple: true) }
        .task { if active { await state.refresh(model, couple: true) } }
        .onChange(of: active) { value in if value { Task { await model.refresh(); await state.refresh(model, couple: true) } } }
        .onChange(of: model.user?.couple.isPaired) { _ in Task { await state.refresh(model, couple: true) } }
        .onChange(of: phase) { value in if value == .active { Task { await state.refresh(model, couple: true) } } }
    }
    private func moodCard(mine: Bool) -> some View {
        let item = state.moods.first { ($0.authorId == model.user?.id) == mine }
        let option = item.map { MoodOption.value($0.text) }
        return VStack(alignment: .leading, spacing: 8) {
            Label(mine ? "我的心情" : "另一半的心情", systemImage: option?.symbol ?? "heart")
                .font(.subheadline.weight(.semibold)).foregroundStyle(mine ? PlaceStyle.rose : PlaceStyle.sage)
            Text(option?.title ?? "还未打卡").font(.title3.bold())
        }.frame(maxWidth: .infinity, alignment: .leading)
    }
    private func quickCard(_ title: String, number: String, detail: String, symbol: String) -> some View {
        PlaceCard { VStack(alignment: .leading, spacing: 10) { Image(systemName: symbol).font(.title2).foregroundStyle(PlaceStyle.rose); Text(number).font(.system(.largeTitle, design: .rounded).bold()); Text(title).font(.headline); Text(detail).font(.caption).foregroundStyle(.secondary) } }.foregroundStyle(.primary)
    }
}
func timestamp(_ milliseconds: Double) -> some View { Text(Date(timeIntervalSince1970: milliseconds / 1000).formatted(date: .abbreviated, time: .shortened)).font(.caption).foregroundStyle(.secondary) }
