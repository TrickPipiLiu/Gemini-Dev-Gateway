import Foundation
import GDGMenuBarCore
import SwiftUI

enum GatewayMode: String, Codable, CaseIterable, Identifiable {
    case autoDev = "AUTO_DEV"
    case reviewAll = "REVIEW_ALL"
    case readOnly = "READ_ONLY"
    case turbo = "TURBO"

    var id: String { rawValue }

    var label: String {
        switch self {
        case .autoDev: return "Auto"
        case .reviewAll: return "Review"
        case .readOnly: return "Read-Only"
        case .turbo: return "Turbo"
        }
    }

    var summary: String {
        switch self {
        case .autoDev: return "Allowlisted dev tools run silently; high-risk asks for approval."
        case .reviewAll: return "All commands escalate to native human approval cards."
        case .readOnly: return "Writes, background starts, and elevated commands are locked."
        case .turbo: return "Turbo: workspace commands & scripts run silently; kernel hard-deny & git remote approvals remain enforced."
        }
    }

    var symbolName: String {
        switch self {
        case .autoDev: return "checkmark.shield"
        case .reviewAll: return "hand.raised.fill"
        case .readOnly: return "lock.shield.fill"
        case .turbo: return "bolt.shield.fill"
        }
    }

    var badgeColor: Color {
        switch self {
        case .autoDev: return .green
        case .reviewAll: return .orange
        case .readOnly: return .blue
        case .turbo: return .purple
        }
    }
}

struct AuditEventDTO: Codable, Identifiable {
    let seq: UInt64?
    let timestamp: String
    let trace_id: String?
    let client: String?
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

struct BGLogsDTO: Codable {
    let job: BGJobDTO
    let logs: String
    let overflow: Bool
}

struct LimitsResponseDTO: Codable {
    let sync_wait_sec: Int
    let gemini_sync_wait_sec: Int
    let max_detached_tasks: Int
    let max_timeout_sec: Int
}

struct WorkspaceMutationDTO: Codable {
    let workspaces: [String]
}

struct ModeResponseDTO: Codable {
    let mode: GatewayMode
    let persisted: Bool?
    let persist_error: String?
}

struct KillAllResponseDTO: Codable {
    let mode: GatewayMode
    let stopped_jobs: Int
    let persisted: Bool?
    let persist_error: String?
}

struct ProfileStatusDTO: Codable, Identifiable {
    let id: String
    let name: String
    let risk_level: String
    let description: String
    let binaries: [String]
    let excluded: [String]
    let extra_paths: [String]?
    let enabled: Bool
}

struct ProfilesResponseDTO: Codable {
    let profiles: [ProfileStatusDTO]
}

struct AuditQueryResponseDTO: Codable {
    let events: [AuditEventDTO]
    let total: Int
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
    let hard_deny_paths: [String]?
    let extra_paths: [String]?
    let active_bg_jobs: Int
    let bg_jobs: [BGJobDTO]?
    let recent_events: [AuditEventDTO]?
    let mcp_total_requests: Int64?
    let mcp_rejected_requests: Int64?
    let last_mcp_request_at: String?
    let last_mcp_reject_reason: String?
    let last_reload_error: String?
    let last_reload_at: String?
    let sync_wait_sec: Int?
    let gemini_sync_wait_sec: Int?
    let max_detached_tasks: Int?
    let max_timeout_sec: Int?
    let missing_bins: [String]?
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
    @Published var hardDenyPaths: [String] = []
    @Published var extraPaths: [String] = []
    @Published var activeBGJobs: Int = 0
    @Published var bgJobs: [BGJobDTO] = []
    @Published var bgLogsByID: [String: String] = [:]
    @Published var bgPreviewURLsByID: [String: URL] = [:]
    @Published var recentEvents: [AuditEventDTO] = []
    @Published var connectionError: String?
    @Published var actionError: String?
    @Published var workspaceError: String?
    @Published var lastRemovedWorkspace: String?
    @Published var lastReloadError: String = ""
    @Published var lastReloadAt: Date? = nil
    @Published var isBootstrapping: Bool = false
    @Published var loginItemEnabled: Bool = false
    @Published var loginItemRequiresApproval: Bool = false
    @Published var mcpConfigured: Bool = true
    @Published var mcpTotalRequests: Int64 = 0
    @Published var mcpRejectedRequests: Int64 = 0
    @Published var lastMCPRequestAt: Date? = nil
    @Published var lastMCPRejectReason: String = ""

