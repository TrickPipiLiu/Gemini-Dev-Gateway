import SwiftUI
import AppKit

@main
struct GDGMenuBarApp: App {
    @StateObject private var store = GatewayStore()

    var body: some Scene {
        MenuBarExtra {
            PopoverView(store: store)
                .frame(width: 340)
        } label: {
            Image(systemName: store.connected ? store.mode.symbolName : "exclamationmark.shield")
                .symbolRenderingMode(.hierarchical)
        }
        .menuBarExtraStyle(.window)
    }
}

struct PopoverView: View {
    @ObservedObject var store: GatewayStore

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            // Header
            HStack {
                Circle()
                    .fill(store.connected ? store.mode.badgeColor : Color.gray)
                    .frame(width: 9, height: 9)
                Text("Gemini Dev Gateway")
                    .font(.headline)
                Spacer()
                if store.connected {
                    Text("PID \(store.pid)")
                        .font(.caption.monospaced())
                        .foregroundStyle(.secondary)
                } else {
                    Text("Offline")
                        .font(.caption)
                        .foregroundStyle(.red)
                }
            }

            if let err = store.lastError, !store.connected {
                Text(err)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
            }

            // 3-Way Mode Switcher
            VStack(alignment: .leading, spacing: 6) {
                Text("Execution Mode")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                Picker("Mode", selection: Binding(
                    get: { store.mode },
                    set: { store.setMode($0) }
                )) {
                    ForEach(GatewayMode.allCases) { m in
                        Text(m.label).tag(m)
                    }
                }
                .pickerStyle(.segmented)
                .disabled(!store.connected)
            }

            // Emergency Kill Switch
            Button(role: .destructive) {
                store.killAllAndLock()
            } label: {
                HStack {
                    Image(systemName: "stop.circle.fill")
                    Text("Stop All Jobs & Lock (Read-Only)")
                    Spacer()
                    if store.activeBGJobs > 0 {
                        Text("\(store.activeBGJobs) active")
                            .font(.caption.monospaced())
                    }
                }
                .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .tint(.red)
            .disabled(!store.connected)

            Divider()

            // Recent Activity Feed
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text("Recent Activity")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                    Text("\(store.recentEvents.count)")
                        .font(.caption.monospaced())
                        .foregroundStyle(.tertiary)
                }

                if store.recentEvents.isEmpty {
                    Text("No commands recorded yet.")
                        .font(.caption)
                        .foregroundStyle(.tertiary)
                        .padding(.vertical, 6)
                } else {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 6) {
                            ForEach(store.recentEvents.prefix(8)) { ev in
                                EventRow(event: ev)
                            }
                        }
                    }
                    .frame(maxHeight: 190)
                }
            }

            Divider()

            // Footer Actions
            HStack {
                Button("Open policy.yaml") {
                    NSWorkspace.shared.open(URL(fileURLWithPath: store.policyPath))
                }
                .buttonStyle(.link)
                .font(.caption)

                Spacer()

                Button("Refresh") {
                    store.refresh()
                }
                .font(.caption)

                Button("Quit") {
                    NSApplication.shared.terminate(nil)
                }
                .font(.caption)
            }
        }
        .padding(14)
        .onAppear {
            store.refresh()
        }
    }
}

struct EventRow: View {
    let event: AuditEventDTO

    var badgeColor: Color {
        switch event.decision {
        case "AUTO_ALLOW": return .green
        case "ESCALATION_REQUIRED": return .orange
        default: return .red
        }
    }

    var shortDecision: String {
        switch event.decision {
        case "AUTO_ALLOW": return "ALLOW"
        case "ESCALATION_REQUIRED": return "ASK"
        default: return "DENY"
        }
    }

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Text(shortDecision)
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
            if let ms = event.duration_ms, ms > 0 {
                Text("\(ms)ms")
                    .font(.caption2.monospaced())
                    .foregroundStyle(.tertiary)
            }
        }
    }
}
