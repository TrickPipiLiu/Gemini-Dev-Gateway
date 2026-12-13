import SwiftUI
import AppKit

struct WorkspacesTabView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                // Allowed Workspaces Section
                VStack(alignment: .leading, spacing: 8) {
                    HStack {
                        Text(l10n.allowedWorkspacesTitle)
                            .font(.subheadline.weight(.semibold))
                        Spacer()
                        Button {
                            pickAndAddWorkspaces()
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: "plus")
                                Text(l10n.configureNow)
                            }
                            .font(.caption)
                        }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.small)
                        .disabled(!store.connected)
                    }

                    if let removed = store.lastRemovedWorkspace {
                        HStack(spacing: 8) {
                            Image(systemName: "arrow.uturn.backward.circle.fill")
                                .foregroundStyle(.orange)
                            Text(l10n.removedWorkspaceToast(URL(fileURLWithPath: removed).lastPathComponent))
                                .font(.caption)
                            Spacer()
                            Button(l10n.undo) {
                                store.undoRemoveWorkspace()
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                        }
                        .padding(8)
                        .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 7))
                    }

                    if let wsErr = store.workspaceError {
                        Text(wsErr)
                            .font(.caption)
                            .foregroundStyle(.red)
                    }

                    if store.workspaces.isEmpty {
                        Text(l10n.noWorkspacesDesc)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .padding(.vertical, 6)
                    } else {
                        VStack(spacing: 6) {
                            ForEach(store.workspaces, id: \.self) { ws in
                                HStack(spacing: 8) {
                                    Image(systemName: "folder.fill")
                                        .foregroundStyle(.blue)
                                        .font(.caption)
                                    Text(ws)
                                        .font(.caption.monospaced())
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                        .textSelection(.enabled)
                                    Spacer()
                                    Button {
                                        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: ws)])
                                    } label: {
                                        Image(systemName: "arrow.up.forward.square")
                                            .font(.caption)
                                    }
                                    .buttonStyle(.plain)
                                    .help(l10n.openInFinderHelp)

                                    Button {
                                        store.removeWorkspace(path: ws)
                                    } label: {
                                        Image(systemName: "trash")
                                            .font(.caption)
                                            .foregroundStyle(.red)
                                    }
                                    .buttonStyle(.plain)
                                    .disabled(!store.connected)
                                    .help(l10n.removeWorkspaceHelp)
                                }
                                .padding(.horizontal, 10)
                                .padding(.vertical, 7)
                                .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 7))
                            }
                        }
                    }
                }

                Divider()

                // System & Notifications Preferences
                VStack(alignment: .leading, spacing: 8) {
                    Toggle(isOn: Binding(
                        get: { store.loginItemEnabled },
                        set: { store.toggleLoginItem($0) }
                    )) {
                        Text(l10n.launchAtLogin)
                            .font(.caption)
                    }
                    .toggleStyle(.checkbox)

                    Toggle(isOn: Binding(
                        get: { store.notificationsEnabled },
                        set: { store.setNotificationsEnabled($0) }
                    )) {
                        Text(l10n.desktopNotifications)
                            .font(.caption)
                    }
                    .toggleStyle(.checkbox)
                }

                Divider()

                // Read-Only Kernel Hard-Deny Paths
                VStack(alignment: .leading, spacing: 6) {
                    HStack {
                        Image(systemName: "lock.shield")
                            .foregroundStyle(.secondary)
                        Text(l10n.hardDenyPathsTitle)
                            .font(.subheadline.weight(.semibold))
                        Spacer()
                        Button(l10n.openPolicy) {
                            NSWorkspace.shared.open(URL(fileURLWithPath: store.policyPath))
                        }
                        .buttonStyle(.link)
                        .font(.caption)
                    }

                    FlowTagList(tags: store.hardDenyPaths)
                }

                if !store.extraPaths.isEmpty {
                    VStack(alignment: .leading, spacing: 6) {
                        Text(l10n.extraPathsLabel)
                            .font(.subheadline.weight(.semibold))
                        FlowTagList(tags: store.extraPaths)
                    }
                }
            }
            .padding(16)
        }
    }

    private func pickAndAddWorkspaces() {
        let panel = NSOpenPanel()
        panel.canChooseFiles = false
        panel.canChooseDirectories = true
        panel.allowsMultipleSelection = true
        panel.canCreateDirectories = false
        panel.title = l10n.addWorkspaceHelp
        panel.message = l10n.addWorkspaceMessage
        panel.prompt = l10n.configureNow
        NSApp.activate(ignoringOtherApps: true)
        if panel.runModal() == .OK {
            let paths = panel.urls.map { $0.path }
            store.addWorkspaces(paths: paths)
        }
    }
}

private struct FlowTagList: View {
    let tags: [String]

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            ForEach(tags, id: \.self) { tag in
                Text(tag)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 4))
            }
        }
    }
}
