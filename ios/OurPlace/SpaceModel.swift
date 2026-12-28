import SwiftUI

@MainActor
final class SpaceModel: ObservableObject {
    @Published private(set) var server: String
    @Published private(set) var session: Session?
    @Published private(set) var user: User?
    @Published private(set) var invite: Invite?
    @Published private(set) var busy = false
    @Published var message = ""
    @Published private(set) var ready = false
    @Published private(set) var cooldownUntil = Date.distantPast
    private let store: SessionStore
    private let clientFactory: (URL) -> APIClient
    private let defaults: UserDefaults
    private var expiryTask: Task<Void, Never>?

    init(store: SessionStore = KeychainStore(), defaults: UserDefaults = .standard, clientFactory: @escaping (URL) -> APIClient = { APIClient(base: $0) }) {
        self.clientFactory = clientFactory
        self.store = store
        self.defaults = defaults
        server = (Bundle.main.object(forInfoDictionaryKey: "APIBaseURL") as? String) ?? ""
    }
    func run(_ operation: () async throws -> Void) async {
        guard !busy else { return }
        busy = true
        message = ""
        defer { busy = false }
        do { try await operation() }
        catch let error as ClientError {
            if error.status == 401 {
                do { try clear() } catch { message = error.localizedDescription; return }
            }
            message = error.message
        } catch is CancellationError { }
        catch { message = "操作未完成：\(error.localizedDescription)" }
    }
    private func client() throws -> APIClient { clientFactory(try Input.server(server)) }
    private func authorized(_ method: String, _ path: String, body: [String: String]? = nil) async throws -> APIResponse {
        guard let session, session.isValid(), session.server == server else {
            throw ClientError(message: "登录已过期，请重新登录", status: 401)
        }
        return try await client().request(method, path, body: body, token: session.token)
    }
    func dataRequest(_ path: String, method: String = "GET", payload: Data? = nil, query: [URLQueryItem] = []) async throws -> APIResponse {
        guard let session, session.isValid(), session.server == server else { throw ClientError(message: "登录已过期，请重新登录", status: 401) }
        var url = try Input.server(server).appendingPathComponent(path)
        if !query.isEmpty { var components = URLComponents(url: url, resolvingAgainstBaseURL: false)!; components.queryItems = query; url = components.url! }
        return try await clientFactory(url).request(method, "", token: session.token, payload: payload)
    }
    private func apply(_ result: APIResponse) throws {
        guard let user = result.user else { throw ClientError(message: "服务响应缺少账号信息") }
        self.user = user
        invite = result.invite
    }
    private func scheduleExpiry() {
        expiryTask?.cancel()
        guard let session else { return }
        let seconds = max(0, session.expiresAt / 1000 - Date().timeIntervalSince1970)
        expiryTask = Task { [weak self] in
            do {
                try await Task.sleep(nanoseconds: UInt64(min(seconds, 31 * 86400) * 1_000_000_000))
                guard let self else { return }
                if self.session?.isValid() == false {
                    try self.clear()
                    self.message = "登录已过期，请重新登录"
                } else { self.scheduleExpiry() }
            } catch is CancellationError { }
            catch { self?.message = error.localizedDescription }
        }
    }
    private func clear() throws {
        // Clear visible credentials even if the device Keychain is temporarily locked.
        expiryTask?.cancel()
        defaults.set(true, forKey: "ignoreStoredSession")
        session = nil; user = nil; invite = nil
        try store.remove()
    }
    func restore() async {
        await run {
            defer { ready = true }
            if !ready {
                if !defaults.bool(forKey: "ignoreStoredSession"), let saved = try store.load() {
                    guard saved.isValid(), saved.server == server else { try clear(); return }
                    session = saved
                    scheduleExpiry()
                }
            }
            if session != nil { try apply(await authorized("GET", "api/me")) }
        }
    }
    func configure(_ value: String) async {
        await run {
            let normalized = try Input.server(value).absoluteString
            guard normalized != server else { return }
            // Service changes cannot carry a token to a different server.
            try clear()
            server = normalized
            defaults.set(server, forKey: "apiServer")
            cooldownUntil = .distantPast
            message = "服务地址已保存，请登录"
        }
    }
    func sendCode(email: String, registering: Bool = false) async {
        await run {
            guard Input.validEmail(email) else { throw ClientError(message: "请输入有效邮箱") }
            guard cooldownUntil <= Date() else { return }
            do {
                _ = try await client().request("POST", "api/auth/email/\(registering ? "register" : "login")/request", body: ["email": Input.email(email)])
                cooldownUntil = Date().addingTimeInterval(60)
                message = "验证码请求已提交。有效期 10 分钟，请检查收件箱和垃圾邮件；登录仅对已有邮箱发码。"
            } catch let error as ClientError {
                if error.status == 429 { cooldownUntil = Date().addingTimeInterval(60) }
                throw error
            }
        }
    }
    private func acceptLogin(_ result: APIResponse) throws {
        guard let token = result.token, !token.isEmpty, let expires = result.expiresAt, result.user != nil else { throw ClientError(message: "登录响应无效") }
        let saved = Session(token: token, expiresAt: expires, server: server)
        guard saved.isValid() else { throw ClientError(message: "服务器返回了已过期会话") }
        try store.save(saved)
        defaults.set(false, forKey: "ignoreStoredSession")
        session = saved; try apply(result); scheduleExpiry()
    }
    func passwordLogin(username: String, password: String, confirmation: String, registering: Bool) async {
        await run {
            let form = PasswordForm(username: username, password: password, confirmation: confirmation, registering: registering)
            if let reason = form.issues.first { throw ClientError(message: reason) }
            var body = ["username": username.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(), "password": password]
            if registering { body["confirmation"] = confirmation }
            let result = try await client().request("POST", "api/auth/password/\(registering ? "register" : "login")", body: body)
            try acceptLogin(result)
        }
    }
    func bindPassword(username: String, password: String, confirmation: String) async {
        await run {
            let form = PasswordForm(username: username, password: password, confirmation: confirmation, registering: true)
            if let reason = form.issues.first { throw ClientError(message: reason) }
            let result = try await authorized("POST", "api/auth/password/bind", body: ["username": username.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(), "password": password, "confirmation": confirmation])
            try apply(result); message = "用户名密码已设置"
        }
    }
    func refresh() async { await run { try apply(await authorized("GET", "api/me")) } }
    func createInvite() async { await run { try apply(await authorized("POST", "api/invites")) } }
    func cancelInvite() async { await run { try apply(await authorized("DELETE", "api/invites/current")) } }
    func acceptInvite(_ value: String) async {
        await run { try apply(await authorized("POST", "api/invites/accept", body: ["code": try Input.invite(value)])) }
    }
    func logout(localOnly: Bool = false) async {
        await run {
            if !localOnly, session != nil {
                _ = try await authorized("POST", "api/auth/logout")
            }
            try clear()
            message = localOnly ? "已清除本机登录，服务端会话将在到期后失效" : "已退出登录"
        }
    }
}
