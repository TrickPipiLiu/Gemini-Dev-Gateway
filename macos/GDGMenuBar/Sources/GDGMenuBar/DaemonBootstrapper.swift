import CryptoKit
import Foundation
import ServiceManagement

enum DaemonBootstrapper {
    static let label = "com.local.gdg"

    static var homeDir: URL {
        FileManager.default.homeDirectoryForCurrentUser
    }

    static var configDir: URL {
        homeDir.appendingPathComponent(".config/gdg", isDirectory: true)
    }

    static var stateDir: URL {
        homeDir.appendingPathComponent(".local/state/gdg", isDirectory: true)
    }

    static var policyFile: URL {
        configDir.appendingPathComponent("policy.yaml")
    }

    static var launchAgentsDir: URL {
        homeDir.appendingPathComponent("Library/LaunchAgents", isDirectory: true)
    }

    static var plistFile: URL {
        launchAgentsDir.appendingPathComponent("\(label).plist")
    }

    static var geminiMCPConfigFile: URL {
        homeDir.appendingPathComponent(".gemini/config/mcp_config.json")
    }

    static let geminiMCPConfigSnippet = """
    {
      "mcpServers": {
        "gdg": {
          "serverUrl": "http://127.0.0.1:8770/mcp"
        }
      }
    }
    """

    /// Read-only check whether ~/.gemini/config/mcp_config.json references the local GDG endpoint.
    static func isGeminiMCPConfigured() -> Bool {
        guard let raw = try? String(contentsOf: geminiMCPConfigFile, encoding: .utf8) else {
            return false
        }
        return raw.contains("127.0.0.1:8770/mcp") || raw.contains("localhost:8770/mcp")
    }

    /// Resolves the bundled `gdg` daemon binary inside `Gemini Dev Gateway.app/Contents/MacOS/gdg`,
    /// falling back to `~/.local/bin/gdg` when running from `swift run`.
    static func resolveDaemonBinary() -> URL? {
        let fm = FileManager.default
        let bundled = Bundle.main.bundleURL
            .appendingPathComponent("Contents/MacOS/gdg")
        if fm.isExecutableFile(atPath: bundled.path) {
            return bundled
        }
        let localBin = homeDir.appendingPathComponent(".local/bin/gdg")
        if fm.isExecutableFile(atPath: localBin.path) {
            return localBin
        }
        return nil
    }

    /// Reads `ProgramArguments[0]` from the installed `com.local.gdg.plist`, if present.
    static func currentLaunchAgentProgramPath() -> String? {
        guard let data = try? Data(contentsOf: plistFile),
              let plist = try? PropertyListSerialization.propertyList(from: data, options: [], format: nil) as? [String: Any],
              let args = plist["ProgramArguments"] as? [String],
              let first = args.first else {
            return nil
        }
        return first
    }

    /// Computes the hex-encoded SHA-256 digest of a file on disk (cached per app process for bundled binary).
    private static var cachedBundledSHA256: String?

    static func bundledBinarySHA256() -> String? {
        if let cached = cachedBundledSHA256 {
            return cached
        }
        let bundled = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/gdg")
        guard let handle = try? FileHandle(forReadingFrom: bundled) else {
            return nil
        }
        defer { try? handle.close() }
        var hasher = SHA256()
        while true {
            let chunk = (try? handle.read(upToCount: 65536)) ?? nil
            guard let data = chunk, !data.isEmpty else { break }
            hasher.update(data: data)
        }
        let hex = hasher.finalize().map { String(format: "%02x", $0) }.joined()
        cachedBundledSHA256 = hex
        return hex
    }

    /// Returns true when running from a self-contained `.app` bundle whose `Contents/MacOS/gdg`
    /// differs from the running daemon's executable path, LaunchAgent plist, or binary SHA-256
    /// (clock- and mtime-independent upgrade convergence).
    static func needsDaemonReload(runningExePath: String?, runningSHA256: String?) -> Bool {
        let bundled = Bundle.main.bundleURL.appendingPathComponent("Contents/MacOS/gdg")
        guard FileManager.default.isExecutableFile(atPath: bundled.path) else {
            return false
        }
        let bundledStd = bundled.standardizedFileURL.path
        guard let currentPlistBin = currentLaunchAgentProgramPath() else {
            return true
        }
        if URL(fileURLWithPath: currentPlistBin).standardizedFileURL.path != bundledStd {
            return true
        }
        if let runningExe = runningExePath, !runningExe.isEmpty,
           URL(fileURLWithPath: runningExe).standardizedFileURL.path != bundledStd {
            return true
        }
        if let runningHash = runningSHA256, !runningHash.isEmpty,
           let bundledHash = bundledBinarySHA256(),
           runningHash.lowercased() != bundledHash.lowercased() {
            return true
        }
        return false
    }

