import AppKit
import GDGMenuBarCore
import SwiftUI

private enum ActivityFilter: String, CaseIterable, Identifiable {
    case all
    case alerts

    var id: String { rawValue }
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

struct PopoverKillSwitchButton: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n
    @Binding var killArmed: Bool

    var body: some View {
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
}

struct PopoverActivitySectionView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n
    let maxHeight: CGFloat
    let toastMessage: String?
    let onOpenSettings: () -> Void

    @State private var activityFilter: ActivityFilter = .all
    @State private var expandedEventID: String?
    @State private var copiedID: String?
    @State private var activityContentHeight: CGFloat = 0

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
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Text(l10n.recentActivity)
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
                Spacer()
                if let toast = toastMessage {
                    Text(toast)
                        .font(.caption2)
                        .foregroundStyle(.green)
                        .lineLimit(1)
                } else if copiedID != nil {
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
                                    },
                                    onSearchInAudit: {
                                        let seed = (ev.rule_id?.isEmpty == false ? ev.rule_id! : ev.tool)
                                        store.openAuditSearch(for: seed)
                                        onOpenSettings()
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
                            maxHeight: maxHeight,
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
}

struct PopoverFooterSectionView: View {
    @ObservedObject var store: GatewayStore
    @ObservedObject var updater: AppUpdateChecker
    let l10n: L10n
    let onOpenSettings: () -> Void
    let onCopyMCPCommand: () -> Void
    let onCopyStdioConfig: () -> Void
    let onCopyDiagnostics: () -> Void

    private var versionTooltip: String {
        var parts = ["v\(store.version)"]
        if store.pid > 0 { parts.append("PID \(store.pid)") }
        if !store.exePath.isEmpty { parts.append(store.exePath) }
        return parts.joined(separator: "\n")
    }

    var body: some View {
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
                    onOpenSettings()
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
                    onCopyMCPCommand()
                }

                Button(l10n.copyStdioConfigMenu) {
                    onCopyStdioConfig()
                }

                Button(l10n.copyDiagnostics) {
                    onCopyDiagnostics()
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
            .help("\(l10n.quitTooltip) (⌘Q)")
            .keyboardShortcut("q", modifiers: .command)
        }
    }
}
