import Foundation
import XCTest
@testable import GDGMenuBarCore

final class GDGMenuBarCoreTests: XCTestCase {
    private func makeURL(scheme: String = "https", host: String, path: String) -> URL {
        URL(string: "\(scheme)://\(host)\(path)")!
    }

    // MARK: - AppUpdateSecurity Tests

    func testTrustedReleaseURLAllowlist() {
        let validRelease = makeURL(host: "github.com", path: "/TrickPipiLiu/Gemini-Dev-Gateway/releases/download/v0.6.0/Gemini-Dev-Gateway-v0.6.0.zip")
        let validAssetHost = makeURL(host: "objects.githubusercontent.com", path: "/github-production-release-asset-123/test.zip")
        let validReleaseAssetsHost = makeURL(host: "release-assets.githubusercontent.com", path: "/github-production-release-asset-123/test.zip")

        XCTAssertTrue(AppUpdateSecurity.isTrustedReleaseDownloadURL(validRelease))
        XCTAssertTrue(AppUpdateSecurity.isTrustedReleaseDownloadURL(validAssetHost))
        XCTAssertTrue(AppUpdateSecurity.isTrustedReleaseDownloadURL(validReleaseAssetsHost))

        let insecureHTTP = makeURL(scheme: "http", host: "github.com", path: "/TrickPipiLiu/Gemini-Dev-Gateway/releases/download/v0.6.0/test.zip")
        let wrongRepo = makeURL(host: "github.com", path: "/OtherUser/Gemini-Dev-Gateway/releases/download/v0.6.0/test.zip")
        let traversal = makeURL(host: "github.com", path: "/TrickPipiLiu/Gemini-Dev-Gateway/releases/../archive/main.zip")
        let encodedTraversal = makeURL(host: "objects.githubusercontent.com", path: "/foo/%2e%2e/bar.zip")
        let evilHost = makeURL(host: "evil.example.com", path: "/Gemini-Dev-Gateway-v0.6.0.zip")

        XCTAssertFalse(AppUpdateSecurity.isTrustedReleaseDownloadURL(insecureHTTP))
        XCTAssertFalse(AppUpdateSecurity.isTrustedReleaseDownloadURL(wrongRepo))
        XCTAssertFalse(AppUpdateSecurity.isTrustedReleaseDownloadURL(traversal))
        XCTAssertFalse(AppUpdateSecurity.isTrustedReleaseDownloadURL(encodedTraversal))
        XCTAssertFalse(AppUpdateSecurity.isTrustedReleaseDownloadURL(evilHost))
    }

    func testSelectReleaseAssetsRequiresExactSHA256Pair() {
        let basePath = "/TrickPipiLiu/Gemini-Dev-Gateway/releases/download/v0.6.0/"
        let zipAsset = GitHubReleaseAsset(
            name: "Gemini-Dev-Gateway-v0.6.0.zip",
            browserDownloadURL: makeURL(host: "github.com", path: basePath + "Gemini-Dev-Gateway-v0.6.0.zip").absoluteString
        )
        let shaAsset = GitHubReleaseAsset(
            name: "Gemini-Dev-Gateway-v0.6.0.zip.sha256",
            browserDownloadURL: makeURL(host: "github.com", path: basePath + "Gemini-Dev-Gateway-v0.6.0.zip.sha256").absoluteString
        )
        let dmgAsset = GitHubReleaseAsset(
            name: "Gemini-Dev-Gateway.dmg",
            browserDownloadURL: makeURL(host: "github.com", path: basePath + "Gemini-Dev-Gateway.dmg").absoluteString
        )

        let matched = AppUpdateSecurity.selectReleaseAssets(from: [dmgAsset, zipAsset, shaAsset])
        XCTAssertNotNil(matched)
        XCTAssertEqual(matched?.zipAsset.name, zipAsset.name)
        XCTAssertEqual(matched?.checksumAsset.name, shaAsset.name)

        // Missing .sha256 must fail closed
        XCTAssertNil(AppUpdateSecurity.selectReleaseAssets(from: [dmgAsset, zipAsset]))
    }

