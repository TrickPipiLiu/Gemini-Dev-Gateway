import AppKit
import SwiftUI

struct PopoverHeroModeSectionView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    var body: some View {
        let tint: Color = store.connected ? store.mode.badgeColor : .gray
        return VStack(alignment: .leading, spacing: 8) {
            Picker("Mode", selection: Binding(
                get: { store.mode },
                set: { store.setMode($0) }
            )) {
                ForEach(GatewayMode.allCases) { m in
                    Text(l10n.modeLabel(m)).tag(m)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .disabled(!store.connected)

            HStack(alignment: .top, spacing: 6) {
                Image(systemName: store.mode.symbolName)
                    .font(.caption)
                    .foregroundStyle(tint)
                    .padding(.top, 1)
                Text(l10n.modeSummary(store.mode))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }

            if store.connected && (store.mode == .reviewAll || store.mode == .turbo) {
                let presets = store.mode == .turbo ? [30, 60, 120] : [15, 30, 60]
                if let target = store.modeAutoRestoreAt, store.modeAutoRestoreSource == store.mode {
                    TimelineView(.periodic(from: .now, by: 15)) { context in
                        let remaining = max(0, Int(target.timeIntervalSince(context.date)))
                        HStack(spacing: 5) {
                            Image(systemName: "timer")
                                .font(.caption2)
                                .foregroundStyle(tint)
                            Text(l10n.autoRestoreCountdown(remaining))
                                .font(.caption2)
                                .foregroundStyle(tint)
                            Spacer()
                            Button(l10n.cancelTimer) {
                                store.cancelModeAutoRestore()
                            }
                            .buttonStyle(.link)
                            .font(.caption2)
                        }
                    }
                } else {
                    HStack(spacing: 5) {
                        Text(l10n.autoRestorePrefix)
                            .font(.caption2)
                            .foregroundStyle(.secondary)
                        ForEach(presets, id: \.self) { mins in
                            Button(mins >= 60 ? "\(mins / 60)h" : "\(mins)m") {
                                store.setTimedMode(store.mode, minutes: mins)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                        }
                        Spacer()
                    }
                }
            }
        }
        .padding(10)
        .background(
            RoundedRectangle(cornerRadius: 9)
                .fill(store.connected ? tint.opacity(0.09) : Color.primary.opacity(0.04))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 9)
                .strokeBorder(store.connected ? tint.opacity(0.28) : Color.primary.opacity(0.08), lineWidth: 1)
        )
    }
}

struct PopoverWorkspacesSectionView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    var body: some View {
        let displayNames = WorkspacePill.disambiguatedNames(for: store.workspaces)
        VStack(alignment: .leading, spacing: 5) {
            if store.connected && store.workspaces.isEmpty {
                HStack(alignment: .top, spacing: 8) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.caption)
                        .foregroundStyle(.orange)
                        .padding(.top, 1)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(l10n.noWorkspacesTitle)
                            .font(.caption.weight(.semibold))
                        Text(l10n.noWorkspacesDesc)
                            .font(.caption2)
                            .foregroundStyle(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    Spacer(minLength: 4)
                    Button {
                        pickAndAddWorkspaces()
                    } label: {
                        HStack(spacing: 3) {
                            Image(systemName: "plus")
                            Text(l10n.configureNow)
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(.orange)
                    .controlSize(.mini)
                }
                .padding(10)
                .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
                .overlay(
                    RoundedRectangle(cornerRadius: 8)
                        .strokeBorder(Color.orange.opacity(0.25), lineWidth: 1)
                )
            } else if !store.workspaces.isEmpty || store.connected {
                HStack(spacing: 6) {
                    Image(systemName: "folder")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 5) {
                            ForEach(store.workspaces, id: \.self) { ws in
                                WorkspacePill(
                                    path: ws,
                                    displayName: displayNames[ws] ?? URL(fileURLWithPath: ws).lastPathComponent,
                                    l10n: l10n,
                                    canRemove: store.connected,
                                    onReveal: {
                                        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: ws)])
                                    },
                                    onRemove: {
                                        store.removeWorkspace(path: ws)
                                    }
                                )
                            }
                        }
                    }
                    .fixedSize(horizontal: false, vertical: true)
                    if store.connected {
                        Button {
                            pickAndAddWorkspaces()
                        } label: {
                            Image(systemName: "plus")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: 20, height: 20)
                                .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 5))
                        }
                        .buttonStyle(.plain)
                        .help(l10n.addWorkspaceHelp)
                    }
                }
            }

            if let removed = store.lastRemovedWorkspace {
                HStack(spacing: 6) {
                    Image(systemName: "arrow.uturn.backward.circle.fill")
                        .font(.caption2)
                        .foregroundStyle(.orange)
                    Text(l10n.removedWorkspaceToast(URL(fileURLWithPath: removed).lastPathComponent))
                        .font(.caption2)
                        .lineLimit(1)
                    Spacer()
                    Button(l10n.undo) {
                        store.undoRemoveWorkspace()
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.mini)
                }
                .padding(.horizontal, 6)
                .padding(.vertical, 4)
                .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 6))
            }

            if let wsErr = store.workspaceError {
                HStack(spacing: 4) {
                    Image(systemName: "xmark.octagon.fill")
                        .font(.caption2)
                        .foregroundStyle(.red)
                    Text(wsErr)
                        .font(.caption2)
                        .foregroundStyle(.red)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer()
                    Button {
                        store.workspaceError = nil
                    } label: {
                        Image(systemName: "xmark")
                            .font(.system(size: 8, weight: .bold))
                            .foregroundStyle(.secondary)
                    }
                    .buttonStyle(.plain)
                }
                .padding(.horizontal, 6)
                .padding(.vertical, 4)
                .background(Color.red.opacity(0.08), in: RoundedRectangle(cornerRadius: 6))
            }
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
            store.addWorkspaces(paths: panel.urls.map { $0.path })
        }
    }
}
