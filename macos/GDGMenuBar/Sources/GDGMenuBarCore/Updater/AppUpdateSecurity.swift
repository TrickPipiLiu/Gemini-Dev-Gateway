import CryptoKit
import Foundation

/// Pure-native security verifier for GDG self-updates:
/// strict URL allowlist, mandatory SHA-256 pairing, symlink-safe ditto unzip,
/// Bundle ID + codesign deep strict check, dual-track signing transition guard,
/// and positional-argument atomic swap script with rollback.
public enum AppUpdateSecurity {
    private static let allowedAssetHosts: Set<String> = [
        "objects.githubusercontent.com",
        "release-assets.githubusercontent.com"
    ]

    // MARK: - Version Normalization & Semver Comparison

    public static func normalizeVersion(_ raw: String) -> String {
        var trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.hasPrefix("v") || trimmed.hasPrefix("V") {
            trimmed.removeFirst()
        }
        return trimmed
    }

    /// Compares semantic versions while gracefully handling dev suffixes like `0.5.0-74038ce`.
    /// A clean release `0.6.0` is considered newer than `0.6.0-abc1234` and `0.5.0-abc1234`.
    public static func isVersion(_ candidate: String, newerThan current: String) -> Bool {
        let cNorm = normalizeVersion(candidate)
        let curNorm = normalizeVersion(current)
        if cNorm == curNorm { return false }

        let (cCore, cHasPre) = splitVersionCore(cNorm)
        let (curCore, curHasPre) = splitVersionCore(curNorm)

        let maxCount = max(cCore.count, curCore.count)
        for i in 0..<maxCount {
            let lhs = i < cCore.count ? cCore[i] : 0
            let rhs = i < curCore.count ? curCore[i] : 0
            if lhs != rhs {
                return lhs > rhs
            }
        }
        // Same numeric core: clean release > pre-release/git-sha build
        if !cHasPre && curHasPre {
            return true
        }
        return false
    }

    private static func splitVersionCore(_ version: String) -> ([Int], Bool) {
        let parts = version.split(separator: "-", maxSplits: 1, omittingEmptySubsequences: false)
        let coreStr = String(parts[0])
        let hasPre = parts.count > 1 && !parts[1].isEmpty
        let nums = coreStr.split(separator: ".").map { Int($0) ?? 0 }
        return (nums, hasPre)
    }

    // MARK: - Fail-Closed URL Allowlist

    public static func isTrustedReleaseDownloadURL(_ url: URL) -> Bool {
        guard url.scheme?.lowercased() == "https",
              let host = url.host?.lowercased() else {
            return false
        }
        let raw = url.absoluteString.lowercased()
        if raw.contains("..") || raw.contains("%2e%2e") {
            return false
        }
        if host == "github.com" {
            let expectedPrefix = "/\(AppUpdateConstants.githubOwner.lowercased())/\(AppUpdateConstants.githubRepo.lowercased())/releases/"
            return url.path.lowercased().hasPrefix(expectedPrefix)
        }
        return allowedAssetHosts.contains(host)
    }

    public static func isTrustedReleasePageURL(_ url: URL) -> Bool {
        guard url.scheme?.lowercased() == "https",
              let host = url.host?.lowercased(),
              host == "github.com" else {
            return false
        }
        let raw = url.absoluteString.lowercased()
        if raw.contains("..") || raw.contains("%2e%2e") {
            return false
        }
        let expectedPrefix = "/\(AppUpdateConstants.githubOwner.lowercased())/\(AppUpdateConstants.githubRepo.lowercased())/releases"
        return url.path.lowercased().hasPrefix(expectedPrefix)
    }

    // MARK: - Strict ZIP + SHA-256 Asset Pairing

    public static func selectReleaseAssets(
        from assets: [GitHubReleaseAsset]
    ) -> (zipAsset: GitHubReleaseAsset, checksumAsset: GitHubReleaseAsset)? {
        let zips = assets.filter { asset in
            let lower = asset.name.lowercased()
            return lower.hasSuffix(".zip")
                && (lower.contains("gemini-dev-gateway") || lower.contains("gdg"))
                && !lower.contains("dsym")
        }

        guard let chosenZip = zips.first(where: { $0.name.lowercased().contains("-v") }) ?? zips.first else {
            return nil
        }

        let expectedChecksumName = (chosenZip.name + ".sha256").lowercased()
        guard let matchedSHA = assets.first(where: { $0.name.lowercased() == expectedChecksumName }) else {
            return nil
        }

        return (chosenZip, matchedSHA)
    }

    // MARK: - SHA-256 Parsing & File Digest

    public static func parseSHA256Checksum(_ content: String) -> String? {
        for rawLine in content.components(separatedBy: .newlines) {
            let trimmed = rawLine.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            let token = trimmed.split(whereSeparator: { $0.isWhitespace }).first.map(String.init) ?? ""
            guard token.count == 64,
                  token.unicodeScalars.allSatisfy({
                      ($0.value >= 48 && $0.value <= 57)
                          || ($0.value >= 65 && $0.value <= 70)
                          || ($0.value >= 97 && $0.value <= 102)
                  }) else {
                continue
            }
            return token.lowercased()
        }
        return nil
    }

