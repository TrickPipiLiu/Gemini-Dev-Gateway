import SwiftUI
import AppKit
import GDGMenuBarCore

@main
struct GDGMenuBarApp: App {
    @StateObject private var store = GatewayStore()
    @AppStorage("gdg.language") private var langRaw: String = AppLanguage.defaultLanguage.rawValue

    init() {
        Task { @MainActor in
            AppUpdateChecker.shared.start()
        }
    }

    private var lang: AppLanguage {
        AppLanguage(rawValue: langRaw) ?? .defaultLanguage
    }

    var body: some Scene {
        let l10n = L10n(lang: lang)

        MenuBarExtra {
            PopoverView(store: store, langRaw: $langRaw)
                .frame(width: PopoverLayoutMetrics.popoverWidth)
        } label: {
            Image(nsImage: MenuBarIconRenderer.icon(
                connected: store.connected,
                mode: store.mode,
                hasUnreadAlerts: store.unreadAlertCount > 0
            ))
            .accessibilityLabel(l10n.accessibilityStatus(
                connected: store.connected,
                mode: store.mode,
                unreadAlerts: store.unreadAlertCount
            ))
        }
        .menuBarExtraStyle(.window)

        Window(l10n.settingsTitle, id: "gdg-settings") {
            SettingsWindowView(store: store, langRaw: $langRaw)
        }
        .defaultSize(width: 680, height: 520)
        .windowResizability(.contentMinSize)
    }
}
