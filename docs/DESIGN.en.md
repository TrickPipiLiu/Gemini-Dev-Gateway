# Gemini Dev Gateway (GDG) Architecture Design (v1.9)

[简体中文](../DESIGN.md) | **English**

- **Project**: `gemini-dev-gateway` (Daemon binary: `gdg`, macOS App: `Gemini Dev Gateway.app`)
- **Version**: `v1.9` (Aligned with v0.9.0: UDS `POST /v1/limits` comment-preserving atomic writes, disabled-profile `ExtraPaths` missing-binary preview with 60s TTL, modular `<400`-line `PopoverView` with pinned Kill Switch/Footer, and `GDGMenuBarCore/GatewayStateReconciler` state-machine hardening; v0.8.0 spec in `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md`)
- **Target Platform**: macOS 13.0+ (Apple Silicon & Intel)
- **Core Purpose**: A local MCP Policy-Gateway Bridge (`127.0.0.1:8770/mcp`, plus `gdg proxy-stdio` for standard stdio MCP clients) that combines zero-prompt routine development workflows, native human approval cards for high-risk or remote-mutating actions, full host toolchain access, and a deterministic Go security kernel.

## 1. Architecture Overview

GDG separates **data-plane MCP execution** (`127.0.0.1:8770/mcp`) from **local control-plane management** (`~/.local/run/gdg.sock`, `0600` Unix Domain Socket). Standard stdio MCP clients (Antigravity, Claude Desktop, Cursor, Gemini CLI) connect via `gdg proxy-stdio`, transparently forwarding JSON-RPC to the single running daemon so all clients share one policy engine, background job manager, per-repo write mutex, live audit stream, and menu bar Kill Switch.

```mermaid
flowchart TB
    subgraph Client["Clients"]
        GM["Gemini for Mac (Streamable HTTP)"]
        STDIO["Stdio MCP Clients via gdg proxy-stdio"]
        MB["SwiftUI Menu Bar Companion (GDGMenuBar)"]
    end

    subgraph Transport["Ingress & Observability (127.0.0.1:8770)"]
        SEC["Host Allowlist + Origin Hard-Deny + Constant-Time Bearer Auth + MCPStats"]
        ROT["Dual-Lane MCP Router (Lane A / Lane B)"]
    end

    subgraph PDP["Policy Decision Point (PDP)"]
        MODE["Global Mode Gate (AUTO_DEV / REVIEW_ALL / READ_ONLY / TURBO)"]
        HD["Kernel Hard-Deny (AST / Wrapper Unwrap / Nested -c / All rm / Secrets)"]
        AST["Strict Bash AST Allowlist (mvdan.cc/sh) + realpath Normalization"]
        RULE["Rule Evaluator (policy.yaml + Fail-Closed Defaults)"]
    end

    subgraph PEP["Policy Enforcement Point (PEP)"]
        EXEC["Direct execve Runner + Per-Repo LockRepo Mutex"]
        BG["Background Job Manager (PGID Isolation + Fixed Circular RingBuffer)"]
        REDACT["UTF-8 Rune-Safe Truncation (4 KB + 12 KB) + Secret Redaction"]
    end

    subgraph Obs["Audit & State (0700/0600)"]
        LOG["Rotating audit.jsonl + Private Spill Logs"]
    end

    GM --> SEC --> ROT
    STDIO -->|"POST /mcp (no Origin)"| SEC
    MB -->|"Unix Socket (~/.local/run/gdg.sock, 0600)"| MODE
    ROT -->|"Lane A (destructiveHint=false)"| MODE
    ROT -->|"Lane B (destructiveHint=true, after native approval)"| MODE
    MODE -->|"READ_ONLY blocks writes & Lane B"| HD
    HD -->|"HARD_DENY"| LOG
    HD -->|"Lane B passes kernel red lines"| EXEC
    HD -->|"Lane A continues allowlist checks"| AST --> RULE
    RULE -->|"AUTO_ALLOW"| EXEC
    RULE -->|"ESCALATION_REQUIRED"| ROT
    RULE -->|"HARD_DENY"| LOG
    EXEC --> BG
    EXEC --> REDACT --> GM
    EXEC --> LOG
```

## 2. Dual-Lane MCP Tool Contract

GDG exposes **8 orthogonal MCP tools** locked by `TestMCPToolCatalogAndAnnotations` in `internal/mcpserver/server_test.go`:

