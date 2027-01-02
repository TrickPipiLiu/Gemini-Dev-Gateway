# 安全策略

**简体中文** | [English](docs/SECURITY.en.md)

## 支持的版本

| 版本 | 是否支持安全更新 |
| :--- | :--- |
| `0.9.x` | 是 |
| `< 0.9.0` | 否（请升级至最新版本） |

## 安全模型与信任边界

Gemini Dev Gateway (GDG) 是面向 macOS 的本地应用层 MCP 策略网关（`127.0.0.1:8770/mcp`），控制面严格限定于权限为 `0600` 的本地 Unix Domain Socket（`~/.local/run/gdg.sock`）。

- **防护范围内（In Scope）**：
  - `internal/policy` 或 `internal/security` 中的策略绕过（如逃逸 `workspaces`、绕过 `workspace_paths_only`、`hard_deny_paths`、AST 白名单/硬拒绝规则、`dev_bg(start, script)` 模式与 AST 校验、`TURBO` 模式的 `CheckHardDenyCommand`/`CheckHardDenyScript` 与 `InspectShellGitCalls` Git 远端审批守护，或 `dev_fs_edit`（含 `batch_read` / `batch_patch`）中的符号链接逃逸）。
  - `127.0.0.1:8770/mcp` 上的本地 HTTP/CSRF/Origin/Host/Bearer 鉴权绕过。
  - 本地控制面变更端点（`/v1/workspaces`、`/v1/profiles`、`/v1/limits`、`/v1/mode`、`/v1/kill-all`、`/v1/bg/logs`）泄露到 `0600` UDS 之外。
  - 工具输出、`BGJobInfo` 任务摘要、`0600 spill_log` 或 `~/.local/state/gdg/audit.jsonl` 中的密钥脱敏遗漏。
- **防护范围外（Out of Scope）**：
  - 用户显式信任的工作区内，由构建脚本、第三方依赖包钩子或恶意 Git 仓库 `.git/hooks` 主动发起的供应链攻击（如 `go test`、`npm`/`pnpm` 脚本、`swift test`、`git commit` 钩子）。请仅将受信任的项目目录加入 `workspaces`。
  - **`TURBO`（极速）模式信任边界**：当用户显式切换至 `TURBO` 模式时，工作区内任意解释器脚本（如 Python/Node/Shell）将以本机当前 macOS 用户权限执行。网关在命令与 Shell AST 层仍强制执行工作区边界、内核硬拒绝红线、Git 远端审批及输出/审计脱敏，但应用层无法拦截脚本代码体内部（如 Python `open(...)` 或网络调用）发起的运行时系统调用。
  - **本机同用户非浏览器进程访问边界**：当未在 `LaunchAgent` 环境中设置 `GDG_AUTH_TOKEN`（例如接入不支持自定义 HTTP 头的客户端）时，`127.0.0.1:8770/mcp` 的 `Host`/`Origin` 校验可有效阻断浏览器 CSRF 与 DNS Rebinding，但**无法阻断本机同用户下的其他非浏览器进程**直接向 `127.0.0.1:8770/mcp` 发起请求（含 Lane B `elevated_exec`）。在多进程隔离要求更高的场景下，请务必配置 `GDG_AUTH_TOKEN` 并通过支持自定义请求头或 `gdg proxy-stdio --auth-token-env GDG_AUTH_TOKEN` 的客户端接入。

## 漏洞披露方式

请**不要**通过公开 GitHub Issue 提交安全漏洞。

请通过本仓库的 **GitHub Security Advisories** 私密通道提交：
`https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/security/advisories/new`

提交时请尽量附带：
- 漏洞描述及受影响的模块/文件；
- 最小复现步骤或失败的 Go 单元测试用例；
- 脱敏诊断信息（可通过菜单栏 **设置 ⚙ -> 复制脱敏诊断报告** 一键获取）。

我们力争在 48 小时内响应并协同修复，再择机公开披露。