    // Wave 2: Stack Profiles & Audit Search
    @Published var profiles: [ProfileStatusDTO] = []
    @Published var profileError: String?
    @Published var isMutatingProfile: Bool = false
    @Published var auditResults: [AuditEventDTO] = []
    @Published var isLoadingAudit: Bool = false

    // v0.8.0+ Task Limits, Missing Bins, Live Log Drawer & Deep-Link Navigation
    @Published var geminiSyncWaitSec: Int = 15
    @Published var maxDetachedTasks: Int = 8
    @Published var maxTimeoutSec: Int = 600
    @Published var missingBins: Set<String> = []
    @Published var limitsError: String?
    @Published var isMutatingLimits: Bool = false
    @Published var limitsSavedNotice: Bool = false
    @Published var activeLogJobID: String? = nil
    @Published var requestedSettingsTab: SettingsTab? = nil
    @Published var pendingAuditSearchQuery: String? = nil

    // Wave 2 (P2-2 & P2-3): Notifications & Timed Mode Auto-Restore (Review / Turbo)
    @Published var unreadAlertCount: Int = 0
    @Published var notificationsEnabled: Bool = NotificationManager.shared.isEnabled
    @Published var modeAutoRestoreAt: Date? = nil
    @Published var modeAutoRestoreSource: GatewayMode? = nil

