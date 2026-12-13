# Contributing to Gemini Dev Gateway

[简体中文](../CONTRIBUTING.md) | **English**

Thank you for your interest in contributing to **Gemini Dev Gateway (GDG)**!

## Prerequisites

- **macOS 13.0+** (Apple Silicon or Intel)
- **Go 1.23+** (see `go.mod` for the current toolchain)
- **Xcode Command Line Tools** (`swift`, `codesign`, `hdiutil`)

## Development Workflow

```bash
# Run Go static checks and race-enabled unit tests
make vet
make test

# Build the Go daemon and SwiftUI menu bar release binary
make build
make swift

# Assemble the self-contained macOS .app and .dmg installer
make app
make dmg
```

## Non-Negotiable Engineering & Security Invariants

1. **Fail-Closed Defaults**: Never relax default allowlists, empty-workspace denials, or `hard_deny_paths` without an explicit security justification and regression tests.
2. **Tool Annotation Contract**: `destructiveHint: true` is reserved strictly for `elevated_*` tools (verified by `TestMCPToolCatalogAndAnnotations` in `internal/mcpserver/server_test.go`).
3. **UDS-Only Control Plane**: Local management endpoints (`/v1/mode`, `/v1/workspaces`, `/v1/bg/stop`, `/v1/bg/logs`, `/v1/kill-all`) must never be exposed on the MCP HTTP listener.
4. **Open-Source Hygiene**: Never commit personal usernames, absolute home paths, API tokens, or local `policy.yaml` files.
5. **macOS 13 Compatibility**: Keep SwiftUI APIs compatible with `LSMinimumSystemVersion = 13.0` (`Package.swift` `.macOS(.v13)`).

## Commit Message Convention

Use **Conventional Commits** with a concise description: `<type>(<scope>): <summary>`, e.g. `feat(policy): ...`, `fix(ui): ...`, `docs: ...`, `ci(release): ...`.

## Pre-Commit Local Gate

```bash
# 1. Go static checks and race-enabled unit tests
make vet
make test

# 2. Swift build and unit tests
make swift
(cd macos/GDGMenuBar && swift test)

# 3. Shell syntax (run whenever install.sh or scripts/*.sh change)
bash -n install.sh scripts/build-app.sh scripts/build-dmg.sh scripts/release.sh
```

## Docs & Version Sync

Any user-facing feature, shortcut, interaction, or release-process change must update, in the same change:

- `README.md` and `README.en.md`
- `CHANGELOG.md` and the matching `docs/RELEASE_NOTES.md` (when releasing)
- The supported-version tables in `SECURITY.md` and `docs/SECURITY.en.md` (minor/major releases)
- Relevant `docs/` design documents

## Pull Requests

- Fill in `.github/PULL_REQUEST_TEMPLATE.md` and wait for `.github/workflows/ci.yml` to pass before merging into `main`.
- Add unit tests for any new policy rule, AST check, or control-plane endpoint.
- Ensure `make vet`, `make test`, and `make swift` pass with zero warnings before opening a PR.
- **Formal releases and hotfixes**: follow [Release Workflow (docs/RELEASE_WORKFLOW.md)](RELEASE_WORKFLOW.md) and use `./scripts/release.sh --bump` / `--check` / `--tag` step by step.
