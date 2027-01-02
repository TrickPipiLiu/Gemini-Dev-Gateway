import SwiftUI
import AppKit
import GDGMenuBarCore

private enum ActivityFilter: String, CaseIterable, Identifiable {
    case all
    case alerts

    var id: String { rawValue }
}

private struct PopoverContentHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        let next = nextValue()
        if next > 0 {
            value = next
        }
    }
}

private struct ActivityListHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        let next = nextValue()
        if next > 0 {
            value = next
        }
    }
}

private struct LogContentHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        let next = nextValue()
        if next > 0 {
            value = next
        }
    }
}

struct PopoverView: View {
    @ObservedObject var store: GatewayStore
    @ObservedObject private var updater = AppUpdateChecker.shared
    @Binding var langRaw: String
    @Environment(\.openWindow) private var openWindow

    @State private var killArmed: Bool = false
    @State private var copiedID: String?
    @State private var copiedBanner: Bool = false
    @State private var copiedJSONBanner: Bool = false
    @State private var copiedDiag: Bool = false
    @State private var mcpBannerDismissed: Bool = false
    @State private var activityFilter: ActivityFilter = .all
    @State private var expandedEventID: String?
    @State private var expandedJobID: String?
    @State private var measuredContentHeight: CGFloat = 0
    @State private var activityContentHeight: CGFloat = 0
    @State private var expandedJobLogHeight: CGFloat = 0

    private var lang: AppLanguage {
        AppLanguage(rawValue: langRaw) ?? .defaultLanguage
    }

    private var l10n: L10n {
        L10n(lang: lang)
    }

    private var alertCount: Int {
        store.recentEvents.filter { $0.isAlert }.count
    }

    private var filteredEvents: [AuditEventDTO] {
        switch activityFilter {
        case .all:
            return Array(store.recentEvents.prefix(15))
        case .alerts:
            return Array(store.recentEvents.filter { $0.isAlert }.prefix(15))
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 11) {
            headerSection

            updateBannerIfNeeded

            if store.connected && !store.lastReloadError.isEmpty {
                reloadErrorBanner
            }

            if store.connected {
                clientActivityStrip
            } else {
                offlineSection
            }

            heroModeSection

            if !store.mcpConfigured && store.mcpTotalRequests == 0 && !mcpBannerDismissed {
                mcpOnboardingBanner
            }

            workspacesSection

            if !store.bgJobs.isEmpty {
                backgroundJobsSection
            }

            killSwitchButton

            activitySection

            footerSection
        }
        .padding(14)
        .frame(width: PopoverLayoutMetrics.popoverWidth, alignment: .topLeading)
        .fixedSize(horizontal: false, vertical: true)
        .background(
            GeometryReader { geo in
                Color.clear
                    .preference(key: PopoverContentHeightKey.self, value: geo.size.height)
            }
        )
        .onPreferenceChange(PopoverContentHeightKey.self) { newHeight in
            if newHeight.isFinite, newHeight > 1, abs(measuredContentHeight - newHeight) > 0.5 {
                measuredContentHeight = newHeight
            }
        }
        .background(
            PopoverWindowSizer(
                width: PopoverLayoutMetrics.popoverWidth,
                contentHeight: measuredContentHeight
            )
        )
        .background(modeShortcutTriggers)
        .onAppear {
            store.setPopoverOpen(true)
        }
        .onDisappear {
            killArmed = false
            store.setPopoverOpen(false)
        }
    }

    // MARK: - Header

