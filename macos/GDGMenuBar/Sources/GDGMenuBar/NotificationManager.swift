import Foundation
import UserNotifications

@MainActor
final class NotificationManager {
    static let shared = NotificationManager()

    private let defaultsKey = "gdg.notificationsEnabled"
    private var requestedAuth = false

    var isEnabled: Bool {
        get {
            if UserDefaults.standard.object(forKey: defaultsKey) == nil {
                return true
            }
            return UserDefaults.standard.bool(forKey: defaultsKey)
        }
        set {
            UserDefaults.standard.set(newValue, forKey: defaultsKey)
        }
    }

    private var canUseUserNotifications: Bool {
        Bundle.main.bundleURL.pathExtension == "app" && Bundle.main.bundleIdentifier != nil
    }

    func requestAuthorizationIfNeeded() {
        guard isEnabled, canUseUserNotifications, !requestedAuth else { return }
        requestedAuth = true
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { _, _ in }
    }

    private var currentL10n: L10n {
        let raw = UserDefaults.standard.string(forKey: "gdg.language") ?? AppLanguage.defaultLanguage.rawValue
        return L10n(lang: AppLanguage(rawValue: raw) ?? .defaultLanguage)
    }

    func notifyHardDeny(tool: String, command: String, reason: String) {
        guard isEnabled, canUseUserNotifications else { return }
        requestAuthorizationIfNeeded()

        let l10n = currentL10n
        let content = UNMutableNotificationContent()
        content.title = l10n.notifyHardDenyTitle
        let summary = command.isEmpty ? tool : "\(tool): \(command)"
        content.subtitle = String(summary.prefix(80))
        content.body = reason.isEmpty ? l10n.notifyHardDenyDefaultBody : String(reason.prefix(160))
        content.sound = .default

        let req = UNNotificationRequest(
            identifier: "gdg-deny-\(UUID().uuidString)",
            content: content,
            trigger: nil
        )
        UNUserNotificationCenter.current().add(req)
    }

    func notifyBGJobExited(bin: String, pid: Int) {
        guard isEnabled, canUseUserNotifications else { return }
        requestAuthorizationIfNeeded()

        let l10n = currentL10n
        let content = UNMutableNotificationContent()
        content.title = l10n.notifyBGExitTitle
        content.body = l10n.notifyBGExitBody(bin, pid)
        content.sound = .default

        let req = UNNotificationRequest(
            identifier: "gdg-bg-\(UUID().uuidString)",
            content: content,
            trigger: nil
        )
        UNUserNotificationCenter.current().add(req)
    }
}
