# Gemini Dev Gateway (GDG) Architecture Design (v1.4)

[简体中文](../DESIGN.md) | **English**

- **Project**: `gemini-dev-gateway` (Daemon binary: `gdg`, macOS App: `Gemini Dev Gateway.app`)
- **Version**: `v1.4` (Aligned with v0.4.0: Zero-YAML workspace management, native macOS menu bar UI/UX upgrade, background live logs drawer, and P0/P1 security hardening)
- **Target Platform**: macOS 13.0+ (Apple Silicon & Intel)
- **Core Purpose**: A local MCP Policy-Gateway Bridge (`127.0.0.1:8770/mcp`) for **Gemini for Mac** that combines zero-prompt routine development workflows, native human approval cards for high-risk or remote-mutating actions, full host toolchain access, and a deterministic Go security kernel.

## 1. Architecture Overview

GDG separates **data-plane MCP execution** (`127.0.0.1:8770/mcp`) from **local control-plane management** (`~/.local/run/gdg.sock`, `0600` Unix Domain Socket).

```mermaid
flowchart TB
    subgraph Client["Clients"]
        GM["Gemini for Mac"]
        MB["SwiftUI Menu Bar Companion (GDGMenuBar)"]
    end

    subgraph Transport["Ingress & Anti-CSRF (127.0.0.1:8770)"]
        SEC["Host Allowlist + Origin Hard-Deny + Constant-Time Bearer Auth + MaxBytesReader"]
        ROT["Dual-Lane MCP Router (Lane A / Lane B)"]
    end

    subgraph PDP["Policy Decision Point (PDP)"]
        MODE["Global Mode Gate (AUTO_DEV / REVIEW_ALL / READ_ONLY)"]
        HD["Kernel Hard-Deny (AST / Secret Paths / sudo)"]
        AST["Strict Bash AST Allowlist (mvdan.cc/sh) + realpath Normalization"]
        RULE["Rule Evaluator (policy.yaml + Fail-Closed Defaults)"]
    end

    subgraph PEP["Policy Enforcement Point (PEP)"]
        EXEC["Direct execve Runner"]
        BG["Background Job Manager (PGID Isolation + 1 MB Ring Buffer)"]
        REDACT["Output Truncation (4 KB + 12 KB) + Secret Redaction"]
    end

    subgraph Obs["Audit & State (0700/0600)"]
        LOG["Rotating audit.jsonl + Private Spill Logs"]
    end

    GM --> SEC --> ROT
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
| `gateway_status` | Meta | `false` (`readOnlyHint: true`) | Returns active mode, workspaces, active background job count, audit log path, and recent blocked events. |
| `dev_exec` | Lane A | `false` | Direct `execve` inside `workspaces` for allowlisted dev binaries; enforces `workspace_paths_only` (with `grep`/`rg` pattern-position awareness), `leading_value_flags`, `deny_flags`, and `hard_deny_paths`. |
| `dev_shell_safe` | Lane A | `false` | Runs restricted shell pipelines/chains (`\|`, `&&`, `\|\|`) verified against a strict `mvdan.cc/sh/v3` AST node allowlist. |
| `dev_git` | Lane A | `false` | Safe local/sync Git operations (`status`, `diff`, `log`, `show`, `add`, `commit`, `fetch`, `pull`, `branch`, `checkout`, `switch`, `stash`); blocks `-c`/`-C`/`--upload-pack` and injects `GIT_TERMINAL_PROMPT=0` + `BatchMode=yes`. |
| `dev_fs_edit` | Lane A | `false` | Read, atomic write (`fsync` + `os.Rename`), or unique-match patch strictly inside `workspaces`; `os.Lstat` symlink defense, 5 MB cap, and `hard_deny_paths` enforcement. |
| `dev_bg` | Lane A | `false` | Manages background dev services (`start`, `logs`, `status`, `stop`, `list`) with `Setpgid: true` process-group isolation, 1 MB ring buffer, and exited-job GC. |
| `elevated_exec` | Lane B | `true` | High-risk command execution after native human approval card; still enforces `READ_ONLY` lock and kernel hard-deny AST checks (blocks `sudo`, `rm -rf -- /`, glued short-flag paths, secret assignments). |
| `elevated_git_remote` | Lane B | `true` | Remote-mutating or history-rewriting Git actions (`push`, `reset`, `rebase`, `clean`, `tag`, `cherry-pick`) after native human approval card. |

## 3. Local UDS Control Plane (`~/.local/run/gdg.sock`, `0600`)

Never exposed over HTTP; consumed exclusively by `Gemini Dev Gateway.app` via `UnixSocketClient.swift`:

- `GET /v1/status`: Returns `version`, `exe_path`, `binary_sha256`, `mode`, `pid`, `uptime_sec`, `policy_path`, `audit_log_path`, `workspaces`, `active_bg_jobs`, `bg_jobs`, and `recent_events`.
- `POST /v1/mode`: Atomically switches `AUTO_DEV` / `REVIEW_ALL` / `READ_ONLY` in memory and preserves the override across `fsnotify` disk hot-reloads.
- `POST /v1/workspaces`: Adds or removes a workspace directory via comment-preserving `yaml.v3` AST atomic write (`Parse` validation + temp `fsync` + `0600` + `os.Rename`). Strictly rejects `/`, `~`, `/System`, `/Library`, `/etc`, `/var`, `/usr`, `/bin`, `/sbin`, non-directories, and `hard_deny_paths`.
- `POST /v1/bg/stop`: Terminates an individual background job process group (`-pgid`).
- `GET /v1/bg/logs?job_id=...&tail=...`: Streams tail lines from a background job's ring buffer for the menu bar log drawer.
- `POST /v1/kill-all`: Immediately locks mode to `READ_ONLY` and stops all active background jobs.

## 4. Security Kernel & Trust Boundary

- **HTTP / Anti-CSRF Defense**: Binds strictly to `127.0.0.1:8770`, validates `Host`, hard-denies any request carrying an `Origin` header, supports constant-time Bearer token auth (`subtle.ConstantTimeCompare`), and bounds request bodies with `http.MaxBytesReader`.
- **Fail-Closed Defaults**: Empty `workspaces` blocks all workspace operations; binary rules with neither `allow_all_subcommands: true` nor non-empty `subcommands`/`allowed_scripts` fail validation.
- **Secret Redaction**: Both command output returned to the LLM and every field written to `~/.local/state/gdg/audit.jsonl` (`0600`) pass through the secret redactor (private keys, Bearer/JWT tokens, cloud API keys, DB password connection strings).
- **Explicit Trust Boundary**: GDG is an application-layer policy gateway, not an OS container sandbox. Auto-approved build/test toolchains execute code inside the configured repository; only add trusted project folders under `workspaces`.

## 5. Native macOS App & Distribution (`v0.4.0`)

- **Self-Contained `.app` Bundle**: `scripts/build-app.sh` compiles Go (`-ldflags "-X main.Version=..."`) and SwiftUI (`swift build -c release`), embeds `GDGMenuBar`, `gdg`, `AppIcon.icns`, and `policy.example.yaml`, and signs inside-out (`gdg` -> `GDGMenuBar` -> `.app`). `scripts/build-dmg.sh` packages `dist/Gemini-Dev-Gateway.dmg`.
- **Zero-Terminal Bootstrap & SHA-256 Convergence**: On first launch, `DaemonBootstrapper` initializes `~/.config/gdg/policy.yaml` (`0600`) and registers `com.local.gdg` (`LaunchAgent`). On upgrades, `GatewayStore` compares `/v1/status` `exe_path` and `binary_sha256` against the bundled binary via `CryptoKit.SHA256` and smoothly reloads the daemon.
- **v0.4.0 UI Highlights**: Custom 18pt CoreGraphics monochrome template menu bar icon (`MenuBarIconRenderer.swift`), semantic ambient Mode Card (`⌘1`/`⌘2`/`⌘3`), zero-YAML `NSOpenPanel` workspace management, filterable (`All`/`Alerts`) Accordion activity feed, inline background job log drawer, read-only `~/.gemini/config/mcp_config.json` detection banner, `SMAppService` Launch at Login, bilingual **中文 / EN** switcher, and one-click sanitized diagnostics report.
