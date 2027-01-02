import AppKit
import GDGMenuBarCore
import SwiftUI

private struct PopoverContentHeightKey: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        let next = nextValue()
        if next > 0 {
            value = next
        }
    }
}

private struct MiddleBodyHeightKey: PreferenceKey {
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

    @AppStorage("gdg.mcpBannerDismissed") private var mcpBannerDismissed: Bool = false

    @State private var killArmed: Bool = false
    @State private var toastMessage: String?
    @State private var expandedJobID: String?
    @State private var measuredContentHeight: CGFloat = 0
    @State private var middleContentHeight: CGFloat = 0
    @State private var hostScreenVisibleHeight: CGFloat?

    private var lang: AppLanguage {
        AppLanguage(rawValue: langRaw) ?? .defaultLanguage
    }

    private var l10n: L10n {
        L10n(lang: lang)
    }

    private var hasVisibleUpdateBanner: Bool {
        switch updater.status {
        case .readyToRestart, .available:
            return true
        case .downloading(_, _, false), .verifying(_, _, false):
            return true
        default:
            return false
        }
    }

    private var hasVisibleOnlineError: Bool {
        store.connected && !(store.actionError ?? "").isEmpty
    }

    private var hasVisibleMCPBanner: Bool {
        !store.mcpConfigured && store.mcpTotalRequests == 0 && !mcpBannerDismissed
    }

    private var extraBannerCount: Int {
        var count = 0
        if hasVisibleUpdateBanner { count += 1 }
        if store.connected && !store.lastReloadError.isEmpty { count += 1 }
        if hasVisibleOnlineError { count += 1 }
        if hasVisibleMCPBanner { count += 1 }
        return count
    }

    private var sectionBudgets: PopoverSectionBudgets {
        PopoverLayoutMetrics.sectionBudgets(
            screenVisibleHeight: hostScreenVisibleHeight ?? NSScreen.main?.visibleFrame.height,
            hasBGJobs: !store.bgJobs.isEmpty,
            hasExpandedLog: expandedJobID != nil,
            extraBannerCount: extraBannerCount
        )
    }