    private let client: UnixSocketClient
    private var timer: Timer?
    private var modeRestoreTask: Task<Void, Never>?
    private var undoWorkspaceTask: Task<Void, Never>?
    private var isPopoverOpen: Bool = false
    private var refreshTask: Task<Void, Never>?
    private var auditQueryTask: Task<Void, Never>?
    private var auditQueryGate = SequencedQueryGate()
    private var bgLogFetchTask: Task<Void, Never>?
    private var bgLogFetchGate = SequencedQueryGate()
    private var errorState = GatewayErrorState()
    private var mutationTask: Task<Void, Never>?
    private var stateVersion: UInt64 = 0
    private var didAutoBootstrap: Bool = false
    private var lastNotifiedDenySeq: UInt64 = 0
    private var hasSeededEventSeq: Bool = false
    private var previousRunningJobs: [String: BGJobDTO] = [:]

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
            unreadAlertCount = 0
            refreshLoginItemState()
            refreshMCPConfigState()
            refresh()
        }
        rescheduleTimer()
    }

    private func syncErrorState() {
        connectionError = errorState.connectionError
        actionError = errorState.actionError
    }

    func dismissActionError() {
        errorState.dismissActionError()
        syncErrorState()
    }

    func setActiveLogJobID(_ id: String?) {
        if activeLogJobID != id {
            activeLogJobID = id
        }
        if id == nil {
            bgLogFetchTask?.cancel()
            bgLogFetchTask = nil
            bgLogFetchGate.invalidate()
        }
    }

    func setNotificationsEnabled(_ enabled: Bool) {
        notificationsEnabled = enabled
        NotificationManager.shared.isEnabled = enabled
        if enabled {
            NotificationManager.shared.requestAuthorizationIfNeeded()
        }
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
                    guard self.stateVersion == expectedVersion else { return }
                    self.connected = true
                    self.version = status.version ?? ""
                    self.exePath = status.exe_path ?? ""
                    self.mode = status.mode
                    if let source = self.modeAutoRestoreSource, status.mode != source {
                        self.cancelModeAutoRestore()
                    }
                    self.pid = status.pid
                    self.uptimeSec = status.uptime_sec
                    if !status.policy_path.isEmpty {
                        self.policyPath = status.policy_path
                    }
                    if !status.audit_log_path.isEmpty {
                        self.auditLogPath = status.audit_log_path
                    }
                    self.workspaces = status.workspaces
                    self.hardDenyPaths = status.hard_deny_paths ?? []
                    self.extraPaths = status.extra_paths ?? []
                    self.activeBGJobs = status.active_bg_jobs

                    let runningJobs = (status.bg_jobs ?? []).filter { $0.running }
                    self.detectBGJobExits(newRunning: runningJobs)
                    self.bgJobs = runningJobs

                    let activeIDs = Set(runningJobs.map { $0.job_id })
                    self.bgLogsByID = BGJobMonitor.pruneCache(self.bgLogsByID, activeJobIDs: activeIDs)
                    self.bgPreviewURLsByID = BGJobMonitor.pruneCache(self.bgPreviewURLsByID, activeJobIDs: activeIDs)
                    if let activeLogID = self.activeLogJobID {
                        if activeIDs.contains(activeLogID) {
                            if self.isPopoverOpen {
                                self.fetchBGLogs(jobID: activeLogID)
                            }
                        } else {
                            self.setActiveLogJobID(nil)
                        }
                    }

                    if let waitSec = status.gemini_sync_wait_sec {
                        self.geminiSyncWaitSec = waitSec
                    }
                    if let maxTasks = status.max_detached_tasks, maxTasks > 0 {
                        self.maxDetachedTasks = maxTasks
                    }
                    if let maxTimeout = status.max_timeout_sec, maxTimeout > 0 {
                        self.maxTimeoutSec = maxTimeout
                    }
                    if let missing = status.missing_bins {
                        self.missingBins = Set(missing)
                    } else {
                        self.missingBins = []
                    }

                    let reversedEvents = (status.recent_events ?? []).reversed()
                    self.recentEvents = Array(reversedEvents)
                    self.processNewAlertNotifications(events: status.recent_events ?? [])

                    self.mcpTotalRequests = status.mcp_total_requests ?? 0
                    self.mcpRejectedRequests = status.mcp_rejected_requests ?? 0
                    self.lastMCPRejectReason = status.last_mcp_reject_reason ?? ""
                    let iso = ISO8601DateFormatter()
                    if let rawTS = status.last_mcp_request_at, !rawTS.isEmpty {
                        self.lastMCPRequestAt = iso.date(from: rawTS)
                    } else {
                        self.lastMCPRequestAt = nil
                    }
                    self.lastReloadError = status.last_reload_error ?? ""
                    if let reloadTS = status.last_reload_at, !reloadTS.isEmpty {
                        self.lastReloadAt = iso.date(from: reloadTS)
                    } else {
                        self.lastReloadAt = nil
                    }
                    self.errorState.recordRefreshSuccess()
                    self.syncErrorState()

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
                    self.errorState.recordRefreshFailure(error.localizedDescription)
                    self.syncErrorState()
                    if !self.didAutoBootstrap && DaemonBootstrapper.resolveDaemonBinary() != nil {
                        self.didAutoBootstrap = true
                        self.startGateway()
                    }
                }
            }
        }
    }

    private func processNewAlertNotifications(events: [AuditEventDTO]) {
        let maxSeq = events.compactMap { $0.seq }.max() ?? 0
        if !hasSeededEventSeq {
            hasSeededEventSeq = true
            lastNotifiedDenySeq = maxSeq
            return
        }
        for ev in events {
            guard let seq = ev.seq, seq > lastNotifiedDenySeq else { continue }
            if ev.decision == "HARD_DENY" {
                if !isPopoverOpen {
                    unreadAlertCount += 1
                }
                NotificationManager.shared.notifyHardDeny(
                    tool: ev.tool,
                    command: ev.fullCommand,
                    reason: ev.reason ?? ""
                )
            }
        }
        if maxSeq > lastNotifiedDenySeq {
            lastNotifiedDenySeq = maxSeq
        }
    }

    private func detectBGJobExits(newRunning: [BGJobDTO]) {
        let prevSummaries = previousRunningJobs.mapValues { $0.summary }
        let exitedServices = BGJobMonitor.exitedServiceJobs(
            previous: prevSummaries,
            currentRunning: newRunning.map { $0.summary }
        )
        for exited in exitedServices {
            let label = BGJobMonitor.displayCommand(displayCmd: exited.displayCmd, bin: exited.bin)
            NotificationManager.shared.notifyBGJobExited(bin: label, pid: exited.pid)
        }
        previousRunningJobs = Dictionary(uniqueKeysWithValues: newRunning.map { ($0.job_id, $0) })
    }

    func startGateway() {
        guard !isBootstrapping else { return }
        isBootstrapping = true
        errorState.clearConnectionError()
        syncErrorState()
        let client = self.client
        Task.detached(priority: .userInitiated) {
            do {
                try DaemonBootstrapper.ensureDaemonRunning()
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
                    self.errorState.recordRefreshFailure(error.localizedDescription)
                    self.syncErrorState()
                }
            }
        }
    }

    func toggleLoginItem(_ enabled: Bool) {
        do {
            try DaemonBootstrapper.setLoginItem(enabled: enabled)
            refreshLoginItemState()
            errorState.recordActionSuccess()
            syncErrorState()
        } catch {
            refreshLoginItemState()
            errorState.recordActionFailure(error.localizedDescription)
            syncErrorState()
        }
    }

    private func enqueueMutation(_ work: @escaping () async -> Void) {
        let previous = mutationTask
        mutationTask = Task { @MainActor in
            await previous?.value
            await work()
        }
    }

    func setMode(_ newMode: GatewayMode) {
        if let source = modeAutoRestoreSource, newMode != source {
            cancelModeAutoRestore()
        }
        stateVersion &+= 1
        let targetVersion = stateVersion
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            let result: Result<ModeResponseDTO, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let body = try JSONEncoder().encode(["mode": newMode.rawValue])
                    let data = try client.request(method: "POST", path: "/v1/mode", body: body)
                    let resp = try JSONDecoder().decode(ModeResponseDTO.self, from: data)
                    return .success(resp)
                } catch {
                    return .failure(error)
                }
            }.value
            switch result {
            case .success(let resp):
                if self.stateVersion == targetVersion {
                    self.mode = resp.mode
                    self.errorState.recordActionSuccess(
                        persistError: resp.persist_error,
                        persistPrefix: "Mode switched in memory, but persist failed"
                    )
                    self.syncErrorState()
                    self.refresh()
                }
            case .failure(let error):
                self.errorState.recordActionFailure(error.localizedDescription)
                self.syncErrorState()
            }
        }
    }

    func setTimedMode(_ targetMode: GatewayMode, minutes: Int) {
        if mode != targetMode {
            setMode(targetMode)
        }
        cancelModeAutoRestore()
        let target = Date().addingTimeInterval(TimeInterval(minutes * 60))
        modeAutoRestoreAt = target
        modeAutoRestoreSource = targetMode
        modeRestoreTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: UInt64(minutes) * 60 * 1_000_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                guard let self, self.mode == targetMode else { return }
                self.modeAutoRestoreAt = nil
                self.modeAutoRestoreSource = nil
                self.setMode(.autoDev)
            }
        }
    }

    func cancelModeAutoRestore() {
        modeRestoreTask?.cancel()
        modeRestoreTask = nil
        modeAutoRestoreAt = nil
        modeAutoRestoreSource = nil
    }

    func addWorkspace(path: String) {
        mutateWorkspace(action: "add", path: path)
    }

    func addWorkspaces(paths: [String]) {
        for p in paths {
            mutateWorkspace(action: "add", path: p)
        }
    }

    func removeWorkspace(path: String) {
        lastRemovedWorkspace = path
        undoWorkspaceTask?.cancel()
        undoWorkspaceTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 8_000_000_000)
            guard !Task.isCancelled else { return }
            await MainActor.run {
                if self?.lastRemovedWorkspace == path {
                    self?.lastRemovedWorkspace = nil
                }
            }
        }
        mutateWorkspace(action: "remove", path: path)
    }

    func undoRemoveWorkspace() {
        guard let path = lastRemovedWorkspace else { return }
        undoWorkspaceTask?.cancel()
        undoWorkspaceTask = nil
        lastRemovedWorkspace = nil
        addWorkspace(path: path)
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

    func fetchProfiles() {
        let client = self.client
        Task.detached(priority: .userInitiated) {
            do {
                let data = try client.request(method: "GET", path: "/v1/profiles")
                let resp = try JSONDecoder().decode(ProfilesResponseDTO.self, from: data)
                await MainActor.run {
                    self.profiles = resp.profiles
                    self.profileError = nil
                }
            } catch {
                await MainActor.run {
                    self.profileError = error.localizedDescription
                }
            }
        }
    }

    func setProfileEnabled(id: String, enabled: Bool) {
        stateVersion &+= 1
        let targetVersion = stateVersion
        isMutatingProfile = true
        profileError = nil
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            struct Payload: Encodable {
                let id: String
                let enabled: Bool
            }
            let result: Result<ProfilesResponseDTO, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let body = try JSONEncoder().encode(Payload(id: id, enabled: enabled))
                    let data = try client.request(method: "POST", path: "/v1/profiles", body: body)
                    let resp = try JSONDecoder().decode(ProfilesResponseDTO.self, from: data)
                    return .success(resp)
                } catch {
                    return .failure(error)
                }
            }.value
            self.isMutatingProfile = false
            switch result {
            case .success(let resp):
                self.profiles = resp.profiles
                self.profileError = nil
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.profileError = error.localizedDescription
            }
        }
    }

    func updateTaskLimits(geminiSyncWaitSec: Int, maxDetachedTasks: Int) {
        stateVersion &+= 1
        let targetVersion = stateVersion
        isMutatingLimits = true
        limitsError = nil
        limitsSavedNotice = false
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            struct Payload: Encodable {
                let gemini_sync_wait_sec: Int
                let max_detached_tasks: Int
            }
            let result: Result<LimitsResponseDTO, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let body = try JSONEncoder().encode(Payload(
                        gemini_sync_wait_sec: geminiSyncWaitSec,
                        max_detached_tasks: maxDetachedTasks
                    ))
                    let data = try client.request(method: "POST", path: "/v1/limits", body: body)
                    let resp = try JSONDecoder().decode(LimitsResponseDTO.self, from: data)
                    return .success(resp)
                } catch {
                    return .failure(error)
                }
            }.value
            self.isMutatingLimits = false
            switch result {
            case .success(let resp):
                self.geminiSyncWaitSec = resp.gemini_sync_wait_sec
                self.maxDetachedTasks = resp.max_detached_tasks
                self.maxTimeoutSec = resp.max_timeout_sec
                self.limitsError = nil
                self.limitsSavedNotice = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) { [weak self] in
                    self?.limitsSavedNotice = false
                }
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.limitsError = error.localizedDescription
            }
        }
    }

    func openAuditSearch(for query: String) {
        pendingAuditSearchQuery = query
        requestedSettingsTab = .audit
    }

    func queryAudit(limit: Int = 200, decision: String = "all", clientFilter: String = "", query: String = "") {
        auditQueryTask?.cancel()
        let expectedSeq = auditQueryGate.issue()
        isLoadingAudit = true
        let client = self.client
        var comps = URLComponents()
        comps.path = "/v1/audit"
        var items: [URLQueryItem] = [URLQueryItem(name: "limit", value: String(limit))]
        if !decision.isEmpty && decision != "all" {
            items.append(URLQueryItem(name: "decision", value: decision))
        }
        if !clientFilter.isEmpty {
            items.append(URLQueryItem(name: "client", value: clientFilter))
        }
        if !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            items.append(URLQueryItem(name: "q", value: query))
        }
        comps.queryItems = items
        let path = comps.string ?? "/v1/audit"

        auditQueryTask = Task.detached(priority: .userInitiated) {
            do {
                let data = try client.request(method: "GET", path: path)
                if Task.isCancelled { return }
                let resp = try JSONDecoder().decode(AuditQueryResponseDTO.self, from: data)
                await MainActor.run {
                    guard self.auditQueryGate.accepts(expectedSeq) else { return }
                    self.auditResults = resp.events
                    self.isLoadingAudit = false
                }
            } catch {
                if Task.isCancelled { return }
                await MainActor.run {
                    guard self.auditQueryGate.accepts(expectedSeq) else { return }
                    self.isLoadingAudit = false
                }
            }
        }
    }

    func fetchBGLogs(jobID: String, tail: Int = 30) {
        activeLogJobID = jobID
        bgLogFetchTask?.cancel()
        let expectedSeq = bgLogFetchGate.issue()
        let client = self.client
        let path = BGLogSelectionState.bgLogsPath(jobID: jobID, tail: tail)

        bgLogFetchTask = Task.detached(priority: .userInitiated) {
            do {
                let data = try client.request(method: "GET", path: path)
                if Task.isCancelled { return }
                let resp = try JSONDecoder().decode(BGLogsDTO.self, from: data)
                let previewURL = Self.detectLoopbackURL(in: resp.logs)
                await MainActor.run {
                    let activeIDs = Set(self.bgJobs.map { $0.job_id })
                    guard BGLogSelectionState.shouldApplyLogFetchResult(
                        responseSeq: expectedSeq,
                        latestSeq: self.bgLogFetchGate.latestSeq,
                        jobID: jobID,
                        activeLogJobID: self.activeLogJobID,
                        activeJobIDs: activeIDs
                    ) else {
                        return
                    }
                    self.bgLogsByID[jobID] = resp.logs
                    if let url = previewURL {
                        self.bgPreviewURLsByID[jobID] = url
                    }
                }
            } catch {
                if Task.isCancelled { return }
                await MainActor.run {
                    let activeIDs = Set(self.bgJobs.map { $0.job_id })
                    guard BGLogSelectionState.shouldApplyLogFetchResult(
                        responseSeq: expectedSeq,
                        latestSeq: self.bgLogFetchGate.latestSeq,
                        jobID: jobID,
                        activeLogJobID: self.activeLogJobID,
                        activeJobIDs: activeIDs
                    ) else {
                        return
                    }
                    self.bgLogsByID[jobID] = "Error loading logs: \(error.localizedDescription)"
                }
            }
        }
    }

    nonisolated static func detectLoopbackURL(in logs: String) -> URL? {
        let pattern = #"https?://(?:127\.0\.0\.1|localhost|\[::1\]):\d{2,5}(?:/[^\s"'<>]*)?"#
        guard let regex = try? NSRegularExpression(pattern: pattern, options: [.caseInsensitive]) else {
            return nil
        }
        let range = NSRange(logs.startIndex..<logs.endIndex, in: logs)
        let matches = regex.matches(in: logs, options: [], range: range)
        guard let last = matches.last, let swiftRange = Range(last.range, in: logs) else {
            return nil
        }
        return URL(string: String(logs[swiftRange]))
    }

    func stopJob(_ jobID: String) {
        previousRunningJobs.removeValue(forKey: jobID)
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
                if self.activeLogJobID == jobID {
                    self.setActiveLogJobID(nil)
                }
                self.bgLogsByID.removeValue(forKey: jobID)
                self.bgPreviewURLsByID.removeValue(forKey: jobID)
                self.errorState.recordActionSuccess()
                self.syncErrorState()
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.errorState.recordActionFailure(error.localizedDescription)
                self.syncErrorState()
            }
        }
    }

    func killAllAndLock() {
        previousRunningJobs.removeAll()
        cancelModeAutoRestore()
        stateVersion &+= 1
        let targetVersion = stateVersion
        let client = self.client
        enqueueMutation { [weak self] in
            guard let self else { return }
            let result: Result<KillAllResponseDTO, Error> = await Task.detached(priority: .userInitiated) {
                do {
                    let data = try client.request(method: "POST", path: "/v1/kill-all")
                    let resp = try JSONDecoder().decode(KillAllResponseDTO.self, from: data)
                    return .success(resp)
                } catch {
                    return .failure(error)
                }
            }.value
            switch result {
            case .success(let resp):
                self.mode = .readOnly
                self.activeBGJobs = 0
                self.bgJobs = []
                self.setActiveLogJobID(nil)
                self.bgLogsByID.removeAll()
                self.bgPreviewURLsByID.removeAll()
                self.errorState.recordActionSuccess(
                    persistError: resp.persist_error,
                    persistPrefix: "Locked READ_ONLY in memory, but persist failed"
                )
                self.syncErrorState()
                if self.stateVersion == targetVersion {
                    self.refresh()
                }
            case .failure(let error):
                self.errorState.recordActionFailure(error.localizedDescription)
                self.syncErrorState()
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
            "Policy Reload Error Present: \(!lastReloadError.isEmpty)",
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
