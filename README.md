# Gemini Dev Gateway (GDG)

A local macOS MCP policy-gateway bridge and native SwiftUI menu bar companion for **Gemini for Mac**. Routine development commands inside configured workspaces execute silently (`AUTO_ALLOW`), high-risk or remote-mutating actions trigger native human approval cards (`ESCALATION_REQUIRED`), and dangerous or secret-access operations are blocked by a kernel hard-deny layer (`HARD_DENY`).

## macOS Installation

### Option 1: DMG Installer (Recommended)

1. Build or download `dist/Gemini-Dev-Gateway.dmg` (`bash scripts/build-dmg.sh`).
2. Open the DMG and drag **Gemini Dev Gateway.app** into **Applications**.
3. Launch **Gemini Dev Gateway** from `/Applications`. On first launch it automatically:
   - Initializes `~/.config/gdg/policy.yaml` from the bundled template if missing.
   - Registers and starts the embedded `gdg` daemon as a user `LaunchAgent` (`com.local.gdg`).
4. Add your project directories under `workspaces:` in `~/.config/gdg/policy.yaml` (fail-closed by default).

> **Gatekeeper note (unsigned / ad-hoc builds)**: If macOS blocks a downloaded unsigned DMG/app with a Gatekeeper warning, clear the quarantine attribute before opening:
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
> ```

### Option 2: Build & Install Locally from Source

```bash
bash scripts/install-menubar.sh
```

For formal signed releases (with Apple Developer ID + Hardened Runtime + Timestamp):

```bash
GDG_VERSION=0.3.0 GDG_BUILD=100 CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" bash scripts/build-dmg.sh
```

## Security & Trust Model

- **Workspace Trust Boundary**: Auto-approved build/test toolchains (`go test`, `npm`/`pnpm` scripts, `swift build`, `dotnet test`) execute code inside the repository being built. Only add trusted project directories under `workspaces:` in `~/.config/gdg/policy.yaml` — never add your entire home directory (`~`) or untrusted download folders.
- **Fail-Closed Defaults**: Empty `workspaces` blocks all workspace operations until configured; secrets (`~/.ssh/**`, `~/.aws/**`, `.env*`, private keys) are hard-denied across both lanes and automatically redacted from command output and `audit.jsonl`.

## Uninstall

```bash
bash scripts/uninstall.sh          # Preserves ~/.config/gdg/policy.yaml
bash scripts/uninstall.sh --purge  # Removes config and logs as well
```
