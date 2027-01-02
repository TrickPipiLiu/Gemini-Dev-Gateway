# Security Policy

[简体中文](../SECURITY.md) | **English**

## Supported Versions

| Version | Supported |
| :--- | :--- |
| `0.9.x` | Yes |
| `< 0.9.0` | No (please upgrade to the latest release) |

## Security Model & Trust Boundary

Gemini Dev Gateway (GDG) is a local application-layer MCP policy gateway for macOS (`127.0.0.1:8770/mcp`) with a `0600` Unix Domain Socket control plane (`~/.local/run/gdg.sock`).

- **In Scope**:
  - Policy bypasses in `internal/policy` or `internal/security` (e.g., escaping `workspaces`, bypassing `workspace_paths_only`, bypassing `hard_deny_paths`, AST allowlist/hard-deny bypasses, `dev_bg(start, script)` mode/AST checks, `TURBO` mode `CheckHardDenyCommand`/`CheckHardDenyScript` or `InspectShellGitCalls` remote Git guard bypasses, or symlink escapes in `dev_fs_edit` including `batch_read` / `batch_patch`).
  - Local HTTP/CSRF/Origin/Host/Bearer authentication bypasses on `127.0.0.1:8770/mcp`.
  - Exposure of local control-plane mutations (`/v1/workspaces`, `/v1/profiles`, `/v1/limits`, `/v1/mode`, `/v1/kill-all`, `/v1/bg/logs`) outside the `0600` UDS.
  - Secret redaction leaks in tool output, `BGJobInfo` summaries, `0600` spill logs, or `~/.local/state/gdg/audit.jsonl`.
- **Out of Scope**:
  - Supply-chain attacks triggered by malicious build scripts, third-party package hooks, or untrusted repository `.git/hooks` inside a workspace explicitly trusted by the user (e.g., `go test`, `npm`/`pnpm` scripts, `swift test`, `git commit` hooks). Only add trusted project directories under `workspaces`.
  - **`TURBO` mode trust boundary**: When a user explicitly opts into `TURBO` mode, arbitrary interpreter scripts (e.g., Python/Node/shell) inside trusted workspaces run under the local macOS user's privileges. GDG continues enforcing workspace boundaries, shell/command-level kernel hard-deny checks, remote Git escalation, and output/audit secret redaction, but application-layer AST inspection cannot intercept runtime syscalls made inside a script body (such as Python `open(...)` or outbound network calls).
  - **Same-user local non-browser process boundary**: When `GDG_AUTH_TOKEN` is unset (for example, when pairing with a client that does not support custom HTTP headers), `Host`/`Origin` checks on `127.0.0.1:8770/mcp` block browser CSRF and DNS Rebinding, but **cannot prevent another non-browser process running as the same macOS user** from calling `127.0.0.1:8770/mcp` (including Lane B `elevated_exec`). For stricter local isolation, configure `GDG_AUTH_TOKEN` and connect via a header-capable client or `gdg proxy-stdio --auth-token-env GDG_AUTH_TOKEN`.

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Instead, report vulnerabilities privately via **GitHub Security Advisories** on this repository:
`https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/security/advisories/new`

Include:
- A clear description of the vulnerability and affected component/file.
- Minimal reproduction steps or a failing Go test case.
- Your sanitized diagnostics output (via **Settings -> Copy Diagnostics Report** in the menu bar app, if applicable).

We aim to acknowledge reports within 48 hours and coordinate a fix before public disclosure.