    public static func computeSHA256(of fileURL: URL) throws -> String {
        let handle = try FileHandle(forReadingFrom: fileURL)
        defer { try? handle.close() }
        var hasher = SHA256()
        while true {
            let chunk = try handle.read(upToCount: 65536)
            guard let data = chunk, !data.isEmpty else { break }
            hasher.update(data: data)
        }
        return hasher.finalize().map { String(format: "%02x", $0) }.joined()
    }

    // MARK: - Symlink-Safe Extraction & Bundle Discovery

    public static func extractZip(_ zipURL: URL, to destinationDir: URL) throws {
        let fm = FileManager.default
        try fm.createDirectory(at: destinationDir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let result = try runProcess(
            executable: "/usr/bin/ditto",
            arguments: ["-x", "-k", zipURL.path, destinationDir.path]
        )
        guard result.exitCode == 0 else {
            throw UpdateInstallError.extractionFailed(result.stderr.nilIfEmpty ?? "ditto exit \(result.exitCode)")
        }
    }

    public static func findAppBundle(in extractedDir: URL) -> URL? {
        let fm = FileManager.default
        let targetName = AppUpdateConstants.appBundleName

        let direct = extractedDir.appendingPathComponent(targetName)
        if isRegularDirectory(direct, fm: fm) {
            return direct
        }

        guard let topEntries = try? fm.contentsOfDirectory(
            at: extractedDir,
            includingPropertiesForKeys: [.isDirectoryKey, .isSymbolicLinkKey],
            options: [.skipsHiddenFiles]
        ) else {
            return nil
        }

        for entry in topEntries where isRegularDirectory(entry, fm: fm) {
            let nested = entry.appendingPathComponent(targetName)
            if isRegularDirectory(nested, fm: fm) {
                return nested
            }
        }
        return nil
    }

    private static func isRegularDirectory(_ url: URL, fm: FileManager) -> Bool {
        guard let attrs = try? fm.attributesOfItem(atPath: url.path) else { return false }
        let fileType = attrs[.type] as? FileAttributeType
        return fileType == .typeDirectory && fileType != .typeSymbolicLink
    }

    // MARK: - Code Signature Inspection & Dual-Track Transition Guard

    public static func inspectSigningIdentity(of appURL: URL) -> AppSigningIdentity {
        guard let result = try? runProcess(
            executable: "/usr/bin/codesign",
            arguments: ["-dvv", appURL.path]
        ), result.exitCode == 0 else {
            return AppSigningIdentity(kind: .unsigned, teamIdentifier: nil, authorities: [], cdHash: nil)
        }
        return parseCodesignInfo(result.stderr + "\n" + result.stdout)
    }

    public static func parseCodesignInfo(_ output: String) -> AppSigningIdentity {
        var teamID: String?
        var authorities: [String] = []
        var cdHash: String?
        var isAdHoc = false

        for line in output.components(separatedBy: .newlines) {
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed.hasPrefix("TeamIdentifier=") {
                let value = String(trimmed.dropFirst("TeamIdentifier=".count))
                if value != "not set", !value.isEmpty {
                    teamID = value
                }
            } else if trimmed.hasPrefix("Authority=") {
                let value = String(trimmed.dropFirst("Authority=".count))
                if !value.isEmpty {
                    authorities.append(value)
                }
            } else if trimmed.hasPrefix("CDHash=") {
                cdHash = String(trimmed.dropFirst("CDHash=".count))
            } else if trimmed.hasPrefix("Signature=adhoc") {
                isAdHoc = true
            }
        }

        if let team = teamID, authorities.contains(where: { $0.hasPrefix("Developer ID Application:") }) {
            return AppSigningIdentity(kind: .developerID(teamID: team), teamIdentifier: team, authorities: authorities, cdHash: cdHash)
        }
        if let firstAuth = authorities.first {
            return AppSigningIdentity(kind: .localSelfSigned(authority: firstAuth), teamIdentifier: teamID, authorities: authorities, cdHash: cdHash)
        }
        if isAdHoc || cdHash != nil {
            return AppSigningIdentity(kind: .adHoc, teamIdentifier: nil, authorities: [], cdHash: cdHash)
        }
        return AppSigningIdentity(kind: .unsigned, teamIdentifier: nil, authorities: [], cdHash: nil)
    }

    /// Dual-track transition guard:
    /// - Developer ID -> Developer ID (same TeamID): allowed
    /// - Developer ID -> different TeamID / Local / Ad-Hoc / Unsigned: REJECTED (prevents downgrade)
    /// - Local / Ad-Hoc -> Developer ID / Local / Ad-Hoc: allowed (smooth upgrade path)
    /// - Any -> Unsigned: REJECTED
    public static func evaluateSigningTransition(
        current: AppSigningIdentity,
        candidate: AppSigningIdentity
    ) -> UpdateSigningTransition {
        if case .unsigned = candidate.kind {
            return .rejected(reason: "候选安装包未包含有效代码签名。")
        }

        if case .developerID(let currentTeam) = current.kind {
            switch candidate.kind {
            case .developerID(let candidateTeam):
                if currentTeam == candidateTeam {
                    return .allowed
                }
                return .rejected(reason: "Developer ID TeamIdentifier 不一致（当前 \(currentTeam)，新包 \(candidateTeam)）。")
            default:
                return .rejected(reason: "禁止从官方 Developer ID 签名降级为 \(candidate.displayLabel)。")
            }
        }

        return .allowed
    }

    public static func verifyExtractedAppBundle(
        at appURL: URL,
        currentSigning: AppSigningIdentity
    ) throws -> AppSigningIdentity {
        let plistURL = appURL.appendingPathComponent("Contents/Info.plist")
        guard let plistData = try? Data(contentsOf: plistURL),
              let plist = try? PropertyListSerialization.propertyList(from: plistData, options: [], format: nil) as? [String: Any],
              let bundleID = plist["CFBundleIdentifier"] as? String else {
            throw UpdateInstallError.invalidBundleIdentifier(nil)
        }

        guard bundleID == AppUpdateConstants.expectedBundleIdentifier else {
            throw UpdateInstallError.invalidBundleIdentifier(bundleID)
        }

        let verifyResult = try runProcess(
            executable: "/usr/bin/codesign",
            arguments: ["--verify", "--deep", "--strict", appURL.path]
        )
        guard verifyResult.exitCode == 0 else {
            throw UpdateInstallError.codeSignatureInvalid(verifyResult.stderr.nilIfEmpty ?? "codesign exit \(verifyResult.exitCode)")
        }

        let candidateIdentity = inspectSigningIdentity(of: appURL)
        if case .rejected(let reason) = evaluateSigningTransition(current: currentSigning, candidate: candidateIdentity) {
            throw UpdateInstallError.signingTransitionRejected(reason)
        }
        return candidateIdentity
    }

    // MARK: - Positional-Arg Atomic Swap Script (No launchctl; GDG auto-converges daemon on launch)

    /// Returns an atomic swap script taking 5 positional arguments:
    /// `$1`: old PID to wait for
    /// `$2`: verified source `.app` bundle path
    /// `$3`: target `.app` bundle path (e.g. `/Applications/Gemini Dev Gateway.app`)
    /// `$4`: backup `.app` path inside staging directory
    /// `$5`: staging directory to clean up on exit
    public static func buildAtomicSwapScript() -> String {
        """
        #!/usr/bin/env bash
        set -euo pipefail

        OLD_PID="$1"
        SOURCE_APP="$2"
        TARGET_APP="$3"
        BACKUP_APP="$4"
        STAGING_DIR="$5"

        cleanup() {
          if [[ -n "${STAGING_DIR}" && -d "${STAGING_DIR}" ]]; then
            rm -rf "${STAGING_DIR}" || true
          fi
        }
        trap cleanup EXIT

        for _ in $(seq 1 100); do
          if ! kill -0 "${OLD_PID}" 2>/dev/null; then
            break
          fi
          sleep 0.1
        done

        if [[ ! -d "${SOURCE_APP}" || -L "${SOURCE_APP}" ]]; then
          exit 2
        fi

        if [[ -d "${TARGET_APP}" ]]; then
          mv "${TARGET_APP}" "${BACKUP_APP}"
        fi

        if mv "${SOURCE_APP}" "${TARGET_APP}"; then
          /usr/bin/xattr -dr com.apple.quarantine "${TARGET_APP}" 2>/dev/null || true
          /usr/bin/open -a "${TARGET_APP}" >/dev/null 2>&1 || true
          exit 0
        else
          if [[ -d "${BACKUP_APP}" ]]; then
            mv "${BACKUP_APP}" "${TARGET_APP}" || true
          fi
          exit 3
        fi
        """
    }

    public static func isReplaceableAppBundle(_ bundleURL: URL) -> Bool {
        guard bundleURL.pathExtension.lowercased() == "app" else { return false }
        let path = bundleURL.standardizedFileURL.path
        if path.hasPrefix("/Volumes/") || path.contains("/AppTranslocation/") {
            return false
        }
        return FileManager.default.fileExists(atPath: bundleURL.appendingPathComponent("Contents/Info.plist").path)
    }

    // MARK: - Process Helper

    public struct ProcessOutput {
        public let exitCode: Int32
        public let stdout: String
        public let stderr: String
    }

    public static func runProcess(executable: String, arguments: [String]) throws -> ProcessOutput {
        let task = Process()
        task.executableURL = URL(fileURLWithPath: executable)
        task.arguments = arguments

        let outPipe = Pipe()
        let errPipe = Pipe()
        task.standardOutput = outPipe
        task.standardError = errPipe

        try task.run()
        let outData = outPipe.fileHandleForReading.readDataToEndOfFile()
        let errData = errPipe.fileHandleForReading.readDataToEndOfFile()
        task.waitUntilExit()

        return ProcessOutput(
            exitCode: task.terminationStatus,
            stdout: String(data: outData, encoding: .utf8) ?? "",
            stderr: String(data: errData, encoding: .utf8) ?? ""
        )
    }
}