    func testParseAndComputeSHA256() throws {
        let tmpFile = FileManager.default.temporaryDirectory.appendingPathComponent("gdg-sha-test-\(UUID().uuidString).txt")
        defer { try? FileManager.default.removeItem(at: tmpFile) }

        try "hello-gdg".data(using: .utf8)!.write(to: tmpFile)
        let actual = try AppUpdateSecurity.computeSHA256(of: tmpFile)
        XCTAssertEqual(actual.count, 64)

        let parsed = AppUpdateSecurity.parseSHA256Checksum("  \(actual.uppercased())  Gemini-Dev-Gateway-v0.6.0.zip\n")
        XCTAssertEqual(parsed, actual)
        XCTAssertNil(AppUpdateSecurity.parseSHA256Checksum("not-a-valid-sha"))
    }

    func testVersionComparison() {
        XCTAssertTrue(AppUpdateSecurity.isVersion("v0.6.0", newerThan: "0.5.0"))
        XCTAssertTrue(AppUpdateSecurity.isVersion("0.6.0", newerThan: "0.5.0-74038ce"))
        XCTAssertTrue(AppUpdateSecurity.isVersion("0.6.0", newerThan: "0.6.0-dev123"))
        XCTAssertTrue(AppUpdateSecurity.isVersion("0.6.1", newerThan: "0.6.0"))
        XCTAssertFalse(AppUpdateSecurity.isVersion("0.6.0", newerThan: "0.6.0"))
        XCTAssertFalse(AppUpdateSecurity.isVersion("0.5.9", newerThan: "0.6.0"))
    }

    func testSigningTransitionGuardPreventsDowngrade() {
        let devIDTeamA = AppSigningIdentity(kind: .developerID(teamID: "TEAMAAA111"), teamIdentifier: "TEAMAAA111", authorities: ["Developer ID Application: Test (TEAMAAA111)"], cdHash: "abc")
        let devIDTeamB = AppSigningIdentity(kind: .developerID(teamID: "TEAMBBB222"), teamIdentifier: "TEAMBBB222", authorities: ["Developer ID Application: Evil (TEAMBBB222)"], cdHash: "def")
        let adHoc = AppSigningIdentity(kind: .adHoc, teamIdentifier: nil, authorities: [], cdHash: "123")
        let unsigned = AppSigningIdentity(kind: .unsigned, teamIdentifier: nil, authorities: [], cdHash: nil)

        XCTAssertEqual(AppUpdateSecurity.evaluateSigningTransition(current: devIDTeamA, candidate: devIDTeamA), .allowed)
        XCTAssertEqual(AppUpdateSecurity.evaluateSigningTransition(current: adHoc, candidate: devIDTeamA), .allowed)
        XCTAssertEqual(AppUpdateSecurity.evaluateSigningTransition(current: adHoc, candidate: adHoc), .allowed)

        if case .rejected = AppUpdateSecurity.evaluateSigningTransition(current: devIDTeamA, candidate: devIDTeamB) {
            // expected
        } else {
            XCTFail("Expected Developer ID team mismatch to be rejected")
        }

        if case .rejected = AppUpdateSecurity.evaluateSigningTransition(current: devIDTeamA, candidate: adHoc) {
            // expected
        } else {
            XCTFail("Expected Developer ID -> AdHoc downgrade to be rejected")
        }

        if case .rejected = AppUpdateSecurity.evaluateSigningTransition(current: adHoc, candidate: unsigned) {
            // expected
        } else {
            XCTFail("Expected unsigned candidate to be rejected")
        }
    }

