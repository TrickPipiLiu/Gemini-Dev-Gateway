import Foundation

/// Pure state holder separating UDS transport connectivity errors from online user-action / persistence errors.
/// Ensures healthy 2.5s status refreshes never wipe unread online persistence warnings (`persist_error`).
public struct GatewayErrorState: Equatable, Sendable {
    public private(set) var connectionError: String?
    public private(set) var actionError: String?

    public init(connectionError: String? = nil, actionError: String? = nil) {
        self.connectionError = connectionError
        self.actionError = actionError
    }

    /// Healthy `/v1/status` clears connectivity error only; online `actionError` stays until dismissed or superseded.
    public mutating func recordRefreshSuccess() {
        connectionError = nil
    }

    public mutating func recordRefreshFailure(_ message: String) {
        connectionError = message
    }

    public mutating func clearConnectionError() {
        connectionError = nil
    }

    public mutating func recordActionSuccess(
        persistError: String? = nil,
        persistPrefix: String = "Operation applied in memory, but persist failed"
    ) {
        if let raw = persistError?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty {
            actionError = "\(persistPrefix): \(raw)"
        } else {
            actionError = nil
        }
    }

    public mutating func recordActionFailure(_ message: String) {
        actionError = message
    }

    public mutating func dismissActionError() {
        actionError = nil
    }
}

/// Pure reconciliation helpers for background job log drawer selection, in-flight fetch gating, and URL encoding.
public enum BGLogSelectionState {
    private static let queryValueAllowed: CharacterSet = {
        var allowed = CharacterSet.urlQueryAllowed
        allowed.remove(charactersIn: "&+=#?;")
        return allowed
    }()

    /// Clears `currentExpandedID` as soon as the job is no longer in `activeJobIDs`.
    public static func reconcileExpandedJobID(
        _ currentExpandedID: String?,
        activeJobIDs: Set<String>
    ) -> String? {
        guard let id = currentExpandedID, activeJobIDs.contains(id) else {
            return nil
        }
        return id
    }

    /// Drops out-of-order, cancelled, or post-exit log fetch responses so exited jobs never pollute caches.
    public static func shouldApplyLogFetchResult(
        responseSeq: UInt64,
        latestSeq: UInt64,
        jobID: String,
        activeLogJobID: String?,
        activeJobIDs: Set<String>
    ) -> Bool {
        latestSeq > 0
            && responseSeq == latestSeq
            && activeLogJobID == jobID
            && activeJobIDs.contains(jobID)
    }

    /// Safely percent-encodes `job_id` (including `+`, `&`, `=`, `#`, spaces) for Go `r.URL.Query().Get("job_id")`.
    public static func bgLogsPath(jobID: String, tail: Int = 30) -> String {
        let encodedID = jobID.addingPercentEncoding(withAllowedCharacters: queryValueAllowed) ?? jobID
        return "/v1/bg/logs?job_id=\(encodedID)&tail=\(tail)"
    }
}

/// Monotonic sequence gate to drop stale/out-of-order asynchronous query responses.
public struct SequencedQueryGate: Equatable, Sendable {
    public private(set) var latestSeq: UInt64 = 0

    public init() {}

    public mutating func issue() -> UInt64 {
        latestSeq &+= 1
        return latestSeq
    }

    public mutating func invalidate() {
        latestSeq &+= 1
    }

    public func accepts(_ seq: UInt64) -> Bool {
        latestSeq > 0 && seq == latestSeq
    }
}
