import AppKit
import GDGMenuBarCore
import SwiftUI

struct PopoverUpdateBannerView: View {
    @ObservedObject var updater: AppUpdateChecker
    let activeBGJobs: Int
    let lang: AppLanguage
    let l10n: L10n

    var body: some View {
        switch updater.status {
        case .readyToRestart(let release):
            HStack(spacing: 8) {
                Image(systemName: "arrow.down.circle.fill")
                    .foregroundStyle(.green)
                    .font(.caption)
                Text(l10n.updateReadyBanner(release.version))
                    .font(.caption.weight(.medium))
                    .lineLimit(1)
                Spacer()
                Button(l10n.restartToUpdate) {
                    updater.installReadyUpdate(activeBGJobs: activeBGJobs, isChinese: lang == .zh)
                }
                .buttonStyle(.borderedProminent)
                .tint(.green)
                .controlSize(.mini)
            }
            .padding(8)
            .background(Color.green.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
            .overlay(
                RoundedRectangle(cornerRadius: 8)
                    .strokeBorder(Color.green.opacity(0.28), lineWidth: 1)
            )
        case .available(let release):
            HStack(spacing: 8) {
                Image(systemName: "sparkles")
                    .foregroundStyle(.blue)
                    .font(.caption)
                Text(l10n.updateAvailableBanner(release.version))
                    .font(.caption.weight(.medium))
                    .lineLimit(1)
                Spacer()
                if release.canAutoInstall {
                    Button(l10n.downloadUpdate) {
                        updater.downloadAndPrepare(release, silent: false)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.mini)
                } else {
                    Button(l10n.openReleases) {
                        updater.openReleasesPage(for: release)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.mini)
                }
            }
            .padding(8)
            .background(Color.blue.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
            .overlay(
                RoundedRectangle(cornerRadius: 8)
                    .strokeBorder(Color.blue.opacity(0.24), lineWidth: 1)
            )
        case .downloading(let release, let progress, false):
            HStack(spacing: 8) {
                ProgressView(value: progress)
                    .frame(width: 72)
                Text("v\(release.version) · \(Int(progress * 100))%")
                    .font(.caption2.monospacedDigit())
                    .foregroundStyle(.secondary)
                Spacer()
                Button(l10n.cancelTimer) {
                    updater.cancelDownload()
                }
                .buttonStyle(.link)
                .font(.caption2)
            }
            .padding(8)
            .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
        case .verifying(_, let stage, false):
            HStack(spacing: 6) {
                ProgressView()
                    .controlSize(.small)
                Text(stage == .checksum ? l10n.updateVerifyingChecksum : (stage == .extracting ? l10n.updateExtracting : l10n.updateVerifyingSig))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                Spacer()
            }
            .padding(8)
            .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
        default:
            EmptyView()
        }
    }
}

struct PopoverReloadErrorBannerView: View {
    let errorMessage: String
    let policyPath: String
    let l10n: L10n

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .top, spacing: 6) {
                Image(systemName: "exclamationmark.octagon.fill")
                    .font(.caption)
                    .foregroundStyle(.red)
                    .padding(.top, 1)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.reloadErrorTitle)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.red)
                    Text(errorMessage)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(3)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 2)
            }
            Button {
                NSWorkspace.shared.open(URL(fileURLWithPath: policyPath))
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "wrench.and.screwdriver")
                    Text(l10n.openPolicyFix)
                }
                .font(.caption2.weight(.medium))
            }
            .buttonStyle(.borderedProminent)
            .tint(.red)
            .controlSize(.mini)
        }
        .padding(9)
        .background(Color.red.opacity(0.09), in: RoundedRectangle(cornerRadius: 8))
        .overlay(
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(Color.red.opacity(0.28), lineWidth: 1)
        )
    }
}

struct PopoverOnlineErrorBannerView: View {
    let message: String
    let policyPath: String
    let l10n: L10n
    let onDismiss: () -> Void