    func testAtomicSwapScriptUsesPositionalArgsAndNoLaunchctl() {
        let script = AppUpdateSecurity.buildAtomicSwapScript()
        XCTAssertTrue(script.contains("OLD_PID=\"$1\""))
        XCTAssertTrue(script.contains("SOURCE_APP=\"$2\""))
        XCTAssertTrue(script.contains("TARGET_APP=\"$3\""))
        XCTAssertTrue(script.contains("BACKUP_APP=\"$4\""))
        XCTAssertTrue(script.contains("STAGING_DIR=\"$5\""))
        XCTAssertTrue(script.contains("com.apple.quarantine"))
        XCTAssertFalse(script.contains("launchctl"))
    }

    // MARK: - ClientConfigDetector Tests

    func testClientConfigDiffPreservesExistingKeysAndCreatesBackup() throws {
        let tmpDir = FileManager.default.temporaryDirectory.appendingPathComponent("gdg-client-test-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: tmpDir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: tmpDir) }

        let configURL = tmpDir.appendingPathComponent("mcp.json")
        let initialJSON = """
        {
          "theme": "dark",
          "mcpServers": {
            "other-tool": {
              "command": "/usr/local/bin/other",
              "args": ["serve"]
            }
          }
        }
        """
        try initialJSON.write(to: configURL, atomically: true, encoding: .utf8)

        let preview = try ClientConfigDetector.buildDiffPreview(
            for: .cursor,
            configURL: configURL,
            binaryPath: "/Users/test/.local/bin/gdg"
        )
        XCTAssertFalse(preview.willCreateFile)
        XCTAssertFalse(preview.willOverwriteExistingEntry)
        XCTAssertTrue(preview.afterJSON.contains("\"theme\" : \"dark\""))
        XCTAssertTrue(preview.afterJSON.contains("\"other-tool\""))
        XCTAssertTrue(preview.afterJSON.contains("--client"))
        XCTAssertTrue(preview.afterJSON.contains("cursor"))

        let backup = try ClientConfigDetector.applyDiffPreview(preview)
        XCTAssertNotNil(backup)
        XCTAssertTrue(FileManager.default.fileExists(atPath: configURL.appendingPathExtension("bak").path))

        let writtenData = try Data(contentsOf: configURL)
        let parsed = try JSONSerialization.jsonObject(with: writtenData) as? [String: Any]
        XCTAssertEqual(parsed?["theme"] as? String, "dark")
        let servers = parsed?["mcpServers"] as? [String: Any]
        XCTAssertNotNil(servers?["other-tool"])
        let gdg = servers?["gdg"] as? [String: Any]
        XCTAssertEqual(gdg?["command"] as? String, "/Users/test/.local/bin/gdg")
        XCTAssertEqual(gdg?["args"] as? [String], ["proxy-stdio", "--client", "cursor"])
    }

    func testClientConfigRejectsMalformedJSON() throws {
        let tmpDir = FileManager.default.temporaryDirectory.appendingPathComponent("gdg-badjson-\(UUID().uuidString)", isDirectory: true)
        try FileManager.default.createDirectory(at: tmpDir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: tmpDir) }

        let configURL = tmpDir.appendingPathComponent("mcp.json")
        try "{ broken json".write(to: configURL, atomically: true, encoding: .utf8)

        XCTAssertThrowsError(try ClientConfigDetector.buildDiffPreview(
            for: .claudeDesktop,
            configURL: configURL,
            binaryPath: "/Users/test/.local/bin/gdg"
        )) { err in
            XCTAssertEqual(err as? ClientConfigError, .invalidJSONFormat(configURL.path))
        }
    }

    func testGeminiAntigravityConflictDetection() {
        let bothOn = [
            ClientConfigStatus(kind: .geminiMac, installed: true, configured: true, configURL: nil, currentClientTag: "gemini-mac", commandPreview: ""),
            ClientConfigStatus(kind: .antigravity, installed: true, configured: true, configURL: nil, currentClientTag: "antigravity", commandPreview: "")
        ]
        XCTAssertTrue(ClientConfigDetector.hasGeminiAntigravityConflict(statuses: bothOn))

        let onlyGemini = [
            ClientConfigStatus(kind: .geminiMac, installed: true, configured: true, configURL: nil, currentClientTag: "gemini-mac", commandPreview: ""),
            ClientConfigStatus(kind: .antigravity, installed: true, configured: false, configURL: nil, currentClientTag: nil, commandPreview: "")
        ]
        XCTAssertFalse(ClientConfigDetector.hasGeminiAntigravityConflict(statuses: onlyGemini))
    }