| Tool | Lane | `destructiveHint` | Purpose & Enforcement |
| :--- | :--- | :--- | :--- |
| `gateway_status` | Meta | `false` (`readOnlyHint: true`) | Returns active mode (`TURBO` / `AUTO_DEV` / `REVIEW_ALL` / `READ_ONLY`), workspaces, active background job count, client-specific `effective_sync_wait_sec`, generation-cached bare `missing_bins`, audit log path, and recent blocked events. |
| `dev_exec` | Lane A | `false` | Direct `execve` inside `workspaces`. In `AUTO_DEV`, requires allowlisted binaries (`workspace_paths_only`, `leading_value_flags`, `deny_flags`, `hard_deny_paths`); in `TURBO`, auto-allows non-allowlisted and workspace-relative executables (resolved against `cwd` via `resolveExecutable`) after `CheckHardDenyCommand` + Git remote/deny-flag guards. Runs under Managed-From-Birth tracking and auto-detaches into the `task` pool after `client_sync_wait_sec`. |
| `dev_shell_safe` | Lane A | `false` | Primary zero-prompt shell tool inside `workspaces`. In `AUTO_DEV`, enforces a strict `mvdan.cc/sh/v3` AST node allowlist (`\|`, `&&`, `\|\|`); in `TURBO`, switches to `CheckHardDenyScript` + `InspectShellGitCalls`, allowing heredocs/Python/complex workspace scripts silently while still hard-denying kernel red lines and escalating remote Git actions to `elevated_git_remote`. Auto-detaches cleanly after `client_sync_wait_sec`. |
| `dev_git` | Lane A | `false` | Safe local/sync Git operations (`status`, `diff`, `log`, `show`, `add`, `commit`, `fetch`, `pull`, `branch`, `checkout`, `switch`, `stash`); remains purely synchronous (never holds `LockRepo` across background goroutines), blocks `-c`/`-C`/`--upload-pack`, serializes mutating actions via `LockRepo`, and injects `GIT_TERMINAL_PROMPT=0` + `BatchMode=yes`. |
| `dev_fs_edit` | Lane A | `false` | Read (full, ranged, or `batch_read` up to 10 items / 256 KB total), atomic write (`fsync` + `os.Rename`), or unique-match patch (`patch`, `multi_patch`, or cross-file atomic `batch_patch` up to 10 files / 40 edits / 10 MB original & updated total with canonical deduplication, sorted `LockRepos`, two-phase staging, and rollback) strictly inside `workspaces`; `Path` is `omitempty` with strict mutual exclusion, `os.Lstat` symlink defense, and `hard_deny_paths` enforcement. |
| `dev_bg` | Lane A | `false` | Manages dual-pool background `service` (default max 5, 2h idle TTL) and auto-detached `task` jobs (default max 8, hard `timeout_sec` deadline) via `start` (mutually exclusive `bin` or AST-checked `script`; rejects negative `timeout_sec`), `wait` (clamped to client soft-wait cap, omits duplicate `BGLogs` when `Result != nil`), `logs`, `status`, `stop`, and `list` with `Setpgid: true` isolation, creation-time secret redaction (`<=160`-rune `display_cmd`), and 16 KB byte-capped `LogsWithResult`. |
| `elevated_exec` | Lane B | `true` | Fallback high-risk command execution after native human approval card (invoked only after Lane A returns `ESCALATION_REQUIRED`); enforces `READ_ONLY` lock and hardened kernel hard-deny AST checks (blocks `sudo`, all out-of-workspace `rm`, `env`/`command`/`nohup`/`xargs` wrappers, recursive static `sh`/`bash`/`zsh`/`dash`/`ksh -c`, dynamic `-c` fail-closed, glued short-flag paths, and secret assignments). Supports soft-wait auto-detach with `lane: "B"` terminal audit and zero second prompt on `dev_bg(wait)`. |
| `elevated_git_remote` | Lane B | `true` | Remote-mutating or history-rewriting Git actions (`push`, `reset`, `rebase`, `clean`, `tag`, `cherry-pick`) serialized via `LockRepo` after native human approval card. |

## 3. Local UDS Control Plane (`~/.local/run/gdg.sock`, `0600`)

Never exposed over HTTP; consumed exclusively by `Gemini Dev Gateway.app` via `UnixSocketClient.swift`:

