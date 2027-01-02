import AppKit
import GDGMenuBarCore
import SwiftUI

private struct BGJobsListHeightKey: PreferenceKey {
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

/// Adaptive scrollable background jobs section for PopoverView.
/// Prevents high-concurrency job lists (up to 13 jobs in v0.8.0) from pushing Kill Switch off-screen,
/// auto-refreshes the expanded log drawer on each 2.5s poll, and shows CWD + quick job_id copy.
struct BackgroundJobsSectionView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n
    let maxListHeight: CGFloat
    @Binding var expandedJobID: String?

    @State private var listContentHeight: CGFloat = 0
    @State private var expandedJobLogHeight: CGFloat = 0
    @State private var copiedJobID: String?
    @State private var copiedLogJobID: String?

    var body: some View {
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

            ScrollView {
                VStack(alignment: .leading, spacing: 6) {
                    ForEach(store.bgJobs) { job in
                        jobRow(job)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(
                    GeometryReader { geo in
                        Color.clear
                            .preference(key: BGJobsListHeightKey.self, value: geo.size.height)
                    }
                )
            }
            .frame(
                height: PopoverLayoutMetrics.clampedScrollHeight(
                    contentHeight: listContentHeight,
                    maxHeight: maxListHeight,
                    minHeight: PopoverLayoutMetrics.minBGJobsScrollHeight
                )
            )
            .clipped()
            .onPreferenceChange(BGJobsListHeightKey.self) { newHeight in
                if newHeight.isFinite, newHeight > 0, abs(listContentHeight - newHeight) > 0.5 {
                    listContentHeight = newHeight
                }
            }
        }
        .padding(10)
        .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
        .onChange(of: expandedJobID) { newID in
            expandedJobLogHeight = 0
            store.setActiveLogJobID(newID)
        }
        .onDisappear {
            store.setActiveLogJobID(nil)
        }
    }

    private func jobRow(_ job: BGJobDTO) -> some View {
        let normalizedKind = BGJobMonitor.normalizedKind(job.kind)
        let isElevated = job.lane == "B"
        let shortDir = BGJobMonitor.shortDirectoryName(job.cwd)

        return VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 6) {
                Image(systemName: "terminal")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                VStack(alignment: .leading, spacing: 1) {
                    HStack(spacing: 4) {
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
                    HStack(spacing: 4) {
                        Text(
                            shortDir.isEmpty
                                ? "PID \(job.pid) · \(formatUptime(job.uptime_sec))"
                                : "PID \(job.pid) · \(formatUptime(job.uptime_sec)) · \(shortDir)"
                        )
                        .font(.caption2.monospacedDigit())
                        .foregroundStyle(.tertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .help(job.cwd)

                        Button {
                            NSPasteboard.general.clearContents()
                            NSPasteboard.general.setString(job.job_id, forType: .string)
                            copiedJobID = job.job_id
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                if copiedJobID == job.job_id { copiedJobID = nil }
                            }
                        } label: {
                            Image(systemName: copiedJobID == job.job_id ? "checkmark" : "number")
                                .font(.system(size: 9))
                                .foregroundStyle(copiedJobID == job.job_id ? .green : .secondary)
                        }
                        .buttonStyle(.plain)
                        .help("\(l10n.copiedJobIDHelp): \(job.job_id)")
                    }
                }
                Spacer(minLength: 4)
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
                        HStack(spacing: 3) {
                            Circle()
                                .fill(Color.green)
                                .frame(width: 5, height: 5)
                            Text(l10n.liveRefreshBadge)
                                .font(.system(size: 9, weight: .medium))
                                .foregroundStyle(.tertiary)
                        }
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
                            copiedLogJobID = job.job_id
                            DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                                if copiedLogJobID == job.job_id { copiedLogJobID = nil }
                            }
                        } label: {
                            Image(systemName: copiedLogJobID == job.job_id ? "checkmark" : "doc.on.doc")
                                .font(.caption2)
                                .foregroundStyle(copiedLogJobID == job.job_id ? .green : .secondary)
                        }
                        .buttonStyle(.plain)
                        .help(copiedLogJobID == job.job_id ? l10n.copiedLogsHelp : l10n.copyDetails)
                    }
                    .foregroundStyle(.secondary)
                }
                .padding(6)
                .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 6))
            }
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