    // MARK: - PopoverLayoutMetrics Tests

    func testClampedScrollHeightAdaptsToContentAndBounds() {
        XCTAssertEqual(
            PopoverLayoutMetrics.clampedScrollHeight(contentHeight: 42.2, maxHeight: 220, minHeight: 28),
            43
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.clampedScrollHeight(contentHeight: 540, maxHeight: 220, minHeight: 28),
            220
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.clampedScrollHeight(contentHeight: 0, maxHeight: 220, minHeight: 28),
            28
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.clampedScrollHeight(contentHeight: -10, maxHeight: 220, minHeight: 28),
            28
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.clampedScrollHeight(contentHeight: .nan, maxHeight: 220, minHeight: 28),
            28
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.clampedScrollHeight(contentHeight: .infinity, maxHeight: 220, minHeight: 28),
            28
        )
    }

    func testTargetWindowHeightRejectsInvalidAndClampsToScreen() {
        XCTAssertNil(PopoverLayoutMetrics.targetWindowHeight(contentHeight: 0, screenVisibleHeight: 900))
        XCTAssertNil(PopoverLayoutMetrics.targetWindowHeight(contentHeight: 1, screenVisibleHeight: 900))
        XCTAssertNil(PopoverLayoutMetrics.targetWindowHeight(contentHeight: .nan, screenVisibleHeight: 900))

        XCTAssertEqual(
            PopoverLayoutMetrics.targetWindowHeight(contentHeight: 542.3, screenVisibleHeight: 900),
            543
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.targetWindowHeight(contentHeight: 1100, screenVisibleHeight: 900),
            852
        )
        XCTAssertEqual(
            PopoverLayoutMetrics.targetWindowHeight(contentHeight: 950, screenVisibleHeight: nil),
            PopoverLayoutMetrics.defaultMaxWindowHeight
        )
    }

    func testTopAnchoredFramePreservesTopEdgeAndRespectsVisibleBottom() {
        let current = CGRect(x: 800, y: 300, width: 392, height: 600)
        let visible = CGRect(x: 0, y: 40, width: 1440, height: 860)

        let shrunk = PopoverLayoutMetrics.topAnchoredFrame(
            currentFrame: current,
            targetSize: CGSize(width: 392, height: 450),
            visibleFrame: visible
        )
        XCTAssertEqual(shrunk.maxY, 900)
        XCTAssertEqual(shrunk.origin.y, 450)
        XCTAssertEqual(shrunk.height, 450)

        let grown = PopoverLayoutMetrics.topAnchoredFrame(
            currentFrame: current,
            targetSize: CGSize(width: 392, height: 880),
            visibleFrame: visible
        )
        XCTAssertEqual(grown.origin.y, 48)
        XCTAssertEqual(grown.height, 880)
    }

    // MARK: - BGJobMonitor Tests (v0.8.0 P0-2 / P0-5)

    func testBGJobMonitorFiltersTaskExitsFromNotifications() {
        let prev: [String: BGJobSummary] = [
            "bg-1": BGJobSummary(jobID: "bg-1", bin: "pnpm", displayCmd: "pnpm dev", kind: "service", lane: "A", pid: 101),
            "bg-legacy": BGJobSummary(jobID: "bg-legacy", bin: "vite", displayCmd: nil, kind: nil, lane: nil, pid: 102),
            "task-1": BGJobSummary(jobID: "task-1", bin: "/bin/bash", displayCmd: "shell: dotnet build", kind: "task", lane: "A", pid: 201),
            "task-2": BGJobSummary(jobID: "task-2", bin: "/bin/bash", displayCmd: "shell: elevated", kind: "task", lane: "B", pid: 202),
        ]
        // Only bg-legacy stays running; bg-1 (service), task-1 (task), task-2 (task) all exited.
        let current = [
            BGJobSummary(jobID: "bg-legacy", bin: "vite", displayCmd: nil, kind: nil, lane: nil, pid: 102)
        ]

        let exited = BGJobMonitor.exitedServiceJobs(previous: prev, currentRunning: current)
        XCTAssertEqual(exited.count, 1)
        XCTAssertEqual(exited.first?.jobID, "bg-1")
    }