    /// Ensures ~/.config/gdg/policy.yaml and ~/.local/state/gdg exist,
    /// writes ~/Library/LaunchAgents/com.local.gdg.plist pointing to the bundled binary,
    /// and starts the LaunchAgent via `launchctl`.
    static func ensureDaemonRunning() throws {
        let fm = FileManager.default

        try fm.createDirectory(at: configDir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        try fm.createDirectory(at: stateDir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        try fm.createDirectory(at: launchAgentsDir, withIntermediateDirectories: true)

        if !fm.fileExists(atPath: policyFile.path) {
            if let templateURL = Bundle.main.url(forResource: "policy.example", withExtension: "yaml") {
                try fm.copyItem(at: templateURL, to: policyFile)
                try fm.setAttributes([.posixPermissions: 0o600], ofItemAtPath: policyFile.path)
            }
        }

        guard let binaryURL = resolveDaemonBinary() else {
            throw NSError(
                domain: "GDGBootstrap",
                code: 1,
                userInfo: [NSLocalizedDescriptionKey: "Bundled gdg daemon binary not found."]
            )
        }

        let plistContent = renderLaunchAgentPlist(binaryPath: binaryURL.path)
        try plistContent.write(to: plistFile, atomically: true, encoding: .utf8)

        let uid = getuid()
        let domain = "gui/\(uid)"
        let service = "\(domain)/\(label)"

        // Best-effort unload existing registration before bootstrapping updated plist
        _ = runProcess("/bin/launchctl", args: ["bootout", domain, plistFile.path])
        let bootStatus = runProcess("/bin/launchctl", args: ["bootstrap", domain, plistFile.path])
        if bootStatus != 0 {
            // If already bootstrapped, kickstart will still bring it up
            _ = runProcess("/bin/launchctl", args: ["kickstart", "-k", service])
        } else {
            _ = runProcess("/bin/launchctl", args: ["kickstart", "-k", service])
        }
    }

    enum LoginItemState {
        case enabled
        case requiresApproval
        case disabled
    }

    static func loginItemState() -> LoginItemState {
        if #available(macOS 13.0, *) {
            switch SMAppService.mainApp.status {
            case .enabled: return .enabled
            case .requiresApproval: return .requiresApproval
            default: return .disabled
            }
        }
        return .disabled
    }

    static func setLoginItem(enabled: Bool) throws {
        if #available(macOS 13.0, *) {
            if enabled {
                try SMAppService.mainApp.register()
            } else {
                try SMAppService.mainApp.unregister()
            }
        }
    }

    static func openLoginItemsSettings() {
        if #available(macOS 13.0, *) {
            SMAppService.openSystemSettingsLoginItems()
        }
    }

    private static func renderLaunchAgentPlist(binaryPath: String) -> String {
        let home = homeDir.path
        let escapedBin = xmlEscape(binaryPath)
        let escapedPolicy = xmlEscape(policyFile.path)
        let escapedHome = xmlEscape(home)
        let escapedLog = xmlEscape(stateDir.appendingPathComponent("gdg.log").path)

        return """
        <?xml version="1.0" encoding="UTF-8"?>
        <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
        <plist version="1.0">
        <dict>
          <key>Label</key>
          <string>\(label)</string>

          <key>ProgramArguments</key>
          <array>
            <string>\(escapedBin)</string>
            <string>--config</string>
            <string>\(escapedPolicy)</string>
          </array>

          <key>EnvironmentVariables</key>
          <dict>
            <key>HOME</key>
            <string>\(escapedHome)</string>
            <key>PATH</key>
            <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
          </dict>

          <key>RunAtLoad</key>
          <true/>

          <key>KeepAlive</key>
          <true/>

          <key>StandardOutPath</key>
          <string>\(escapedLog)</string>

          <key>StandardErrorPath</key>
          <string>\(escapedLog)</string>
        </dict>
        </plist>
        """
    }

    private static func xmlEscape(_ s: String) -> String {
        s.replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
    }

    @discardableResult
    private static func runProcess(_ executable: String, args: [String]) -> Int32 {
        let task = Process()
        task.executableURL = URL(fileURLWithPath: executable)
        task.arguments = args
        task.standardOutput = FileHandle.nullDevice
        task.standardError = FileHandle.nullDevice
        do {
            try task.run()
            task.waitUntilExit()
            return task.terminationStatus
        } catch {
            return -1
        }
    }
}
