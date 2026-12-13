import Foundation

public enum AppUpdateConstants {
    public static let githubOwner = "TrickPipiLiu"
    public static let githubRepo = "Gemini-Dev-Gateway"
    public static let appBundleName = "Gemini Dev Gateway.app"
    public static let expectedBundleIdentifier = "com.local.gdg.app"
    public static let executableName = "GDGMenuBar"
    public static let tempDirectoryPrefix = "GDG-Update-"

    public static var releasesPageURL: URL {
        var components = URLComponents()
        components.scheme = "https"
        components.host = "github.com"
        components.path = "/\(githubOwner)/\(githubRepo)/releases"
        return components.url!
    }

    public static var latestReleaseAPIURL: URL {
        var components = URLComponents()
        components.scheme = "https"
        components.host = "api.github.com"
        components.path = "/repos/\(githubOwner)/\(githubRepo)/releases/latest"
        return components.url!
    }
}

public struct AppReleaseInfo: Equatable, Sendable {
    public let version: String
    public let tagName: String
    public let releaseURL: URL
    public let downloadURL: URL?
    public let checksumURL: URL?
    public let assetName: String?
    public let publishedAt: String?
    public let notes: String?

    public init(
        version: String,
        tagName: String,
        releaseURL: URL,
        downloadURL: URL?,
        checksumURL: URL?,
        assetName: String?,
        publishedAt: String?,
        notes: String?
    ) {
        self.version = version
        self.tagName = tagName
        self.releaseURL = releaseURL
        self.downloadURL = downloadURL
        self.checksumURL = checksumURL
        self.assetName = assetName
        self.publishedAt = publishedAt
        self.notes = notes
    }

    public var canAutoInstall: Bool {
        downloadURL != nil && checksumURL != nil
    }
}

public enum AppUpdateVerificationStage: Equatable, Sendable {
    case checksum
    case extracting
    case codeSignature
}

public enum AppUpdateStatus: Equatable, Sendable {
    case idle
    case checking
    case upToDate(version: String)
    case available(AppReleaseInfo)
    case downloading(release: AppReleaseInfo, progress: Double, silent: Bool)
    case verifying(release: AppReleaseInfo, stage: AppUpdateVerificationStage, silent: Bool)
    case readyToRestart(AppReleaseInfo)
    case installing(version: String)
    case failed(message: String, release: AppReleaseInfo?)

    public var isBusy: Bool {
        switch self {
        case .checking, .downloading, .verifying, .installing:
            return true
        default:
            return false
        }
    }
}

public struct PreparedAppUpdate: Sendable {
    public let release: AppReleaseInfo
    public let stagingDirectory: URL
    public let extractedAppURL: URL
    public let signingIdentity: AppSigningIdentity

    public init(
        release: AppReleaseInfo,
        stagingDirectory: URL,
        extractedAppURL: URL,
        signingIdentity: AppSigningIdentity
    ) {
        self.release = release
        self.stagingDirectory = stagingDirectory
        self.extractedAppURL = extractedAppURL
        self.signingIdentity = signingIdentity
    }
}

public struct GitHubReleaseAsset: Decodable, Equatable, Sendable {
    public let name: String
    public let browserDownloadURL: String
    public let size: Int64?

    enum CodingKeys: String, CodingKey {
        case name
        case browserDownloadURL = "browser_download_url"
        case size
    }

    public init(name: String, browserDownloadURL: String, size: Int64? = nil) {
        self.name = name
        self.browserDownloadURL = browserDownloadURL
        self.size = size
    }
}

public struct GitHubReleasePayload: Decodable, Sendable {
    public let tagName: String
    public let htmlURL: String
    public let publishedAt: String?
    public let body: String?
    public let draft: Bool?
    public let prerelease: Bool?
    public let assets: [GitHubReleaseAsset]?

    enum CodingKeys: String, CodingKey {
        case tagName = "tag_name"
        case htmlURL = "html_url"
        case publishedAt = "published_at"
        case body
        case draft
        case prerelease
        case assets
    }
}

public enum UpdateInstallError: LocalizedError, Equatable {
    case missingDownloadAsset
    case missingChecksumAsset
    case untrustedDownloadURL(String)
    case downloadHTTPStatus(Int)
    case invalidChecksumFormat
    case checksumMismatch(expected: String, actual: String)
    case extractionFailed(String)
    case appBundleNotFoundInArchive
    case invalidBundleIdentifier(String?)
    case codeSignatureInvalid(String)
    case signingTransitionRejected(String)
    case currentBundleNotReplaceable(String)
    case installScriptWriteFailed(String)
    case adminAuthorizationCancelled
    case adminInstallFailed(String)