    private var headerSection: some View {
        HStack(spacing: 8) {
            Circle()
                .fill(store.connected ? store.mode.badgeColor : Color.gray)
                .frame(width: 8, height: 8)
            Text(l10n.appTitle)
                .font(.headline)
            Spacer()
            if store.connected {
                Text(formatUptime(store.uptimeSec))
                    .font(.system(size: 10, design: .monospaced))
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.06), in: Capsule())
            } else {
                Text(l10n.offline)
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(.red)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Color.red.opacity(0.12), in: Capsule())
            }
            languageToggle
        }
    }

    // MARK: - Native Auto-Update Banner

    @ViewBuilder
    private var updateBannerIfNeeded: some View {
        switch updater.status {
        case .readyToRestart(let release):
            HStack(spacing: 8) {
                Image(systemName: "arrow.down.circle.fill")
                    .foregroundStyle(.green)
                    .font(.caption)
                Text(l10n.updateReadyBanner(release.version))
                    .font(.caption.weight(.medium))
                    .lineLimit(1)
                Spacer()
                Button(l10n.restartToUpdate) {
                    updater.installReadyUpdate(activeBGJobs: store.activeBGJobs, isChinese: lang == .zh)
                }
                .buttonStyle(.borderedProminent)
                .tint(.green)
                .controlSize(.mini)
            }
            .padding(8)
            .background(Color.green.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
            .overlay(
                RoundedRectangle(cornerRadius: 8)
                    .strokeBorder(Color.green.opacity(0.28), lineWidth: 1)
            )
        case .available(let release):
            HStack(spacing: 8) {
                Image(systemName: "sparkles")
                    .foregroundStyle(.blue)
                    .font(.caption)
                Text(l10n.updateAvailableBanner(release.version))
                    .font(.caption.weight(.medium))
                    .lineLimit(1)
                Spacer()
                if release.canAutoInstall {
                    Button(l10n.downloadUpdate) {
                        updater.downloadAndPrepare(release, silent: false)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.mini)
                } else {
                    Button(l10n.openReleases) {
                        updater.openReleasesPage(for: release)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.mini)
                }
            }
            .padding(8)
            .background(Color.blue.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
            .overlay(
                RoundedRectangle(cornerRadius: 8)
                    .strokeBorder(Color.blue.opacity(0.24), lineWidth: 1)
            )
        case .downloading(let release, let progress, false):
            HStack(spacing: 8) {
                ProgressView(value: progress)
                    .frame(width: 72)
                Text("v\(release.version) · \(Int(progress * 100))%")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
                Spacer()
                Button(l10n.cancelTimer) {
                    updater.cancelDownload()
                }
                .buttonStyle(.link)
                .font(.caption2)
            }
            .padding(8)
            .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
        case .verifying(_, let stage, false):
            HStack(spacing: 6) {
                ProgressView()
                    .controlSize(.small)
                Text(stage == .checksum ? l10n.updateVerifyingChecksum : (stage == .extracting ? l10n.updateExtracting : l10n.updateVerifyingSig))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                Spacer()
            }
            .padding(8)
            .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
        default:
            EmptyView()
        }
    }

    // MARK: - P0-2 Hot-Reload Error Banner

    private var reloadErrorBanner: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .top, spacing: 6) {
                Image(systemName: "exclamationmark.octagon.fill")
                    .font(.caption)
                    .foregroundStyle(.red)
                    .padding(.top, 1)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.reloadErrorTitle)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.red)
                    Text(store.lastReloadError)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(3)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 2)
            }
            Button {
                NSWorkspace.shared.open(URL(fileURLWithPath: store.policyPath))
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "wrench.and.screwdriver")
                    Text(l10n.openPolicyFix)
                }
                .font(.caption2.weight(.medium))
            }
            .buttonStyle(.borderedProminent)
            .tint(.red)
            .controlSize(.mini)
        }
        .padding(9)
        .background(Color.red.opacity(0.09), in: RoundedRectangle(cornerRadius: 8))
        .overlay(
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(Color.red.opacity(0.28), lineWidth: 1)
        )
    }

    private var clientActivityStrip: some View {
        HStack(spacing: 6) {
            if let lastReq = store.lastMCPRequestAt {
                Circle()
                    .fill(Color.green)
                    .frame(width: 6, height: 6)
                Text(l10n.clientLastRequest(lastReq, total: store.mcpTotalRequests))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            } else {
                Circle()
                    .fill(store.mcpRejectedRequests > 0 ? Color.orange : Color.yellow)
                    .frame(width: 6, height: 6)
                Text(store.mcpConfigured ? l10n.clientNeverConnectedConfigured : l10n.clientNeverConnectedUnconfigured)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 4)
            if store.mcpRejectedRequests > 0 {
                Text(l10n.clientRejectedSummary(count: store.mcpRejectedRequests, reason: store.lastMCPRejectReason))
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(.orange)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1.5)
                    .background(Color.orange.opacity(0.12), in: Capsule())
                    .lineLimit(1)
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 5)
        .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 7))
    }

    private var languageToggle: some View {
        HStack(spacing: 2) {
            Button {
                langRaw = AppLanguage.zh.rawValue
            } label: {
                Text("中")
                    .font(.system(size: 10, weight: lang == .zh ? .semibold : .regular))
                    .foregroundStyle(lang == .zh ? .primary : .secondary)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(lang == .zh ? Color.primary.opacity(0.14) : Color.clear, in: Capsule())
            }
            .buttonStyle(.plain)

            Button {
                langRaw = AppLanguage.en.rawValue
            } label: {
                Text("EN")
                    .font(.system(size: 10, weight: lang == .en ? .semibold : .regular))
                    .foregroundStyle(lang == .en ? .primary : .secondary)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(lang == .en ? Color.primary.opacity(0.14) : Color.clear, in: Capsule())
            }
            .buttonStyle(.plain)
        }
        .padding(2)
        .background(Color.primary.opacity(0.06), in: Capsule())
        .help(l10n.switchLangHelp)
    }

    // MARK: - Offline Recovery

    private var offlineSection: some View {
        HStack(spacing: 8) {
            if let err = store.lastError {
                Text(err)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 4)
            Button {
                store.startGateway()
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: store.isBootstrapping ? "hourglass" : "play.fill")
                    Text(store.isBootstrapping ? l10n.startingGateway : l10n.startGateway)
                }
                .font(.caption.weight(.medium))
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .disabled(store.isBootstrapping)
        }
    }

    // MARK: - Ambient Hero Mode Card + P2-3 Timed Review Auto-Restore

    private var heroModeSection: some View {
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
                HStack(spacing: 5) {
                    if let target = store.modeAutoRestoreAt, store.modeAutoRestoreSource == store.mode {
                        let remaining = max(0, Int(target.timeIntervalSinceNow))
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
                    } else {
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

    // Hidden keyboard shortcuts: ⌘1 Auto, ⌘2 Review, ⌘3 Read-Only, ⌘4 Turbo, ⌘, Settings
    private var modeShortcutTriggers: some View {
        HStack {
            Button("") { if store.connected { store.setMode(.autoDev) } }
                .keyboardShortcut("1", modifiers: .command)
            Button("") { if store.connected { store.setMode(.reviewAll) } }
                .keyboardShortcut("2", modifiers: .command)
            Button("") { if store.connected { store.setMode(.readOnly) } }
                .keyboardShortcut("3", modifiers: .command)
            Button("") { if store.connected { store.setMode(.turbo) } }
                .keyboardShortcut("4", modifiers: .command)
            Button("") { openSettingsWindow() }
                .keyboardShortcut(",", modifiers: .command)
        }
        .frame(width: 0, height: 0)
        .opacity(0)
        .allowsHitTesting(false)
    }

    // MARK: - Gemini MCP Onboarding Banner

    private var mcpOnboardingBanner: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .top, spacing: 7) {
                Image(systemName: "link.badge.plus")
                    .font(.caption)
                    .foregroundStyle(.blue)
                    .padding(.top, 1)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.mcpNotConfiguredTitle)
                        .font(.caption.weight(.semibold))
                    Text(l10n.mcpNotConfiguredDesc)
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 2)
                Button {
                    mcpBannerDismissed = true
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
            }

            HStack(spacing: 6) {
                Button {
                    copyLocalMCPCommand()
                    copiedBanner = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        copiedBanner = false
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: copiedBanner ? "checkmark" : "terminal")
                        Text(copiedBanner ? l10n.copied : l10n.copyCommand)
                    }
                    .font(.caption2.weight(.medium))
                }
                .buttonStyle(.borderedProminent)
                .tint(.blue)
                .controlSize(.mini)

                Button {
                    copyStdioMCPConfig()
                    copiedJSONBanner = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        copiedJSONBanner = false
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: copiedJSONBanner ? "checkmark" : "doc.on.doc")
                        Text(copiedJSONBanner ? l10n.copied : l10n.copyJSON)
                    }
                    .font(.caption2)
                }
                .buttonStyle(.bordered)
                .controlSize(.mini)
            }
        }
        .padding(9)
        .background(Color.blue.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
        .overlay(
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(Color.blue.opacity(0.22), lineWidth: 1)
        )
    }

    // MARK: - Workspaces (Zero-YAML + P2-1 Multi-Select / Disambiguation / Undo)

    @ViewBuilder
    private var workspacesSection: some View {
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

    // MARK: - Background Jobs + Live Logs Drawer + P2-4 Loopback Preview Link

    private var backgroundJobsSection: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(l10n.backgroundJobs)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
                Spacer()
                Text(l10n.runningCount(store.bgJobs.count))
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
            }
            ForEach(store.bgJobs) { job in
                VStack(alignment: .leading, spacing: 5) {
                    HStack(spacing: 6) {
                        Image(systemName: "terminal")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        VStack(alignment: .leading, spacing: 1) {
                            HStack(spacing: 4) {
                                let normalizedKind = BGJobMonitor.normalizedKind(job.kind)
                                let isElevated = job.lane == "B"
                                Text(normalizedKind == .task ? l10n.jobKindTask : l10n.jobKindService)
                                    .font(.system(size: 9, weight: .semibold))
                                    .padding(.horizontal, 5)
                                    .padding(.vertical, 1)
                                    .foregroundStyle(isElevated ? Color.orange : (normalizedKind == .task ? Color.blue : Color.secondary))
                                    .background(
                                        (isElevated ? Color.orange.opacity(0.16) : (normalizedKind == .task ? Color.blue.opacity(0.14) : Color.secondary.opacity(0.14))),
                                        in: Capsule()
                                    )
                                Text(BGJobMonitor.displayCommand(displayCmd: job.display_cmd, bin: job.bin))
                                    .font(.caption.monospaced())
                                    .lineLimit(1)
                                    .truncationMode(.tail)
                            }
                            Text("PID \(job.pid) · \(formatUptime(job.uptime_sec))")
                                .font(.caption2.monospacedDigit())
                                .foregroundStyle(.tertiary)
                        }
                        Spacer()
                        if let previewURL = store.bgPreviewURLsByID[job.job_id] {
                            Button {
                                NSWorkspace.shared.open(previewURL)
                            } label: {
                                HStack(spacing: 2) {
                                    Image(systemName: "safari")
                                    Text(l10n.openPreview)
                                }
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                            .help(previewURL.absoluteString)
                        }
                        Button(expandedJobID == job.job_id ? l10n.hideLogs : l10n.viewLogs) {
                            if expandedJobID == job.job_id {
                                expandedJobID = nil
                            } else {
                                expandedJobID = job.job_id
                                store.fetchBGLogs(jobID: job.job_id)
                            }
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)

                        Button(l10n.stop) {
                            if expandedJobID == job.job_id {
                                expandedJobID = nil
                            }
                            store.stopJob(job.job_id)
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)
                    }

                    if expandedJobID == job.job_id {
                        let logText = store.bgLogsByID[job.job_id] ?? ""
                        VStack(alignment: .leading, spacing: 4) {
                            ScrollView {
                                Text(logText.isEmpty ? l10n.noLogsYet : logText)
                                    .font(.system(size: 10, design: .monospaced))
                                    .foregroundStyle(logText.isEmpty ? .tertiary : .primary)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .fixedSize(horizontal: false, vertical: true)
                                    .textSelection(.enabled)
                                    .background(
                                        GeometryReader { geo in
                                            Color.clear
                                                .preference(key: LogContentHeightKey.self, value: geo.size.height)
                                        }
                                    )
                            }
                            .frame(
                                height: PopoverLayoutMetrics.clampedScrollHeight(
                                    contentHeight: expandedJobLogHeight,
                                    maxHeight: PopoverLayoutMetrics.maxLogScrollHeight,
                                    minHeight: PopoverLayoutMetrics.minLogScrollHeight
                                )
                            )
                            .onPreferenceChange(LogContentHeightKey.self) { newHeight in
                                if newHeight.isFinite, newHeight > 0, abs(expandedJobLogHeight - newHeight) > 0.5 {
                                    expandedJobLogHeight = newHeight
                                }
                            }

                            HStack(spacing: 8) {
                                if let previewURL = store.bgPreviewURLsByID[job.job_id] {
                                    Link(previewURL.absoluteString, destination: previewURL)
                                        .font(.system(size: 10, design: .monospaced))
                                        .lineLimit(1)
                                }
                                Spacer()
                                Button {
                                    store.fetchBGLogs(jobID: job.job_id)
                                } label: {
                                    Image(systemName: "arrow.clockwise")
                                        .font(.caption2)
                                }
                                .buttonStyle(.plain)
                                .help(l10n.refresh)

                                Button {
                                    NSPasteboard.general.clearContents()
                                    NSPasteboard.general.setString(logText, forType: .string)
                                } label: {
                                    Image(systemName: "doc.on.doc")
                                        .font(.caption2)
                                }
                                .buttonStyle(.plain)
                                .help(l10n.copyDetails)
                            }
                            .foregroundStyle(.secondary)
                        }
                        .padding(6)
                        .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 6))
                    }
                }
            }
        }
        .padding(10)
        .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
    }

    // MARK: - Two-Step Anti-Misclick Kill Switch

    private var killSwitchButton: some View {
        Button(role: .destructive) {
            if killArmed {
                killArmed = false
                store.killAllAndLock()
            } else {
                killArmed = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 3.0) {
                    killArmed = false
                }
            }
        } label: {
            HStack(spacing: 6) {
                Image(systemName: killArmed ? "exclamationmark.triangle.fill" : "stop.circle")
                Text(killArmed ? l10n.killSwitchArmed : l10n.killSwitchIdle)
                Spacer()
                if store.activeBGJobs > 0 {
                    Text("\(store.activeBGJobs)")
                        .font(.caption2.monospacedDigit().weight(.semibold))
                        .padding(.horizontal, 6)
                        .padding(.vertical, 1)
                        .background(Color.red.opacity(0.18), in: Capsule())
                }
            }
            .font(.caption.weight(.medium))
            .frame(maxWidth: .infinity)
        }
        .buttonStyle(.bordered)
        .tint(.red)
        .disabled(!store.connected)
    }

    // MARK: - Filterable Recent Activity Feed + Accordion

    private var activitySection: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Text(l10n.recentActivity)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
                Spacer()
                if copiedID != nil || copiedDiag {
                    Text(l10n.copied)
                        .font(.caption2)
                        .foregroundStyle(.green)
                }
                HStack(spacing: 2) {
                    filterChip(title: l10n.filterAll, count: nil, filter: .all)
                    filterChip(title: l10n.filterAlerts, count: alertCount > 0 ? alertCount : nil, filter: .alerts)
                }
                .padding(2)
                .background(Color.primary.opacity(0.06), in: Capsule())
            }

            if filteredEvents.isEmpty {
                Text(activityFilter == .alerts ? l10n.noAlerts : l10n.noEvents)
                    .font(.caption)
                    .foregroundStyle(.tertiary)
                    .padding(.vertical, 8)
            } else {
                ScrollViewReader { proxy in
                    ScrollView {
                        VStack(alignment: .leading, spacing: 4) {
                            ForEach(filteredEvents) { ev in
                                EventRow(
                                    event: ev,
                                    l10n: l10n,
                                    isExpanded: expandedEventID == ev.id,
                                    isCopied: copiedID == ev.id,
                                    onToggleExpand: {
                                        let nextID = (expandedEventID == ev.id) ? nil : ev.id
                                        expandedEventID = nextID
                                        if let target = nextID {
                                            DispatchQueue.main.async {
                                                proxy.scrollTo(target, anchor: .center)
                                            }
                                        }
                                    },
                                    onCopy: {
                                        copyEventSummary(ev)
                                    },
                                    onOpenSpillLog: { spillPath in
                                        NSWorkspace.shared.open(URL(fileURLWithPath: spillPath))
                                    }
                                )
                                .id(ev.id)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(
                            GeometryReader { geo in
                                Color.clear
                                    .preference(key: ActivityListHeightKey.self, value: geo.size.height)
                            }
                        )
                    }
                    .frame(
                        height: PopoverLayoutMetrics.clampedScrollHeight(
                            contentHeight: activityContentHeight,
                            maxHeight: PopoverLayoutMetrics.maxActivityScrollHeight,
                            minHeight: PopoverLayoutMetrics.minActivityScrollHeight
                        )
                    )
                    .clipped()
                    .onPreferenceChange(ActivityListHeightKey.self) { newHeight in
                        if newHeight.isFinite, newHeight > 0, abs(activityContentHeight - newHeight) > 0.5 {
                            activityContentHeight = newHeight
                        }
                    }
                }
            }
        }
        .padding(10)
        .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
    }

    private func filterChip(title: String, count: Int?, filter: ActivityFilter) -> some View {
        let active = activityFilter == filter
        return Button {
            activityFilter = filter
        } label: {
            HStack(spacing: 3) {
                Text(title)
                    .font(.system(size: 10, weight: active ? .semibold : .regular))
                if let count = count {
                    Text("\(count)")
                        .font(.system(size: 9, weight: .bold, design: .monospaced))
                        .foregroundStyle(.white)
                        .padding(.horizontal, 4)
                        .padding(.vertical, 0.5)
                        .background(Color.orange, in: Capsule())
                }
            }
            .foregroundStyle(active ? .primary : .secondary)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(active ? Color.primary.opacity(0.14) : Color.clear, in: Capsule())
        }
        .buttonStyle(.plain)
    }

    // MARK: - Compact Single-Row Footer + Settings Window Entry

    private var footerSection: some View {
        HStack(spacing: 8) {
            Toggle(isOn: Binding(
                get: { store.loginItemEnabled },
                set: { store.toggleLoginItem($0) }
            )) {
                Text(l10n.launchAtLogin)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            .toggleStyle(.checkbox)
            .controlSize(.small)

            if store.loginItemRequiresApproval {
                Button(l10n.approveLoginItem) {
                    DaemonBootstrapper.openLoginItemsSettings()
                }
                .buttonStyle(.link)
                .font(.caption2)
                .foregroundStyle(.orange)
            }

            if !store.version.isEmpty {
                Text("v\(store.version)")
                    .font(.system(size: 10, design: .monospaced))
                    .foregroundStyle(.tertiary)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .help(versionTooltip)
            }

            Spacer(minLength: 4)

            Menu {
                Button(l10n.openSettings) {
                    openSettingsWindow()
                }
                .keyboardShortcut(",", modifiers: .command)

                Button(l10n.checkForUpdates) {
                    Task { await updater.checkForUpdates(userInitiated: true) }
                }
                .disabled(updater.status.isBusy)

                Divider()

                Button(l10n.openPolicy) {
                    NSWorkspace.shared.open(URL(fileURLWithPath: store.policyPath))
                }

                Button(l10n.openAuditLog) {
                    NSWorkspace.shared.open(URL(fileURLWithPath: store.auditLogPath))
                }

                Divider()

                Button(l10n.copyMCPCommandMenu) {
                    copyLocalMCPCommand()
                }

                Button(l10n.copyStdioConfigMenu) {
                    copyStdioMCPConfig()
                }

                Button(l10n.copyDiagnostics) {
                    copyDiagnostics()
                }

                Divider()

                Button(l10n.restartGateway) {
                    store.startGateway()
                }
            } label: {
                Image(systemName: "gearshape")
                    .font(.caption)
            }
            .menuStyle(.borderlessButton)
            .fixedSize()
            .help(l10n.settingsMenuHelp)

            Button {
                store.refresh()
                store.refreshMCPConfigState()
            } label: {
                Image(systemName: "arrow.clockwise")
                    .font(.caption)
            }
            .buttonStyle(.plain)
            .foregroundStyle(.secondary)
            .help("\(l10n.refresh) (⌘R)")
            .keyboardShortcut("r", modifiers: .command)

            Button {
                NSApplication.shared.terminate(nil)
            } label: {
                Image(systemName: "power")
                    .font(.caption)
            }
            .buttonStyle(.plain)
            .foregroundStyle(.secondary)
            .help("\(l10n.quit) (⌘Q)")
            .keyboardShortcut("q", modifiers: .command)
        }
    }

    private var versionTooltip: String {
        var parts = ["v\(store.version)"]
        if store.pid > 0 { parts.append("PID \(store.pid)") }
        if !store.exePath.isEmpty { parts.append(store.exePath) }
        return parts.joined(separator: "\n")
    }

    // MARK: - Actions

    private func openSettingsWindow() {
        openWindow(id: "gdg-settings")
        NSApp.activate(ignoringOtherApps: true)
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

    private func copyLocalMCPCommand() {
        DaemonBootstrapper.syncLocalBinIfNeeded()
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(DaemonBootstrapper.geminiLocalMCPCommand, forType: .string)
    }

    private func copyStdioMCPConfig() {
        DaemonBootstrapper.syncLocalBinIfNeeded()
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(DaemonBootstrapper.stdioMCPConfigSnippet, forType: .string)
    }

    private func copyDiagnostics() {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(store.buildDiagnosticsReport(), forType: .string)
        copiedDiag = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
            copiedDiag = false
        }
    }

    private func copyEventSummary(_ ev: AuditEventDTO) {
        var parts = ["[\(ev.decision)] \(ev.tool) \(ev.fullCommand)"]
        if let client = ev.client, !client.isEmpty { parts.append("client=\(client)") }
        if let cwd = ev.cwd, !cwd.isEmpty { parts.append("cwd=\(cwd)") }
        if let rule = ev.rule_id, !rule.isEmpty { parts.append("rule=\(rule)") }
        if let trace = ev.trace_id, !trace.isEmpty { parts.append("trace=\(trace)") }
        if let reason = ev.reason, !reason.isEmpty { parts.append("reason=\(reason)") }
        if let err = ev.error, !err.isEmpty { parts.append("error=\(err)") }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(parts.joined(separator: " | "), forType: .string)
        copiedID = ev.id
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
            if copiedID == ev.id { copiedID = nil }
        }
    }

    private func formatUptime(_ sec: Int64) -> String {
        if sec < 60 { return "\(sec)s" }
        let mins = sec / 60
        if mins < 60 { return "\(mins)m" }
        let hrs = mins / 60
        return "\(hrs)h \(mins % 60)m"
    }
}