    func testBGJobMonitorDisplayCommandAndKindFallback() {
        XCTAssertEqual(BGJobMonitor.normalizedKind(nil), .service)
        XCTAssertEqual(BGJobMonitor.normalizedKind(""), .service)
        XCTAssertEqual(BGJobMonitor.normalizedKind("service"), .service)
        XCTAssertEqual(BGJobMonitor.normalizedKind("task"), .task)
        XCTAssertEqual(BGJobMonitor.normalizedKind("TASK"), .task)

        XCTAssertEqual(
            BGJobMonitor.displayCommand(displayCmd: "shell: dotnet test", bin: "/bin/bash"),
            "shell: dotnet test"
        )
        XCTAssertEqual(
            BGJobMonitor.displayCommand(displayCmd: "   ", bin: "pnpm"),
            "pnpm"
        )
        XCTAssertEqual(
            BGJobMonitor.displayCommand(displayCmd: nil, bin: "go"),
            "go"
        )
    }

    func testGeminiLocalMCPCommandIncludesClientTag() {
        let cmd = BGJobMonitor.geminiLocalMCPCommand(localBinPath: "/Users/test/.local/bin/gdg")
        XCTAssertEqual(cmd, "/Users/test/.local/bin/gdg proxy-stdio --client gemini-mac")
    }

    func testBGJobKindBackwardCompatibleDecoding() throws {
        let legacyJSON = #"{"job_id":"bg-old","bin":"pnpm","cwd":"/tmp/demo","pid":123,"running":true,"uptime_sec":12}"#.data(using: .utf8)!
        let legacy = try JSONDecoder().decode(BGJobDTO.self, from: legacyJSON)
        XCTAssertEqual(BGJobMonitor.normalizedKind(legacy.kind), .service)
        XCTAssertEqual(BGJobMonitor.displayCommand(displayCmd: legacy.display_cmd, bin: legacy.bin), "pnpm")
        XCTAssertNil(legacy.timed_out)

        let v080JSON = #"{"job_id":"task-1","kind":"task","lane":"B","display_cmd":"shell: python3 run.py","bin":"/bin/bash","cwd":"/Users/test/Projects/app","pid":456,"running":true,"timed_out":false,"uptime_sec":18}"#.data(using: .utf8)!
        let v080 = try JSONDecoder().decode(BGJobDTO.self, from: v080JSON)
        XCTAssertEqual(BGJobMonitor.normalizedKind(v080.kind), .task)
        XCTAssertEqual(v080.lane, "B")
        XCTAssertEqual(BGJobMonitor.displayCommand(displayCmd: v080.display_cmd, bin: v080.bin), "shell: python3 run.py")
        XCTAssertEqual(v080.timed_out, false)
        XCTAssertEqual(v080.summary.jobID, "task-1")
    }

