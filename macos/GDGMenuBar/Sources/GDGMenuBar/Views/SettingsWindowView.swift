import SwiftUI
import AppKit

enum SettingsTab: String, CaseIterable, Identifiable {
    case profiles
    case workspaces
    case clients
    case audit

    var id: String { rawValue }
}

struct SettingsWindowView: View {
    @ObservedObject var store: GatewayStore
    @Binding var langRaw: String
    @State private var selectedTab: SettingsTab = .profiles

    private var lang: AppLanguage {
        AppLanguage(rawValue: langRaw) ?? .defaultLanguage
    }

    private var l10n: L10n {
        L10n(lang: lang)
    }

    var body: some View {
        VStack(spacing: 0) {
            // Top Toolbar Bar
            HStack(spacing: 10) {
                Circle()
                    .fill(store.connected ? store.mode.badgeColor : Color.gray)
                    .frame(width: 8, height: 8)
                Text(l10n.settingsTitle)
                    .font(.headline)

                Spacer()

                Picker("", selection: $selectedTab) {
                    Text(l10n.tabProfiles).tag(SettingsTab.profiles)
                    Text(l10n.tabWorkspaces).tag(SettingsTab.workspaces)
                    Text(l10n.tabClients).tag(SettingsTab.clients)
                    Text(l10n.tabAudit).tag(SettingsTab.audit)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(maxWidth: 360)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 10)
            .background(Color.primary.opacity(0.03))

            Divider()

            Group {
                switch selectedTab {
                case .profiles:
                    ProfilesTabView(store: store, l10n: l10n)
                case .workspaces:
                    WorkspacesTabView(store: store, l10n: l10n)
                case .clients:
                    ClientsTabView(store: store, l10n: l10n)
                case .audit:
                    AuditSearchTabView(store: store, l10n: l10n)
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(minWidth: 660, minHeight: 500)
        .onAppear {
            store.refresh()
            store.fetchProfiles()
        }
    }
}
