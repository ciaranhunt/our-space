import XCTest
import UIKit
@testable import OurPlace

final class ContractTests: XCTestCase {
    func testRealKeychainSessionRoundTrip() throws {
        let store = KeychainStore(account: "contract-test-" + UUID().uuidString)
        defer { try? store.remove() }
        XCTAssertNil(try store.load())
        let original = Session(token: "synthetic-session", expiresAt: 4000000000000, server: "https://example.com")
        try store.save(original)
        XCTAssertEqual(try store.load()?.token, original.token)
        try store.save(Session(token: "synthetic-updated", expiresAt: original.expiresAt, server: original.server))
        XCTAssertEqual(try store.load()?.token, "synthetic-updated")
        try store.remove()
        XCTAssertNil(try store.load())
    }
    func testContentResponseAndCivilDates() throws {
        let data = Data(#"{"ok":true,"items":[{"id":12,"authorId":"a","text":"记录","done":false,"version":3,"createdAt":1000,"updatedAt":2000}],"nextBefore":12}"#.utf8)
        let result = try JSONDecoder().decode(APIResponse.self, from: data)
        XCTAssertEqual(result.items?.first?.version, 3)
        XCTAssertEqual(result.items?.first?.text, "记录")
        XCTAssertEqual(result.nextBefore, 12)
        let zone = TimeZone(identifier: "America/Los_Angeles")!
        var calendar = Calendar(identifier: .gregorian); calendar.timeZone = zone
        let a = calendar.date(from: DateComponents(year: 2025, month: 3, day: 9))!
        let b = calendar.date(from: DateComponents(year: 2025, month: 3, day: 10))!
        XCTAssertEqual(CivilDays.difference(from: a, to: b, timeZone: zone), 1)
        XCTAssertEqual(CivilDays.difference(from: b, to: a, timeZone: zone), -1)
        XCTAssertEqual(CivilDays.difference(from: a, to: a, timeZone: zone), 0)
    }
    @MainActor func testDeploymentEndpointIgnoresUserEditedDefaults() throws {
        let defaults = UserDefaults(suiteName: UUID().uuidString)!
        defaults.set("https://untrusted.example.com", forKey: "apiServer")
        let model = SpaceModel(store: MemoryStore(nil), defaults: defaults)
        let configured = Bundle.main.object(forInfoDictionaryKey: "APIBaseURL") as? String
        XCTAssertEqual(model.server, configured)
        XCTAssertEqual(try Input.server(model.server).scheme, "https")
        XCTAssertNotEqual(model.server, defaults.string(forKey: "apiServer"))
    }
    func testPasswordInputBoundaries() {
        XCTAssertTrue(Input.validUsername(" Test_user "))
        XCTAssertFalse(Input.validUsername("1user"))
        XCTAssertFalse(Input.validUsername("用户名"))
        XCTAssertTrue(Input.validPassword(String(repeating: "a", count: 72)))
        XCTAssertFalse(Input.validPassword(String(repeating: "a", count: 73)))
        XCTAssertFalse(Input.validPassword(String(repeating: "字", count: 25)))
        XCTAssertFalse(Input.validPassword("short"))
    }
    func testPasswordFormExplainsInvalidInputAndModeChanges() {
        var form = PasswordForm()
        XCTAssertEqual(form.issues.first, "请输入用户名")
        form.username = "1invalid"; form.password = "12345678"; form.confirmation = "different"
        XCTAssertEqual(form.issues.count, 3)
        XCTAssertTrue(form.issues.contains { $0.contains("至少12") })
        XCTAssertTrue(form.issues.contains("两次密码不一致"))
        form.username = " Valid_user "; form.password = "a-valid-test-password"; form.confirmation = form.password
        XCTAssertTrue(form.issues.isEmpty)
        form.setMode(false)
        XCTAssertEqual(form.normalizedUsername, "valid_user")
        XCTAssertTrue(form.password.isEmpty); XCTAssertTrue(form.confirmation.isEmpty)
        form.password = "short"; form.confirmation = "ignored"
        XCTAssertTrue(form.issues.isEmpty, "Login must not apply registration length or confirmation")
        form.password = String(repeating: "a", count: 73)
        XCTAssertTrue(form.issues.first?.contains("最多72") == true)
        form.setMode(true)
        XCTAssertTrue(form.password.isEmpty); XCTAssertTrue(form.confirmation.isEmpty)
    }
    @MainActor func testSubmitValidationRequestFailureAndRetryReleaseBusy() async throws {
        let config = URLSessionConfiguration.ephemeral
        config.protocolClasses = [MockURLProtocol.self]
        let transport = URLSession(configuration: config)
        defer { transport.invalidateAndCancel(); MockURLProtocol.handler = nil }
        var requests = 0
        let store = MemoryStore(nil)
        let model = SpaceModel(store: store, defaults: UserDefaults(suiteName: UUID().uuidString)!, clientFactory: { APIClient(base: $0, transport: transport) })
        MockURLProtocol.handler = { request in
            requests += 1
            XCTAssertEqual(request.url?.path, "/api/auth/password/login")
            throw URLError(.timedOut)
        }
        await model.passwordLogin(username: "1invalid", password: "short", confirmation: "no", registering: true)
        XCTAssertEqual(requests, 0); XCTAssertFalse(model.busy)
        XCTAssertTrue(model.message.contains("用户名需"))
        await model.passwordLogin(username: "valid_user", password: "short", confirmation: "ignored", registering: false)
        XCTAssertEqual(requests, 1); XCTAssertFalse(model.busy)
        XCTAssertTrue(model.message.contains("操作未完成"))
        MockURLProtocol.handler = { request in
            requests += 1
            XCTAssertEqual(request.url?.path, "/api/auth/password/login")
            return (200, Data(#"{"ok":true,"user":{"id":"test","username":"valid_user","personalSpaceId":"personal","couple":{"isPaired":false,"memberCount":0,"spaceId":null}},"invite":null,"token":"test-token","expiresAt":4000000000000}"#.utf8))
        }
        await model.passwordLogin(username: "valid_user", password: "valid-test-password", confirmation: "ignored", registering: false)
        XCTAssertEqual(requests, 2); XCTAssertFalse(model.busy)
        XCTAssertEqual(store.session?.token, "test-token")
        await model.logout(localOnly: true)
        XCTAssertNil(store.session)
    }
    @MainActor func testBusyGuardAndCancellationAlwaysRelease() async {
        let model = SpaceModel(store: MemoryStore(nil), defaults: UserDefaults(suiteName: UUID().uuidString)!)
        await model.run {
            XCTAssertTrue(model.busy)
            await model.run { XCTFail("Busy operation must not submit twice") }
            throw CancellationError()
        }
        XCTAssertFalse(model.busy)
        await model.run { XCTAssertTrue(model.busy) }
        XCTAssertFalse(model.busy)
    }
    func testCoupleCivilDatesAndMoodOptions() {
        XCTAssertNil(PlaceDates.date("2025-02-29"))
        XCTAssertEqual(PlaceDates.distance("2024-03-01", today: "2024-02-28"), 2)
        XCTAssertEqual(PlaceDates.caption("2024-02-28", today: "2024-03-01"), "已过 2 天")
        XCTAssertEqual(PlaceDates.caption("2024-03-01", today: "2024-03-01"), "就在今天")
        XCTAssertEqual(Set(MoodOption.all.map(\.id)).count, 5)
        XCTAssertEqual(PlaceDates.calendar.timeZone.secondsFromGMT(), 28800)
        XCTAssertNotEqual(PlaceSpace.personal, PlaceSpace.couple)
    }
    func testServerIsHTTPSOriginOnly() throws {
        XCTAssertEqual(try Input.server(" https://API.Example.com/ ").absoluteString, "https://api.example.com")
        for value in ["", "http://example.com", "https://user:pass@example.com", "https://example.com/api", "https://example.com?token=secret", "https://example.com/#x", "https://example.com:0"] {
            XCTAssertThrowsError(try Input.server(value), value)
        }
    }
    func testCodesRemainStrings() throws {
        XCTAssertTrue(Input.validCode("012345"))
        XCTAssertFalse(Input.validCode("12345"))
        XCTAssertFalse(Input.validCode("012345\n"))
        XCTAssertFalse(Input.validCode("１２３４５６"))
        XCTAssertEqual(try Input.invite("  ABCDEF0123456789ABCDEF0123456789  "), "abcdef0123456789abcdef0123456789")
        XCTAssertThrowsError(try Input.invite("short"))
    }
    func testExistingGoResponseAndMillisecondExpiry() throws {
        let data = Data(#"{"ok":true,"user":{"id":"u1","personalSpaceId":"p1","couple":{"isPaired":false,"memberCount":0,"spaceId":null}},"invite":{"code":"abcdef0123456789abcdef0123456789","expiresAt":2000000000000},"token":"test","expiresAt":2000000000000}"#.utf8)
        let result = try JSONDecoder().decode(APIResponse.self, from: data)
        XCTAssertNil(result.user?.email)
        XCTAssertEqual(result.user?.personalSpaceId, "p1")
        XCTAssertEqual(result.invite?.expiry.timeIntervalSince1970, 2000000000)
        let session = Session(token: "test", expiresAt: 2000000000000, server: "https://example.com")
        XCTAssertTrue(session.isValid(at: Date(timeIntervalSince1970: 1999999999)))
        XCTAssertFalse(session.isValid(at: Date(timeIntervalSince1970: 2000000000)))
    }
    func testTransportUsesExistingAPIContractAndPreservesErrors() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        let client = APIClient(base: URL(string: "https://example.com")!, transport: URLSession(configuration: configuration))
        MockURLProtocol.handler = { request in
            XCTAssertEqual(request.url?.path, "/api/auth/email/login")
            XCTAssertEqual(request.httpMethod, "POST")
            XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer test-session")
            return (401, Data(#"{"ok":false,"code":"UNAUTHENTICATED","message":"登录已过期，请重新登录"}"#.utf8))
        }
        defer { MockURLProtocol.handler = nil }
        do {
            _ = try await client.request("POST", "api/auth/email/login", body: ["email": "name@example.com", "code": "012345"], token: "test-session")
            XCTFail("401 must throw")
        } catch let error as ClientError {
            XCTAssertEqual(error.status, 401)
            XCTAssertEqual(error.message, "登录已过期，请重新登录")
        }
    }
    @MainActor func testRestorationRejectsDifferentServerAndExpiredSession() async {
        for session in [Session(token: "test", expiresAt: 1, server: "https://example.com"),
                        Session(token: "test", expiresAt: 4000000000000, server: "https://other.example.com")] {
            // Each case starts as a fresh installation, without the preceding logout marker.
            let suite = UUID().uuidString
            let defaults = UserDefaults(suiteName: suite)!
            defer { defaults.removePersistentDomain(forName: suite) }
            defaults.set("https://example.com", forKey: "apiServer")
            let store = MemoryStore(session)
            let model = SpaceModel(store: store, defaults: defaults)
            await model.restore()
            XCTAssertTrue(model.ready)
            XCTAssertNil(model.session)
            XCTAssertNil(store.session)
        }
    }
    @MainActor func testLocalLogoutCannotRestoreCredentialAfterKeychainDeleteFailure() async {
        let defaults = UserDefaults(suiteName: UUID().uuidString)!
        defaults.set("https://example.com", forKey: "apiServer")
        let store = MemoryStore(Session(token: "test", expiresAt: 4000000000000, server: "https://example.com"))
        store.failRemove = true
        let model = SpaceModel(store: store, defaults: defaults)
        await model.logout(localOnly: true)
        XCTAssertTrue(defaults.bool(forKey: "ignoreStoredSession"))
        let restored = SpaceModel(store: store, defaults: defaults)
        await restored.restore()
        XCTAssertNil(restored.session)
        XCTAssertTrue(restored.ready)
    }
    @MainActor func testChangingServerClearsStoredCredentials() async {
        let store = MemoryStore(Session(token: "test", expiresAt: 4000000000000, server: "https://old.example.com"))
        let defaults = UserDefaults(suiteName: UUID().uuidString)!
        let model = SpaceModel(store: store, defaults: defaults)
        await model.configure("https://new.example.com/")
        XCTAssertNil(store.session)
        XCTAssertEqual(model.server, "https://new.example.com")
        XCTAssertEqual(defaults.string(forKey: "apiServer"), model.server)
    }
}
private final class MemoryStore: SessionStore {
    var session: Session?
    var failRemove = false
    init(_ session: Session?) { self.session = session }
    func load() throws -> Session? { session }
    func save(_ session: Session) throws { self.session = session }
    func remove() throws {
        if failRemove { throw ClientError(message: "Keychain locked") }
        session = nil
    }
}

private final class MockURLProtocol: URLProtocol {
    static var handler: ((URLRequest) throws -> (Int, Data))?
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        do {
            guard let handler = Self.handler else { throw URLError(.badServerResponse) }
            let (status, data) = try handler(request)
            let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch { client?.urlProtocol(self, didFailWithError: error) }
    }
    override func stopLoading() { }
}

final class PluginCycleTests: XCTestCase {
    func testEstimateNeedsHistoryAndShowsCivilRange() {
        XCTAssertNil(CyclePrediction.estimate([], reference: 28))
        XCTAssertNil(CyclePrediction.estimate(["2026-01-01", "2026-01-29"], reference: 28))
        XCTAssertEqual(CyclePrediction.estimate(["2026-01-01", "2026-01-29", "2026-02-26"], reference: 28), CycleEstimate(start: "2026-03-24", end: "2026-03-28"))
        XCTAssertNil(CyclePrediction.estimate(["2026-01-01", "2026-01-05", "2026-02-02"], reference: 28))
        XCTAssertNil(CyclePrediction.estimate(["2026-01-01", "2026-01-01", "2026-02-01"], reference: 28))
        XCTAssertEqual(PlaceDates.day(Date(timeIntervalSince1970: 1798732800)), "2027-01-01")
    }
    @MainActor func testPluginRegistryAndGenderEntry() {
        let store = PluginStore()
        XCTAssertEqual(store.features(gender: "unspecified").map(\.id), ["todos", "notes", "dates", "inventory"])
        XCTAssertTrue(store.features(gender: "female").contains { $0.id == "periods" })
        store.preferences[0].enabled = false
        XCTAssertFalse(store.features(gender: "female").contains { $0.id == "todos" })
        XCTAssertEqual(SpaceFeature.couple.count, 6)
        let couple = PluginStore(scope: .couple)
        XCTAssertEqual(couple.features(gender: "unspecified").map(\.id), ["records", "todos", "anniversaries", "moods", "memories", "meals"])
        XCTAssertEqual(Array(couple.features(gender: "unspecified").prefix(couple.scope.tabLimit)).map(\.id), ["records", "todos", "anniversaries", "moods"])
        couple.preferences.swapAt(0, 4)
        couple.preferences[4].enabled = false
        XCTAssertEqual(couple.features(gender: "unspecified").map(\.id), ["memories", "todos", "anniversaries", "moods", "meals"])
        XCTAssertEqual(Set(store.features(gender: "female").map(\.id)), ["notes", "dates", "inventory", "periods"])
    }
}

@MainActor final class PrivatePhotoStateTests: XCTestCase {
    func testRepeatedLoadsReuseDecodedImageAndNewIDLoadsAgain() async throws {
        let fixture = UIGraphicsImageRenderer(size: CGSize(width: 2, height: 2)).pngData { context in
            UIColor.green.setFill(); context.fill(CGRect(x: 0, y: 0, width: 2, height: 2))
        }
        let state = PrivatePhotoState()
        var reads = 0
        let fetch: (String) async throws -> Data = { _ in reads += 1; return fixture }
        try await state.load(id: "first", fetch: fetch)
        for _ in 0..<10 { try await state.load(id: "first", fetch: fetch) }
        XCTAssertEqual(reads, 1, "View updates must not repeatedly download an already decoded photo")
        XCTAssertNotNil(state.image)
        try await state.load(id: "second", fetch: fetch)
        XCTAssertEqual(reads, 2)
        do { try await state.load(id: "invalid") { _ in Data() }; XCTFail("Invalid image must fail") }
        catch { XCTAssertNil(state.image) }
        try await state.load(id: "invalid", fetch: fetch)
        XCTAssertNotNil(state.image, "A failed download must remain retryable")
    }
}
