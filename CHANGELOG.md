# Changelog

All notable changes to **Gemini Dev Gateway (GDG)** are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.4.0] - 2026-12-09

### Added
- **Zero-YAML Workspace Management**: UDS-only (`0600`) `POST /v1/workspaces` endpoint using comment-preserving `yaml.v3` AST atomic writes (`fsync` + `0600` + `os.Rename`), paired with a native `NSOpenPanel` folder picker, reveal-in-Finder, and hover-remove controls in the macOS menu bar app.
- **Custom Menu Bar Template Icon**: 18pt CoreGraphics vector monochrome shield + four-point star icon (`MenuBarIconRenderer.swift`) with automatic light/dark adaptation and offline / review / read-only badges.
- **Semantic Ambient Mode Card & Shortcuts**: Dynamic tinted mode card for `AUTO_DEV` / `REVIEW_ALL` / `READ_ONLY` with `⌘1` / `⌘2` / `⌘3` keyboard shortcuts.
- **Filterable Accordion Activity Feed**: `All` / `Alerts` filter pill with alert count badge, expandable event rows showing full command, `cwd`, `rule_id`, `reason`/`error`, `trace_id`, one-click copy, and `Open Full Log` for spilled output.
- **Background Job Live Logs Drawer**: UDS-only `GET /v1/bg/logs` endpoint with inline scrollable log tail drawer in the menu bar app.
- **Onboarding & Diagnostics**: Read-only `~/.gemini/config/mcp_config.json` detection banner, compact single-row footer with Settings menu, and one-click sanitized diagnostics report copy.

### Security
- Strict server-side validation on `POST /v1/workspaces` blocking `/`, `~`, `/System`, `/Library`, `/etc`, `/var`, `/usr`, `/bin`, `/sbin`, non-directories, and `hard_deny_paths`.

## [0.3.0] - 2026-12-09

### Added
- Self-contained `Gemini Dev Gateway.app` bundle (embedding `GDGMenuBar`, `gdg` daemon, custom vector `AppIcon.icns`, and `policy.example.yaml`) and drag-to-Applications `Gemini-Dev-Gateway.dmg` installer.
- Zero-terminal first-launch auto-bootstrap, native `SMAppService` Launch at Login toggle, and `CryptoKit.SHA256` automatic daemon upgrade convergence.
- Bilingual **中文 / EN** UI switcher and embedded `//go:embed` template for location-independent `gdg --init-config`.

### Security
- Enforced `workspace_paths_only` on read/search tools (`cat`, `ls`, `head`, `tail`, `wc`, `find`, `grep`, `rg`, `fd`) with `grep`/`rg` pattern-position awareness and `RecommendedTool: elevated_exec`.
- Hardened `CheckHardDenyScript` (`rm -rf -- /`, glued short-flag paths, variable assignments), `os.Lstat` + 5 MB cap in `dev_fs_edit`, constant-time Bearer auth + `MaxBytesReader`, and full-field secret redaction in `audit.jsonl`.