    func testSectionBudgetsProtectKillSwitchUnderHighConcurrencyAndShortScreens() {
        // 13-inch MacBook (~840pt visible height): 13 jobs + expanded log + 2 extra banners must stay inside ceiling.
        let mac13 = PopoverLayoutMetrics.sectionBudgets(
            screenVisibleHeight: 840,
            hasBGJobs: true,
            hasExpandedLog: true,
            extraBannerCount: 2
        )
        let ceiling13 = PopoverLayoutMetrics.maxWindowHeight(screenVisibleHeight: 840)
        XCTAssertGreaterThanOrEqual(mac13.bgJobsMax, PopoverLayoutMetrics.minBGJobsScrollHeight)
        XCTAssertGreaterThanOrEqual(mac13.activityMax, PopoverLayoutMetrics.minActivityScrollHeight)
        XCTAssertLessThanOrEqual(390 + 36 + 2 * 52 + mac13.bgJobsMax + mac13.activityMax, ceiling13)
        XCTAssertLessThanOrEqual(PopoverLayoutMetrics.pinnedOuterChromeHeight + mac13.middleBodyMax, ceiling13)

        // Compact screen (710pt visible height) + 3 stacked banners: inner budgets stay strictly within ceiling.
        let compact3 = PopoverLayoutMetrics.sectionBudgets(
            screenVisibleHeight: 710,
            hasBGJobs: true,
            hasExpandedLog: false,
            extraBannerCount: 3
        )
        let ceiling710 = PopoverLayoutMetrics.maxWindowHeight(screenVisibleHeight: 710)
        XCTAssertGreaterThanOrEqual(compact3.bgJobsMax, PopoverLayoutMetrics.minBGJobsScrollHeight)
        XCTAssertGreaterThanOrEqual(compact3.activityMax, PopoverLayoutMetrics.minActivityScrollHeight)
        XCTAssertLessThanOrEqual(390 + 36 + 3 * 52 + compact3.bgJobsMax + compact3.activityMax, ceiling710)
        XCTAssertLessThanOrEqual(PopoverLayoutMetrics.pinnedOuterChromeHeight + compact3.middleBodyMax, ceiling710)

        // Ultra-compact screen (680pt visible height) + 4 banners: outer middleBodyMax still strictly protects pinned footer/Kill Switch.
        let ultraCompact4 = PopoverLayoutMetrics.sectionBudgets(
            screenVisibleHeight: 680,
            hasBGJobs: true,
            hasExpandedLog: true,
            extraBannerCount: 4
        )
        let ceiling680 = PopoverLayoutMetrics.maxWindowHeight(screenVisibleHeight: 680)
        XCTAssertGreaterThanOrEqual(ultraCompact4.bgJobsMax, PopoverLayoutMetrics.minBGJobsScrollHeight)
        XCTAssertGreaterThanOrEqual(ultraCompact4.activityMax, PopoverLayoutMetrics.minActivityScrollHeight)
        XCTAssertLessThanOrEqual(PopoverLayoutMetrics.pinnedOuterChromeHeight + ultraCompact4.middleBodyMax, ceiling680)

        // Normal screen without BG jobs keeps full 220pt activity budget.
        let normal = PopoverLayoutMetrics.sectionBudgets(
            screenVisibleHeight: 930,
            hasBGJobs: false,
            hasExpandedLog: false,
            extraBannerCount: 0
        )
        XCTAssertEqual(normal.bgJobsMax, 0)
        XCTAssertEqual(normal.activityMax, PopoverLayoutMetrics.maxActivityScrollHeight)
    }

    func testGatewayErrorStatePreservesOnlineActionErrorAcrossRefreshes() {
        var state = GatewayErrorState()

        // Mode switch succeeds in memory but policy.yaml is read-only.
        state.recordActionSuccess(
            persistError: "permission denied",
            persistPrefix: "Mode switched in memory, but persist failed"
        )
        XCTAssertEqual(state.actionError, "Mode switched in memory, but persist failed: permission denied")
        XCTAssertNil(state.connectionError)

        // Immediate follow-up GET /v1/status HTTP 200 refreshes MUST NOT erase online actionError.
        state.recordRefreshSuccess()
        state.recordRefreshSuccess()
        XCTAssertEqual(state.actionError, "Mode switched in memory, but persist failed: permission denied")
        XCTAssertNil(state.connectionError)

        // Transient offline failure updates connectionError only and preserves actionError.
        state.recordRefreshFailure("socket refused")
        XCTAssertEqual(state.connectionError, "socket refused")
        XCTAssertEqual(state.actionError, "Mode switched in memory, but persist failed: permission denied")

        // Reconnect clears connectionError while keeping actionError until explicitly dismissed or superseded.
        state.recordRefreshSuccess()
        XCTAssertNil(state.connectionError)
        XCTAssertEqual(state.actionError, "Mode switched in memory, but persist failed: permission denied")

        state.dismissActionError()
        XCTAssertNil(state.actionError)

        // Subsequent action failure is recorded and cleared only by a clean action success.
        state.recordActionFailure("stopJob failed")
        state.recordRefreshSuccess()
        XCTAssertEqual(state.actionError, "stopJob failed")
        state.recordActionSuccess()
        XCTAssertNil(state.actionError)
    }

