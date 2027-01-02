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

            if !store.connected {
                HStack(spacing: 8) {
                    Image(systemName: "wifi.slash")
                        .font(.caption)
                        .foregroundStyle(.orange)
                    Text(l10n.settingsOfflineTitle)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                    Button {
                        store.startGateway()
                    } label: {
                        Text(store.isBootstrapping ? l10n.startingGateway : l10n.startGateway)
                            .font(.caption)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
                    .disabled(store.isBootstrapping)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 8)
                .background(Color.orange.opacity(0.08))
                Divider()
            }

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
        .background(tabShortcutTriggers)
        .onAppear {
            if let req = store.requestedSettingsTab {
                selectedTab = req
                store.requestedSettingsTab = nil
            }
            store.refresh()
            store.fetchProfiles()
        }
        .onChange(of: store.requestedSettingsTab) { req in
            if let req {
                selectedTab = req
                store.requestedSettingsTab = nil
            }
        }
    }

    private var tabShortcutTriggers: some View {
        HStack {
            Button("") { selectedTab = .profiles }.keyboardShortcut("1", modifiers: .command)
            Button("") { selectedTab = .workspaces }.keyboardShortcut("2", modifiers: .command)
            Button("") { selectedTab = .clients }.keyboardShortcut("3", modifiers: .command)
            Button("") { selectedTab = .audit }.keyboardShortcut("4", modifiers: .command)
        }
        .frame(width: 0, height: 0)
        .opacity(0)
        .allowsHitTesting(false)
    }
}
