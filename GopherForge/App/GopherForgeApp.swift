import SwiftUI

@main
struct GopherForgeApp: App {
    init() {
        #if GOPHERFORGE_AUDIT_QA
        AuditLibraryFixtures.prepareIfRequested()
        #endif
    }
    /// Applied to the window itself so every sheet, popover and alert inherits
    /// it. See `WindowInterfaceStyle` for why this is not
    /// `preferredColorScheme`.
    @AppStorage(AppearanceMode.storageKey) private var appearance = AppearanceMode.system.rawValue
    @AppStorage(ThemePalette.storageKey) private var palette = ThemePalette.go.rawValue

    var body: some Scene {
        WindowGroup {
            ContentView()
                .background {
                    WindowInterfaceStyle(
                        style: ThemePalette.stored(palette)
                            .interfaceStyle(for: AppearanceMode.stored(appearance))
                    )
                    .frame(width: 0, height: 0)
                    .accessibilityHidden(true)
                }
        }
    }
}