    public var errorDescription: String? {
        switch self {
        case .missingDownloadAsset:
            return "未在 GitHub Release 中找到可自动安装的 ZIP 更新包。"
        case .missingChecksumAsset:
            return "该版本缺少精确配对的 SHA-256 校验文件，已拒绝自动安装以保障安全。"
        case .untrustedDownloadURL(let url):
            return "拒绝访问不受信任的更新链接：\(url)"
        case .downloadHTTPStatus(let code):
            return "下载更新包失败（HTTP \(code)）。"
        case .invalidChecksumFormat:
            return "SHA-256 校验文件格式无效。"
        case .checksumMismatch:
            return "更新包 SHA-256 完整性校验失败，文件可能损坏或被篡改。"
        case .extractionFailed(let detail):
            return "解压更新包失败：\(detail)"
        case .appBundleNotFoundInArchive:
            return "更新包中未找到有效的 \(AppUpdateConstants.appBundleName)。"
        case .invalidBundleIdentifier(let actual):
            return "更新包 Bundle ID 不匹配（\(actual ?? "nil")），已中止安装。"
        case .codeSignatureInvalid(let detail):
            return "更新包代码签名验证失败：\(detail)"
        case .signingTransitionRejected(let reason):
            return "拒绝不安全的签名迁移：\(reason)"
        case .currentBundleNotReplaceable(let path):
            return "当前运行路径不支持自动覆盖更新：\(path)"
        case .installScriptWriteFailed(let detail):
            return "写入原子替换脚本失败：\(detail)"
        case .adminAuthorizationCancelled:
            return "已取消管理员授权，本次更新未执行。"
        case .adminInstallFailed(let detail):
            return "提权安装更新失败：\(detail)"
        }
    }
}

public enum AppSigningKind: Equatable, Sendable {
    case developerID(teamID: String)
    case localSelfSigned(authority: String)
    case adHoc
    case unsigned
}

public struct AppSigningIdentity: Equatable, Sendable {
    public let kind: AppSigningKind
    public let teamIdentifier: String?
    public let authorities: [String]
    public let cdHash: String?

    public init(kind: AppSigningKind, teamIdentifier: String?, authorities: [String], cdHash: String?) {
        self.kind = kind
        self.teamIdentifier = teamIdentifier
        self.authorities = authorities
        self.cdHash = cdHash
    }

    public var displayLabel: String {
        switch kind {
        case .developerID(let teamID):
            return "Developer ID (\(teamID))"
        case .localSelfSigned(let authority):
            return "Local Cert (\(authority))"
        case .adHoc:
            return "Ad-Hoc"
        case .unsigned:
            return "Unsigned"
        }
    }
}

public enum UpdateSigningTransition: Equatable, Sendable {
    case allowed
    case rejected(reason: String)
}

/// Fail-closed atomic executable script writer inside a private `0700` staging directory.
public enum AppUpdateSecureFileWriter {
    public static func writeExecutableScript(_ content: String, to destinationURL: URL) throws {
        let fm = FileManager.default
        let dir = destinationURL.deletingLastPathComponent()
        let tempURL = dir.appendingPathComponent(".tmp-script-\(UUID().uuidString).sh")
        guard let data = content.data(using: .utf8) else {
            throw UpdateInstallError.installScriptWriteFailed("UTF-8 encoding failed")
        }
        do {
            try data.write(to: tempURL, options: [.withoutOverwriting])
            try fm.setAttributes([.posixPermissions: 0o700], ofItemAtPath: tempURL.path)
            if fm.fileExists(atPath: destinationURL.path) {
                let attrs = try fm.attributesOfItem(atPath: destinationURL.path)
                if (attrs[.type] as? FileAttributeType) == .typeSymbolicLink {
                    try? fm.removeItem(at: tempURL)
                    throw UpdateInstallError.installScriptWriteFailed("refusing to overwrite symlink")
                }
                _ = try fm.replaceItemAt(destinationURL, withItemAt: tempURL)
            } else {
                try fm.moveItem(at: tempURL, to: destinationURL)
            }
            try fm.setAttributes([.posixPermissions: 0o700], ofItemAtPath: destinationURL.path)
        } catch let err as UpdateInstallError {
            throw err
        } catch {
            try? fm.removeItem(at: tempURL)
            throw UpdateInstallError.installScriptWriteFailed(error.localizedDescription)
        }
    }
}

public extension String {
    var nilIfEmpty: String? {
        let trimmed = trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }
}
