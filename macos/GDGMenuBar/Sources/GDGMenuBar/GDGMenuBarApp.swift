import SwiftUI
import AppKit

@main
struct GDGMenuBarApp: App {
    @StateObject private var store = GatewayStore()
    @AppStorage("gdg.language") private var langRaw: String = AppLanguage.defaultLanguage.rawValue

    private var lang: AppLanguage {
        AppLanguage(rawValue: langRaw) ?? .defaultLanguage
    }

    var body: some Scene {
        let l10n = L10n(lang: lang)
        MenuBarExtra {
            PopoverView(store: store, langRaw: $langRaw)
                .frame(width: 360)
        } label: {
            Image(systemName: store.connected ? store.mode.symbolName : "exclamationmark.shield")
                .symbolRenderingMode(.hierarchical)
                .accessibilityLabel(l10n.accessibilityStatus(connected: store.connected, mode: store.mode))
        }
        .menuBarExtraStyle(.window)
    }
}

struct PopoverView: View {
    @ObservedObject var store: GatewayStore
    @Binding var langRaw: String
    @State private var killArmed: Bool = false
    @State private var copiedID: String?

    private var lang: AppLanguage {
        AppLanguage(rawValue: langRaw) ?? .defaultLanguage
    }

    private var l10n: L10n {
        L10n(lang: lang)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            // Header
            HStack(spacing: 8) {
                Circle()
                    .fill(store.connected ? store.mode.badgeColor : Color.gray)
                    .frame(width: 9, height: 9)
                Text(l10n.appTitle)
                    .font(.headline)
                Spacer()
                if store.connected {
                    Text("PID \(store.pid) · \(formatUptime(store.uptimeSec))")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                } else {
                    Text(l10n.offline)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(.red)
                }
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

            if !store.connected {
                HStack(spacing: 8) {
                    if let err = store.lastError {
                        Text(err)
                            .font(.caption2)
                            .foregroundStyle(.secondary)
                            .lineLimit(2)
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

            // Mode Card
            VStack(alignment: .leading, spacing: 8) {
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

                Text(l10n.modeSummary(store.mode))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(10)
            .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))

            // Active Background Jobs (shown when running)
            if !store.bgJobs.isEmpty {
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
                        HStack(spacing: 8) {
                            Image(systemName: "terminal")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            VStack(alignment: .leading, spacing: 1) {
                                Text(job.bin)
                                    .font(.caption.monospaced())
                                Text("PID \(job.pid) · \(formatUptime(job.uptime_sec))")
                                    .font(.caption2.monospacedDigit())
                                    .foregroundStyle(.tertiary)
                            }
                            Spacer()
                            Button(l10n.stop) {
                                store.stopJob(job.job_id)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                        }
                    }
                }
                .padding(10)
                .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
            }

            // Two-Step Anti-Misclick Kill Switch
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

            // Workspaces Strip or First-Launch Empty-Workspace Onboarding Card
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
                    Button(l10n.configureNow) {
                        NSWorkspace.shared.open(URL(fileURLWithPath: store.policyPath))
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(.orange)
                    .controlSize(.mini)
                }
                .padding(10)
                .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
            } else if !store.workspaces.isEmpty {
                HStack(spacing: 6) {
                    Image(systemName: "folder")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 4) {
                            ForEach(store.workspaces, id: \.self) { ws in
                                Text(URL(fileURLWithPath: ws).lastPathComponent)
                                    .font(.caption2.monospaced())
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 4))
                                    .help(ws)
                            }
                        }
                    }
                }
            }

            // Recent Activity Feed
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text(l10n.recentActivity)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(.secondary)
                    Spacer()
                    if copiedID != nil {
                        Text(l10n.copied)
                            .font(.caption2)
                            .foregroundStyle(.green)
                    } else {
                        Text("\(store.recentEvents.count)")
                            .font(.caption2.monospacedDigit())
                            .foregroundStyle(.tertiary)
                    }
                }

                if store.recentEvents.isEmpty {
                    Text(l10n.noEvents)
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                        .padding(.vertical, 6)
                } else {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 4) {
                            ForEach(store.recentEvents.prefix(10)) { ev in
                                EventRow(event: ev, l10n: l10n, isCopied: copiedID == ev.id)
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        copyEventSummary(ev)
                                    }
                            }
                        }
                    }
                    .frame(maxHeight: 190)
                }
            }
            .padding(10)
            .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))

            // Footer Actions
            VStack(spacing: 8) {
                HStack {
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

                    Spacer()

                    Button(l10n.openPolicy) {
                        NSWorkspace.shared.open(URL(fileURLWithPath: store.policyPath))
                    }
                    .buttonStyle(.link)
                    .font(.caption)
                    .keyboardShortcut(",", modifiers: .command)
                }

                HStack {
                    if !store.version.isEmpty {
                        Text("v\(store.version)")
                            .font(.system(size: 10, design: .monospaced))
                            .foregroundStyle(.tertiary)
                            .help(store.exePath.isEmpty ? store.version : "\(store.version)\n\(store.exePath)")
                    }

                    Spacer()

                    Button(l10n.refresh) {
                        store.refresh()
                    }
                    .font(.caption)
                    .keyboardShortcut("r", modifiers: .command)

                    Button(l10n.quit) {
                        NSApplication.shared.terminate(nil)
                    }
                    .font(.caption)
                    .keyboardShortcut("q", modifiers: .command)
                }
            }
        }
        .padding(14)
        .onAppear {
            store.setPopoverOpen(true)
        }
        .onDisappear {
            killArmed = false
            store.setPopoverOpen(false)
        }
    }

    private func copyEventSummary(_ ev: AuditEventDTO) {
        var parts = ["[\(ev.decision)] \(ev.tool) \(ev.command ?? "")"]
        if let rule = ev.rule_id, !rule.isEmpty { parts.append("rule=\(rule)") }
        if let trace = ev.trace_id, !trace.isEmpty { parts.append("trace=\(trace)") }
        if let reason = ev.reason, !reason.isEmpty { parts.append("reason=\(reason)") }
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

struct EventRow: View {
    let event: AuditEventDTO
    let l10n: L10n
    let isCopied: Bool
    @State private var isHovering: Bool = false

    var badgeColor: Color {
        switch event.decision {
        case "AUTO_ALLOW": return .green
        case "ESCALATION_REQUIRED": return .orange
        default: return .red
        }
    }

    var shortTime: String {
        if let tIdx = event.timestamp.firstIndex(of: "T") {
            let afterT = event.timestamp[event.timestamp.index(after: tIdx)...]
            return String(afterT.prefix(8))
        }
        return ""
    }

    var tooltipText: String {
        var lines = ["\(event.tool) \(event.command ?? "")"]
        if let rule = event.rule_id, !rule.isEmpty { lines.append("\(l10n.ruleLabel): \(rule)") }
        if let reason = event.reason, !reason.isEmpty { lines.append("\(l10n.reasonLabel): \(reason)") }
        if let trace = event.trace_id, !trace.isEmpty { lines.append("\(l10n.traceLabel): \(trace)") }
        lines.append(l10n.clickToCopy)
        return lines.joined(separator: "\n")
    }

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Text(l10n.shortDecision(event.decision))
                .font(.system(size: 9, weight: .bold, design: .monospaced))
                .foregroundStyle(.white)
                .padding(.horizontal, 5)
                .padding(.vertical, 2)
                .background(badgeColor, in: RoundedRectangle(cornerRadius: 4))

            VStack(alignment: .leading, spacing: 2) {
                Text("\(event.tool) \(event.command ?? "")")
                    .font(.caption.monospaced())
                    .lineLimit(1)
                    .truncationMode(.tail)
                if let reason = event.reason, !reason.isEmpty {
                    Text(reason)
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                }
            }
            Spacer()
            if isCopied {
                Image(systemName: "checkmark.circle.fill")
                    .font(.caption)
                    .foregroundStyle(.green)
            } else {
                VStack(alignment: .trailing, spacing: 1) {
                    if !shortTime.isEmpty {
                        Text(shortTime)
                            .font(.system(size: 9, design: .monospaced))
                            .foregroundStyle(.tertiary)
                    }
                    if let ms = event.duration_ms, ms > 0 {
                        Text("\(ms)ms")
                            .font(.caption2.monospacedDigit())
                            .foregroundStyle(.tertiary)
                    }
                }
            }
        }
        .padding(.horizontal, 4)
        .padding(.vertical, 3)
        .background(isHovering ? Color.primary.opacity(0.06) : Color.clear, in: RoundedRectangle(cornerRadius: 5))
        .onHover { hovering in
            isHovering = hovering
        }
        .help(tooltipText)
    }
}
