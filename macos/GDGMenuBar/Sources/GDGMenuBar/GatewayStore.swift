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

    var summary: String {
        switch self {
        case .autoDev: return "Allowlisted dev tools run silently; high-risk asks for approval."
        case .reviewAll: return "All commands escalate to native human approval cards."
        case .readOnly: return "Writes, background starts, and elevated commands are locked."
        }
    }

    var symbolName: String {
        switch self {
        case .autoDev: return "checkmark.shield"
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
    let seq: UInt64?
    let timestamp: String
    let trace_id: String?
    let tool: String
    let lane: String
    let command: String?
    let args: [String]?
    let cwd: String?
    let decision: String
    let rule_id: String?
    let risk_level: String?
    let reason: String?
    let error: String?
    let duration_ms: Int64?
    let spill_log: String?

    var id: String {
        if let seq = seq, seq > 0 {
            return "seq-\(seq)"
        }
        return "\(timestamp)-\(tool)-\(command ?? "")-\(trace_id ?? "")"
    }

    var isAlert: Bool {
        decision != "AUTO_ALLOW"
    }

    var fullCommand: String {
        var parts: [String] = []
        if let cmd = command, !cmd.isEmpty {
            parts.append(cmd)
        }
        if let args = args, !args.isEmpty {
            parts.append(contentsOf: args)
        }
        return parts.joined(separator: " ")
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

struct BGLogsDTO: Codable {
    let job: BGJobDTO
    let logs: String
    let overflow: Bool
}

struct WorkspaceMutationDTO: Codable {
    let workspaces: [String]
}

struct GatewayStatusDTO: Codable {
    let version: String?
    let exe_path: String?
    let binary_sha256: String?
    let mode: GatewayMode
    let pid: Int
    let uptime_sec: Int64
    let policy_path: String
    let audit_log_path: String
    let workspaces: [String]
    let active_bg_jobs: Int
    let bg_jobs: [BGJobDTO]?
    let recent_events: [AuditEventDTO]?
    let mcp_total_requests: Int64?
    let mcp_rejected_requests: Int64?
    let last_mcp_request_at: String?
    let last_mcp_reject_reason: String?
}

@MainActor
final class GatewayStore: ObservableObject {
    @Published var connected: Bool = false
    @Published var version: String = ""
    @Published var exePath: String = ""
    @Published var mode: GatewayMode = .autoDev
    @Published var pid: Int = 0
    @Published var uptimeSec: Int64 = 0
    @Published var policyPath: String = NSString(string: "~/.config/gdg/policy.yaml").expandingTildeInPath
    @Published var auditLogPath: String = NSString(string: "~/.local/state/gdg/audit.jsonl").expandingTildeInPath
    @Published var workspaces: [String] = []
    @Published var activeBGJobs: Int = 0
    @Published var bgJobs: [BGJobDTO] = []
    @Published var bgLogsByID: [String: String] = [:]
    @Published var recentEvents: [AuditEventDTO] = []
    @Published var lastError: String?
    @Published var workspaceError: String?
    @Published var isBootstrapping: Bool = false
    @Published var loginItemEnabled: Bool = false
    @Published var loginItemRequiresApproval: Bool = false
    @Published var mcpConfigured: Bool = true
    @Published var mcpTotalRequests: Int64 = 0
    @Published var mcpRejectedRequests: Int64 = 0
    @Published var lastMCPRequestAt: Date? = nil
    @Published var lastMCPRejectReason: String = ""

    private let client: UnixSocketClient
    private var timer: Timer?
    private var isPopoverOpen: Bool = false
    private var refreshTask: Task<Void, Never>?
    private var mutationTask: Task<Void, Never>?
    private var stateVersion: UInt64 = 0
    private var didAutoBootstrap: Bool = false

    init() {
        let sockPath = NSString(string: "~/.local/run/gdg.sock").expandingTildeInPath
        self.client = UnixSocketClient(socketPath: sockPath)
        Task.detached(priority: .utility) {
            DaemonBootstrapper.syncLocalBinIfNeeded()
        }
        refreshLoginItemState()
        refreshMCPConfigState()
        refresh()
        rescheduleTimer()
    }

    func setPopoverOpen(_ open: Bool) {
        guard isPopoverOpen != open else { return }
        isPopoverOpen = open
        if open {
            refreshLoginItemState()
            refreshMCPConfigState()
            refresh()
        }
        rescheduleTimer()
    }

    func refreshMCPConfigState() {
        mcpConfigured = DaemonBootstrapper.isGeminiMCPConfigured()
    }

    func refreshLoginItemState() {
        switch DaemonBootstrapper.loginItemState() {
        case .enabled:
            loginItemEnabled = true
            loginItemRequiresApproval = false
        case .requiresApproval:
            loginItemEnabled = false
            loginItemRequiresApproval = true
        case .disabled:
            loginItemEnabled = false
            loginItemRequiresApproval = false
        }
    }

    private func rescheduleTimer() {
        timer?.invalidate()
        let interval: TimeInterval = isPopoverOpen ? 2.5 : 15.0
        timer = Timer.scheduledTimer(withTimeInterval: interval, repeats: true) { [weak self] _ in
            Task { @MainActor in
                self?.refresh()
            }
        }
    }

    func refresh() {
        refreshTask?.cancel()
        let expectedVersion = stateVersion
        let client = self.client

        refreshTask = Task.detached(priority: .utility) {
            do {
                let data = try client.request(method: "GET", path: "/v1/status")
                let status = try JSONDecoder().decode(GatewayStatusDTO.self, from: data)
                if Task.isCancelled { return }
                await MainActor.run {
                    // Discard stale poll if a mutation occurred in-flight.
                    guard self.stateVersion == expectedVersion else { return }
                    self.connected = true
                    self.version = status.version ?? ""
                    self.exePath = status.exe_path ?? ""
                    self.mode = status.mode
                    self.pid = status.pid
                    self.uptimeSec = status.uptime_sec
                    if !status.policy_path.isEmpty {
                        self.policyPath = status.policy_path
                    }
                    if !status.audit_log_path.isEmpty {
                        self.auditLogPath = status.audit_log_path
                    }
                    self.workspaces = status.workspaces
                    self.activeBGJobs = status.active_bg_jobs
                    self.bgJobs = (status.bg_jobs ?? []).filter { $0.running }
                    self.recentEvents = (status.recent_events ?? []).reversed()
                    self.mcpTotalRequests = status.mcp_total_requests ?? 0
                    self.mcpRejectedRequests = status.mcp_rejected_requests ?? 0
                    self.lastMCPRejectReason = status.last_mcp_reject_reason ?? ""
                    if let rawTS = status.last_mcp_request_at, !rawTS.isEmpty {
                        self.lastMCPRequestAt = ISO8601DateFormatter().date(from: rawTS)
                    } else {
                        self.lastMCPRequestAt = nil
                    }
                    self.lastError = nil
                    // Upgrade convergence: reload LaunchAgent if plist/exe path or binary SHA-256 differs.
                    if !self.didAutoBootstrap && DaemonBootstrapper.needsDaemonReload(
                        runningExePath: status.exe_path,
                        runningSHA256: status.binary_sha256
                    ) {
                        self.didAutoBootstrap = true
                        self.startGateway()
                    }
                }
            } catch {
                if Task.isCancelled { return }
                await MainActor.run {
                    guard self.stateVersion == expectedVersion else { return }
                    self.connected = false
                    self.lastError = error.localizedDescription
                    // Zero-terminal first-launch auto-bootstrap if daemon isn't running yet
                    if !self.didAutoBootstrap && DaemonBootstrapper.resolveDaemonBinary() != nil {
                        self.didAutoBootstrap = true
                        self.startGateway()
                    }
                }
            }
        }
    }

    func startGateway() {
        guard !isBootstrapping else { return }
        isBootstrapping = true
        lastError = nil
        let client = self.client
        Task.detached(priority: .userInitiated) {
            do {
                try DaemonBootstrapper.ensureDaemonRunning()
                // Bounded exponential backoff probe: 100ms -> 200ms -> 400ms -> 800ms
                let backoffNS: [UInt64] = [100_000_000, 200_000_000, 400_000_000, 800_000_000]
                for delay in backoffNS {
                    try? await Task.sleep(nanoseconds: delay)
                    if (try? client.request(method: "GET", path: "/v1/status")) != nil {
                        break
                    }
                }
                await MainActor.run {
                    self.isBootstrapping = false
                    self.refresh()
                }
            } catch {
                await MainActor.run {
                    self.isBootstrapping = false
                    self.lastError = error.localizedDescription
                }
            }
        }
    }

    func toggleLoginItem(_ enabled: Bool) {
        do {
            try DaemonBootstrapper.setLoginItem(enabled: enabled)
            refreshLoginItemState()
        } catch {
            refreshLoginItemState()
            lastError = error.localizedDescription
        }
    }

    /// Serializes control-plane mutations in strict FIFO order so rapid shortcuts (⌘1/⌘2/⌘3)
    /// or concurrent clicks never overwrite newer UI state with out-of-order responses.
    private func enqueueMutation(_ work: @escaping () async -> Void) {
        let previous = mutationTask
        mutationTask = Task { @MainActor in
            await previous?.value
            await work()
        }
    }

    func setMode(_ newMode: GatewayMode) {
        stateVersion &+= 1
        let targetVersion = stateVersion
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            let result: Result<Void, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let body = try JSONEncoder().encode(["mode": newMode.rawValue])
                    _ = try client.request(method: "POST", path: "/v1/mode", body: body)
                    return .success(())
                } catch {
                    return .failure(error)
                }
            }.value
            switch result {
            case .success:
                if self.stateVersion == targetVersion {
                    self.mode = newMode
                    self.lastError = nil
                    self.refresh()
                }
            case .failure(let error):
                self.lastError = error.localizedDescription
            }
        }
    }

    func addWorkspace(path: String) {
        mutateWorkspace(action: "add", path: path)
    }

    func removeWorkspace(path: String) {
        mutateWorkspace(action: "remove", path: path)
    }

    private func mutateWorkspace(action: String, path: String) {
        stateVersion &+= 1
        let targetVersion = stateVersion
        workspaceError = nil
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            let result: Result<WorkspaceMutationDTO, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let body = try JSONEncoder().encode(["action": action, "path": path])
                    let data = try client.request(method: "POST", path: "/v1/workspaces", body: body)
                    let resp = try JSONDecoder().decode(WorkspaceMutationDTO.self, from: data)
                    return .success(resp)
                } catch {
                    return .failure(error)
                }
            }.value
            switch result {
            case .success(let resp):
                self.workspaces = resp.workspaces
                self.workspaceError = nil
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.workspaceError = error.localizedDescription
            }
        }
    }

    func fetchBGLogs(jobID: String, tail: Int = 30) {
        let client = self.client
        let encodedID = jobID.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? jobID
        let path = "/v1/bg/logs?job_id=\(encodedID)&tail=\(tail)"
        Task.detached(priority: .userInitiated) {
            do {
                let data = try client.request(method: "GET", path: path)
                let resp = try JSONDecoder().decode(BGLogsDTO.self, from: data)
                await MainActor.run {
                    self.bgLogsByID[jobID] = resp.logs
                }
            } catch {
                await MainActor.run {
                    self.bgLogsByID[jobID] = "Error loading logs: \(error.localizedDescription)"
                }
            }
        }
    }

    func stopJob(_ jobID: String) {
        stateVersion &+= 1
        let targetVersion = stateVersion
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            let result: Result<Void, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let body = try JSONEncoder().encode(["job_id": jobID])
                    _ = try client.request(method: "POST", path: "/v1/bg/stop", body: body)
                    return .success(())
                } catch {
                    return .failure(error)
                }
            }.value
            switch result {
            case .success:
                self.bgLogsByID.removeValue(forKey: jobID)
                self.lastError = nil
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.lastError = error.localizedDescription
            }
        }
    }

    func killAllAndLock() {
        stateVersion &+= 1
        let targetVersion = stateVersion
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            let result: Result<Void, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    _ = try client.request(method: "POST", path: "/v1/kill-all")
                    return .success(())
                } catch {
                    return .failure(error)
                }
            }.value
            switch result {
            case .success:
                self.mode = .readOnly
                self.activeBGJobs = 0
                self.bgJobs = []
                self.bgLogsByID.removeAll()
                self.lastError = nil
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.lastError = error.localizedDescription
            }
        }
    }

    /// Generates a sanitized diagnostics summary suitable for issue reports (no usernames, paths, or secrets).
    func buildDiagnosticsReport() -> String {
        let osVer = ProcessInfo.processInfo.operatingSystemVersionString
        let alertEvents = recentEvents.filter { $0.isAlert }
        let alertRules = Array(Set(alertEvents.compactMap { $0.rule_id })).sorted()
        let loginState: String = loginItemEnabled ? "enabled" : (loginItemRequiresApproval ? "requires_approval" : "disabled")

        var lines: [String] = [
            "Gemini Dev Gateway Diagnostics (Sanitized)",
            "------------------------------------------",
            "App Version: \(version.isEmpty ? "unknown" : version)",
            "macOS: \(osVer)",
            "Connected: \(connected)",
            "Mode: \(mode.rawValue)",
            "Uptime: \(uptimeSec)s",
            "Workspaces Configured: \(workspaces.count)",
            "Active Background Jobs: \(activeBGJobs)",
            "Gemini MCP Config Detected: \(mcpConfigured || mcpTotalRequests > 0)",
            "MCP Requests: total=\(mcpTotalRequests), rejected=\(mcpRejectedRequests)",
            "Last MCP Request: \(lastMCPRequestAt.map { ISO8601DateFormatter().string(from: $0) } ?? "never")",
            "Launch at Login: \(loginState)",
            "Recent Events (window): \(recentEvents.count) (alerts: \(alertEvents.count))"
        ]
        if !lastMCPRejectReason.isEmpty {
            lines.append("Last MCP Reject Reason: \(lastMCPRejectReason)")
        }
        if !alertRules.isEmpty {
            lines.append("Recent Alert Rules: \(alertRules.joined(separator: ", "))")
        }
        return lines.joined(separator: "\n")
    }
}
