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
    @State private var copiedKey: String?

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
                    clientsQuickSetupView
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

    private var clientsQuickSetupView: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                clientCard(
                    id: "gemini-mac",
                    title: "Gemini for Mac",
                    subtitle: store.mcpTotalRequests > 0
                        ? (lang == .zh ? "已检测到实时流量（共 \(store.mcpTotalRequests) 次请求）" : "Live traffic detected (\(store.mcpTotalRequests) requests)")
                        : l10n.mcpNotConfiguredDesc,
                    command: "\(DaemonBootstrapper.localBinFile.path) proxy-stdio --client gemini-mac",
                    isConnected: store.mcpTotalRequests > 0 || store.mcpConfigured
                )

                clientCard(
                    id: "cursor",
                    title: "Cursor",
                    subtitle: lang == .zh ? "在 ~/.cursor/mcp.json 中添加 stdio MCP 服务器配置" : "Add stdio MCP server entry in ~/.cursor/mcp.json",
                    command: "\(DaemonBootstrapper.localBinFile.path) proxy-stdio --client cursor",
                    isConnected: false
                )

                clientCard(
                    id: "claude-desktop",
                    title: "Claude Desktop",
                    subtitle: lang == .zh ? "在 claude_desktop_config.json 中添加 stdio MCP 服务器配置" : "Add stdio MCP server entry in claude_desktop_config.json",
                    command: "\(DaemonBootstrapper.localBinFile.path) proxy-stdio --client claude-desktop",
                    isConnected: false
                )

                clientCard(
                    id: "antigravity",
                    title: "Antigravity / Gemini CLI",
                    subtitle: lang == .zh ? "在 ~/.gemini/config/mcp_config.json 中添加（带客户端归因标签）" : "Add in ~/.gemini/config/mcp_config.json with client attribution tag",
                    command: "\(DaemonBootstrapper.localBinFile.path) proxy-stdio --client antigravity",
                    isConnected: false
                )
            }
            .padding(16)
        }
    }

    private func clientCard(id: String, title: String, subtitle: String, command: String, isConnected: Bool) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(title)
                    .font(.subheadline.weight(.semibold))
                if isConnected {
                    Image(systemName: "checkmark.circle.fill")
                        .foregroundStyle(.green)
                        .font(.caption)
                }
                Spacer()
                Button {
                    DaemonBootstrapper.syncLocalBinIfNeeded()
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(command, forType: .string)
                    copiedKey = id
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        if copiedKey == id { copiedKey = nil }
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: copiedKey == id ? "checkmark" : "doc.on.doc")
                        Text(copiedKey == id ? l10n.copied : l10n.copyCommand)
                    }
                    .font(.caption)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
            }
            Text(subtitle)
                .font(.caption)
                .foregroundStyle(.secondary)
            Text(command)
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(.primary)
                .textSelection(.enabled)
                .padding(6)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 6))
        }
        .padding(12)
        .background(Color.primary.opacity(0.03), in: RoundedRectangle(cornerRadius: 9))
        .overlay(
            RoundedRectangle(cornerRadius: 9)
                .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
        )
    }
}