    var body: some View {
        let budgets = sectionBudgets
        VStack(alignment: .leading, spacing: 11) {
            headerSection

            ScrollView(.vertical, showsIndicators: middleContentHeight > budgets.middleBodyMax + 1) {
                VStack(alignment: .leading, spacing: 11) {
                    PopoverUpdateBannerView(
                        updater: updater,
                        activeBGJobs: store.activeBGJobs,
                        lang: lang,
                        l10n: l10n
                    )

                    if store.connected && !store.lastReloadError.isEmpty {
                        PopoverReloadErrorBannerView(
                            errorMessage: store.lastReloadError,
                            policyPath: store.policyPath,
                            l10n: l10n
                        )
                    }

                    if hasVisibleOnlineError, let err = store.actionError {
                        PopoverOnlineErrorBannerView(
                            message: err,
                            policyPath: store.policyPath,
                            l10n: l10n,
                            onDismiss: { store.dismissActionError() }
                        )
                    }

                    if store.connected {
                        PopoverClientActivityStripView(store: store, l10n: l10n)
                    } else {
                        PopoverOfflineSectionView(store: store, l10n: l10n)
                    }

                    PopoverHeroModeSectionView(store: store, l10n: l10n)

                    if hasVisibleMCPBanner {
                        PopoverMCPOnboardingBannerView(
                            l10n: l10n,
                            onDismiss: { mcpBannerDismissed = true },
                            onCopyCommand: copyLocalMCPCommand,
                            onCopyJSON: copyStdioMCPConfig
                        )
                    }

                    PopoverWorkspacesSectionView(store: store, l10n: l10n)

                    if !store.bgJobs.isEmpty {
                        BackgroundJobsSectionView(
                            store: store,
                            l10n: l10n,
                            maxListHeight: budgets.bgJobsMax,
                            expandedJobID: $expandedJobID
                        )
                    }

                    PopoverActivitySectionView(
                        store: store,
                        l10n: l10n,
                        maxHeight: budgets.activityMax,
                        toastMessage: toastMessage,
                        onOpenSettings: openSettingsWindow
                    )
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(
                    GeometryReader { geo in
                        Color.clear
                            .preference(key: MiddleBodyHeightKey.self, value: geo.size.height)
                    }
                )
            }
            .frame(
                height: PopoverLayoutMetrics.clampedScrollHeight(
                    contentHeight: middleContentHeight,
                    maxHeight: budgets.middleBodyMax,
                    minHeight: 40
                )
            )
            .clipped()
            .onPreferenceChange(MiddleBodyHeightKey.self) { newHeight in
                if newHeight.isFinite, newHeight > 1, abs(middleContentHeight - newHeight) > 1.0 {
                    middleContentHeight = newHeight
                }
            }

            PopoverKillSwitchButton(store: store, l10n: l10n, killArmed: $killArmed)

            PopoverFooterSectionView(
                store: store,
                updater: updater,
                l10n: l10n,
                onOpenSettings: openSettingsWindow,
                onCopyMCPCommand: copyLocalMCPCommand,
                onCopyStdioConfig: copyStdioMCPConfig,
                onCopyDiagnostics: copyDiagnostics
            )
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
            if newHeight.isFinite, newHeight > 1, abs(measuredContentHeight - newHeight) > 1.0 {
                measuredContentHeight = newHeight
            }
        }
        .background(
            PopoverWindowSizer(
                width: PopoverLayoutMetrics.popoverWidth,
                contentHeight: measuredContentHeight,
                onScreenHeightChange: { screenH in
                    hostScreenVisibleHeight = screenH
                }
            )
        )
        .background(modeShortcutTriggers)
        .onChange(of: store.bgJobs.map { $0.job_id }) { activeIDList in
            reconcileExpandedJob(activeIDs: Set(activeIDList))
        }
        .onAppear {
            reconcileExpandedJob(activeIDs: Set(store.bgJobs.map { $0.job_id }))
            store.setPopoverOpen(true)
        }
        .onDisappear {
            killArmed = false
            store.setActiveLogJobID(nil)
            store.setPopoverOpen(false)
        }
    }

    // MARK: - Pinned Header & Shortcuts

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

    // MARK: - Actions & Helpers

    private func reconcileExpandedJob(activeIDs: Set<String>) {
        let reconciled = BGLogSelectionState.reconcileExpandedJobID(expandedJobID, activeJobIDs: activeIDs)
        if expandedJobID != reconciled {
            expandedJobID = reconciled
        }
        store.setActiveLogJobID(reconciled)
    }

    private func openSettingsWindow() {
        openWindow(id: "gdg-settings")
        NSApp.activate(ignoringOtherApps: true)
    }

    private func showToast(_ text: String) {
        toastMessage = text
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            if toastMessage == text {
                toastMessage = nil
            }
        }
    }

    private func copyLocalMCPCommand() {
        DaemonBootstrapper.syncLocalBinIfNeeded()
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(DaemonBootstrapper.geminiLocalMCPCommand, forType: .string)
        showToast(l10n.copiedCommandToast)
    }

    private func copyStdioMCPConfig() {
        DaemonBootstrapper.syncLocalBinIfNeeded()
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(DaemonBootstrapper.stdioMCPConfigSnippet, forType: .string)
        showToast(l10n.copiedJSONToast)
    }

    private func copyDiagnostics() {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(store.buildDiagnosticsReport(), forType: .string)
        showToast(l10n.copiedDiagnosticsToast)
    }

    private func formatUptime(_ sec: Int64) -> String {
        if sec < 60 { return "\(sec)s" }
        let mins = sec / 60
        if mins < 60 { return "\(mins)m" }
        let hrs = mins / 60
        return "\(hrs)h \(mins % 60)m"
    }
}
