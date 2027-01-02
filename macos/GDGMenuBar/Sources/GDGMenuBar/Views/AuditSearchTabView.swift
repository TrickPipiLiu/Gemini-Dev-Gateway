import SwiftUI
import AppKit

private struct AuditQueryCriteria: Equatable {
    let query: String
    let decision: String
    let client: String
}

struct AuditSearchTabView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    @State private var query: String = ""
    @State private var decisionFilter: String = "all"
    @State private var clientFilter: String = ""
    @State private var expandedEventID: String?
    @State private var copiedID: String?
    @State private var debounceTask: Task<Void, Never>?
    @State private var lastDispatchedCriteria: AuditQueryCriteria?

    private var currentCriteria: AuditQueryCriteria {
        AuditQueryCriteria(query: query, decision: decisionFilter, client: clientFilter)
    }

    private var knownClients: [String] {
        var set = Set<String>()
        if !clientFilter.isEmpty {
            set.insert(clientFilter)
        }
        for ev in store.auditResults {
            if let c = ev.client, !c.isEmpty { set.insert(c) }
        }
        for ev in store.recentEvents {
            if let c = ev.client, !c.isEmpty { set.insert(c) }
        }
        return set.sorted()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            // Search & Filter Toolbar
            HStack(spacing: 8) {
                HStack(spacing: 4) {
                    Image(systemName: "magnifyingglass")
                        .foregroundStyle(.secondary)
                        .font(.caption)
                    TextField(l10n.searchPlaceholder, text: $query)
                        .textFieldStyle(.plain)
                        .font(.caption)
                        .onSubmit { runQuery(force: true) }
                }
                .padding(.horizontal, 8)
                .padding(.vertical, 5)
                .background(Color.primary.opacity(0.06), in: RoundedRectangle(cornerRadius: 7))

                Picker("", selection: $decisionFilter) {
                    Text(l10n.filterAll).tag("all")
                    Text(l10n.filterAlerts).tag("alerts")
                    Text("HARD_DENY").tag("HARD_DENY")
                    Text("ESCALATION").tag("ESCALATION_REQUIRED")
                    Text("AUTO_ALLOW").tag("AUTO_ALLOW")
                }
                .labelsHidden()
                .frame(width: 118)
                .onChange(of: decisionFilter) { _ in
                    if currentCriteria != lastDispatchedCriteria {
                        runQuery()
                    }
                }

                Picker("", selection: $clientFilter) {
                    Text(l10n.allClients).tag("")
                    ForEach(knownClients, id: \.self) { c in
                        Text(c).tag(c)
                    }
                }
                .labelsHidden()
                .frame(width: 110)
                .onChange(of: clientFilter) { _ in
                    if currentCriteria != lastDispatchedCriteria {
                        runQuery()
                    }
                }

                Button {
                    runQuery(force: true)
                } label: {
                    Image(systemName: "arrow.clockwise")
                        .font(.caption)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .help(l10n.refresh)
            }

            HStack(spacing: 6) {
                Text(l10n.auditCountSummary(store.auditResults.count))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                if store.isLoadingAudit {
                    ProgressView()
                        .controlSize(.mini)
                    Text(l10n.loadingAudit)
                        .font(.caption2)
                        .foregroundStyle(.tertiary)
                }
                Spacer()
                if !query.isEmpty || decisionFilter != "all" || !clientFilter.isEmpty {
                    Button(l10n.clearFilters) {
                        query = ""
                        decisionFilter = "all"
                        clientFilter = ""
                        runQuery(force: true)
                    }
                    .buttonStyle(.link)
                    .font(.caption2)
                }
                Button(l10n.openAuditLog) {
                    NSWorkspace.shared.open(URL(fileURLWithPath: store.auditLogPath))
                }
                .buttonStyle(.link)
                .font(.caption2)
            }

            if store.auditResults.isEmpty {
                VStack {
                    Spacer()
                    Text(l10n.noEvents)
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                    Spacer()
                }
                .frame(maxWidth: .infinity)
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 4) {
                        ForEach(store.auditResults) { ev in
                            EventRow(
                                event: ev,
                                l10n: l10n,
                                isExpanded: expandedEventID == ev.id,
                                isCopied: copiedID == ev.id,
                                onToggleExpand: {
                                    expandedEventID = (expandedEventID == ev.id) ? nil : ev.id
                                },
                                onCopy: {
                                    copyEventSummary(ev)
                                },
                                onOpenSpillLog: { spillPath in
                                    NSWorkspace.shared.open(URL(fileURLWithPath: spillPath))
                                }
                            )
                        }
                    }
                }
            }
        }
        .padding(16)
        .onAppear {
            if let pending = store.pendingAuditSearchQuery {
                query = pending
                store.pendingAuditSearchQuery = nil
            }
            runQuery(force: true)
        }
        .onChange(of: store.pendingAuditSearchQuery) { pending in
            if let pending {
                query = pending
                store.pendingAuditSearchQuery = nil
                runQuery(force: true)
            }
        }
        .onChange(of: query) { _ in
            debounceTask?.cancel()
            guard currentCriteria != lastDispatchedCriteria else { return }
            debounceTask = Task {
                try? await Task.sleep(nanoseconds: 250_000_000)
                guard !Task.isCancelled else { return }
                await MainActor.run {
                    guard currentCriteria != lastDispatchedCriteria else { return }
                    runQuery()
                }
            }
        }
        .onDisappear {
            debounceTask?.cancel()
        }
    }

    private func runQuery(force: Bool = false) {
        debounceTask?.cancel()
        let criteria = currentCriteria
        if !force && criteria == lastDispatchedCriteria {
            return
        }
        lastDispatchedCriteria = criteria
        store.queryAudit(limit: 200, decision: decisionFilter, clientFilter: clientFilter, query: query)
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
