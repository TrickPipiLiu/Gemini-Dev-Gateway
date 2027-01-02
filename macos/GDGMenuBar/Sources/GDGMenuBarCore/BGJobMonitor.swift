import Foundation

public enum BGJobKind: String, Codable, Sendable, Equatable {
    case service
    case task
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
}
