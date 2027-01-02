# Gemini Dev Gateway (GDG)

[简体中文](README.md) | **English**

[![CI](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/TrickPipiLiu/Gemini-Dev-Gateway)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platform: macOS 13+](https://img.shields.io/badge/Platform-macOS%2013%2B-lightgrey.svg)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases)

A local macOS MCP policy-gateway bridge (`127.0.0.1:8770/mcp`) and native SwiftUI menu bar companion for **Gemini for Mac**. Routine development commands inside configured workspaces execute silently (`AUTO_ALLOW`), high-risk or remote-mutating actions trigger native human approval cards (`ESCALATION_REQUIRED`), and dangerous or secret-access operations are blocked by a deterministic Go security kernel (`HARD_DENY`).

## Key Features

- **Dual-Lane MCP Policy Gateway & Turn Step-Budget Optimization (`v0.8.0`)**: 8 orthogonal tools split cleanly across Lane A (`destructiveHint: false` for zero-prompt dev workflows) and Lane B (`destructiveHint: true` for native human approval cards), backed by Managed-From-Birth soft-wait auto-detach (`client_sync_wait_sec: 15` by default for `gemini-mac` to eliminate 20s `StdioMCPClient` hard timeouts and non-idempotent replay risk), `dev_bg(wait/script)` with 16 KB byte-capped logs, `dev_fs_edit` atomic `batch_read`/`batch_patch`, and `gateway_status` missing-binary probing.
- **Deterministic Security Kernel**:
  - `workspace_paths_only` boundary enforcement on read/search tools (`cat`, `ls`, `head`, `tail`, `wc`, `find`, `grep`, `rg`, `fd`) with pattern-position awareness for `grep`/`rg`.
  - Strict Bash AST node allowlist (`mvdan.cc/sh/v3`) for `dev_shell_safe` in `AUTO_DEV` mode (switching to kernel hard-deny + remote Git escalation checks in `TURBO` mode), and kernel hard-deny AST checks for `elevated_exec` (blocks `sudo`, `rm -rf -- /`, glued short-flag paths, and secret assignments).
  - Symlink-safe atomic file editing (`os.Lstat`, 5 MB write cap), constant-time Bearer token auth, HTTP/UDS `MaxBytesReader`, and automatic secret redaction in both command output and `audit.jsonl`.
- **Native macOS Menu Bar App (`Gemini Dev Gateway.app`)**:
  - Self-contained `.app` bundle (embeds `GDGMenuBar`, `gdg` daemon, custom vector `AppIcon.icns`, and `policy.example.yaml`) distributed via a standard drag-to-Applications `.dmg`.
  - Zero-terminal first-launch bootstrap, native `SMAppService` Launch at Login toggle, SHA-256 automatic daemon upgrade convergence, and custom 18pt CoreGraphics monochrome template menu bar icon with state badges.
  - Zero-YAML workspace & task-limits management (`+` native folder picker, reveal in Finder, context-menu/hover remove, plus `v0.9.0` visual soft-wait & detached-task pool controls backed by comment-preserving atomic `policy.yaml` updates), pinned-header/footer adaptive top-anchored popover window sizing (multi-monitor screen height aware; guarantees the two-step Kill Switch never clips even under 13 concurrent jobs or compact screens), 4-mode semantic ambient Mode Card (**Auto** `⌘1` / **Review** `⌘2` / **Read-Only** `⌘3` / **Turbo** `⌘4` with `TimelineView` auto-restore timer), filterable (`All`/`Alerts`) Accordion activity feed with one-click jump to Audit Search, auto-refreshing background job live log drawer, top-right unread `HARD_DENY` menu bar alert dot, non-ephemeral online persistence error banner, missing-binary profile badges, bilingual **中文 / EN** UI & desktop notifications, and one-click sanitized diagnostics report.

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
GDG_VERSION=0.9.0 GDG_BUILD=6 CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" bash scripts/build-dmg.sh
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

### Prerequisites (All Clients)

Before connecting any MCP client, verify these two items:

1. **Gateway running & local binary synced**: Launch `/Applications/Gemini Dev Gateway.app` (or the headless LaunchAgent daemon) and verify it shows online in the menu bar (or run `curl -fsS http://127.0.0.1:8770/healthz` and confirm `ok`), with `~/.local/bin/gdg` automatically synced.
2. **At least one trusted workspace configured**: Click **`+`** in the menu bar to add your trusted project folder(s) (or add `workspaces:` in `~/.config/gdg/policy.yaml`). Empty workspaces remain fail-closed by default.

### Option 1: Gemini for Mac (Recommended: Native Local MCP Direct Tools)

Modern Gemini for Mac (`1.153.4+` with Direct Local MCP Tools enabled) requires a one-time UI registration so all 8 tool schemas are persisted in Gemini's local SwiftData store:

1. **Copy the startup command**:
   - **Recommended (with audit client attribution)**: Click **Gemini Dev Gateway** in the menu bar → Gear menu → **Open Settings… (`⌘,`)** → **Clients** → click **Copy Command** on the **Gemini for Mac** card:
     ```text
     /Users/<your-username>/.local/bin/gdg proxy-stdio --client gemini-mac
     ```
   - **Shortcut**: You can also click **Copy Command** on the menu bar onboarding banner (or Gear menu → **Copy Gemini Local MCP Command**) to copy the exact same `/Users/<your-username>/.local/bin/gdg proxy-stdio --client gemini-mac` command (with `gemini-mac` client attribution and 15s soft-wait auto-detach enabled out of the box).
   - > **Path requirement**: Always use the full absolute path `/Users/<your-username>/.local/bin/gdg` — **do not use `~`**, and **do not point into `/Applications/Gemini Dev Gateway.app/...`** (which contains spaces and sits outside `~/.local`). `~/.local` is allowlisted by default in Gemini for Mac's Seatbelt sandbox.
2. **Add Local MCP in Gemini for Mac**:
   Open **Gemini for Mac** → **Customize > Connected Apps** (or `⌘,` **Settings > Connected Apps**) → **Add custom app** → switch to the **Local MCP** tab and fill in:
   - **Name**: `GDG` (if you also keep a `"gdg"` entry in global `~/.gemini/config/mcp_config.json` for Antigravity / Gemini CLI, name this **`GDG-Mac`** so their internal IDs do not collide and overwrite cached tools)
   - **Description**: `Gemini Dev Gateway local dev policy gateway`
   - **Command**: Paste the absolute-path command from Step 1 (e.g., `/Users/<your-username>/.local/bin/gdg proxy-stdio --client gemini-mac`)
   - **Sandbox**: Keep the default (`~/.local` and loopback `127.0.0.1` are allowlisted by default; full file access is not required)
   - *(Optional: when Bearer token auth is enabled)* If `GDG_AUTH_TOKEN` is configured for the daemon, append `--auth-token-env GDG_AUTH_TOKEN` and provide that environment variable in the client.
3. **Verify all 8 functions and connect**:
   Click **Next**, confirm all **8 available functions** are listed, then click **Connect**:
   - Routine lane (zero-prompt): `gateway_status`, `dev_exec`, `dev_shell_safe`, `dev_git`, `dev_fs_edit`, `dev_bg`
   - Elevated lane (native approval card): `elevated_exec`, `elevated_git_remote`
4. **Verify in a new conversation**:
   Start a **new conversation** in Gemini for Mac (existing chats may not pick up newly connected tools), enable **Task Mode** or mention **`@GDG`** (or **`@GDG-Mac`**), and send:
   ```text
   @GDG check current gateway status
   ```
   Confirm it returns the active mode and workspaces, and that **Gemini Dev Gateway → Recent Activity** records the `gateway_status` call (attributed to `gemini-mac`).

### Option 2: Standard stdio MCP Clients (Cursor / Claude Desktop / Antigravity / Gemini CLI)

Use the `gdg proxy-stdio` subcommand to bridge any stdio MCP client to the single running `127.0.0.1:8770/mcp` daemon, sharing the same policy engine, background jobs, live audit stream, and menu bar Kill Switch:

- **One-click GUI setup (Recommended)**: Open **Settings (`⌘,`) → Clients** in the menu bar app to auto-detect installed clients, then click **Preview & Write** to inspect the full JSON diff, automatically create a `.bak` backup, and atomically write the config (with `--client <tag>` attribution).
- **Manual JSON setup**: Alternatively, merge this block into your client's MCP config file (replace `"antigravity"` with `"cursor"` or `"claude-desktop"` as appropriate):

```json
{
  "mcpServers": {
    "gdg": {
      "command": "/Users/<your-username>/.local/bin/gdg",
      "args": ["proxy-stdio", "--client", "antigravity"]
    }
  }
}
```

> **Coexistence note**: Gemini for Mac also reads `~/.gemini/config/mcp_config.json` at startup and overwrites same-named IDs with an uncached tool list. When running both Gemini for Mac and Antigravity on the same Mac, either register as `GDG-Mac` in Gemini for Mac UI or scope Antigravity's config under a dedicated plugin (`~/.gemini/config/plugins/gdg/mcp_config.json`).

When Bearer token authentication is enabled, pass `["proxy-stdio", "--client", "antigravity", "--auth-token-env", "GDG_AUTH_TOKEN"]`.

### Troubleshooting

- **Clicking "Next" fails or does not list 8 functions**: Confirm `Gemini Dev Gateway.app` is running (`curl -fsS http://127.0.0.1:8770/healthz` returns `ok`) and that the command uses the full absolute path `/Users/<your-username>/.local/bin/gdg` (no `~` and no spaces).
- **`@GDG` missing or tools appear empty after connecting**: Open a **new conversation**. If `~/.gemini/config/mcp_config.json` also registers `gdg`, rename the Gemini for Mac entry to `GDG-Mac` and remove any duplicate entry in **Connected Apps**.
- **Tool calls denied for workspace**: Click **`+`** in the menu bar to add your trusted project folder and verify the target path lies inside an allowed workspace.
- **Connection issues after upgrading/reinstalling GDG**: Reopen the menu bar app to automatically sync `~/.local/bin/gdg` and converge the daemon; if tool schemas changed, reconnect the entry in Gemini for Mac **Connected Apps** to refresh its local cache.

## Operating Modes

| Mode | Shortcut | Behavior & Guardrails |
| :--- | :---: | :--- |
| **Auto (`AUTO_DEV` · Default)** | `⌘1` | Allowlisted dev tools and safe shell pipelines run silently; non-allowlisted or high-risk commands escalate to native human approval cards. |
| **Review (`REVIEW_ALL`)** | `⌘2` | All mutating and execution commands escalate to native human approval cards; supports optional `15m` / `30m` / `1h` auto-restore back to Auto. |
| **Read-Only (`READ_ONLY`)** | `⌘3` | Locks all writes, background starts, and Lane B elevated commands; read-only queries only (also activated immediately by the Kill Switch). |
| **Turbo (`TURBO`)** | `⌘4` | Workspace commands and scripts (including `python3 - << 'EOF'` heredocs, loops, variables, and workspace-relative executables like `.venv/bin/python`) run silently via Lane A; **still enforces** workspace boundaries, kernel hard-deny rules (`sudo`, `rm -rf /`, out-of-workspace `rm`, `hard_deny_paths`), and Git remote/history-rewrite approval (`push`/`reset`/`rebase`/`clean`/`tag`/`cherry-pick` still escalate to `elevated_git_remote`). Displays a bottom-right lightning-bolt menu bar badge and supports optional `30m` / `1h` / `2h` auto-restore back to Auto. |

> **How to activate `v0.8.0+` Soft-Wait Auto-Detach, Batch FS Ops & Turbo Mode in Gemini for Mac**:
> 1. Upgrade via in-app **Check for Updates → Restart & Update** or `install.sh`, then relaunch **Gemini Dev Gateway.app** (automatically converges the daemon and syncs `~/.local/bin/gdg`).
> 2. `client_sync_wait_sec: 15` is enabled automatically for `gemini-mac` (preventing Gemini for Mac's 20s `StdioMCPClient` hard timeout and enabling `dev_bg(action="wait" | "start" script)`, `dev_fs_edit(op="batch_read" | "batch_patch")`, and `gateway_status` `missing_bins`); optionally switch to **Turbo** (`⌘4`) in the menu bar app when desired.
> 3. In Gemini for Mac **Customize > Connected Apps**, remove and re-add GDG once (using `/Users/<your-username>/.local/bin/gdg proxy-stdio --client gemini-mac`), then start a **new conversation** so Gemini refreshes its cached MCP tool schemas and descriptions.

## Security & Trust Model

- **Workspace Trust Boundary**: Auto-approved build/test toolchains (`go test`, `npm`/`pnpm` scripts, `swift build`, `dotnet test`) and repository `.git/hooks` execute code inside the repository. Only add trusted project directories under `workspaces:` in `~/.config/gdg/policy.yaml` — never add your entire home directory (`~`) or untrusted download folders.
- **Turbo Mode Boundary (`TURBO`)**: `TURBO` is strictly opt-in (default remains `AUTO_DEV`). While shell/argument-level kernel hard-deny checks, `hard_deny_paths` validation, remote Git escalation, and output/audit secret redaction remain enforced, arbitrary interpreter scripts (e.g., Python/Node) execute with the local macOS user's privileges and GDG cannot inspect runtime syscalls inside script bodies. Enable `TURBO` only in trusted workspaces and pair with the optional auto-restore timer or Kill Switch when needed.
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

See [Architecture Design (EN)](docs/DESIGN.en.md) ([简体中文](DESIGN.md)) for the full architecture specification, [docs/REMEDIATION_PLAN.md](docs/REMEDIATION_PLAN.md) for the security & engineering audit log, [docs/UI_OPTIMIZATION_PLAN.md](docs/UI_OPTIMIZATION_PLAN.md) for the v0.4.0 UI/UX specification, [docs/V050_REMEDIATION_PLAN.md](docs/V050_REMEDIATION_PLAN.md) for the v0.5.0 post-launch remediation plan, [docs/RFC_V060_EVOLUTION.md](docs/RFC_V060_EVOLUTION.md) for the v0.6.0 product review & architecture evolution RFC, and [docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md](docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md) for the v0.8.0 step-budget & soft-wait async handoff RFC.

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
