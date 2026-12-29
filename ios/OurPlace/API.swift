import Foundation

struct PublicMember: Decodable, Identifiable { let id: String; let name: String; let gender: String }
struct Couple: Decodable {
    let members: [PublicMember]?
    let isPaired: Bool
    let memberCount: Int
    let spaceId: String?
}
struct User: Decodable {
    let gender: String?
    let id: String
    let username: String?
    let email: String?
    let personalSpaceId: String
    let couple: Couple
}
struct Invite: Decodable {
    let code: String
    let expiresAt: Double
    var expiry: Date { Date(timeIntervalSince1970: expiresAt / 1000) }
}
struct APIResponse: Decodable {
    let entries: [ModuleItem]?
    let entry: ModuleItem?
    let mediaId: String?
    let plugins: [PluginPreference]?
    let scope: String?
    let preferenceVersion: Int64?
    let gender: String?
    let cycleDays: Int?
    let ok: Bool
    let stats: [String: Int]?
    let today: String?
    let timezone: String?
    let items: [ContentItem]?
    let nextBefore: Int64?
    let item: ContentItem?
    let user: User?
    let invite: Invite?
    let token: String?
    let expiresAt: Double?
    let code: String?
    let message: String?
}
struct Session: Codable {
    let token: String
    let expiresAt: Double
    let server: String
    func isValid(at date: Date = Date()) -> Bool {
        !token.isEmpty && expiresAt > date.timeIntervalSince1970 * 1000
    }
}
struct ClientError: LocalizedError {
    let message: String
    var status = 0
    var errorDescription: String? { message }
}
enum Input {
    static func validUsername(_ value: String) -> Bool {
        value.trimmingCharacters(in: .whitespacesAndNewlines).lowercased().range(of: #"^[a-z][a-z0-9_]{2,31}$"#, options: .regularExpression) != nil
    }
    static func validPassword(_ value: String) -> Bool { (12...72).contains(value.utf8.count) && !value.contains("\0") }

    static func server(_ value: String) throws -> URL {
        let text = value.trimmingCharacters(in: .whitespacesAndNewlines)
        guard var parts = URLComponents(string: text), parts.scheme?.lowercased() == "https",
              let host = parts.host, !host.isEmpty, parts.user == nil, parts.password == nil,
              parts.query == nil, parts.fragment == nil, parts.path.isEmpty || parts.path == "/",
              parts.port == nil || (1...65535).contains(parts.port!), let _ = parts.url else {
            throw ClientError(message: "请输入有效的 HTTPS 服务根地址，不含路径、账号或查询参数")
        }
        parts.scheme = "https"
        parts.host = host.lowercased()
        parts.path = ""
        guard let url = parts.url else { throw ClientError(message: "服务地址无效") }
        return url
    }
    static func email(_ value: String) -> String {
        value.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
    }
    static func validEmail(_ value: String) -> Bool {
        let text = email(value)
        return text.count <= 254 && text.range(of: #"^[^\s@]+@[^\s@]+\.[^\s@]+$"#, options: .regularExpression) != nil
    }
    static func validCode(_ value: String) -> Bool {
        value.utf8.count == 6 && value.range(of: #"^[0-9]{6}$"#, options: .regularExpression) != nil
    }
    static func invite(_ value: String) throws -> String {
        let code = value.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard code.range(of: #"^[a-f0-9]{32}$"#, options: .regularExpression) != nil else {
            throw ClientError(message: "请输入完整的 32 位邀请码")
        }
        return code
    }
}

// Prevent an API redirect from forwarding credentials to another origin (or HTTP).
final class NoRedirect: NSObject, URLSessionTaskDelegate {
    func urlSession(_ session: URLSession, task: URLSessionTask,
                    willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest,
                    completionHandler: @escaping (URLRequest?) -> Void) {
        completionHandler(nil)
    }
}
private enum HTTPTransport {
    static let shared = URLSession(configuration: .ephemeral, delegate: NoRedirect(), delegateQueue: nil)
}
struct APIClient {
    let base: URL
    var transport: URLSession = HTTPTransport.shared
    func request(_ method: String, _ path: String, body: [String: String]? = nil,
                 token: String? = nil, payload: Data? = nil) async throws -> APIResponse {
        var request = URLRequest(url: path.isEmpty ? base : base.appendingPathComponent(path))
        request.httpMethod = method
        request.timeoutInterval = 45
        request.cachePolicy = .reloadIgnoringLocalCacheData
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if let token { request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization") }
        if let body { request.httpBody = try JSONEncoder().encode(body) } else { request.httpBody = payload }
        let (data, response) = try await transport.data(for: request)
        guard let http = response as? HTTPURLResponse else { throw ClientError(message: "服务响应无效") }
        let result = try? JSONDecoder().decode(APIResponse.self, from: data)
        guard (200..<300).contains(http.statusCode), let result, result.ok else {
            throw ClientError(message: result?.message ?? "服务响应异常（\(http.statusCode)）", status: http.statusCode)
        }
        return result
    }
}
