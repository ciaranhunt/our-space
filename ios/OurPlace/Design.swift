import SwiftUI
import UIKit

enum PlaceStyle {
    static let rose = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0.91, green: 0.66, blue: 0.72, alpha: 1) : UIColor(red: 0.65, green: 0.34, blue: 0.41, alpha: 1) })
    static let sage = Color(uiColor: UIColor { $0.userInterfaceStyle == .dark ? UIColor(red: 0.65, green: 0.79, blue: 0.69, alpha: 1) : UIColor(red: 0.36, green: 0.51, blue: 0.43, alpha: 1) })
    static let background = Color(uiColor: .systemGroupedBackground)
    static let surface = Color(uiColor: .secondarySystemGroupedBackground)
}
struct PlaceBackdrop: View {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    var space: PlaceSpace? = nil
    var body: some View {
        ZStack(alignment: .topLeading) {
            PlaceStyle.background
            LinearGradient(colors: gradient, startPoint: .topLeading, endPoint: .bottomTrailing).frame(height: 480)
            Circle().fill(primaryOrb).frame(width: 280, height: 280).blur(radius: 44)
                .offset(x: space == .couple ? 190 : -80, y: space == .couple ? -50 : 40)
            Circle().fill(secondaryOrb).frame(width: 240, height: 240).blur(radius: 52)
                .offset(x: space == .couple ? -70 : 210, y: 150)
        }.ignoresSafeArea().accessibilityHidden(true)
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.6), value: space)
    }
    private var gradient: [Color] {
        if space == .couple {
            return [Color(red: 0.86, green: 0.42, blue: 0.56).opacity(0.18), Color(red: 0.67, green: 0.48, blue: 0.88).opacity(0.08), .clear]
        }
        if space == .personal {
            return [PlaceStyle.sage.opacity(0.16), Color(red: 0.92, green: 0.72, blue: 0.55).opacity(0.06), .clear]
        }
        return [PlaceStyle.rose.opacity(0.12), PlaceStyle.sage.opacity(0.04), .clear]
    }
    private var primaryOrb: Color {
        space == .couple ? PlaceStyle.rose.opacity(0.12) : PlaceStyle.sage.opacity(0.11)
    }
    private var secondaryOrb: Color {
        space == .couple ? Color(red: 0.72, green: 0.48, blue: 0.88).opacity(0.09) : Color(red: 0.93, green: 0.72, blue: 0.52).opacity(0.08)
    }
}
struct PlaceCard<Content: View>: View {
    let content: Content
    init(@ViewBuilder content: () -> Content) { self.content = content() }
    var body: some View {
        content.frame(maxWidth: .infinity, alignment: .leading).padding(20)
            .background(PlaceStyle.surface, in: RoundedRectangle(cornerRadius: 24, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 24).strokeBorder(Color.primary.opacity(0.05)))
    }
}
struct PlaceGlass: ViewModifier {
    @Environment(\.accessibilityReduceTransparency) private var reduced
    @ViewBuilder func body(content: Content) -> some View {
        if reduced { content.background(PlaceStyle.surface, in: Capsule()) }
        else if #available(iOS 26.0, *) { content.glassEffect(.regular, in: Capsule()) }
        else { content.background(.ultraThinMaterial, in: Capsule()) }
    }
}
struct PrimaryAction: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label.font(.headline).foregroundStyle(.white).frame(maxWidth: .infinity, minHeight: 52)
            .background(Color(red: 0.65, green: 0.34, blue: 0.41).opacity(configuration.isPressed ? 0.75 : 1), in: RoundedRectangle(cornerRadius: 17))
    }
}
struct SectionHeading: View {
    let title: String
    var subtitle: String? = nil
    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title).font(.title3.bold())
            if let subtitle { Text(subtitle).font(.subheadline).foregroundStyle(.secondary) }
        }.frame(maxWidth: .infinity, alignment: .leading)
    }
}
struct StatusNotice: View {
    let message: String
    var body: some View {
        if !message.isEmpty {
            Label(message, systemImage: "info.circle").font(.subheadline).foregroundStyle(.primary)
                .padding(14).frame(maxWidth: .infinity, alignment: .leading)
                .background(PlaceStyle.rose.opacity(0.10), in: RoundedRectangle(cornerRadius: 16))
                .accessibilityIdentifier("status.notice")
        }
    }
}
struct EmptyPlace: View {
    let symbol: String
    let title: String
    let detail: String
    var body: some View {
        VStack(spacing: 12) {
            Image(systemName: symbol).font(.system(size: 32, weight: .light)).foregroundStyle(PlaceStyle.rose)
            Text(title).font(.headline)
            Text(detail).font(.subheadline).foregroundStyle(.secondary).multilineTextAlignment(.center)
        }.frame(maxWidth: .infinity).padding(.vertical, 22)
    }
}
struct ToolRow: View {
    let title: String
    let detail: String
    let symbol: String
    var tint: Color = PlaceStyle.rose
    var body: some View {
        HStack(spacing: 14) {
            Image(systemName: symbol).font(.title3).foregroundStyle(tint).frame(width: 46, height: 46).background(tint.opacity(0.12), in: RoundedRectangle(cornerRadius: 15))
            VStack(alignment: .leading, spacing: 5) { Text(title).font(.headline); Text(detail).font(.caption).foregroundStyle(.secondary) }
            Spacer(minLength: 4)
            Image(systemName: "chevron.right").font(.caption.bold()).foregroundStyle(.tertiary)
        }.padding(.vertical, 5).contentShape(Rectangle())
    }
}
struct MoodOption: Identifiable {
    let id: String
    let title: String
    let symbol: String
    static let all = [MoodOption(id: "happy", title: "开心", symbol: "sun.max.fill"), MoodOption(id: "loved", title: "被爱着", symbol: "heart.fill"), MoodOption(id: "calm", title: "平静", symbol: "leaf.fill"), MoodOption(id: "tired", title: "有点累", symbol: "moon.fill"), MoodOption(id: "low", title: "低落", symbol: "cloud.rain.fill")]
    static func value(_ code: String) -> MoodOption { all.first { $0.id == code } ?? all[2] }
}
enum PlaceDates {
    static var calendar: Calendar { var c = Calendar(identifier: .gregorian); c.timeZone = TimeZone(secondsFromGMT: 8 * 3600)!; return c }
    static func day(_ date: Date) -> String {
        let c = calendar.dateComponents([.year, .month, .day], from: date)
        return String(format: "%04d-%02d-%02d", c.year!, c.month!, c.day!)
    }
    static func date(_ day: String) -> Date? {
        let bits = day.split(separator: "-").compactMap { Int($0) }
        guard bits.count == 3 else { return nil }
        let date = calendar.date(from: DateComponents(year: bits[0], month: bits[1], day: bits[2], hour: 12))
        return date.flatMap { self.day($0) == day ? $0 : nil }
    }
    static func distance(_ day: String, today: String) -> Int? {
        guard let target = date(day), let now = date(today) else { return nil }
        return calendar.dateComponents([.day], from: calendar.startOfDay(for: now), to: calendar.startOfDay(for: target)).day
    }
    static func caption(_ day: String, today: String) -> String {
        guard let value = distance(day, today: today) else { return day }
        return value == 0 ? "就在今天" : value > 0 ? "还有 \(value) 天" : "已过 \(-value) 天"
    }
}
