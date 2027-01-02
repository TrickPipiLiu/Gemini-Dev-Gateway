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
        struct WireBGJob: Decodable {
            let job_id: String
            let kind: String?
            let lane: String?
            let display_cmd: String?
            let bin: String
            let pid: Int
            let running: Bool
            let timed_out: Bool?
        }

        let legacyJSON = #"{"job_id":"bg-old","bin":"pnpm","pid":123,"running":true}"#.data(using: .utf8)!
        let legacy = try JSONDecoder().decode(WireBGJob.self, from: legacyJSON)
        XCTAssertEqual(BGJobMonitor.normalizedKind(legacy.kind), .service)
        XCTAssertEqual(BGJobMonitor.displayCommand(displayCmd: legacy.display_cmd, bin: legacy.bin), "pnpm")
        XCTAssertNil(legacy.timed_out)

        let v080JSON = #"{"job_id":"task-1","kind":"task","lane":"B","display_cmd":"shell: python3 run.py","bin":"/bin/bash","pid":456,"running":true,"timed_out":false}"#.data(using: .utf8)!
        let v080 = try JSONDecoder().decode(WireBGJob.self, from: v080JSON)
        XCTAssertEqual(BGJobMonitor.normalizedKind(v080.kind), .task)
        XCTAssertEqual(v080.lane, "B")
        XCTAssertEqual(BGJobMonitor.displayCommand(displayCmd: v080.display_cmd, bin: v080.bin), "shell: python3 run.py")
        XCTAssertEqual(v080.timed_out, false)
    }
}