    func testBGLogSelectionReconcilesExitedJobsAndRejectsStaleFetches() {
        XCTAssertEqual(
            BGLogSelectionState.reconcileExpandedJobID("job-1", activeJobIDs: ["job-1", "job-2"]),
            "job-1"
        )
        XCTAssertNil(
            BGLogSelectionState.reconcileExpandedJobID("job-1", activeJobIDs: ["job-2"])
        )
        XCTAssertNil(
            BGLogSelectionState.reconcileExpandedJobID("job-1", activeJobIDs: [])
        )

        // Current in-flight fetch for active selected job is accepted.
        XCTAssertTrue(
            BGLogSelectionState.shouldApplyLogFetchResult(
                responseSeq: 3,
                latestSeq: 3,
                jobID: "job-1",
                activeLogJobID: "job-1",
                activeJobIDs: ["job-1"]
            )
        )
        // Post-exit 404 or stale response arriving after pruneCache must be dropped.
        XCTAssertFalse(
            BGLogSelectionState.shouldApplyLogFetchResult(
                responseSeq: 3,
                latestSeq: 3,
                jobID: "job-1",
                activeLogJobID: nil,
                activeJobIDs: []
            )
        )
        // Out-of-order response from older poll sequence must be dropped.
        XCTAssertFalse(
            BGLogSelectionState.shouldApplyLogFetchResult(
                responseSeq: 2,
                latestSeq: 3,
                jobID: "job-1",
                activeLogJobID: "job-1",
                activeJobIDs: ["job-1"]
            )
        )
        // Special query characters in job_id must be percent-encoded safely for Go net/url.
        let path = BGLogSelectionState.bgLogsPath(jobID: "task+1&foo=bar#x", tail: 40)
        XCTAssertEqual(path, "/v1/bg/logs?job_id=task%2B1%26foo%3Dbar%23x&tail=40")
    }

    func testSequencedQueryGateDropsOutOfOrderResponses() {
        var gate = SequencedQueryGate()
        XCTAssertFalse(gate.accepts(0))

        let s1 = gate.issue()
        XCTAssertTrue(gate.accepts(s1))

        let s2 = gate.issue()
        XCTAssertFalse(gate.accepts(s1))
        XCTAssertTrue(gate.accepts(s2))

        gate.invalidate()
        XCTAssertFalse(gate.accepts(s2))
    }

    func testBGJobMonitorDurationFormattingAndCachePruning() {
        XCTAssertEqual(BGJobMonitor.formatDuration(ms: 0), "0ms")
        XCTAssertEqual(BGJobMonitor.formatDuration(ms: 450), "450ms")
        XCTAssertEqual(BGJobMonitor.formatDuration(ms: 1000), "1.0s")
        XCTAssertEqual(BGJobMonitor.formatDuration(ms: 24800), "24.8s")
        XCTAssertEqual(BGJobMonitor.formatDuration(ms: 72000), "1m 12s")

        XCTAssertEqual(BGJobMonitor.shortDirectoryName("/Users/test/Projects/Gemini-Dev-Gateway"), "Gemini-Dev-Gateway")
        XCTAssertEqual(BGJobMonitor.shortDirectoryName(""), "")

        let pruned = BGJobMonitor.pruneCache(
            ["job-1": "log1", "job-2": "log2", "job-3": "log3"],
            activeJobIDs: ["job-2"]
        )
        XCTAssertEqual(pruned, ["job-2": "log2"])
    }
}
