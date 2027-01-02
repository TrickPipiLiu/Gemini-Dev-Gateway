import SwiftUI
import AppKit
import GDGMenuBarCore

struct WorkspacesTabView: View {
    @ObservedObject var store: GatewayStore
    @ObservedObject private var updater = AppUpdateChecker.shared
    let l10n: L10n

    @State private var draftGeminiSyncWait: Int = 15
    @State private var draftMaxDetachedTasks: Int = 8
    @State private var didSyncDrafts: Bool = false

    private var hasUnsavedLimits: Bool {
        draftGeminiSyncWait != store.geminiSyncWaitSec || draftMaxDetachedTasks != store.maxDetachedTasks
    }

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

                    Toggle(isOn: $updater.autoCheckEnabled) {
                        Text(l10n.autoCheckUpdates)
                            .font(.caption)
                    }
                    .toggleStyle(.checkbox)
                }

                Divider()

                // v0.8.0 Soft-Wait Auto-Detach & Task Concurrency Limits (P1-1 Option A)
                taskLimitsSection

                Divider()

                // Software Updates (Pure Native)
                softwareUpdateSection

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
        .onAppear {
            if !didSyncDrafts {
                draftGeminiSyncWait = store.geminiSyncWaitSec
                draftMaxDetachedTasks = store.maxDetachedTasks
                didSyncDrafts = true
            }
        }
        .onChange(of: store.geminiSyncWaitSec) { newVal in
            if !store.isMutatingLimits { draftGeminiSyncWait = newVal }
        }
        .onChange(of: store.maxDetachedTasks) { newVal in
            if !store.isMutatingLimits { draftMaxDetachedTasks = newVal }
        }
    }

    private var taskLimitsSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.taskLimitsTitle)
                        .font(.subheadline.weight(.semibold))
                    Text(l10n.taskLimitsDesc)
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer()
                Button {
                    store.updateTaskLimits(
                        geminiSyncWaitSec: draftGeminiSyncWait,
                        maxDetachedTasks: draftMaxDetachedTasks
                    )
                } label: {
                    Text(l10n.saveLimits)
                        .font(.caption)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .disabled(!store.connected || store.isMutatingLimits || !hasUnsavedLimits)
            }

            HStack(spacing: 10) {
                Text(l10n.geminiSyncWaitLabel)
                    .font(.caption)
                Spacer()
                HStack(spacing: 4) {
                    ForEach([0, 12, 15], id: \.self) { preset in
                        Button(preset == 0 ? l10n.geminiSyncWaitOff : "\(preset)s") {
                            draftGeminiSyncWait = preset
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)
                        .tint(draftGeminiSyncWait == preset ? .blue : .secondary)
                        .disabled(!store.connected || store.isMutatingLimits)
                    }
                }
                Stepper(
                    value: $draftGeminiSyncWait,
                    in: 0...max(30, store.maxTimeoutSec)
                ) {
                    Text("\(draftGeminiSyncWait)s")
                        .font(.caption.monospacedDigit())
                        .frame(minWidth: 34, alignment: .trailing)
                }
                .controlSize(.small)
                .disabled(!store.connected || store.isMutatingLimits)
            }

            HStack(spacing: 10) {
                Text(l10n.maxDetachedTasksLabel)
                    .font(.caption)
                Spacer()
                Stepper(
                    value: $draftMaxDetachedTasks,
                    in: 1...64
                ) {
                    Text("\(draftMaxDetachedTasks)")
                        .font(.caption.monospacedDigit())
                        .frame(minWidth: 28, alignment: .trailing)
                }
                .controlSize(.small)
                .disabled(!store.connected || store.isMutatingLimits)
            }

            if let err = store.limitsError {
                Text(err)
                    .font(.caption2)
                    .foregroundStyle(.red)
            } else if store.limitsSavedNotice {
                HStack(spacing: 4) {
                    Image(systemName: "checkmark.circle.fill")
                        .foregroundStyle(.green)
                    Text(l10n.limitsSaved)
                        .foregroundStyle(.green)
                }
                .font(.caption2)
            }
        }
    }

    private var softwareUpdateSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(l10n.softwareUpdatesTitle)
                    .font(.subheadline.weight(.semibold))
                Text("v\(updater.currentVersion) (\(updater.currentBuild))")
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(.secondary)
                Text(updater.currentSigningIdentity.displayLabel)
                    .font(.system(size: 10, design: .monospaced))
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 1.5)
                    .background(Color.primary.opacity(0.06), in: Capsule())
                Spacer()
                updateActionButton
            }

            updateStatusRow
        }
    }

    @ViewBuilder
    private var updateActionButton: some View {
        switch updater.status {
        case .readyToRestart:
            Button(l10n.restartToUpdate) {
                updater.installReadyUpdate(activeBGJobs: store.activeBGJobs, isChinese: l10n.lang == .zh)
            }
            .buttonStyle(.borderedProminent)
            .tint(.green)
            .controlSize(.small)
        case .available(let release):
            if release.canAutoInstall {
                Button(l10n.downloadUpdate) {
                    updater.downloadAndPrepare(release, silent: false)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
            } else {
                Button(l10n.openReleases) {
                    updater.openReleasesPage(for: release)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
            }
        case .downloading:
            Button(l10n.cancelTimer) {
                updater.cancelDownload()
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
        default:
            Button(l10n.checkForUpdates) {
                Task { await updater.checkForUpdates(userInitiated: true) }
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .disabled(updater.status.isBusy)
        }
    }

    @ViewBuilder
    private var updateStatusRow: some View {
        switch updater.status {
        case .idle:
            EmptyView()
        case .checking:
            HStack(spacing: 6) {
                ProgressView().controlSize(.small)
                Text(l10n.checkingUpdates).font(.caption).foregroundStyle(.secondary)
            }
        case .upToDate(let ver):
            Text(l10n.upToDateStatus(ver))
                .font(.caption)
                .foregroundStyle(.green)
        case .available(let release):
            Text(l10n.updateAvailableBanner(release.version))
                .font(.caption)
                .foregroundStyle(.blue)
        case .downloading(let release, let progress, _):
            HStack(spacing: 8) {
                ProgressView(value: progress).frame(width: 140)
                Text("v\(release.version) · \(Int(progress * 100))%")
                    .font(.caption.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
        case .verifying(_, let stage, _):
            HStack(spacing: 6) {
                ProgressView().controlSize(.small)
                Text(stage == .checksum ? l10n.updateVerifyingChecksum : (stage == .extracting ? l10n.updateExtracting : l10n.updateVerifyingSig))
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
        case .readyToRestart(let release):
            Text(l10n.updateReadyBanner(release.version))
                .font(.caption)
                .foregroundStyle(.green)
        case .installing:
            Text(l10n.updateInstalling)
                .font(.caption)
                .foregroundStyle(.secondary)
        case .failed(let message, let release):
            HStack(spacing: 8) {
                Text(message)
                    .font(.caption)
                    .foregroundStyle(.red)
                Spacer()
                Button(l10n.openReleases) {
                    updater.openReleasesPage(for: release)
                }
                .buttonStyle(.link)
                .font(.caption)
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
            let paths = panel.urls.map { $0.path }
            store.addWorkspaces(paths: paths)
        }
    }
}

private struct FlowTagList: View {
    let tags: [String]

    var body: some View {
        WrappingFlowLayout(spacing: 5, lineSpacing: 5) {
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
