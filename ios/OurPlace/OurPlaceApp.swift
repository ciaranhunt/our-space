import SwiftUI

@main
struct OurPlaceApp: App {
    @StateObject private var model = SpaceModel()
    @Environment(\.scenePhase) private var scenePhase
    var body: some Scene {
        WindowGroup {
            ContentView().environmentObject(model)
                .task { await model.restore() }
                .onChange(of: scenePhase) { phase in
                    if phase == .active { Task { await model.restore() } }
                }
        }
    }
}
