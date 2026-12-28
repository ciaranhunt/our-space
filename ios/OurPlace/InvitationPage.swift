import SwiftUI
import UIKit
struct InvitationPage: View {
    @EnvironmentObject private var model: SpaceModel
    @State private var code = ""
    @State private var copied = false
    @State private var cancel = false
    var body: some View {
        ScrollView { VStack(alignment: .leading, spacing: 24) {
            SectionHeading(title: "连接另一半", subtitle: "从此，你的日常也有了见证者")
            if model.user?.couple.isPaired == true {
                PlaceCard { EmptyPlace(symbol: "heart.fill", title: "已经连接在一起", detail: "返回情侣空间，写下共同的第一篇日常吧。") }
            } else {
                PlaceCard { VStack(alignment: .leading, spacing: 16) {
                    Label("把邀请码给对方", systemImage: "paperplane").font(.headline)
                    if let invite = model.invite {
                        Text(invite.code).accessibilityIdentifier("invite.code").font(.system(.callout, design: .monospaced)).textSelection(.enabled)
                        TimelineView(.periodic(from: .now, by: 1)) { context in
                            Text(invite.expiry > context.date ? "有效至 " + invite.expiry.formatted(date: .abbreviated, time: .shortened) : "邀请码已过期，请重新创建").font(.caption).foregroundStyle(.secondary)
                            Button(copied ? "已复制邀请码" : "复制邀请码") {
                                UIPasteboard.general.setItems([[UIPasteboard.typeAutomatic: invite.code]], options: [.localOnly: true, .expirationDate: invite.expiry]); copied = true
                            }.buttonStyle(.bordered).disabled(invite.expiry <= context.date || model.busy)
                        }
                        Button("撤销邀请码", role: .destructive) { cancel = true }.disabled(model.busy)
                    }
                    Button(model.invite == nil ? "创建邀请码" : "重新创建邀请码") { Task { copied = false; await model.createInvite() } }.buttonStyle(PrimaryAction()).disabled(model.busy)
                    Text("24小时有效，一次使用；重新创建至少间隔30秒。").font(.caption).foregroundStyle(.secondary)
                } }
                PlaceCard { VStack(alignment: .leading, spacing: 16) {
                    Label("已有对方的邀请码？", systemImage: "link").font(.headline)
                    TextField("粘贴32位邀请码", text: $code).textInputAutocapitalization(.never).autocorrectionDisabled().textFieldStyle(.roundedBorder)
                    Button("接受邀请，连接空间") { Task { await model.acceptInvite(code) } }.buttonStyle(PrimaryAction()).disabled(model.busy)
                    Text("连接后，情侣记录、共同待办、纪念日和心情仅对彼此开放。").font(.caption).foregroundStyle(.secondary)
                } }
            }
            if model.busy { ProgressView("正在处理…") }
            StatusNotice(message: model.message)
            Button("刷新连接状态") { Task { await model.refresh() } }.disabled(model.busy).accessibilityIdentifier("invite.refresh")
        }.padding(22).frame(maxWidth: 650).frame(maxWidth: .infinity) }.background(PlaceBackdrop()).navigationTitle("邀请与连接").navigationBarTitleDisplayMode(.inline).toolbar(.visible, for: .navigationBar)
        .task { await model.refresh() }
        .confirmationDialog("撤销后，当前邀请码将失效。", isPresented: $cancel) { Button("撤销邀请码", role: .destructive) { Task { await model.cancelInvite() } } }
    }
}
