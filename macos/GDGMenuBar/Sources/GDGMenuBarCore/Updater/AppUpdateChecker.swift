import AppKit
import Foundation

@MainActor
public final class AppUpdateChecker: ObservableObject {
    public static let shared = AppUpdateChecker()

    @Published public private(set) var status: AppUpdateStatus = .idle
    @Published public var autoCheckEnabled: Bool {
        didSet {
            UserDefaults.standard.set(autoCheckEnabled, forKey: Self.autoCheckKey)
        }
    }

    private static let autoCheckKey = "gdg.updater.autoCheckEnabled"
    private static let checkIntervalSec: TimeInterval = 12 * 3600

    private var periodicTimer: Timer?
    private var activeDownloadTask: Task<Void, Never>?
    private var preparedUpdate: PreparedAppUpdate?

    public var currentVersion: String {
        (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String)?
            .nilIfEmpty ?? "0.6.1"
    }

    public var currentBuild: String {
        (Bundle.main.infoDictionary?["CFBundleVersion"] as? String)?
            .nilIfEmpty ?? "2"
    }

    public private(set) lazy var currentSigningIdentity: AppSigningIdentity = {
        AppUpdateSecurity.inspectSigningIdentity(of: Bundle.main.bundleURL)
    }()

    private var userAgent: String {
        "Gemini-Dev-Gateway/\(currentVersion)"
    }

    private init() {
        if UserDefaults.standard.object(forKey: Self.autoCheckKey) == nil {
            self.autoCheckEnabled = true
        } else {
            self.autoCheckEnabled = UserDefaults.standard.bool(forKey: Self.autoCheckKey)
        }
        cleanupStaleStagingDirectories()
    }

    public func start() {
        guard periodicTimer == nil else { return }
        if autoCheckEnabled {
            Task { [weak self] in
                try? await Task.sleep(nanoseconds: 5_000_000_000)
                await self?.checkForUpdates(userInitiated: false)
            }
        }
        periodicTimer = Timer.scheduledTimer(withTimeInterval: Self.checkIntervalSec, repeats: true) { [weak self] _ in
            Task { @MainActor [weak self] in
                guard let self, self.autoCheckEnabled else { return }
                await self.checkForUpdates(userInitiated: false)
            }
        }
    }

