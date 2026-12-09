# 安全策略

**简体中文** | [English](docs/SECURITY.en.md)

## 支持的版本

| 版本 | 是否支持安全更新 |
| :--- | :--- |
| `0.4.x` | 是 |
| `< 0.4.0` | 否（请升级至最新版本） |

## 安全模型与信任边界

Gemini Dev Gateway (GDG) 是面向 macOS 的本地应用层 MCP 策略网关（`127.0.0.1:8770/mcp`），控制面严格限定于权限为 `0600` 的本地 Unix Domain Socket（`~/.local/run/gdg.sock`）。

- **防护范围内（In Scope）**：
  - `internal/policy` 或 `internal/security` 中的策略绕过（如逃逸 `workspaces`、绕过 `workspace_paths_only`、`hard_deny_paths`、AST 白名单/硬拒绝规则，或 `dev_fs_edit` 中的符号链接逃逸）。
  - `127.0.0.1:8770/mcp` 上的本地 HTTP/CSRF/Origin/Host/Bearer 鉴权绕过。
  - 本地控制面变更端点（`/v1/workspaces`、`/v1/mode`、`/v1/kill-all`、`/v1/bg/logs`）泄露到 `0600` UDS 之外。
  - 工具输出或 `~/.local/state/gdg/audit.jsonl` 中的密钥脱敏遗漏。
- **防护范围外（Out of Scope）**：
  - 用户显式信任的工作区内，由构建脚本或第三方依赖包钩子主动发起的供应链攻击（如 `go test`、`npm`/`pnpm` 脚本、`swift test`）。请仅将受信任的项目目录加入 `workspaces`。

## 漏洞披露方式

请**不要**通过公开 GitHub Issue 提交安全漏洞。

请通过本仓库的 **GitHub Security Advisories** 私密通道提交：
`https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/security/advisories/new`

提交时请尽量附带：
- 漏洞描述及受影响的模块/文件；
- 最小复现步骤或失败的 Go 单元测试用例；
- 脱敏诊断信息（可通过菜单栏 **设置 ⚙ -> 复制脱敏诊断报告** 一键获取）。

我们力争在 48 小时内响应并协同修复，再择机公开披露。
