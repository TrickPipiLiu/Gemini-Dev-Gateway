import SwiftUI
import AppKit
import GDGMenuBarCore

// MARK: - Workspace Pill (with Duplicate-Name Disambiguation)

struct WorkspacePill: View {
    let path: String
    let displayName: String
    let l10n: L10n
    let canRemove: Bool
    let onReveal: () -> Void
    let onRemove: () -> Void
    @State private var isHovering: Bool = false

    var body: some View {
        HStack(spacing: 4) {
            Button(action: onReveal) {
                Text(displayName)
                    .font(.caption2.monospaced())
            }
            .buttonStyle(.plain)
            .help("\(path)\n\(l10n.openInFinderHelp)")

            if canRemove && isHovering {
                Button(action: onRemove) {
                    Image(systemName: "xmark")
                        .font(.system(size: 8, weight: .bold))
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
                .help(l10n.removeWorkspaceHelp)
            }
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 3)
        .background(Color.primary.opacity(isHovering ? 0.11 : 0.06), in: RoundedRectangle(cornerRadius: 5))
        .onHover { hovering in
            isHovering = hovering
        }
        .contextMenu {
            Button(l10n.openInFinderHelp, action: onReveal)
            if canRemove {
                Button(l10n.removeWorkspaceHelp, role: .destructive, action: onRemove)
            }
        }
    }

    static func disambiguatedNames(for paths: [String]) -> [String: String] {
        var counts: [String: Int] = [:]
        for p in paths {
            let base = URL(fileURLWithPath: p).lastPathComponent
            counts[base, default: 0] += 1
        }
        var out: [String: String] = [:]
        for p in paths {
            let url = URL(fileURLWithPath: p)
            let base = url.lastPathComponent
            if (counts[base] ?? 0) > 1 {
                let parent = url.deletingLastPathComponent().lastPathComponent
                out[p] = parent.isEmpty ? base : "\(parent)/\(base)"
            } else {
                out[p] = base
            }
        }
        return out
    }
}

// MARK: - Activity Event Row (Accordion + Client Source Capsule)

struct EventRow: View {
    let event: AuditEventDTO
    let l10n: L10n
    let isExpanded: Bool
    let isCopied: Bool
    let onToggleExpand: () -> Void
    let onCopy: () -> Void
    let onOpenSpillLog: (String) -> Void
    var onSearchInAudit: (() -> Void)? = nil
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

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            Button(action: onToggleExpand) {
                HStack(alignment: .top, spacing: 8) {
                    Text(l10n.shortDecision(event.decision))
                        .font(.system(size: 9, weight: .bold, design: .monospaced))
                        .foregroundStyle(.white)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 2)
                        .background(badgeColor, in: RoundedRectangle(cornerRadius: 4))

                    VStack(alignment: .leading, spacing: 2) {
                        HStack(spacing: 5) {
                            if let client = event.client, !client.isEmpty {
                                Text(client)
                                    .font(.system(size: 9, weight: .medium, design: .monospaced))
                                    .foregroundStyle(.secondary)
                                    .padding(.horizontal, 4)
                                    .padding(.vertical, 1)
                                    .background(Color.primary.opacity(0.08), in: Capsule())
                            }
                            Text("\(event.tool) \(event.fullCommand)")
                                .font(.caption.monospaced())
                                .lineLimit(isExpanded ? 4 : 1)
                                .truncationMode(.tail)
                        }
                        if !isExpanded, let reason = event.reason, !reason.isEmpty {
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
                                Text(BGJobMonitor.formatDuration(ms: ms))
                                    .font(.caption2.monospacedDigit())
                                    .foregroundStyle(.tertiary)
                            }
                        }
                    }
                }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if isExpanded {
                VStack(alignment: .leading, spacing: 3) {
                    if let client = event.client, !client.isEmpty {
                        detailLine(label: l10n.clientLabel, value: client)
                    }
                    if let cwd = event.cwd, !cwd.isEmpty {
                        detailLine(label: l10n.cwdLabel, value: cwd)
                    }
                    if let rule = event.rule_id, !rule.isEmpty {
                        detailLine(label: l10n.ruleLabel, value: rule)
                    }
                    if let reason = event.reason, !reason.isEmpty {
                        detailLine(label: l10n.reasonLabel, value: reason)
                    }
                    if let err = event.error, !err.isEmpty {
                        detailLine(label: "Error", value: err)
                    }
                    if let trace = event.trace_id, !trace.isEmpty {
                        detailLine(label: l10n.traceLabel, value: trace)
                    }

                    HStack(spacing: 8) {
                        Button {
                            onCopy()
                        } label: {
                            HStack(spacing: 3) {
                                Image(systemName: isCopied ? "checkmark" : "doc.on.doc")
                                Text(isCopied ? l10n.copied : l10n.copyDetails)
                            }
                            .font(.caption2)
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.mini)

                        if let spill = event.spill_log, !spill.isEmpty {
                            Button {
                                onOpenSpillLog(spill)
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "doc.text")
                                    Text(l10n.openSpillLog)
                                }
                                .font(.caption2)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                        }

                        if let onSearch = onSearchInAudit {
                            Button {
                                onSearch()
                            } label: {
                                HStack(spacing: 3) {
                                    Image(systemName: "magnifyingglass")
                                    Text(l10n.searchInAudit)
                                }
                                .font(.caption2)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                        }
                    }
                    .padding(.top, 3)
                }
                .padding(.leading, 4)
                .padding(.top, 2)
            }
        }
        .padding(.horizontal, 5)
        .padding(.vertical, 4)
        .background(
            (isExpanded || isHovering) ? Color.primary.opacity(isExpanded ? 0.08 : 0.05) : Color.clear,
            in: RoundedRectangle(cornerRadius: 6)
        )
        .onHover { hovering in
            isHovering = hovering
        }
    }

    private func detailLine(label: String, value: String) -> some View {
        HStack(alignment: .top, spacing: 4) {
            Text("\(label):")
                .font(.caption2.weight(.medium))
                .foregroundStyle(.secondary)
            Text(value)
                .font(.caption2.monospaced())
                .foregroundStyle(.primary)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
        }
    }
}
