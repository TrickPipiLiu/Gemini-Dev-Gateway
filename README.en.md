# Gemini Dev Gateway (GDG)

[简体中文](README.md) | **English**

[![CI](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/TrickPipiLiu/Gemini-Dev-Gateway)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platform: macOS 13+](https://img.shields.io/badge/Platform-macOS%2013%2B-lightgrey.svg)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases)

A local macOS MCP policy-gateway bridge (`127.0.0.1:8770/mcp`) and native SwiftUI menu bar companion for **Gemini for Mac**. Routine development commands inside configured workspaces execute silently (`AUTO_ALLOW`), high-risk or remote-mutating actions trigger native human approval cards (`ESCALATION_REQUIRED`), and dangerous or secret-access operations are blocked by a deterministic Go security kernel (`HARD_DENY`).

## Key Features

- **Dual-Lane MCP Policy Gateway**: 8 orthogonal tools split cleanly across Lane A (`destructiveHint: false` for zero-prompt dev workflows) and Lane B (`destructiveHint: true` for native human approval cards).
- **Deterministic Security Kernel**:
  - `workspace_paths_only` boundary enforcement on read/search tools (`cat`, `ls`, `head`, `tail`, `wc`, `find`, `grep`, `rg`, `fd`) with pattern-position awareness for `grep`/`rg`.
  - Bash AST allowlist (`mvdan.cc/sh/v3`) for `dev_shell_safe` and kernel hard-deny AST checks for `elevated_exec` (blocks `sudo`, `rm -rf -- /`, glued short-flag paths, and secret assignments).
  - Symlink-safe atomic file editing (`os.Lstat`, 5 MB write cap), constant-time Bearer token auth, HTTP/UDS `MaxBytesReader`, and automatic secret redaction in both command output and `audit.jsonl`.
- **Native macOS Menu Bar App (`Gemini Dev Gateway.app`)**:
  - Self-contained `.app` bundle (embeds `GDGMenuBar`, `gdg` daemon, custom vector `AppIcon.icns`, and `policy.example.yaml`) distributed via a standard drag-to-Applications `.dmg`.
  - Zero-terminal first-launch bootstrap, native `SMAppService` Launch at Login toggle, SHA-256 automatic daemon upgrade convergence, and custom 18pt CoreGraphics monochrome template menu bar icon with state badges.
  - Zero-YAML workspace management (`+` native folder picker, reveal in Finder, hover remove) backed by comment-preserving atomic `policy.yaml` updates, semantic ambient Mode Card (`⌘1`/`⌘2`/`⌘3`), filterable (`All`/`Alerts`) Accordion activity feed, background job live tail logs drawer, read-only Gemini MCP config detection banner, bilingual **中文 / EN** switcher, two-step Kill Switch, and one-click sanitized diagnostics report.

## macOS Installation

### Option 1: One-Line Terminal Install (Recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
```

> Queries the latest Release, verifies URL allowlist / SHA-256 / Bundle ID / code signature, and installs atomically (`/Applications` with fallback to `~/Applications`). Append `-s -- --sign-identity "Your Certificate Name"` to re-sign with a local certificate.

### Option 2: DMG Installer

1. Download from [Releases](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases) (or build locally via `make dmg`) `Gemini-Dev-Gateway.dmg`.
2. Open the DMG and drag **Gemini Dev Gateway.app** into **Applications**.
3. Launch **Gemini Dev Gateway** from `/Applications`. On first launch it automatically:
   - Initializes `~/.config/gdg/policy.yaml` from the bundled template if missing.
   - Registers and starts the embedded `gdg` daemon as a user `LaunchAgent` (`com.local.gdg`).
   - Syncs a real binary copy of `gdg` to `~/.local/bin/gdg` (SHA-256 converged, directly allowlisted by Gemini for Mac's default Seatbelt sandbox).
4. Add your trusted project directories via the menu bar `+` folder picker (or edit `workspaces:` in `~/.config/gdg/policy.yaml`; fail-closed by default).

> **Gatekeeper note (unsigned / ad-hoc builds)**: If macOS blocks a downloaded unsigned DMG/app with a Gatekeeper warning, clear the quarantine attribute before opening:
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
> ```

### Option 3: Build & Install Locally from Source

```bash
make install
```

For formal signed releases (with Apple Developer ID + Hardened Runtime + Timestamp):

```bash
GDG_VERSION=0.6.0 GDG_BUILD=1 CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" bash scripts/build-dmg.sh
```

### Option 4: Headless CLI-Only LaunchAgent (No Menu Bar App)

```bash
bash scripts/install-launchd.sh
```

You can also initialize `~/.config/gdg/policy.yaml` from any directory using the embedded template (`//go:embed`):

```bash
gdg --init-config
```

## Connecting MCP Clients

### Option 1: Gemini for Mac (Recommended: Native Local MCP Direct Tools)

Modern Gemini for Mac (`1.153.4+` with Direct Local MCP Tools enabled) requires a one-time UI registration so all 8 tool schemas are persisted in Gemini's local SwiftData store:

1. Click **Copy Command** on the **Gemini Dev Gateway** menu bar banner (or Gear menu → **Copy Gemini Local MCP Command**) to copy the resolved command for your user:
   ```text
   /Users/<your-username>/.local/bin/gdg proxy-stdio
   ```
2. Open **Gemini for Mac** → **Customize > Connected Apps** (or `⌘,` **Settings > Connected Apps**) → **Add custom app** → **Local MCP** tab:
   - **Name**: `GDG` (if you also keep a `"gdg"` entry in global `~/.gemini/config/mcp_config.json` for other tools, name this `GDG-Mac` so their internal IDs do not collide)
   - **Description**: `Gemini Dev Gateway local dev policy gateway`
   - **Command**: Paste `/Users/<your-username>/.local/bin/gdg proxy-stdio`
   - **Sandbox**: Default works out of the box (`~/.local` and loopback networking are allowlisted by default; full file access is not required)
3. Click **Next** → verify **8 available functions** are listed → click **Connect**.
4. Start a **new conversation** in **Task Mode** or mention **`@GDG`** (or `@GDG-Mac`) in your prompt.

### Option 2: Standard stdio MCP Clients (Antigravity / Claude Desktop / Cursor / Gemini CLI)

Use the `gdg proxy-stdio` subcommand to bridge any stdio MCP client to the single running `127.0.0.1:8770/mcp` daemon, sharing the same policy engine, background jobs, live audit stream, and menu bar Kill Switch:

```json
{
  "mcpServers": {
    "gdg": {
      "command": "/Users/<your-username>/.local/bin/gdg",
      "args": ["proxy-stdio"]
    }
  }
}
```

> **Coexistence note**: Gemini for Mac also reads `~/.gemini/config/mcp_config.json` at startup and overwrites same-named IDs with an uncached tool list. When running both Gemini for Mac and Antigravity on the same Mac, either register as `GDG-Mac` in Gemini for Mac UI or scope Antigravity's config under a dedicated plugin (`~/.gemini/config/plugins/gdg/mcp_config.json`).

When Bearer token authentication is enabled, pass `["proxy-stdio", "--auth-token-env", "GDG_AUTH_TOKEN"]`.

## Security & Trust Model

- **Workspace Trust Boundary**: Auto-approved build/test toolchains (`go test`, `npm`/`pnpm` scripts, `swift build`, `dotnet test`) and repository `.git/hooks` execute code inside the repository. Only add trusted project directories under `workspaces:` in `~/.config/gdg/policy.yaml` — never add your entire home directory (`~`) or untrusted download folders.
- **Same-User Loopback Boundary**: When `GDG_AUTH_TOKEN` is unset, `Host`/`Origin` checks block browser CSRF and DNS Rebinding, but other non-browser processes running as the same local user can still reach `127.0.0.1:8770/mcp` (see [docs/SECURITY.en.md](docs/SECURITY.en.md) for details).
- **Fail-Closed Defaults**: Empty `workspaces` blocks all workspace operations until configured; secrets (`~/.ssh/**`, `~/.aws/**`, `.env*`, private keys) are hard-denied across both lanes and automatically redacted from command output and `audit.jsonl`.

## Development & Verification

```bash
make vet
make test
make swift
```

Regenerate the vector macOS app icon (`AppIcon.icns` + `AppIcon.png`):

```bash
swift scripts/generate-icon.swift macos/GDGMenuBar/Resources
```

See [Architecture Design (EN)](docs/DESIGN.en.md) ([简体中文](DESIGN.md)) for the full architecture specification, [docs/REMEDIATION_PLAN.md](docs/REMEDIATION_PLAN.md) for the security & engineering audit log, [docs/UI_OPTIMIZATION_PLAN.md](docs/UI_OPTIMIZATION_PLAN.md) for the v0.4.0 UI/UX specification, [docs/V050_REMEDIATION_PLAN.md](docs/V050_REMEDIATION_PLAN.md) for the v0.5.0 post-launch remediation plan, and [docs/RFC_V060_EVOLUTION.md](docs/RFC_V060_EVOLUTION.md) for the v0.6.0 product review & architecture evolution RFC.

## Community & Governance

- [CHANGELOG.md](CHANGELOG.md) — Release history
- [docs/RELEASE_NOTES.md](docs/RELEASE_NOTES.md) — Release notes for the current version
- [docs/RELEASE_WORKFLOW.md](docs/RELEASE_WORKFLOW.md) — Development, commit, and standardized release workflow
- [Contributing (EN)](docs/CONTRIBUTING.en.md) ([简体中文](CONTRIBUTING.md)) — Development setup and security invariants
- [Security Policy (EN)](docs/SECURITY.en.md) ([简体中文](SECURITY.md)) — Threat model and vulnerability disclosure policy
- [LICENSE](LICENSE) — MIT License

## Uninstall

```bash
bash scripts/uninstall.sh          # Preserves ~/.config/gdg/policy.yaml
bash scripts/uninstall.sh --purge  # Removes config and logs as well
```