- `GET /v1/status`: Returns `version`, `exe_path`, `binary_sha256`, `mode`, `pid`, `uptime_sec`, `policy_path`, `audit_log_path`, `workspaces`, `active_bg_jobs`, `bg_jobs`, `recent_events`, task-limit settings (`sync_wait_sec`, `gemini_sync_wait_sec`, `max_detached_tasks`, `max_timeout_sec`), cached `missing_bins` (60s TTL; includes declared `ExtraPaths` when previewing disabled profiles), plus real MCP ingress telemetry (`mcp_total_requests`, `mcp_rejected_requests`, `last_mcp_request_at`, `last_mcp_reject_reason`).
- `POST /v1/mode`: Atomically switches `AUTO_DEV` / `REVIEW_ALL` / `READ_ONLY` / `TURBO` in memory and persists `mode:` back to `policy.yaml` via `UpdateMode`.
- `POST /v1/workspaces`: Adds or removes a workspace directory via comment-preserving `yaml.v3` AST atomic write (`Parse` validation + temp `fsync` + `0600` + `os.Rename`). Strictly rejects `/`, `~`, `/System`, `/Library`, `/etc`, `/var`, `/usr`, `/bin`, `/sbin`, non-directories, and `hard_deny_paths`.
- `GET/POST /v1/profiles`: Lists curated stack profiles (`go`, `rust`, `swift`, `node`, `dotnet`, `python`, `readonly_cli`) and enables/disables them with audited mutations.
- `POST /v1/limits`: Atomically updates `limits.client_sync_wait_sec.gemini-mac` and `limits.max_detached_tasks` in `policy.yaml` (preserving comments, `Parse` validation, `0600` temp-file `fsync` + rename), distinguishing `400 Bad Request` (`ErrInvalidLimits`) from `500 Internal Server Error` (disk persistence failure) with control-plane audit logging.
- `GET /v1/audit?limit=&decision=&client=&q=`: Queries the in-memory audit ring for recent events filtered by decision, client tag, and keyword.
- `POST /v1/bg/stop`: Terminates an individual background job process group (`-pgid`).
- `GET /v1/bg/logs?job_id=...&tail=...`: Streams tail lines from a background job's circular ring buffer for the menu bar log drawer.
- `POST /v1/kill-all`: Immediately locks mode to `READ_ONLY` and stops all active background jobs.

## 4. Security Kernel & Trust Boundary

- **HTTP / Anti-CSRF Defense & Ingress Observability**: Binds strictly to `127.0.0.1:8770`, validates `Host`, hard-denies any request carrying an `Origin` header, supports constant-time Bearer token auth (`subtle.ConstantTimeCompare`), bounds request bodies with `http.MaxBytesReader`, and records atomic `MCPStats` plus sanitized rejection logs (never logging `Authorization` values).
- **Fail-Closed Defaults**: Empty `workspaces` blocks all workspace operations; binary rules with neither `allow_all_subcommands: true` nor non-empty `subcommands`/`allowed_scripts` fail validation. Repository-level `.gdg.yaml` / `trusted_repo_overrides` is **not yet implemented** (Future Roadmap; legacy YAML entries emit a `[warn]` log and are ignored).
- **UTF-8 Safe Truncation & Secret Redaction**: `truncateHeadTail` aligns prefix/suffix cuts on `utf8.RuneStart` boundaries so multi-byte CJK/Emoji output is never corrupted; both command output and every field written to `~/.local/state/gdg/audit.jsonl` (`0600`) pass through the secret redactor.
- **Explicit Trust Boundary**: GDG is an application-layer policy gateway, not an OS container sandbox. Auto-approved build/test toolchains and repository `.git/hooks` execute code inside the configured repository; only add trusted project folders under `workspaces`. In opt-in `TURBO` mode, shell/exec-level kernel hard-deny and remote Git guards remain enforced, while arbitrary interpreter bodies (e.g., Python/Node) execute with local user privileges. When `GDG_AUTH_TOKEN` is unset, `Host`/`Origin` checks stop browser CSRF/DNS Rebinding, but same-user local non-browser processes can still reach `127.0.0.1:8770/mcp` (configure `GDG_AUTH_TOKEN` and `--auth-token-env` when stricter local isolation is required).

## 5. Native macOS App & Distribution (`v0.9.0`)

