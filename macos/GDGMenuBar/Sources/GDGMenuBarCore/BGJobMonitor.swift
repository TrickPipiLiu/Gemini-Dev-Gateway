import Foundation

public enum BGJobKind: String, Codable, Sendable, Equatable {
    case service
    case task
}

public struct BGJobDTO: Codable, Identifiable, Equatable, Sendable {
    public let job_id: String
    public let kind: String?
    public let lane: String?
    public let display_cmd: String?
    public let bin: String
    public let cwd: String
    public let pid: Int
    public let running: Bool
    public let timed_out: Bool?
    public let uptime_sec: Int64

    public init(
        job_id: String,
        kind: String? = nil,
        lane: String? = nil,
        display_cmd: String? = nil,
        bin: String,
        cwd: String,
        pid: Int,
        running: Bool,
        timed_out: Bool? = nil,
        uptime_sec: Int64
    ) {
        self.job_id = job_id
        self.kind = kind
        self.lane = lane
        self.display_cmd = display_cmd
        self.bin = bin
        self.cwd = cwd
        self.pid = pid
        self.running = running
        self.timed_out = timed_out
        self.uptime_sec = uptime_sec
    }

    public var id: String { job_id }

    public var summary: BGJobSummary {
        BGJobSummary(
            jobID: job_id,
            bin: bin,
            displayCmd: display_cmd,
            kind: kind,
            lane: lane,
            pid: pid
        )
    }
}

public struct BGJobSummary: Equatable, Sendable {
    public let jobID: String
    public let bin: String
    public let displayCmd: String?
    public let kind: String?
    public let lane: String?
    public let pid: Int

    public init(
        jobID: String,
        bin: String,
        displayCmd: String? = nil,
        kind: String? = nil,
        lane: String? = nil,
        pid: Int
    ) {
        self.jobID = jobID
        self.bin = bin
        self.displayCmd = displayCmd
        self.kind = kind
        self.lane = lane
        self.pid = pid
    }
}

public enum BGJobMonitor {
    /// Normalizes job kind strings from GDG `/v1/status`, defaulting nil or unknown values to `.service`
    /// for backward compatibility with older daemons.
    public static func normalizedKind(_ rawKind: String?) -> BGJobKind {
        guard let raw = rawKind?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased(), !raw.isEmpty else {
            return .service
        }
        return raw == BGJobKind.task.rawValue ? .task : .service
    }

    /// Returns a concise redacted display label for a background job, preferring server-provided `display_cmd`.
    public static func displayCommand(displayCmd: String?, bin: String) -> String {
        if let cmd = displayCmd?.trimmingCharacters(in: .whitespacesAndNewlines), !cmd.isEmpty {
            return cmd
        }
        return bin
    }

    /// Returns exited long-lived `.service` jobs that disappeared from `currentRunning`.
    /// Transient auto-detached `.task` jobs are intentionally excluded to avoid desktop notification spam.
    public static func exitedServiceJobs(
        previous: [String: BGJobSummary],
        currentRunning: [BGJobSummary]
    ) -> [BGJobSummary] {
        let currentIDs = Set(currentRunning.map { $0.jobID })
        return previous.values
            .filter { !currentIDs.contains($0.jobID) && normalizedKind($0.kind) == .service }
            .sorted { $0.jobID < $1.jobID }
    }

    /// Returns the canonical Gemini for Mac Local MCP startup command with explicit `--client gemini-mac`
    /// attribution so GDG applies the Gemini for Mac soft-wait auto-detach window.
    public static func geminiLocalMCPCommand(localBinPath: String) -> String {
        "\(localBinPath) proxy-stdio --client gemini-mac"
    }

    /// Formats a millisecond duration into human-friendly units (`450ms`, `24.8s`, `1m 12s`).
    public static func formatDuration(ms: Int64) -> String {
        guard ms >= 0 else { return "0ms" }
        if ms < 1000 {
            return "\(ms)ms"
        }
        if ms < 60_000 {
            return String(format: "%.1fs", Double(ms) / 1000.0)
        }
        let totalSec = ms / 1000
        let mins = totalSec / 60
        let secs = totalSec % 60
        return "\(mins)m \(secs)s"
    }

    /// Extracts the compact leaf folder name for a job working directory.
    public static func shortDirectoryName(_ path: String) -> String {
        let trimmed = path.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "" }
        let last = URL(fileURLWithPath: trimmed).lastPathComponent
        return last == "/" ? trimmed : last
    }

    /// Removes entries belonging to exited jobs so per-job caches do not grow unbounded over long sessions.
    public static func pruneCache<Value>(_ cache: [String: Value], activeJobIDs: Set<String>) -> [String: Value] {
        cache.filter { activeJobIDs.contains($0.key) }
    }
}