    public func checkForUpdates(userInitiated: Bool) async {
        if status.isBusy { return }
        if case .readyToRestart = status, !userInitiated { return }

        status = .checking

        do {
            let session = AppUpdateDownloadSession.makeEphemeralSession(timeoutForRequest: 15, timeoutForResource: 30)
            defer { session.finishTasksAndInvalidate() }

            var request = URLRequest(url: AppUpdateConstants.latestReleaseAPIURL)
            request.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
            request.setValue(userAgent, forHTTPHeaderField: "User-Agent")

            let (data, response) = try await session.data(for: request)
            if let http = response as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
                throw UpdateInstallError.downloadHTTPStatus(http.statusCode)
            }

            let payload = try JSONDecoder().decode(GitHubReleasePayload.self, from: data)
            if payload.draft == true || payload.prerelease == true {
                status = .upToDate(version: currentVersion)
                return
            }

            let candidateVersion = AppUpdateSecurity.normalizeVersion(payload.tagName)
            guard AppUpdateSecurity.isVersion(candidateVersion, newerThan: currentVersion) else {
                status = .upToDate(version: currentVersion)
                return
            }

            let pageURL = URL(string: payload.htmlURL).flatMap {
                AppUpdateSecurity.isTrustedReleasePageURL($0) ? $0 : nil
            } ?? AppUpdateConstants.releasesPageURL

            var downloadURL: URL?
            var checksumURL: URL?
            var assetName: String?

            if let pair = AppUpdateSecurity.selectReleaseAssets(from: payload.assets ?? []),
               let zipURL = URL(string: pair.zipAsset.browserDownloadURL),
               let shaURL = URL(string: pair.checksumAsset.browserDownloadURL),
               AppUpdateSecurity.isTrustedReleaseDownloadURL(zipURL),
               AppUpdateSecurity.isTrustedReleaseDownloadURL(shaURL) {
                downloadURL = zipURL
                checksumURL = shaURL
                assetName = pair.zipAsset.name
            }

            let release = AppReleaseInfo(
                version: candidateVersion,
                tagName: payload.tagName,
                releaseURL: pageURL,
                downloadURL: downloadURL,
                checksumURL: checksumURL,
                assetName: assetName,
                publishedAt: payload.publishedAt,
                notes: payload.body
            )

            status = .available(release)
        } catch {
            if userInitiated {
                status = .failed(message: error.localizedDescription, release: nil)
            } else {
                status = .idle
            }
        }
    }

    public func downloadAndPrepare(_ release: AppReleaseInfo, silent: Bool = false) {
        if status.isBusy { return }

        guard let downloadURL = release.downloadURL else {
            status = .failed(message: UpdateInstallError.missingDownloadAsset.localizedDescription, release: release)
            return
        }
        guard let checksumURL = release.checksumURL else {
            status = .failed(message: UpdateInstallError.missingChecksumAsset.localizedDescription, release: release)
            return
        }
        guard AppUpdateSecurity.isTrustedReleaseDownloadURL(downloadURL) else {
            status = .failed(message: UpdateInstallError.untrustedDownloadURL(downloadURL.absoluteString).localizedDescription, release: release)
            return
        }
        guard AppUpdateSecurity.isTrustedReleaseDownloadURL(checksumURL) else {
            status = .failed(message: UpdateInstallError.untrustedDownloadURL(checksumURL.absoluteString).localizedDescription, release: release)
            return
        }

        clearPreparedUpdate()
        status = .downloading(release: release, progress: 0, silent: silent)

        let ua = userAgent
        let curSigning = currentSigningIdentity

        activeDownloadTask = Task { [weak self] in
            guard let self else { return }
            let stagingDir = FileManager.default.temporaryDirectory
                .appendingPathComponent("\(AppUpdateConstants.tempDirectoryPrefix)\(UUID().uuidString)", isDirectory: true)
            do {
                try FileManager.default.createDirectory(
                    at: stagingDir,
                    withIntermediateDirectories: true,
                    attributes: [.posixPermissions: 0o700]
                )
                let zipURL = stagingDir.appendingPathComponent("update.zip")

                let downloader = AppUpdateDownloadSession(destinationURL: zipURL) { [weak self] ratio in
                    Task { @MainActor [weak self] in
                        guard let self else { return }
                        if case .downloading(let r, _, let isSilent) = self.status {
                            self.status = .downloading(release: r, progress: ratio, silent: isSilent)
                        }
                    }
                }
                _ = try await downloader.download(url: downloadURL, userAgent: ua)

                // Verify SHA-256
                self.status = .verifying(release: release, stage: .checksum, silent: silent)
                let shaSession = AppUpdateDownloadSession.makeEphemeralSession(timeoutForRequest: 15, timeoutForResource: 30)
                defer { shaSession.finishTasksAndInvalidate() }

                var shaReq = URLRequest(url: checksumURL)
                shaReq.setValue(ua, forHTTPHeaderField: "User-Agent")
                let (shaData, shaResp) = try await shaSession.data(for: shaReq)
                if let finalURL = shaResp.url, !AppUpdateSecurity.isTrustedReleaseDownloadURL(finalURL) {
                    throw UpdateInstallError.untrustedDownloadURL(finalURL.absoluteString)
                }
                if let http = shaResp as? HTTPURLResponse, !(200...299).contains(http.statusCode) {
                    throw UpdateInstallError.downloadHTTPStatus(http.statusCode)
                }
                guard let shaText = String(data: shaData, encoding: .utf8),
                      let expectedSHA = AppUpdateSecurity.parseSHA256Checksum(shaText) else {
                    throw UpdateInstallError.invalidChecksumFormat
                }

                let actualSHA = try await Task.detached(priority: .userInitiated) {
                    try AppUpdateSecurity.computeSHA256(of: zipURL)
                }.value

                guard actualSHA.lowercased() == expectedSHA.lowercased() else {
                    throw UpdateInstallError.checksumMismatch(expected: expectedSHA, actual: actualSHA)
                }

                // Extract
                self.status = .verifying(release: release, stage: .extracting, silent: silent)
                let extractDir = stagingDir.appendingPathComponent("extracted", isDirectory: true)
                let extractedAppURL = try await Task.detached(priority: .userInitiated) { () -> URL in
                    try AppUpdateSecurity.extractZip(zipURL, to: extractDir)
                    guard let found = AppUpdateSecurity.findAppBundle(in: extractDir) else {
                        throw UpdateInstallError.appBundleNotFoundInArchive
                    }
                    return found
                }.value

                // Verify Bundle ID + Codesign + Signing Transition
                self.status = .verifying(release: release, stage: .codeSignature, silent: silent)
                let verifiedIdentity = try await Task.detached(priority: .userInitiated) {
                    try AppUpdateSecurity.verifyExtractedAppBundle(at: extractedAppURL, currentSigning: curSigning)
                }.value

                self.preparedUpdate = PreparedAppUpdate(
                    release: release,
                    stagingDirectory: stagingDir,
                    extractedAppURL: extractedAppURL,
                    signingIdentity: verifiedIdentity
                )
                self.status = .readyToRestart(release)
            } catch is CancellationError {
                try? FileManager.default.removeItem(at: stagingDir)
                self.status = .available(release)
            } catch {
                try? FileManager.default.removeItem(at: stagingDir)
                self.status = .failed(message: error.localizedDescription, release: release)
            }
        }
    }

    public func cancelDownload() {
        activeDownloadTask?.cancel()
        activeDownloadTask = nil
    }

    public func openReleasesPage(for release: AppReleaseInfo? = nil) {
        let url = release?.releaseURL ?? AppUpdateConstants.releasesPageURL
        NSWorkspace.shared.open(url)
    }

    /// Installs the verified prepared update, guarding against active GDG background jobs.
    public func installReadyUpdate(activeBGJobs: Int, isChinese: Bool) {
        guard let prepared = preparedUpdate else { return }

        let targetAppURL = Bundle.main.bundleURL
        guard AppUpdateSecurity.isReplaceableAppBundle(targetAppURL) else {
            status = .failed(
                message: UpdateInstallError.currentBundleNotReplaceable(targetAppURL.path).localizedDescription,
                release: prepared.release
            )
            return
        }

        if activeBGJobs > 0 {
            let alert = NSAlert()
            alert.alertStyle = .warning
            alert.messageText = isChinese
                ? "当前有 \(activeBGJobs) 个后台开发服务正在运行"
                : "\(activeBGJobs) background dev service(s) are currently running"
            alert.informativeText = isChinese
                ? "立即重启更新将重载网关守护进程并中断正在运行的后台服务。确认继续更新至 v\(prepared.release.version) 吗？"
                : "Restarting to update will reload the gateway daemon and stop active background jobs. Continue updating to v\(prepared.release.version)?"
            alert.addButton(withTitle: isChinese ? "确认重启并更新" : "Restart & Update")
            alert.addButton(withTitle: isChinese ? "取消" : "Cancel")
            NSApp.activate(ignoringOtherApps: true)
            if alert.runModal() != .alertFirstButtonReturn {
                return
            }
        }

        // TOCTOU pre-swap re-verification
        do {
            _ = try AppUpdateSecurity.verifyExtractedAppBundle(
                at: prepared.extractedAppURL,
                currentSigning: currentSigningIdentity
            )
        } catch {
            status = .failed(message: error.localizedDescription, release: prepared.release)
            return
        }

        status = .installing(version: prepared.release.version)

        let scriptURL = prepared.stagingDirectory.appendingPathComponent("swap-update.sh")
        let backupURL = prepared.stagingDirectory.appendingPathComponent("backup.app")
        let pidStr = String(ProcessInfo.processInfo.processIdentifier)

        do {
            try AppUpdateSecureFileWriter.writeExecutableScript(AppUpdateSecurity.buildAtomicSwapScript(), to: scriptURL)

            let parentDir = targetAppURL.deletingLastPathComponent()
            if FileManager.default.isWritableFile(atPath: parentDir.path) {
                let proc = Process()
                proc.executableURL = URL(fileURLWithPath: "/bin/bash")
                proc.arguments = [
                    scriptURL.path,
                    pidStr,
                    prepared.extractedAppURL.path,
                    targetAppURL.path,
                    backupURL.path,
                    prepared.stagingDirectory.path
                ]
                proc.standardOutput = FileHandle.nullDevice
                proc.standardError = FileHandle.nullDevice
                try proc.run()
                NSApplication.shared.terminate(nil)
            } else {
                // Escalate via osascript when /Applications is owned by root
                try runSwapWithAdminPrivileges(
                    scriptPath: scriptURL.path,
                    pid: pidStr,
                    sourceApp: prepared.extractedAppURL.path,
                    targetApp: targetAppURL.path,
                    backupApp: backupURL.path,
                    stagingDir: prepared.stagingDirectory.path
                )
                NSApplication.shared.terminate(nil)
            }
        } catch {
            status = .failed(message: error.localizedDescription, release: prepared.release)
        }
    }

    private func runSwapWithAdminPrivileges(
        scriptPath: String,
        pid: String,
        sourceApp: String,
        targetApp: String,
        backupApp: String,
        stagingDir: String
    ) throws {
        func shellQuote(_ s: String) -> String {
            "'" + s.replacingOccurrences(of: "'", with: "'\\''") + "'"
        }
        let cmd = "/bin/bash \(shellQuote(scriptPath)) \(shellQuote(pid)) \(shellQuote(sourceApp)) \(shellQuote(targetApp)) \(shellQuote(backupApp)) \(shellQuote(stagingDir)) >/dev/null 2>&1 &"
        let escapedCmd = cmd
            .replacingOccurrences(of: "\\", with: "\\\\")
            .replacingOccurrences(of: "\"", with: "\\\"")
        let appleScript = "do shell script \"\(escapedCmd)\" with administrator privileges"
        let out = try AppUpdateSecurity.runProcess(executable: "/usr/bin/osascript", arguments: ["-e", appleScript])
        if out.exitCode != 0 {
            if out.stderr.contains("-128") || out.stderr.lowercased().contains("cancel") {
                throw UpdateInstallError.adminAuthorizationCancelled
            }
            throw UpdateInstallError.adminInstallFailed(out.stderr.nilIfEmpty ?? "osascript exit \(out.exitCode)")
        }
    }

    private func clearPreparedUpdate() {
        if let existing = preparedUpdate {
            try? FileManager.default.removeItem(at: existing.stagingDirectory)
            preparedUpdate = nil
        }
    }

    private func cleanupStaleStagingDirectories() {
        let fm = FileManager.default
        let tmpDir = fm.temporaryDirectory
        guard let entries = try? fm.contentsOfDirectory(at: tmpDir, includingPropertiesForKeys: nil) else { return }
        for entry in entries where entry.lastPathComponent.hasPrefix(AppUpdateConstants.tempDirectoryPrefix) {
            try? fm.removeItem(at: entry)
        }
    }
}
