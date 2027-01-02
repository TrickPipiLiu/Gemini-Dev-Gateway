import SwiftUI
import AppKit
import GDGMenuBarCore

struct ClientsTabView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    @State private var statuses: [ClientConfigStatus] = []
    @State private var activePreview: ClientConfigDiffPreview?
    @State private var copiedClientID: String?
    @State private var statusBanner: (isError: Bool, message: String)?

    private var hasConflict: Bool {
        ClientConfigDetector.hasGeminiAntigravityConflict(statuses: statuses)
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Text(l10n.clientsHeaderDesc)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                    Button {
                        refreshDetection()
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.clockwise")
                            Text(l10n.refresh)
                        }
                        .font(.caption)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }

                if hasConflict {
                    HStack(alignment: .top, spacing: 8) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .foregroundStyle(.orange)
                            .padding(.top, 1)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(l10n.clientConflictTitle)
                                .font(.caption.weight(.semibold))
                                .foregroundStyle(.orange)
                            Text(l10n.clientConflictDesc)
                                .font(.caption2)
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        Spacer()
                    }
                    .padding(10)
                    .background(Color.orange.opacity(0.10), in: RoundedRectangle(cornerRadius: 8))
                    .overlay(
                        RoundedRectangle(cornerRadius: 8)
                            .strokeBorder(Color.orange.opacity(0.28), lineWidth: 1)
                    )
                }

                if let banner = statusBanner {
                    HStack(spacing: 6) {
                        Image(systemName: banner.isError ? "xmark.octagon.fill" : "checkmark.circle.fill")
                            .foregroundStyle(banner.isError ? .red : .green)
                        Text(banner.message)
                            .font(.caption)
                            .foregroundStyle(banner.isError ? .red : .primary)
                        Spacer()
                        Button {
                            statusBanner = nil
                        } label: {
                            Image(systemName: "xmark")
                                .font(.caption2)
                        }
                        .buttonStyle(.plain)
                    }
                    .padding(8)
                    .background((banner.isError ? Color.red : Color.green).opacity(0.10), in: RoundedRectangle(cornerRadius: 7))
                }

                ForEach(statuses) { item in
                    clientCard(item)
                }
            }
            .padding(16)
        }
        .onAppear {
            refreshDetection()
        }
        .sheet(item: $activePreview) { preview in
            diffPreviewSheet(preview)
        }
    }

    private func clientCard(_ item: ClientConfigStatus) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(item.kind.displayName)
                    .font(.subheadline.weight(.semibold))

                if item.configured {
                    badge(l10n.clientConfiguredBadge, color: .green)
                } else if item.installed {
                    badge(l10n.clientInstalledBadge, color: .blue)
                } else {
                    badge(l10n.clientNotDetectedBadge, color: .secondary)
                }

                if let tag = item.currentClientTag {
                    Text("--client \(tag)")
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .padding(.horizontal, 5)
                        .padding(.vertical, 1.5)
                        .background(Color.primary.opacity(0.06), in: Capsule())
                }

                Spacer()

                Button {
                    DaemonBootstrapper.syncLocalBinIfNeeded()
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(item.commandPreview, forType: .string)
                    copiedClientID = item.id
                    DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) {
                        if copiedClientID == item.id { copiedClientID = nil }
                    }
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: copiedClientID == item.id ? "checkmark" : "doc.on.doc")
                        Text(copiedClientID == item.id ? l10n.copied : l10n.copyCommand)
                    }
                    .font(.caption)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)

                if item.kind.supportsJSONWrite {
                    Button {
                        openDiffPreview(for: item.kind)
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "doc.text.magnifyingglass")
                            Text(item.configured ? l10n.clientUpdateConfig : l10n.clientPreviewAndWrite)
                        }
                        .font(.caption)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
                }
            }

            if let configURL = item.configURL {
                HStack(spacing: 6) {
                    Text(configURL.path)
                        .font(.system(size: 10, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .textSelection(.enabled)
                    if FileManager.default.fileExists(atPath: configURL.path) {
                        Button {
                            NSWorkspace.shared.activateFileViewerSelecting([configURL])
                        } label: {
                            Image(systemName: "arrow.up.forward.square")
                                .font(.caption2)
                        }
                        .buttonStyle(.plain)
                        .help(l10n.openInFinderHelp)
                    }
                }
            } else {
                Text(l10n.mcpNotConfiguredDesc)
                    .font(.caption2)
                    .foregroundStyle(.secondary)
            }

            Text(item.commandPreview)
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(.primary)
                .textSelection(.enabled)
                .padding(6)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 6))

            if item.kind == .geminiMac {
                HStack(alignment: .top, spacing: 5) {
                    Image(systemName: "info.circle")
                        .font(.caption2)
                        .foregroundStyle(.blue)
                        .padding(.top, 1)
                    Text(l10n.geminiSchemaRefreshTip)
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .padding(12)
        .background(Color.primary.opacity(0.03), in: RoundedRectangle(cornerRadius: 9))
        .overlay(
            RoundedRectangle(cornerRadius: 9)
                .strokeBorder(Color.primary.opacity(0.08), lineWidth: 1)
        )
    }

    private func badge(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.system(size: 10, weight: .semibold))
            .foregroundStyle(color)
            .padding(.horizontal, 6)
            .padding(.vertical, 1.5)
            .background(color.opacity(0.14), in: Capsule())
    }

    private func diffPreviewSheet(_ preview: ClientConfigDiffPreview) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text("\(l10n.clientDiffTitle) · \(preview.kind.displayName)")
                        .font(.headline)
                    Text(preview.configURL.path)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                }
                Spacer()
            }

            if !preview.willCreateFile {
                HStack(spacing: 6) {
                    Image(systemName: "externaldrive.badge.checkmark")
                        .foregroundStyle(.blue)
                    Text(l10n.clientBackupNotice(preview.backupURL.lastPathComponent))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                .padding(8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.blue.opacity(0.08), in: RoundedRectangle(cornerRadius: 7))
            }

            HStack(alignment: .top, spacing: 10) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(l10n.clientDiffBefore)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.secondary)
                    ScrollView {
                        Text(preview.beforeJSON.isEmpty ? l10n.clientDiffNewFile : preview.beforeJSON)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundStyle(preview.beforeJSON.isEmpty ? .tertiary : .secondary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .textSelection(.enabled)
                    }
                    .padding(8)
                    .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 7))
                }

                VStack(alignment: .leading, spacing: 4) {
                    Text(l10n.clientDiffAfter)
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(.green)
                    ScrollView {
                        Text(preview.afterJSON)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundStyle(.primary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .textSelection(.enabled)
                    }
                    .padding(8)
                    .background(Color.green.opacity(0.06), in: RoundedRectangle(cornerRadius: 7))
                    .overlay(
                        RoundedRectangle(cornerRadius: 7)
                            .strokeBorder(Color.green.opacity(0.25), lineWidth: 1)
                    )
                }
            }
            .frame(minHeight: 240)

            HStack {
                Spacer()
                Button(l10n.cancelTimer) {
                    activePreview = nil
                }
                .keyboardShortcut(.cancelAction)

                Button(l10n.clientConfirmWrite) {
                    applyPreview(preview)
                }
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(16)
        .frame(width: 680, height: 440)
    }

    private func refreshDetection() {
        DaemonBootstrapper.syncLocalBinIfNeeded()
        store.refreshMCPConfigState()
        statuses = ClientConfigDetector.detectAll(
            binaryPath: DaemonBootstrapper.localBinFile.path,
            geminiNativeConfigured: DaemonBootstrapper.hasGeminiMacNativeLocalMCPRegistration()
        )
    }

    private func openDiffPreview(for kind: MCPClientKind) {
        DaemonBootstrapper.syncLocalBinIfNeeded()
        do {
            activePreview = try ClientConfigDetector.buildDiffPreview(
                for: kind,
                binaryPath: DaemonBootstrapper.localBinFile.path
            )
        } catch {
            statusBanner = (true, error.localizedDescription)
        }
    }

    private func applyPreview(_ preview: ClientConfigDiffPreview) {
        do {
            let backup = try ClientConfigDetector.applyDiffPreview(preview)
            activePreview = nil
            refreshDetection()
            if let backup {
                statusBanner = (false, l10n.clientWriteSuccessWithBackup(preview.kind.displayName, backup.lastPathComponent))
            } else {
                statusBanner = (false, l10n.clientWriteSuccess(preview.kind.displayName))
            }
        } catch {
            activePreview = nil
            statusBanner = (true, error.localizedDescription)
        }
    }
}
