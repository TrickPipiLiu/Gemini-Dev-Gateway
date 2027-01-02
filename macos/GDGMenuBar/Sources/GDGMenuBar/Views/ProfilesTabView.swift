import SwiftUI

struct ProfilesTabView: View {
    @ObservedObject var store: GatewayStore
    let l10n: L10n

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                Text(l10n.profilesHeaderDesc)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)

                if let err = store.profileError {
                    HStack(spacing: 6) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .foregroundStyle(.red)
                        Text(err)
                            .font(.caption)
                            .foregroundStyle(.red)
                        Spacer()
                    }
                    .padding(8)
                    .background(Color.red.opacity(0.08), in: RoundedRectangle(cornerRadius: 8))
                }

                LazyVStack(spacing: 10) {
                    ForEach(store.profiles) { profile in
                        ProfileCardView(
                            profile: profile,
                            missingBins: store.missingBins,
                            l10n: l10n,
                            disabled: !store.connected || store.isMutatingProfile,
                            onToggle: { enabled in
                                store.setProfileEnabled(id: profile.id, enabled: enabled)
                            }
                        )
                    }
                }
            }
            .padding(16)
        }
        .onAppear {
            store.fetchProfiles()
        }
    }
}

private struct ProfileCardView: View {
    let profile: ProfileStatusDTO
    let missingBins: Set<String>
    let l10n: L10n
    let disabled: Bool
    let onToggle: (Bool) -> Void

    private var riskColor: Color {
        switch profile.risk_level {
        case "LOW": return .green
        case "TRUSTED_REPO": return .orange
        default: return .blue
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Text(profile.name)
                    .font(.subheadline.weight(.semibold))

                Text(profile.risk_level)
                    .font(.system(size: 9, weight: .bold, design: .monospaced))
                    .foregroundStyle(riskColor)
                    .padding(.horizontal, 5)
                    .padding(.vertical, 2)
                    .background(riskColor.opacity(0.12), in: Capsule())

                Spacer()

                Toggle("", isOn: Binding(
                    get: { profile.enabled },
                    set: { onToggle($0) }
                ))
                .toggleStyle(.switch)
                .labelsHidden()
                .controlSize(.small)
                .disabled(disabled)
            }

            Text(profile.description)
                .font(.caption)
                .foregroundStyle(.secondary)

            WrappingFlowLayout(spacing: 5, lineSpacing: 5) {
                ForEach(profile.binaries, id: \.self) { bin in
                    let isMissing = missingBins.contains(bin)
                    HStack(spacing: 3) {
                        if isMissing {
                            Image(systemName: "exclamationmark.circle")
                                .font(.system(size: 9))
                                .foregroundStyle(.orange)
                        }
                        Text(bin)
                            .font(.system(size: 10, design: .monospaced))
                            .foregroundStyle(isMissing ? .secondary : .primary)
                    }
                    .padding(.horizontal, 5)
                    .padding(.vertical, 1.5)
                    .background(
                        isMissing ? Color.orange.opacity(0.08) : Color.primary.opacity(0.07),
                        in: RoundedRectangle(cornerRadius: 4)
                    )
                    .overlay(
                        RoundedRectangle(cornerRadius: 4)
                            .strokeBorder(
                                isMissing ? Color.orange.opacity(0.35) : Color.clear,
                                style: StrokeStyle(lineWidth: 0.8, dash: [2.5, 2])
                            )
                    )
                    .help(isMissing ? l10n.missingBinTooltip(bin) : bin)
                }
            }

            if !profile.excluded.isEmpty {
                HStack(spacing: 4) {
                    Image(systemName: "shield.lefthalf.filled")
                        .font(.caption2)
                        .foregroundStyle(.orange)
                    Text("\(l10n.excludedLabel): \(profile.excluded.joined(separator: ", "))")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                }
            }

            if let extras = profile.extra_paths, !extras.isEmpty {
                HStack(spacing: 4) {
                    Image(systemName: "folder.badge.gearshape")
                        .font(.caption2)
                        .foregroundStyle(.secondary)
                    Text("\(l10n.extraPathsLabel): \(extras.joined(separator: ", "))")
                        .font(.caption2.monospaced())
                        .foregroundStyle(.tertiary)
                }
            }
        }
        .padding(12)
        .background(Color.primary.opacity(profile.enabled ? 0.05 : 0.03), in: RoundedRectangle(cornerRadius: 9))
        .overlay(
            RoundedRectangle(cornerRadius: 9)
                .strokeBorder(profile.enabled ? riskColor.opacity(0.28) : Color.primary.opacity(0.08), lineWidth: 1)
        )
    }
}