- **Self-Contained `.app` Bundle**: `scripts/build-app.sh` (`BASE_VERSION=0.9.0` + `BASE_BUILD=6`) compiles Go (`-ldflags "-X main.Version=..."`) and SwiftUI (`swift build -c release`), embeds `GDGMenuBar`, `gdg`, `AppIcon.icns`, and `policy.example.yaml`, and signs inside-out (`gdg` -> `GDGMenuBar` -> `.app`). `scripts/build-dmg.sh` packages `dist/Gemini-Dev-Gateway.dmg` and accepts `--skip-build` for CI reuse.
- **Zero-Terminal Bootstrap, Exponential Backoff & SHA-256 Convergence**: On first launch, `DaemonBootstrapper` initializes `~/.config/gdg/policy.yaml` (`0600`), registers `com.local.gdg` (`LaunchAgent`), and syncs a regular-file copy of `gdg` to `~/.local/bin/gdg` (SHA-256 verified so Gemini for Mac's default Seatbelt sandbox can execute `gdg proxy-stdio` without full-disk permissions). `GatewayStore.startGateway()` probes `/v1/status` with bounded exponential backoff (`100ms → 200ms → 400ms → 800ms`) and serializes all control-plane mutations via a FIFO `enqueueMutation` chain. On upgrades, `GatewayStore` compares `exe_path` and `binary_sha256` against the bundled binary via `CryptoKit.SHA256` and smoothly reloads the daemon.
- **v0.6.0+ UI Highlights**: Dual-layer connectivity status strip (distinguishing daemon health from real MCP client traffic and rejected-request summaries), custom 18pt CoreGraphics monochrome template menu bar icon (`MenuBarIconRenderer.swift`, with Review dot, Read-Only lock, and Turbo lightning-bolt badges), adaptive top-anchored popover window sizing (`PopoverWindowSizer.swift` + `PopoverLayoutMetrics.swift` syncing measured SwiftUI heights and clamped scroll regions without top/bottom dead space), 4-mode semantic ambient Mode Card (`⌘1` Auto / `⌘2` Review / `⌘3` Read-Only / `⌘4` purple Turbo, with optional timed auto-restore for Review and Turbo), zero-YAML `NSOpenPanel` workspace management, filterable (`All`/`Alerts`) Accordion activity feed, inline background job log drawer, native Gemini for Mac Local MCP registration detection & one-click startup command copy banner, `SMAppService` Launch at Login, bilingual **中文 / EN** switcher, and one-click sanitized diagnostics report (including MCP request/rejection counters). Views are now split into `PopoverView`, `PopoverWindowSizer`, `WorkspacesTabView`, `ProfilesTabView`, `AuditSearchTabView`, `ClientsTabView`, `EventRowView`, and a standalone `SettingsWindowView`, with `NotificationManager` alerts and hot-reload failure warnings.
- **Native Self-Update Engine**: `AppUpdateChecker` / `AppUpdateDownloader` / `AppUpdateSecurity` / `AppUpdateModels` check GitHub Releases 5 seconds after launch and every 12 hours, download in the background, enforce SHA-256 + Bundle ID + `codesign --deep --strict` + a signing-transition downgrade guard, then atomically swap the bundle (with admin escalation and rollback). Release assets must be `Gemini-Dev-Gateway-v<ver>.zip` plus an exactly named `.zip.sha256`.
- **Multi-Client Config Detection**: `ClientConfigDetector` reports install/config status for Gemini for Mac, Cursor, Claude Desktop, and Antigravity/Gemini CLI, offers diff-preview + backup + atomic JSON writes for writable clients, and flags Gemini-native vs Antigravity duplicate-ID conflicts. `gdg proxy-stdio --client <tag>` attributes audit events per client.

## 6. v0.6.0 Control-Plane & Policy Increment

- **Persisted Runtime Mode**: `POST /v1/mode` and the Kill Switch write `mode:` back to `policy.yaml` (`fsync` + `0600` + atomic rename) and return `persisted` / `persist_error`; hot reload keeps the runtime override and logs conflicts.
- **`dev_fs_edit` v2**: Ranged reads (`start_line`, `end_line`, `line_numbers`; 10 MB cap, 256 KB inline output) and ordered `multi_patch` with up to 20 unique-match edits, retaining symlink defense, `Lstat` checks, and atomic writes.
- **Release Engineering**: `install.sh` one-line install, `scripts/release.sh` (`--bump` / `--check` / `--tag`), `docs/RELEASE_NOTES.md`, `docs/RELEASE_WORKFLOW.md`, and a tag-triggered `.github/workflows/release.yml` that verifies tag/version/release-notes/docs consistency before publishing the flat ZIP, DMG, and both SHA-256 files.

## 7. v0.8.0 Step-Budget & Soft-Wait Auto-Detach Increment

- **Managed-From-Birth Execution & Dual-Pool Isolation**: `BGManager.RunManagedTask` executes `dev_exec`, `dev_shell_safe`, and `elevated_exec` under independent `timeout_sec` deadlines, isolated from `dev_bg` long-lived `service` jobs (`max_bg_jobs: 5` vs `max_detached_tasks: 8`). Legacy `policy.yaml` configs automatically inherit `client_sync_wait_sec.gemini-mac: 15` (respecting explicit `0` overrides), while early `reqCtx.Done()` cancellation terminates in-flight jobs cleanly, `OnDetach → OnComplete` guarantees chronological audit ordering, `0600` spill logs capture oversized streams, and Kill Switch `StopAllActive` terminates both pools.
- **`dev_bg` Upgrade & Bounded Logs**: Adds `action="wait"` (clamped to client soft-wait cap; omits duplicate `BGLogs` on completed `task` jobs while keeping `status`/`logs` legacy fallback) and `action="start"` `script` support (gated by `EvaluateShellSafe`; rejects negative `timeout_sec`). `LogsWithResult` enforces `MaxInlineOutputBytes` (16 KB) across all `BGLogs` paths, and `BGJobInfo` redacts and summarizes commands (`<=160` runes) at creation time.
- **`dev_fs_edit` Batch Primitives & `gateway_status` Probing**: Adds `batch_read` (up to 10 items, 256 KB shared budget, whole-batch `HARD_DENY` on policy/symlink violations, full-path audit) and `batch_patch` (up to 10 files / 40 edits / 10 MB original & updated total caps, canonical deduplication, lexicographical `LockRepos`, two-phase `fsync` staging + rollback); `gateway_status` reports `effective_sync_wait_sec` and generation-cached bare `missing_bins`.
- **`GDGMenuBar` Companion Sync**: Adds `GDGMenuBarCore/BGJobMonitor.swift`, appends `--client gemini-mac` to `DaemonBootstrapper.geminiLocalMCPCommand`, filters transient `.task` exits from desktop notifications, and renders redacted `display_cmd` with `Service`/`Task` (orange for Lane B) badges in `PopoverView`.

## 8. v0.9.0 Menu Bar UX Hardening & Control-Plane Limits Increment

- **Control-Plane Limits & Missing-Binary Preview**: Extends `GET /v1/status` with task-limit settings and 60s TTL `missing_bins` (probing disabled Stack Profiles with their declared `ExtraPaths` via `runner.FindMissingBinsForCandidates`, while MCP `FindMissingAllowlistedBins` remains strictly bound to active `policy.ExtraPaths`); adds `POST /v1/limits` backed by `Store.UpdateTaskLimits` (`ErrInvalidLimits` -> `400`, disk I/O -> `500`).
- **Modular Popover & State-Machine Hardening**: Splits `PopoverView` into `<400` lines (`PopoverView`, `BackgroundJobsSectionView`, `PopoverBannersSectionView`, `PopoverModeAndWorkspacesView`, `PopoverActivityAndFooterView`) with pinned top header and pinned bottom Kill Switch/Footer protected by `PopoverLayoutMetrics.middleBodyMax`; adds `GDGMenuBarCore/GatewayStateReconciler.swift` (`GatewayErrorState` separating `connectionError` vs `actionError`, `BGLogSelectionState` reconciling exited jobs & gating stale 404 log writes, and `SequencedQueryGate`).
- **Settings & Accessibility Polish**: Wires `unreadAlertCount` to the top-right menu bar alert indicator; adds width-clamping `WrappingFlowLayout`, 250ms debounced & deduplicated `AuditSearchTabView`, multi-monitor host screen height reporting in `PopoverWindowSizer`, `⌘1`–`⌘4` settings shortcuts, bilingual desktop notifications, and `TimelineView` auto-restore countdowns (verified with 21/21 Swift unit tests & 7/7 Go `-race` packages).
