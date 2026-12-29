import XCTest

@MainActor final class ExperienceTests: XCTestCase {
    func testAccountSpacesAndCoupleExperience() async throws {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments += [
            "-ui-testing-no-password-autofill",
            "-AppleLanguages", "(en)",
            "-AppleLocale", "en_US"
        ]
        app.launch()
        XCTAssertTrue(app.buttons["auth.submit"].waitForExistence(timeout: 30))
        XCTAssertTrue(app.buttons["auth.submit"].isEnabled, "Empty form must allow a tap with an explanation")
        screenshot("01-register-light", app)
        app.swipeUp()
        app.buttons["auth.submit"].tap()
        app.swipeDown()
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@", "请输入用户名")).firstMatch.exists)
        let suffix = UUID().uuidString.replacingOccurrences(of: "-", with: "").prefix(8).lowercased()
        let username = "ui_" + suffix
        try await enterText(username, into: app.textFields["auth.username"], app: app)
        try enterPassword("ui-test-password-long", fieldIdentifier: "auth.password", app: app)
        try enterPassword("ui-test-password-long", fieldIdentifier: "auth.confirmation", app: app)
        app.swipeUp()
        app.buttons["auth.submit"].tap()
        // Entering the authenticated shell mounts both native tab views. On the
        // slow Intel CI simulator, querying accessibility during that transition
        // can hit XCUITest's snapshot timeout even though registration succeeded.
        // Let the local request save the Keychain session, then verify the real
        // persisted state through the relaunch below.
        try await waitForRegistration(username: username, password: "ui-test-password-long")
        app.terminate()
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["待办"].waitForExistence(timeout: 45), "Registration must restore from the real Keychain after relaunch")
        screenshot("02-personal-todos", app)
        app.tabBars.buttons["随手记"].tap()
        screenshot("03-personal-notes", app)
        try await tapWhenReady(app.buttons["entry.add"], name: "notes-add", app: app)
        try await enterText("A note worth keeping", into: app.textViews["entry.text"], app: app)
        app.swipeUp(); app.buttons["entry.save"].tap()
        XCTAssertTrue(app.staticTexts["A note worth keeping"].waitForExistence(timeout: 10))
        app.staticTexts["A note worth keeping"].tap()
        XCTAssertTrue(app.buttons["编辑"].waitForExistence(timeout: 5))
        app.buttons["编辑"].tap()
        XCTAssertFalse(app.buttons["space.personal"].exists && app.buttons["space.personal"].isHittable, "Editing must block personal space switching")
        XCTAssertFalse(app.buttons["space.couple"].exists && app.buttons["space.couple"].isHittable, "Editing must block couple space switching")
        XCTAssertFalse(app.tabBars.buttons["日期计算"].exists && app.tabBars.buttons["日期计算"].isHittable, "Editing must block tab switching")
        app.textViews["entry.text"].tap(); app.textViews["entry.text"].typeText(" updated")
        let editedNote = try await editedValue(app.textViews["entry.text"], original: "A note worth keeping", app: app)
        app.swipeUp(); app.buttons["entry.save"].tap()
        XCTAssertTrue(app.staticTexts[editedNote].waitForExistence(timeout: 10))
        screenshot("03b-personal-note-edited", app)
        app.tabBars.buttons["日期计算"].tap()
        screenshot("04-personal-dates", app)
        app.tabBars.buttons["随手记"].tap()
        XCTAssertTrue(app.staticTexts[editedNote].exists, "Each tab must preserve its navigation path")
        screenshot("05-space-switcher", app)
        switchSpace("space.couple", app)
        XCTAssertTrue(app.buttons["couple.invite"].waitForExistence(timeout: 5))
        screenshot("06-unpaired-records", app)
        app.buttons["couple.invite"].tap()
        let create = app.buttons["创建邀请码"]
        await fulfillment(of: [XCTNSPredicateExpectation(predicate: NSPredicate(format: "enabled == true"), object: create)], timeout: 10)
        create.tap()
        let codeLabel = app.staticTexts["invite.code"]
        XCTAssertTrue(codeLabel.waitForExistence(timeout: 10))
        let code = codeLabel.label
        XCTAssertEqual(code.count, 32)
        let partner = try await request("api/auth/password/register", body: ["username": "partner_" + suffix, "password": "ui-test-partner-password", "confirmation": "ui-test-partner-password"])
        let token = try XCTUnwrap(partner["token"] as? String)
        _ = try await request("api/invites/accept", body: ["code": code], token: token)
        app.swipeUp(); app.buttons["invite.refresh"].tap()
        XCTAssertTrue(app.staticTexts["已经连接在一起"].waitForExistence(timeout: 10))
        app.navigationBars.buttons.firstMatch.tap()
        XCTAssertTrue(app.buttons["entry.add"].waitForExistence(timeout: 10))
        screenshot("07-couple-records", app)
        app.tabBars.buttons["共同待办"].tap()
        try await tapWhenReady(app.buttons["entry.add"], name: "couple-todos-add", app: app)
        try await enterText("Walk together under the sky", into: app.textViews["entry.text"], app: app)
        app.swipeUp(); app.buttons["entry.save"].tap()
        XCTAssertTrue(app.staticTexts["Walk together under the sky"].waitForExistence(timeout: 10))
        screenshot("08-couple-todos", app)
        app.staticTexts["Walk together under the sky"].tap()
        app.buttons["完成这件事"].tap()
        XCTAssertTrue(app.buttons["标为未完成"].waitForExistence(timeout: 10))
        switchSpace("space.personal", app)
        XCTAssertTrue(app.staticTexts[editedNote].waitForExistence(timeout: 5), "Personal selection and detail path must survive space switching")
        switchSpace("space.couple", app)
        XCTAssertTrue(app.buttons["标为未完成"].waitForExistence(timeout: 5), "Couple detail must survive space switching")
        app.tabBars.buttons["纪念日"].tap()
        try await tapWhenReady(app.buttons["entry.add"], name: "anniversaries-add", app: app)
        try await enterText("Our first UI journey", into: app.textViews["entry.text"], app: app)
        app.swipeUp(); app.buttons["entry.save"].tap()
        XCTAssertTrue(app.staticTexts["Our first UI journey"].waitForExistence(timeout: 10))
        screenshot("09-couple-anniversaries", app)
        app.tabBars.buttons["心情"].tap()
        try await tapWhenReady(app.buttons["entry.add"], name: "mood-add", app: app)
        XCTAssertTrue(app.buttons["平静"].waitForExistence(timeout: 5), "Mood editor must open after the list finishes loading")
        app.buttons["平静"].tap(); app.buttons["entry.save"].tap()
        XCTAssertTrue(app.staticTexts["平静"].waitForExistence(timeout: 10))
        screenshot("10-couple-mood", app)
        try await configureCouplePlugins(app)
        try await newModules(app, partnerToken: token, editedNote: editedNote)
        app.buttons["account.open"].tap()
        XCTAssertTrue(app.staticTexts["账户与设置"].waitForExistence(timeout: 5))
        screenshot("07-account", app)
        app.swipeUp(); app.buttons["account.logout.open"].tap()
        // iOS 26 exposes each native alert action as an outer Button and a
        // nested Button with the same identifier. Select the outer match.
        let cancelLogout = app.alerts.buttons.matching(identifier: "account.logout.cancel").firstMatch
        guard cancelLogout.waitForExistence(timeout: 5) else { XCTFail("Logout must offer a native cancel action"); return }
        cancelLogout.tap()
        XCTAssertTrue(app.alerts.firstMatch.waitForNonExistence(timeout: 5), "Cancel must dismiss the native alert")
        XCTAssertTrue(app.buttons["account.logout.open"].waitForExistence(timeout: 5), "Cancel must preserve the logged-in account")
        app.buttons["account.logout.open"].tap()
        let confirmLogout = app.alerts.buttons.matching(identifier: "account.logout.confirm").firstMatch
        await fulfillment(of: [XCTNSPredicateExpectation(predicate: NSPredicate(format: "hittable == true"), object: confirmLogout)], timeout: 5)
        guard confirmLogout.waitForExistence(timeout: 5), confirmLogout.isHittable else {
            screenshot("logout-confirmation-failure", app)
            let hierarchy = XCTAttachment(string: app.debugDescription); hierarchy.name = "logout-failure-hierarchy"; hierarchy.lifetime = .keepAlways; add(hierarchy)
            XCTFail("Native logout confirmation must be visible and tappable"); return
        }
        screenshot("07b-logout-confirmation", app)
        confirmLogout.tap()
        guard app.buttons["auth.submit"].waitForExistence(timeout: 10) else {
            screenshot("logout-result-failure", app)
            XCTFail("Confirmed logout must return to account entry"); return
        }
        app.segmentedControls.buttons["欢迎回来"].tap()
        screenshot("08-login", app)
        XCTAssertTrue(app.buttons["auth.submit"].isEnabled)
        XCTAssertFalse(app.secureTextFields["auth.confirmation"].exists)
        try await enterText(username, into: app.textFields["auth.username"], app: app)
        try enterPassword("ui-test-password-long", fieldIdentifier: "auth.password", app: app)
        app.swipeUp(); app.buttons["auth.submit"].tap()
        try await Task.sleep(nanoseconds: 5_000_000_000)
        app.terminate()
        app.launch()
        XCTAssertTrue(app.tabBars.buttons["待办"].waitForExistence(timeout: 45), "Existing account must log in again and restore its Keychain session")
        screenshot("08b-relogin-home", app)
    }
    private func configureCouplePlugins(_ app: XCUIApplication) async throws {
        try selectLibrary(app)
        screenshot("10b-couple-library", app)
        try tapPluginManagement(app)
        let anniversaries = app.switches["plugin.anniversaries"]
        guard anniversaries.waitForExistence(timeout: 10) else {
            screenshot("couple-plugin-management-unavailable", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "couple-plugin-management-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("Couple plugin management must render the persisted anniversaries toggle")
            throw InputFailure.incompleteSecureInput
        }
        screenshot("10c-couple-plugin-management", app)
        try await setPlugin("anniversaries", enabled: false, app: app)
        app.buttons["plugins.save"].tap()
        let anniversaryTab = app.tabBars.buttons.matching(NSPredicate(format: "label == %@", "纪念日")).firstMatch
        XCTAssertTrue(anniversaryTab.waitForNonExistence(timeout: 10), "Disabling a couple plugin must remove its configured tab")
        screenshot("10d-couple-plugin-tab-hidden", app)
        try tapPluginManagement(app)
        XCTAssertEqual(app.switches["plugin.anniversaries"].value as? String, "0")
        try await setPlugin("anniversaries", enabled: true, app: app)
        app.buttons["plugins.save"].tap()
        XCTAssertTrue(anniversaryTab.waitForExistence(timeout: 10), "Re-enabling a couple plugin must restore its configured tab")
        try await tapWhenReady(anniversaryTab, name: "restored-anniversary", app: app)
        XCTAssertTrue(app.staticTexts["Our first UI journey"].waitForExistence(timeout: 20), "Re-enabling must preserve shared data")
    }
    private func tapPluginManagement(_ app: XCUIApplication) throws {
        let button = app.buttons["plugins.manage"]
        for _ in 0..<6 {
            if button.exists && button.isHittable {
                button.tap()
                return
            }
            app.swipeUp()
        }
        guard button.waitForExistence(timeout: 3), button.isHittable else {
            screenshot("plugin-management-entry-unreachable", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "plugin-management-entry-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("Plugin management must be reachable in the feature library")
            throw InputFailure.incompleteSecureInput
        }
        button.tap()
    }
    private func newModules(_ app: XCUIApplication, partnerToken: String, editedNote: String) async throws {
        switchSpace("space.personal", app)
        try selectLibrary(app)
        screenshot("11a-personal-library", app)
        try tapPluginManagement(app)
        let notes = app.switches["plugin.notes"]
        guard notes.waitForExistence(timeout: 10) else {
            screenshot("plugin-management-unavailable", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "plugin-management-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("Plugin management must render the persisted notes toggle")
            throw InputFailure.incompleteSecureInput
        }
        screenshot("11b-plugin-management", app)
        try await setPlugin("notes", enabled: false, app: app)
        app.buttons["plugins.save"].tap()
        XCTAssertTrue(app.buttons["plugins.manage"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.tabBars.buttons["随手记"].waitForNonExistence(timeout: 10))
        screenshot("11-plugin-disabled-data-preserved", app)
        try tapPluginManagement(app)
        XCTAssertEqual(app.switches["plugin.notes"].value as? String, "0")
        try await setPlugin("notes", enabled: true, app: app)
        app.buttons["plugins.save"].tap()
        XCTAssertTrue(app.tabBars.buttons["随手记"].waitForExistence(timeout: 10))
        app.tabBars.buttons["随手记"].tap()
        XCTAssertTrue(app.staticTexts[editedNote].waitForExistence(timeout: 10), "Disabling must preserve data")
        try selectLibrary(app)
        app.buttons["feature.inventory"].tap()
        try await tapWhenReady(app.buttons["module.add"], name: "inventory-add", app: app)
        try await enterText("Blue sweater", into: app.textFields["module.name"], app: app)
        try await enterText("Bedroom / Wardrobe / Drawer 2", into: app.textFields["module.location"], app: app)
        app.buttons["module.save"].tap()
        XCTAssertTrue(app.staticTexts["Blue sweater"].waitForExistence(timeout: 10))
        app.buttons["module.filter"].tap()
        try await enterText("sweater", into: app.textFields["filter.keyword"], app: app)
        try await enterText("Wardrobe", into: app.textFields["filter.location"], app: app)
        app.buttons["filter.apply"].tap()
        XCTAssertTrue(app.staticTexts["Blue sweater"].waitForExistence(timeout: 10))
        app.buttons["module.filter"].tap()
        screenshot("12-inventory-search", app)
        app.staticTexts["Blue sweater"].tap()
        app.buttons["module.edit"].tap()
        app.textFields["module.name"].tap(); app.textFields["module.name"].typeText(" updated")
        let editedInventory = try await editedValue(app.textFields["module.name"], original: "Blue sweater", app: app)
        app.buttons["module.save"].tap()
        XCTAssertTrue(app.staticTexts[editedInventory].waitForExistence(timeout: 10))
        try selectLibrary(app)
        // Pop to the library root through the native back button.
        for _ in 0..<3 { if app.buttons["profile.open"].exists { break }; app.navigationBars.buttons.firstMatch.tap() }
        app.buttons["profile.open"].tap()
        app.buttons["profile.gender"].tap()
        app.buttons["女生"].tap()
        app.buttons["profile.save"].tap()
        XCTAssertTrue(app.staticTexts["已保存"].waitForExistence(timeout: 10))
        screenshot("13-member-gender", app)
        app.navigationBars.buttons.firstMatch.tap()
        app.buttons["feature.periods"].tap()
        XCTAssertTrue(app.staticTexts["cycle.insufficient"].waitForExistence(timeout: 10))
        app.buttons["cycle.add"].tap(); app.buttons["cycle.save"].tap()
        XCTAssertTrue(app.staticTexts["尚未记录结束日期"].waitForExistence(timeout: 10))
        screenshot("14-private-cycle-history", app)
        let partnerCycles = try await request("api/modules/periods", body: [:], token: partnerToken, method: "GET")
        XCTAssertEqual((partnerCycles["entries"] as? [[String: Any]])?.count, 0, "Partner must not receive the private UI-created record")
        switchSpace("space.couple", app)
        try selectLibrary(app)
        XCTAssertFalse(app.buttons["feature.periods"].exists)
        app.buttons["feature.memories"].tap()
        try await tapWhenReady(app.buttons["module.add"], name: "memories-add", app: app)
        try await enterText("A photo together", into: app.textFields["module.name"], app: app)
        try await enterText("Shanghai Park", into: app.textFields["module.location"], app: app)
        app.buttons["module.photo"].tap()
        try pickPhoto(app)
        app.buttons["module.save"].tap()
        try requireRecord("A photo together", app: app)
        app.buttons["module.filter"].tap()
        try await enterText("Shanghai", into: app.textFields["filter.location"], app: app)
        let dateFilter = app.switches["filter.dates"]
        let nativeDateFilter = dateFilter.switches.firstMatch
        (nativeDateFilter.exists ? nativeDateFilter : dateFilter).tap()
        XCTAssertEqual(dateFilter.value as? String, "1")
        screenshot("15b-photo-combined-date-location-filter", app)
        app.buttons["filter.apply"].tap(); app.buttons["module.filter"].tap()
        XCTAssertTrue(app.staticTexts["A photo together"].waitForExistence(timeout: 10))
        app.staticTexts["A photo together"].tap()
        try await requireLoadedPhoto(app)
        screenshot("15-photo-upload-detail", app)
        app.buttons["module.edit"].tap()
        app.textFields["module.name"].tap(); app.textFields["module.name"].typeText(" updated")
        let editedMemory = try await editedValue(app.textFields["module.name"], original: "A photo together", app: app)
        app.buttons["module.save"].tap()
        XCTAssertTrue(app.staticTexts[editedMemory].waitForExistence(timeout: 10))
        app.buttons["module.delete"].tap(); app.alerts.buttons.matching(identifier: "module.delete.confirm").firstMatch.tap()
        try requireModuleList(app)
        app.navigationBars.buttons.firstMatch.tap()
        app.buttons["feature.meals"].tap()
        try await tapWhenReady(app.buttons["module.add"], name: "meals-add", app: app)
        try await enterText("Noodles", into: app.textFields["module.name"], app: app)
        try await enterText("Corner restaurant", into: app.textFields["module.location"], app: app)
        app.buttons["module.photo"].tap(); try pickPhoto(app)
        app.buttons["module.save"].tap()
        try requireRecord("Noodles", app: app)
        app.staticTexts["Noodles"].tap(); app.buttons["module.edit"].tap()
        app.textFields["module.name"].tap(); app.textFields["module.name"].typeText(" updated")
        let editedMeal = try await editedValue(app.textFields["module.name"], original: "Noodles", app: app)
        app.buttons["module.save"].tap()
        XCTAssertTrue(app.staticTexts[editedMeal].waitForExistence(timeout: 10))
        try await requireLoadedPhoto(app)
        screenshot("16-meal-detail", app)
        app.buttons["module.delete"].tap(); app.alerts.buttons.matching(identifier: "module.delete.confirm").firstMatch.tap()
        try requireModuleList(app)
    }
    private func requireModuleList(_ app: XCUIApplication) throws {
        guard app.buttons["module.add"].waitForExistence(timeout: 10) else {
            screenshot("module-list-return-failure", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "module-list-return-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("Successful deletion must return to the module list")
            throw InputFailure.incompleteSecureInput
        }
    }
    private func requireLoadedPhoto(_ app: XCUIApplication) async throws {
        let visible = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
            app.images.matching(identifier: "media.loaded").allElementsBoundByIndex.contains { $0.isHittable }
        }, object: nil)
        guard await XCTWaiter.fulfillment(of: [visible], timeout: 15) == .completed else {
            screenshot("remote-photo-load-failure", app)
            XCTFail("The authenticated saved photo must finish loading and be visible")
            throw InputFailure.incompleteSecureInput
        }
    }
    private func requireRecord(_ name: String, app: XCUIApplication) throws {
        guard app.staticTexts[name].waitForExistence(timeout: 20) else {
            screenshot("record-save-failure", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "record-save-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            app.swipeUp(); screenshot("record-save-status", app)
            XCTFail("The real media upload and record save must complete before continuing")
            throw InputFailure.incompleteSecureInput
        }
    }
    private func editedValue(_ field: XCUIElement, original: String, app: XCUIApplication) async throws -> String {
        let changed = XCTNSPredicateExpectation(
            predicate: NSPredicate(format: "value != %@ AND value CONTAINS %@", original, "updated"),
            object: field
        )
        guard await XCTWaiter.fulfillment(of: [changed], timeout: 20) == .completed else {
            screenshot("edit-value-not-updated", app)
            let hierarchy = XCTAttachment(string: app.debugDescription)
            hierarchy.name = "edit-value-hierarchy"
            hierarchy.lifetime = .keepAlways
            add(hierarchy)
            XCTFail("Edited field must include the original text and update before saving")
            throw InputFailure.incompleteSecureInput
        }
        let value = try XCTUnwrap(field.value as? String).trimmingCharacters(in: .whitespacesAndNewlines)
        XCTAssertNotEqual(value, original)
        XCTAssertTrue(value.contains(" updated"), "Edited text must include the appended word")
        XCTAssertEqual(
            value.replacingOccurrences(of: " updated", with: ""),
            original,
            "Editing must insert text without replacing existing content"
        )
        return value
    }
    private func waitForRegistration(username: String, password: String) async throws {
        // Confirm the server committed the UI registration before terminating.
        // The probe only logs in and never creates the account; the relaunch
        // assertion below still proves the app saved its own session to Keychain.
        for attempt in 0..<4 {
            var request = URLRequest(url: URL(string: "https://127.0.0.1:3443/api/auth/password/login")!)
            request.httpMethod = "POST"
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try JSONSerialization.data(withJSONObject: ["username": username, "password": password])
            if let (_, response) = try? await URLSession.shared.data(for: request),
               (response as? HTTPURLResponse)?.statusCode == 200 {
                try await Task.sleep(nanoseconds: 3_000_000_000)
                return
            }
            if attempt < 3 {
                try await Task.sleep(nanoseconds: 2_000_000_000)
            }
        }
        XCTFail("The UI registration must create the account before relaunch")
        throw InputFailure.incompleteSecureInput
    }
    private func enterText(_ text: String, into field: XCUIElement, app: XCUIApplication, timeout: TimeInterval = 20) async throws {
        field.tap()
        _ = app.keyboards.firstMatch.waitForExistence(timeout: 8)
        for attempt in 0..<4 {
            let current = (field.value as? String) ?? ""
            let remaining: String
            if attempt == 0 {
                remaining = text
            } else {
                if current == text { return }
                guard text.hasPrefix(current) else {
                    recordTextInputFailure(field: field, text: text, app: app)
                    XCTFail("Text field changed unexpectedly before input completed")
                    throw InputFailure.incompleteSecureInput
                }
                remaining = String(text.dropFirst(current.count))
                if remaining.isEmpty { return }
                if !app.keyboards.firstMatch.exists {
                    field.tap()
                    _ = app.keyboards.firstMatch.waitForExistence(timeout: 8)
                }
            }
            field.typeText(remaining)
            let exact = XCTNSPredicateExpectation(
                predicate: NSPredicate(format: "value == %@", text),
                object: field
            )
            if await XCTWaiter.fulfillment(of: [exact], timeout: timeout) == .completed {
                return
            }
        }
        recordTextInputFailure(field: field, text: text, app: app)
        XCTFail("Text field did not receive the complete expected input after retrying")
        throw InputFailure.incompleteSecureInput
    }
    private func recordTextInputFailure(field: XCUIElement, text: String, app: XCUIApplication) {
        let actual = (field.value as? String) ?? "<nil>"
        screenshot("text-input-incomplete", app)
        let hierarchy = XCTAttachment(string: app.debugDescription)
        hierarchy.name = "text-input-incomplete-hierarchy"
        hierarchy.lifetime = .keepAlways
        add(hierarchy)
        let evidence = XCTAttachment(string: "expected=\(text.debugDescription)\nactual=\(actual.debugDescription)")
        evidence.name = "text-input-incomplete-values"
        evidence.lifetime = .keepAlways
        add(evidence)
    }
    private func setPlugin(_ id: String, enabled: Bool, app: XCUIApplication) async throws {
        let row = app.switches["plugin." + id]
        guard row.waitForExistence(timeout: 10) else { throw InputFailure.incompleteSecureInput }
        // iOS 26 exposes a SwiftUI Toggle wrapper plus its native switch. The
        // wrapper's center is its label; use the actual switch's accessibility node.
        let native = row.switches.firstMatch
        let control = native.exists ? native : row
        XCTAssertTrue(control.isHittable)
        control.tap()
        let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", enabled ? "1" : "0"), object: row)
        let result = await XCTWaiter.fulfillment(of: [changed], timeout: 5)
        guard result == .completed else {
            screenshot("plugin-switch-did-not-change", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "plugin-switch-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("The native plugin switch must change before saving")
            throw InputFailure.incompleteSecureInput
        }
    }
    private func selectLibrary(_ app: XCUIApplication) throws {
        // Both spaces retain their native TabViews; iOS 26 additionally exposes
        // duplicate parent/child tab buttons. Tap a visible interactive match.
        let candidates = app.tabBars.buttons.matching(NSPredicate(format: "label == %@", "功能库"))
        guard let button = candidates.allElementsBoundByIndex.first(where: { $0.isHittable }) else {
            screenshot("library-tab-unavailable", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "library-tab-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("The current space must expose an interactive native feature library tab")
            throw InputFailure.incompleteSecureInput
        }
        button.tap()
        XCTAssertTrue(button.isSelected, "The tapped native feature library tab must become selected")
    }
    private func pickPhoto(_ app: XCUIApplication) throws {
        // The real iOS 26 picker exposes grid photos as PXGGridLayout-Info
        // images. A broad Photo query also matches the covered editor's icon.
        // The remote Photos extension can take tens of seconds to load on a
        // clean CI simulator, so wait for its shell and grid separately.
        let picker = app.navigationBars["Photos"]
        guard picker.waitForExistence(timeout: 45) else {
            screenshot("photo-picker-launch-failure", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "photo-picker-launch-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("The real system photo picker must finish launching")
            throw InputFailure.incompleteSecureInput
        }
        let photo = app.images.matching(identifier: "PXGGridLayout-Info").firstMatch
        guard photo.waitForExistence(timeout: 30) else {
            screenshot("photo-picker-failure", app)
            let tree = XCTAttachment(string: app.debugDescription); tree.name = "photo-picker-hierarchy"; tree.lifetime = .keepAlways; add(tree)
            XCTFail("The real system photo picker must expose the seeded photo")
            throw InputFailure.incompleteSecureInput
        }
        screenshot("15a-system-photo-picker", app)
        // The remote iOS 26 Photos grid reports a visible frame but a {-1,-1}
        // AX hit point. Touch the center of that measured, fully visible photo;
        // selection, decoding and upload must still happen through the real UI.
        let frame = photo.frame
        guard frame.width >= 10, frame.height >= 10, app.frame.contains(frame) else {
            XCTFail("The seeded system photo must be fully visible before touching it")
            throw InputFailure.incompleteSecureInput
        }
        photo.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5)).tap()
        guard app.images["module.photo.preview"].waitForExistence(timeout: 15) else {
            screenshot("photo-transfer-failure", app)
            XCTFail("Selecting the system photo must produce a decoded editor preview")
            throw InputFailure.incompleteSecureInput
        }
    }
    private func switchSpace(_ identifier: String, _ app: XCUIApplication) {
        let target = app.buttons[identifier]
        XCTAssertTrue(target.waitForExistence(timeout: 10), "The animated space switcher must expose \(identifier)")
        XCTAssertTrue(target.isHittable, "The animated space switcher option must be tappable")
        target.tap()
        XCTAssertTrue(target.isSelected, "The space switcher must update its selection")
    }
    private func tapWhenReady(_ element: XCUIElement, name: String, app: XCUIApplication, timeout: TimeInterval = 20) async throws {
        guard element.waitForExistence(timeout: timeout) else {
            screenshot("\(name)-missing", app)
            let hierarchy = XCTAttachment(string: app.debugDescription)
            hierarchy.name = "\(name)-missing-hierarchy"
            hierarchy.lifetime = .keepAlways
            add(hierarchy)
            XCTFail("\(name) must exist before interaction")
            throw InputFailure.incompleteSecureInput
        }
        let ready = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
            element.exists && element.isEnabled && element.isHittable
        }, object: nil)
        guard await XCTWaiter.fulfillment(of: [ready], timeout: timeout) == .completed else {
            screenshot("\(name)-not-ready", app)
            let hierarchy = XCTAttachment(string: app.debugDescription)
            hierarchy.name = "\(name)-not-ready-hierarchy"
            hierarchy.lifetime = .keepAlways
            add(hierarchy)
            XCTFail("\(name) must become enabled and tappable before interaction")
            throw InputFailure.incompleteSecureInput
        }
        element.tap()
    }
    private enum InputFailure: Error { case incompleteSecureInput }
    private func enterPassword(_ fixture: String, fieldIdentifier: String, app: XCUIApplication) throws {
        // Product keeps native AutoFill. UI tests disable only the system
        // strong-password suggestion through a launch argument so synthetic
        // keystrokes are not swallowed on slow simulators. Input remains real.
        let close = app.buttons["Close"]
        func passwordField() -> XCUIElement { app.secureTextFields[fieldIdentifier] }
        func maskedCount() -> Int {
            guard let value = passwordField().value as? String else { return 0 }
            return value.filter { $0 == "•" || $0 == "●" }.count
        }

        passwordField().tap()
        passwordField().typeText(fixture)
        if maskedCount() != fixture.count, close.exists {
            close.tap()
            XCTAssertTrue(close.waitForNonExistence(timeout: 3), "Password suggestion sheet must dismiss")
            passwordField().tap()
            passwordField().typeText(fixture)
        }

        // Check only the masked count, never include password values in failures.
        guard maskedCount() == fixture.count else {
            screenshot("secure-input-interruption", app)
            let hierarchy = XCTAttachment(string: app.debugDescription)
            hierarchy.name = "secure-input-hierarchy"
            hierarchy.lifetime = .keepAlways
            add(hierarchy)
            XCTFail("Secure input was interrupted before submission")
            throw InputFailure.incompleteSecureInput
        }
    }
    private func screenshot(_ name: String, _ app: XCUIApplication) {
        let attachment = XCTAttachment(screenshot: app.screenshot()); attachment.name = name; attachment.lifetime = .keepAlways; add(attachment)
    }
    private func request(_ path: String, body: [String: String], token: String? = nil, method: String = "POST") async throws -> [String: Any] {
        // Ephemeral CI-only localhost API; production app configuration is built separately.
        var request = URLRequest(url: URL(string: "https://127.0.0.1:3443/" + path)!)
        request.httpMethod = method; request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        if let token { request.setValue("Bearer " + token, forHTTPHeaderField: "Authorization") }
        if method != "GET" { request.httpBody = try JSONEncoder().encode(body) }
        let (data, response) = try await URLSession.shared.data(for: request)
        XCTAssertEqual((response as? HTTPURLResponse)?.statusCode, 200)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
}
