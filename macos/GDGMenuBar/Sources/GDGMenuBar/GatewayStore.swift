import Foundation
import SwiftUI

enum GatewayMode: String, Codable, CaseIterable, Identifiable {
    case autoDev = "AUTO_DEV"
    case reviewAll = "REVIEW_ALL"
    case readOnly = "READ_ONLY"

    var id: String { rawValue }

    var label: String {
        switch self {
        case .autoDev: return "Auto"
        case .reviewAll: return "Review"
        case .readOnly: return "Read-Only"
        }
    }

    var symbolName: String {
        switch self {
        case .autoDev: return "shield.checkered"
        case .reviewAll: return "hand.raised.fill"
        case .readOnly: return "lock.shield.fill"
        }
    }

    var badgeColor: Color {
        switch self {
        case .autoDev: return .green
        case .reviewAll: return .orange
        case .readOnly: return .blue
        }
    }
}

struct AuditEventDTO: Codable, Identifiable {
    let timestamp: String
    let trace_id: String?
    let tool: String
    let lane: String
    let command: String?
    let decision: String
    let rule_id: String?
    let risk_level: String?
    let reason: String?
    let duration_ms: Int64?

    var id: String {
        "\(timestamp)-\(tool)-\(command ?? "")-\(trace_id ?? "")"
    }
}

struct BGJobDTO: Codable, Identifiable {
    let job_id: String
    let bin: String
    let cwd: String
    let pid: Int
    let running: Bool
    let uptime_sec: Int64

    var id: String { job_id }
}

struct GatewayStatusDTO: Codable {
    let mode: GatewayMode
    let pid: Int
    let uptime_sec: Int64
    let policy_path: String
    let audit_log_path: String
    let workspaces: [String]
    let active_bg_jobs: Int
    let bg_jobs: [BGJobDTO]?
    let recent_events: [AuditEventDTO]?
}

@MainActor
final class GatewayStore: ObservableObject {
    @Published var connected: Bool = false
    @Published var mode: GatewayMode = .autoDev
    @Published var pid: Int = 0
    @Published var uptimeSec: Int64 = 0
    @Published var policyPath: String = NSString(string: "~/.config/gdg/policy.yaml").expandingTildeInPath
    @Published var activeBGJobs: Int = 0
    @Published var bgJobs: [BGJobDTO] = []
    @Published var recentEvents: [AuditEventDTO] = []
    @Published var lastError: String?

    private let client: UnixSocketClient
    private var timer: Timer?

    init() {
        let sockPath = NSString(string: "~/.local/run/gdg.sock").expandingTildeInPath
        self.client = UnixSocketClient(socketPath: sockPath)
        refresh()
        startPolling()
    }

    func startPolling() {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 3.0, repeats: true) { [weak self] _ in
            Task { @MainActor in
                self?.refresh()
            }
        }
    }

    func refresh() {
        let client = self.client
        Task.detached(priority: .utility) {
            do {
                let data = try client.request(method: "GET", path: "/v1/status")
                let status = try JSONDecoder().decode(GatewayStatusDTO.self, from: data)
                await MainActor.run {
                    self.connected = true
                    self.mode = status.mode
                    self.pid = status.pid
                    self.uptimeSec = status.uptime_sec
                    if !status.policy_path.isEmpty {
                        self.policyPath = status.policy_path
                    }
                    self.activeBGJobs = status.active_bg_jobs
                    self.bgJobs = status.bg_jobs ?? []
                    self.recentEvents = (status.recent_events ?? []).reversed()
                    self.lastError = nil
                }
            } catch {
                await MainActor.run {
                    self.connected = false
                    self.lastError = error.localizedDescription
                }
            }
        }
    }

    func setMode(_ newMode: GatewayMode) {
        let client = self.client
        Task.detached(priority: .userInitiated) {
            do {
                let body = try JSONEncoder().encode(["mode": newMode.rawValue])
                _ = try client.request(method: "POST", path: "/v1/mode", body: body)
                await MainActor.run {
                    self.mode = newMode
                    self.lastError = nil
                    self.refresh()
                }
            } catch {
                await MainActor.run {
                    self.lastError = error.localizedDescription
                }
            }
        }
    }

    func killAllAndLock() {
        let client = self.client
        Task.detached(priority: .userInitiated) {
            do {
                _ = try client.request(method: "POST", path: "/v1/kill-all")
                await MainActor.run {
                    self.mode = .readOnly
                    self.lastError = nil
                    self.refresh()
                }
            } catch {
                await MainActor.run {
                    self.lastError = error.localizedDescription
                }
            }
        }
    }
}
