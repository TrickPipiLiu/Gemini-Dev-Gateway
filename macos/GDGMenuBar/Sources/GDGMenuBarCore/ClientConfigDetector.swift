import Foundation

public enum MCPClientKind: String, CaseIterable, Identifiable, Sendable {
    case geminiMac = "gemini-mac"
    case cursor = "cursor"
    case claudeDesktop = "claude-desktop"
    case antigravity = "antigravity"

    public var id: String { rawValue }

    public var clientTag: String { rawValue }

    public var displayName: String {
        switch self {
        case .geminiMac: return "Gemini for Mac"
        case .cursor: return "Cursor"
        case .claudeDesktop: return "Claude Desktop"
        case .antigravity: return "Antigravity / Gemini CLI"
        }
    }

    public var supportsJSONWrite: Bool {
        self != .geminiMac
    }

    public func configFileURL(homeDir: URL = FileManager.default.homeDirectoryForCurrentUser) -> URL? {
        switch self {
        case .geminiMac:
            return nil
        case .cursor:
            return homeDir.appendingPathComponent(".cursor/mcp.json")
        case .claudeDesktop:
            return homeDir.appendingPathComponent("Library/Application Support/Claude/claude_desktop_config.json")
        case .antigravity:
            return homeDir.appendingPathComponent(".gemini/config/mcp_config.json")
        }
    }

    public func installProbePaths(homeDir: URL = FileManager.default.homeDirectoryForCurrentUser) -> [URL] {
        switch self {
        case .geminiMac:
            return [
                URL(fileURLWithPath: "/Applications/Gemini.app"),
                homeDir.appendingPathComponent("Library/Preferences/com.google.GeminiMacOS.plist")
            ]
        case .cursor:
            return [
                URL(fileURLWithPath: "/Applications/Cursor.app"),
                homeDir.appendingPathComponent(".cursor")
            ]
        case .claudeDesktop:
            return [
                URL(fileURLWithPath: "/Applications/Claude.app"),
                homeDir.appendingPathComponent("Library/Application Support/Claude")
            ]
        case .antigravity:
            return [
                URL(fileURLWithPath: "/Applications/Antigravity.app"),
                homeDir.appendingPathComponent(".gemini")
            ]
        }
    }
}

public struct ClientConfigStatus: Identifiable, Sendable {
    public var id: String { kind.id }
    public let kind: MCPClientKind
    public let installed: Bool
    public let configured: Bool
    public let configURL: URL?
    public let currentClientTag: String?
    public let commandPreview: String

    public init(
        kind: MCPClientKind,
        installed: Bool,
        configured: Bool,
        configURL: URL?,
        currentClientTag: String?,
        commandPreview: String
    ) {
        self.kind = kind
        self.installed = installed
        self.configured = configured
        self.configURL = configURL
        self.currentClientTag = currentClientTag
        self.commandPreview = commandPreview
    }
}

public struct ClientConfigDiffPreview: Identifiable, Sendable {
    public let id = UUID()
    public let kind: MCPClientKind
    public let configURL: URL
    public let backupURL: URL
    public let beforeJSON: String
    public let afterJSON: String
    public let willCreateFile: Bool
    public let willOverwriteExistingEntry: Bool
}

public enum ClientConfigError: LocalizedError, Equatable {
    case unsupportedDirectWrite(MCPClientKind)
    case invalidJSONFormat(String)
    case invalidMCPServersType(String)
    case ioFailed(String)

    public var errorDescription: String? {
        switch self {
        case .unsupportedDirectWrite(let kind):
            return "\(kind.displayName) uses native UI registration and does not support direct JSON file writes."
        case .invalidJSONFormat(let path):
            return "Existing config at \(path) is not a valid JSON object. Please fix it manually before writing."
        case .invalidMCPServersType(let path):
            return "Existing 'mcpServers' field in \(path) is not a JSON object."
        case .ioFailed(let detail):
            return "Failed to write config file: \(detail)"
        }
    }
}

public enum ClientConfigDetector {
    /// Detects installation & GDG configuration status across all supported MCP clients.
    public static func detectAll(
        binaryPath: String,
        homeDir: URL = FileManager.default.homeDirectoryForCurrentUser,
        geminiNativeConfigured: Bool = false
    ) -> [ClientConfigStatus] {
        let fm = FileManager.default
        return MCPClientKind.allCases.map { kind in
            let installed = kind.installProbePaths(homeDir: homeDir).contains { fm.fileExists(atPath: $0.path) }
            let configURL = kind.configFileURL(homeDir: homeDir)
            let cmd = "\(binaryPath) proxy-stdio --client \(kind.clientTag)"

            if kind == .geminiMac {
                return ClientConfigStatus(
                    kind: kind,
                    installed: installed || geminiNativeConfigured,
                    configured: geminiNativeConfigured,
                    configURL: nil,
                    currentClientTag: geminiNativeConfigured ? "gemini-mac" : nil,
                    commandPreview: cmd
                )
            }

            let inspection: (configured: Bool, clientTag: String?) = configURL.map { inspectJSONConfig(at: $0) } ?? (false, nil)
            return ClientConfigStatus(
                kind: kind,
                installed: installed,
                configured: inspection.configured,
                configURL: configURL,
                currentClientTag: inspection.clientTag,
                commandPreview: cmd
            )
        }
    }

    /// Warns when BOTH Gemini for Mac native Local MCP and Antigravity/Gemini CLI json config have GDG registered,
    /// which may surface duplicate tool IDs if the same runtime reads both sources.
    public static func hasGeminiAntigravityConflict(statuses: [ClientConfigStatus]) -> Bool {
        let geminiOn = statuses.first(where: { $0.kind == .geminiMac })?.configured ?? false
        let agOn = statuses.first(where: { $0.kind == .antigravity })?.configured ?? false
        return geminiOn && agOn
    }