    var body: some View {
        let isPersistIssue = message.localizedCaseInsensitiveContains("persist") || message.localizedCaseInsensitiveContains("policy")
        return VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .top, spacing: 6) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .font(.caption)
                    .foregroundStyle(.orange)
                    .padding(.top, 1)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.onlineErrorTitle)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.orange)
                    Text(message)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(3)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 2)
                Button(action: onDismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
                .help(l10n.dismiss)
            }
            if isPersistIssue {
                Button {
                    NSWorkspace.shared.open(URL(fileURLWithPath: policyPath))
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "doc.text")
                        Text(l10n.openPolicy)
                    }
                    .font(.caption2.weight(.medium))
                }
                .buttonStyle(.bordered)
                .controlSize(.mini)
            }
        }
        .padding(9)
        .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
        .overlay(
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(Color.orange.opacity(0.28), lineWidth: 1)
        )
    }
}

struct PopoverClientActivityStripView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    var body: some View {
        HStack(spacing: 6) {
            if let lastReq = store.lastMCPRequestAt {
                Circle()
                    .fill(Color.green)
                    .frame(width: 6, height: 6)
                Text(l10n.clientLastRequest(lastReq, total: store.mcpTotalRequests))
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            } else {
                Circle()
                    .fill(store.mcpRejectedRequests > 0 ? Color.orange : Color.yellow)
                    .frame(width: 6, height: 6)
                Text(store.mcpConfigured ? l10n.clientNeverConnectedConfigured : l10n.clientNeverConnectedUnconfigured)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
            }
            Spacer(minLength: 4)
            if store.mcpRejectedRequests > 0 {
                Text(l10n.clientRejectedSummary(count: store.mcpRejectedRequests, reason: store.lastMCPRejectReason))
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(.orange)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1.5)
                    .background(Color.orange.opacity(0.12), in: Capsule())
                    .lineLimit(1)
            }
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 5)
        .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 7))
    }
}

struct PopoverOfflineSectionView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    var body: some View {
        HStack(spacing: 8) {
            if let err = store.connectionError {
                Text(err)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 4)
            Button {
                store.startGateway()
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: store.isBootstrapping ? "hourglass" : "play.fill")
                    Text(store.isBootstrapping ? l10n.startingGateway : l10n.startGateway)
                }
                .font(.caption.weight(.medium))
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .disabled(store.isBootstrapping)
        }
    }
}

struct PopoverMCPOnboardingBannerView: View {
    let l10n: L10n
    let onDismiss: () -> Void
    let onCopyCommand: () -> Void
    let onCopyJSON: () -> Void

    @State private var copiedBanner: Bool = false
    @State private var copiedJSONBanner: Bool = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .top, spacing: 7) {
                Image(systemName: "link.badge.plus")
                    .font(.caption)
                    .foregroundStyle(.blue)
                    .padding(.top, 1)
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.mcpNotConfiguredTitle)
                        .font(.caption.weight(.semibold))
                    Text(l10n.mcpNotConfiguredDesc)
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                Spacer(minLength: 2)
                Button(action: onDismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
            }

            HStack(spacing: 6) {
                Button {
                    onCopyCommand()
                    copiedBanner = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        copiedBanner = false
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: copiedBanner ? "checkmark" : "terminal")
                        Text(copiedBanner ? l10n.copied : l10n.copyCommand)
                    }
                    .font(.caption2.weight(.medium))
                }
                .buttonStyle(.borderedProminent)
                .tint(.blue)
                .controlSize(.mini)

                Button {
                    onCopyJSON()
                    copiedJSONBanner = true
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        copiedJSONBanner = false
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: copiedJSONBanner ? "checkmark" : "doc.on.doc")
                        Text(copiedJSONBanner ? l10n.copied : l10n.copyJSON)
                    }
                    .font(.caption2)
                }
                .buttonStyle(.bordered)
                .controlSize(.mini)
            }
        }
        .padding(9)
        .background(Color.blue.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
        .overlay(
            RoundedRectangle(cornerRadius: 8)
                .strokeBorder(Color.blue.opacity(0.22), lineWidth: 1)
        )
    }
}
