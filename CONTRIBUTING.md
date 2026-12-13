# 贡献指南

**简体中文** | [English](docs/CONTRIBUTING.en.md)

感谢关注并参与 **Gemini Dev Gateway (GDG)** 的开源建设！

## 开发环境要求

- **macOS 13.0+**（Apple Silicon 或 Intel）
- **Go 1.23+**（具体版本见 `go.mod`）
- **Xcode Command Line Tools**（`swift`、`codesign`、`hdiutil`）

## 本地开发与构建命令

```bash
# 运行 Go 静态检查与竞态单元测试
make vet
make test

# 编译 Go 守护进程与 SwiftUI 菜单栏 Release 二进制
make build
make swift

# 组装自包含 macOS .app 与 .dmg 安装镜像
make app
make dmg
```

## 不可退让的工程与安全不变量

1. **默认拒绝（Fail-Closed）**：未经充分安全论证并补充回归测试，不得放宽默认白名单、空工作区拒绝策略或 `hard_deny_paths`。
2. **工具注解契约**：`destructiveHint: true` 严格仅限 `elevated_*` 工具使用（由 `internal/mcpserver/server_test.go` 中的 `TestMCPToolCatalogAndAnnotations` 锁定）。
3. **UDS 独占控制面**：本地管理接口（`/v1/mode`、`/v1/workspaces`、`/v1/bg/stop`、`/v1/bg/logs`、`/v1/kill-all`）严禁暴露在 MCP HTTP 监听端口上。
4. **开源卫生红线**：严禁向仓库提交个人用户名、绝对用户目录路径、API Token 或本机 `policy.yaml`。
5. **macOS 13 兼容性**：SwiftUI 代码必须兼容 `LSMinimumSystemVersion = 13.0`（`Package.swift` 中的 `.macOS(.v13)`）。

## 提交信息规范

统一使用 **Conventional Commits + 简体中文描述**：`<type>(<scope>): <简明描述>`，例如 `feat(policy): ...`、`fix(ui): ...`、`docs: ...`、`ci(release): ...`。

## 提交前本地门禁

```bash
# 1. Go 静态检查与竞态单测
make vet
make test

# 2. Swift 构建与单元测试
make swift
(cd macos/GDGMenuBar && swift test)

# 3. Shell 脚本语法（改动 install.sh 或 scripts/*.sh 时必跑）
bash -n install.sh scripts/build-app.sh scripts/build-dmg.sh scripts/release.sh
```

## 文档与版本同步

凡面向用户的新增功能、快捷键、交互或发版流程变更，须在同一次变更中同步更新：

- `README.md` 与 `README.en.md`
- `CHANGELOG.md` 与对应版本的 `docs/RELEASE_NOTES.md`（发版时）
- `SECURITY.md` 与 `docs/SECURITY.en.md` 的支持版本表（大版本/次版本发版时）
- 相关 `docs/` 设计文档

## 提交 Pull Request

- 填写 `.github/PULL_REQUEST_TEMPLATE.md`，等待 `.github/workflows/ci.yml` 全部变绿后再合入 `main`。
- 任何新增策略规则、AST 检查或控制面端点都必须附带单元测试。
- 提交 PR 前请确保 `make vet`、`make test` 与 `make swift` 零警告通过。
- **正式发版与热修复**：严格按照 [开发、提交与发版规范（docs/RELEASE_WORKFLOW.md）](docs/RELEASE_WORKFLOW.md) 使用 `./scripts/release.sh --bump` / `--check` / `--tag` 分步执行。