    /// Generates a formatted before/after JSON diff preview without touching disk.
    public static func buildDiffPreview(
        for kind: MCPClientKind,
        binaryPath: String,
        homeDir: URL = FileManager.default.homeDirectoryForCurrentUser
    ) throws -> ClientConfigDiffPreview {
        guard kind.supportsJSONWrite, let configURL = kind.configFileURL(homeDir: homeDir) else {
            throw ClientConfigError.unsupportedDirectWrite(kind)
        }
        return try buildDiffPreview(for: kind, configURL: configURL, binaryPath: binaryPath)
    }

    public static func buildDiffPreview(
        for kind: MCPClientKind,
        configURL: URL,
        binaryPath: String
    ) throws -> ClientConfigDiffPreview {
        guard kind.supportsJSONWrite else {
            throw ClientConfigError.unsupportedDirectWrite(kind)
        }

        let fm = FileManager.default
        let fileExists = fm.fileExists(atPath: configURL.path)
        let beforeJSON: String
        var rootObject: [String: Any]

        if fileExists {
            let rawData = try Data(contentsOf: configURL)
            beforeJSON = String(data: rawData, encoding: .utf8) ?? ""
            if rawData.isEmpty || beforeJSON.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                rootObject = [:]
            } else {
                guard let parsed = try? JSONSerialization.jsonObject(with: rawData, options: []),
                      let dict = parsed as? [String: Any] else {
                    throw ClientConfigError.invalidJSONFormat(configURL.path)
                }
                rootObject = dict
            }
        } else {
            beforeJSON = ""
            rootObject = [:]
        }

        var servers: [String: Any]
        if let existingServers = rootObject["mcpServers"] {
            guard let dict = existingServers as? [String: Any] else {
                throw ClientConfigError.invalidMCPServersType(configURL.path)
            }
            servers = dict
        } else {
            servers = [:]
        }

        let willOverwrite = servers["gdg"] != nil
        servers["gdg"] = [
            "command": binaryPath,
            "args": ["proxy-stdio", "--client", kind.clientTag]
        ]
        rootObject["mcpServers"] = servers

        let afterData = try JSONSerialization.data(
            withJSONObject: rootObject,
            options: [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        )
        let afterJSON = (String(data: afterData, encoding: .utf8) ?? "{}") + "\n"
        let backupURL = configURL.appendingPathExtension("bak")

        return ClientConfigDiffPreview(
            kind: kind,
            configURL: configURL,
            backupURL: backupURL,
            beforeJSON: beforeJSON,
            afterJSON: afterJSON,
            willCreateFile: !fileExists,
            willOverwriteExistingEntry: willOverwrite
        )
    }

    /// Atomically writes the merged MCP JSON config, creating a `.bak` backup if the target already exists.
    @discardableResult
    public static func applyDiffPreview(_ preview: ClientConfigDiffPreview) throws -> URL? {
        let fm = FileManager.default
        let parentDir = preview.configURL.deletingLastPathComponent()

        do {
            try fm.createDirectory(at: parentDir, withIntermediateDirectories: true)

            var createdBackup: URL?
            if fm.fileExists(atPath: preview.configURL.path) {
                if fm.fileExists(atPath: preview.backupURL.path) {
                    try fm.removeItem(at: preview.backupURL)
                }
                try fm.copyItem(at: preview.configURL, to: preview.backupURL)
                createdBackup = preview.backupURL
            }

            let tempURL = parentDir.appendingPathComponent(".\(preview.configURL.lastPathComponent).tmp.\(UUID().uuidString)")
            guard let data = preview.afterJSON.data(using: .utf8) else {
                throw ClientConfigError.ioFailed("UTF-8 encoding failed")
            }
            try data.write(to: tempURL, options: [.atomic])
            if fm.fileExists(atPath: preview.configURL.path) {
                _ = try fm.replaceItemAt(preview.configURL, withItemAt: tempURL)
            } else {
                try fm.moveItem(at: tempURL, to: preview.configURL)
            }
            return createdBackup
        } catch let err as ClientConfigError {
            throw err
        } catch {
            throw ClientConfigError.ioFailed(error.localizedDescription)
        }
    }

    private static func inspectJSONConfig(at url: URL) -> (configured: Bool, clientTag: String?) {
        guard let data = try? Data(contentsOf: url),
              let json = try? JSONSerialization.jsonObject(with: data, options: []) as? [String: Any],
              let servers = json["mcpServers"] as? [String: Any] else {
            return (false, nil)
        }

        for (key, value) in servers {
            guard let entry = value as? [String: Any] else { continue }
            let cmd = (entry["command"] as? String) ?? ""
            let args = (entry["args"] as? [String]) ?? []
            let urlStr = (entry["url"] as? String) ?? (entry["serverUrl"] as? String) ?? ""

            let isGDG = key.lowercased().contains("gdg")
                || cmd.lowercased().hasSuffix("/gdg")
                || cmd == "gdg"
                || args.contains("proxy-stdio")
                || urlStr.contains("127.0.0.1:8770/mcp")
                || urlStr.contains("localhost:8770/mcp")

            if isGDG {
                var tag: String?
                if let idx = args.firstIndex(of: "--client"), idx + 1 < args.count {
                    tag = args[idx + 1]
                }
                return (true, tag)
            }
        }
        return (false, nil)
    }
}
