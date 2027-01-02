# Gemini Dev Gateway (GDG)

**简体中文** | [English](README.en.md)

[![CI](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/actions/workflows/ci.yml/badge.svg)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/TrickPipiLiu/Gemini-Dev-Gateway)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Platform: macOS 13+](https://img.shields.io/badge/Platform-macOS%2013%2B-lightgrey.svg)](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases)

面向 **Gemini for Mac** 的本地 macOS MCP 策略网关（`127.0.0.1:8770/mcp`）与原生 SwiftUI 菜单栏伴侣应用。配置工作区内的常规研发命令零弹窗静默放行（`AUTO_ALLOW`），高危或远端变更操作自动触发原生人工审批卡片（`ESCALATION_REQUIRED`），危险命令与敏感凭据访问由确定性 Go 安全内核直接拦截（`HARD_DENY`）。

## 核心特性

- **双通道 MCP 策略网关与单回合步数降耗（`v0.8.0`）**：8 个正交工具按通道清晰拆分——Lane A（`destructiveHint: false`）实现常规研发零弹窗流转，Lane B（`destructiveHint: true`）触发 Gemini for Mac 原生人工审批卡片；内置 Managed-From-Birth 统一托管与 `client_sync_wait_sec` 软等待自动转后台（默认面向 `gemini-mac` 开启 `15s` 软等待，彻底规避 20s `StdioMCPClient` 硬超时与非幂等重跑）、`dev_bg(wait/script)`、`dev_fs_edit(batch_read/batch_patch)` 批量原子原语与 `gateway_status` 环境自省。
- **确定性代码级安全内核**：
  - 读/搜工具（`cat`、`ls`、`head`、`tail`、`wc`、`find`、`grep`、`rg`、`fd`）强制启用 `workspace_paths_only` 工作区围栏，并为 `grep`/`rg` 提供搜索模式位感知。
  - `dev_shell_safe` 在 `AUTO_DEV` 模式下采用严格 Bash AST 节点白名单（`mvdan.cc/sh/v3`），在 `TURBO` 模式下切为内核硬拒绝 AST + Git 远端审批守护；`elevated_exec` 强制执行内核硬拒绝 AST 校验（拦截 `sudo`、`rm -rf -- /`、短参粘连路径与敏感变量赋值）。
  - 符号链接安全的原子文件编辑（`os.Lstat`、5 MB 写入上限）、恒定时间 Bearer Token 鉴权、HTTP/UDS `MaxBytesReader`，以及命令输出与 `audit.jsonl` 全字段密钥自动脱敏。
- **原生 macOS 菜单栏应用（`Gemini Dev Gateway.app`）**：
  - 自包含 `.app` 应用包（内置 `GDGMenuBar`、`gdg` 守护进程、矢量 `AppIcon.icns` 与 `policy.example.yaml`），通过标准拖拽式 `.dmg` 镜像分发。
  - 零终端首次启动自动引导、原生 `SMAppService` 开机自启、SHA-256 守护进程自动升级收敛，以及带状态角标的 18pt CoreGraphics 矢量单色菜单栏模板图标。
  - 零 YAML 图形化工作区与任务限额管理（`+` 原生目录选择器、Finder 定位、右键/悬停移除，以及 `v0.9.0` 软等待秒数与并发任务池步进器，底层均保注释原子写回 `policy.yaml`）、固定顶底栏自适应高度弹窗（支持多屏高度回传、并发 13 个后台任务可滚动与极窄屏兜底滚动，确保两步式 Kill Switch 永不裁切）、四档语义氛围模式卡（**自动** `⌘1` / **全审** `⌘2` / **只读** `⌘3` / **极速 `TURBO`** `⌘4`——极速模式允许工作区内任意脚本与 Python heredoc 零弹窗放行，同时仍强制内核硬拒绝与 Git 远端审批，并支持 `TimelineView` 定时恢复自动模式）、支持 **全部 / 拦截** 筛选与一键跳审计检索的手风琴动态流、随轮询自动刷新的后台任务实时日志抽屉、菜单栏右上角未读 `HARD_DENY` 告警点、在线持久化报错条、缺失工具橙色虚线提示、**中文 / EN** 双语界面与通知，以及一键脱敏诊断报告。

## macOS 安装方式

### 方式一：终端一行命令安装（推荐）

```bash
curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
```

> 自动查询最新 Release、校验 URL 白名单 / SHA-256 / Bundle ID / 代码签名并原子安装（`/Applications` 不可写时回落至 `~/Applications`）；如需使用本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。

### 方式二：DMG 安装镜像

1. 从 [Releases](https://github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases) 下载（或本地执行 `make dmg` 构建）`Gemini-Dev-Gateway.dmg`。
2. 打开 DMG，将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）**。
3. 从 `/Applications` 启动 **Gemini Dev Gateway**，首次启动会自动完成：
   - 若缺失 `~/.config/gdg/policy.yaml`，从内置模板自动初始化（权限 `0600`）。
   - 注册并启动内置 `gdg` 守护进程作为用户态 `LaunchAgent`（`com.local.gdg`）。
   - 自动将当前版本的 `gdg` 实体二进制同步至 `~/.local/bin/gdg`（基于 SHA-256 校验收敛，直接落入 Gemini for Mac 默认沙盒白名单）。
4. 点击菜单栏应用中的 **`+`** 按钮选择受信任的项目目录（或手动编辑 `~/.config/gdg/policy.yaml` 中的 `workspaces:`；默认空工作区处于 Fail-Closed 安全拒绝状态）。

> **Gatekeeper 提示（未公证 / ad-hoc 签名版本）**：若 macOS 拦截下载的未公证 DMG/应用，可在打开前清除隔离属性：
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
> ```

### 方式三：从源码本地编译并安装

```bash
make install
# 或直接执行：bash scripts/install-menubar.sh
```

正式签名发布（Apple Developer ID + Hardened Runtime + Timestamp）：

```bash
GDG_VERSION=0.9.0 GDG_BUILD=6 CODESIGN_IDENTITY="Developer ID Application: Your Name (TEAMID)" bash scripts/build-dmg.sh
```

### 方式四：无 UI 纯 CLI LaunchAgent 模式

```bash
bash scripts/install-launchd.sh
```

也可在任意目录通过内嵌模板（`//go:embed`）初始化 `~/.config/gdg/policy.yaml`：

```bash
gdg --init-config
```

## 接入 MCP 客户端

### 前置确认（所有客户端通用）

在接入任意 MCP 客户端前，请先确认以下两项已就绪：

1. **网关服务已运行且二进制已同步**：启动 `/Applications/Gemini Dev Gateway.app`（或无 UI 守护进程），确认菜单栏显示在线（可在终端执行 `curl -fsS http://127.0.0.1:8770/healthz` 确认返回 `ok`），且 `~/.local/bin/gdg` 已自动同步生成。
2. **已添加至少一个受信任工作区**：在菜单栏点击 **`+`** 选择受信任的项目目录（或编辑 `~/.config/gdg/policy.yaml` 中的 `workspaces:`）。默认空工作区处于 Fail-Closed 安全拒绝状态。

### 方式一：Gemini for Mac（推荐：原生本地 MCP 直连模式）

新版 Gemini for Mac（`1.153.4+` Direct Local MCP Tools 架构）要求在界面内完成一次本地 MCP 注册，以便将 8 个工具 Schema 持久化缓存至客户端本地数据库：

1. **获取启动命令**：
   - **推荐（带客户端审计来源标记）**：点击菜单栏 **Gemini Dev Gateway** → 右下角设置齿轮 → **打开设置窗口…（`⌘,`）** → **客户端接入** → 在 **Gemini for Mac** 卡片点击 **复制启动命令**，获得：
     ```text
     /Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac
     ```
   - **快捷方式**：也可直接点击菜单栏引导条的 **复制启动命令**（或设置齿轮菜单 → **复制 Gemini 本地 MCP 命令**），同样获得 `/Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac`（已自带 `gemini-mac` 客户端来源标记与 15s 软等待自动转后台适配）。
   - > **路径要求**：必须填写 `/Users/<你的用户名>/.local/bin/gdg` 完整绝对路径——**不要使用 `~` 缩写**，也**不要指向含空格的 `/Applications/Gemini Dev Gateway.app/...`**。`~/.local` 位于 Gemini for Mac 默认 Seatbelt 沙盒白名单内。
2. **在 Gemini for Mac 中添加「本地 MCP」**：
   打开 **Gemini for Mac** → 左侧边栏 **自定义 > 关联应用**（或按 `⌘,` 打开 **设置 > 关联的应用**）→ 点击 **添加自定义应用** → 切换到 **本地 MCP** 标签页，按如下填写：
   - **名称**：`GDG`（若本机同时在全局 `~/.gemini/config/mcp_config.json` 中保留了 `gdg` 条目供 Antigravity / Gemini CLI 使用，请在此改名为 **`GDG-Mac`**，避免内部 ID 冲突导致工具缓存被覆盖）
   - **说明**：`Gemini Dev Gateway 本地研发策略网关`
   - **命令**：粘贴步骤 1 复制的绝对路径命令（例如 `/Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac`）
   - **沙盒设置**：保持默认即可（`~/.local` 与回环网络 `127.0.0.1` 均在默认白名单内，无需开启完整磁盘权限）
   - *（可选：开启 Token 鉴权时）* 若为守护进程设置了 `GDG_AUTH_TOKEN` 环境变量，命令需追加 `--auth-token-env GDG_AUTH_TOKEN` 并在客户端提供同名环境变量。
3. **校验 8 个可用函数并完成关联**：
   点击 **继续**，确认界面正确列出全部 **8 个可用函数**后点击 **关联**：
   - 常规通道（零弹窗）：`gateway_status`、`dev_exec`、`dev_shell_safe`、`dev_git`、`dev_fs_edit`、`dev_bg`
   - 高危通道（原生审批卡）：`elevated_exec`、`elevated_git_remote`
4. **新建对话并验证**：
   在 Gemini for Mac 中**新建一个对话**（旧对话不会自动加载刚关联的工具），开启 **任务模式** 或在输入框输入 **`@GDG`**（若上面改名则输入 **`@GDG-Mac`**），发送：
   ```text
   @GDG 查看当前网关状态
   ```
   若返回当前模式与工作区列表，且菜单栏 **Gemini Dev Gateway → 最近活动** 出现 `gateway_status` 记录（带 `gemini-mac` 来源标签），即表示接入完成。

### 方式二：标准 stdio MCP 客户端（Cursor / Claude Desktop / Antigravity / Gemini CLI）

通过 `gdg proxy-stdio` 子命令桥接至常驻的 `127.0.0.1:8770/mcp` 守护进程，复用同一套策略引擎、后台任务托管与菜单栏实时审计流/Kill Switch：

- **图形化一键接入（推荐）**：点击菜单栏设置齿轮 → **打开设置窗口…（`⌘,`）** → **客户端接入**，自动探测本机已安装客户端，点击 **预览并写入** 即可查看完整 JSON Diff、自动备份原文件为 `.bak` 并原子写入配置（自带 `--client <tag>` 审计来源标签）。
- **手动配置 JSON**：也可将以下配置合并进对应客户端的 MCP 配置文件（`--client` 可按客户端替换为 `cursor`、`claude-desktop` 或 `antigravity`）：

```json
{
  "mcpServers": {
    "gdg": {
      "command": "/Users/<你的用户名>/.local/bin/gdg",
      "args": ["proxy-stdio", "--client", "antigravity"]
    }
  }
}
```

> **多客户端共存提示**：Gemini for Mac 也会读取 `~/.gemini/config/mcp_config.json` 并在启动时覆盖同名内部 ID 的工具缓存。若本机同时使用 Gemini for Mac 与 Antigravity，建议在 Gemini for Mac 界面注册时命名为 `GDG-Mac`，或将 Antigravity 的 `mcp_config.json` 封装至独立插件目录 `~/.gemini/config/plugins/gdg/mcp_config.json`。

若启用了 Bearer Token 鉴权，可附加参数 `["proxy-stdio", "--client", "antigravity", "--auth-token-env", "GDG_AUTH_TOKEN"]`。

### 常见问题排查

- **点击「继续」失败或未列出 8 个函数**：确认 `Gemini Dev Gateway.app` 正在运行（`curl -fsS http://127.0.0.1:8770/healthz` 应返回 `ok`），且命令使用的是 `/Users/<你的用户名>/.local/bin/gdg` 完整绝对路径（非 `~` 且不含空格）。
- **关联后找不到 `@GDG` 或工具列表为空**：请**新建一个对话**；若同时在 `~/.gemini/config/mcp_config.json` 中配置了同名 `gdg`，请在 Gemini for Mac 中改名为 `GDG-Mac` 并在 **关联应用** 中删除重复项。
- **调用工具后提示工作区被拒绝**：在菜单栏点击 **`+`** 添加受信任的项目目录，并确认目标路径位于已授权工作区内。
- **升级或重装 GDG 后连接异常**：重新打开菜单栏应用会自动同步 `~/.local/bin/gdg` 并收敛守护进程；若工具定义有变更，在 Gemini for Mac 的 **关联应用** 中重新关联即可刷新本地缓存。

## 运行模式

| 模式 | 快捷键 | 行为与安全边界 |
| :--- | :---: | :--- |
| **自动（`AUTO_DEV` · 默认）** | `⌘1` | 白名单研发工具与安全管道零弹窗放行；非白名单与高危命令升级至原生人工审批卡。 |
| **全审（`REVIEW_ALL`）** | `⌘2` | 全部写入与执行命令均升级为原生人工审批卡，逐条确认后执行；支持 `15m` / `30m` / `1h` 定时自动恢复回自动模式。 |
| **只读（`READ_ONLY`）** | `⌘3` | 锁定全部写入、后台任务启动与 Lane B 高危执行通道，仅保留只读查询；Kill Switch 一键切换至此模式。 |
| **极速（`TURBO`）** | `⌘4` | 工作区内任意脚本与命令（含 `python3 - << 'EOF'` heredoc、循环、变量与工作区相对路径脚本如 `.venv/bin/python`）经 Lane A 零弹窗放行；**仍强制执行**工作区边界、内核硬拒绝红线（`sudo`、`rm -rf /`、工作区外 `rm`、`hard_deny_paths`）以及 Git 远端/改写历史审批（`push`/`reset`/`rebase`/`clean`/`tag`/`cherry-pick` 仍走 `elevated_git_remote`）。菜单栏图标叠加右下角闪电角标，并支持可选 `30m` / `1h` / `2h` 定时自动恢复回自动模式。 |

> **新版本升级与极速/长命令无超时模式生效步骤（Gemini for Mac）**：
> 1. 通过应用内 **检查更新 → 重启并更新** 或 `install.sh` 升级并重启 **Gemini Dev Gateway.app**（自动收敛守护进程并同步 `~/.local/bin/gdg`）。
> 2. 默认已为 `gemini-mac` 客户端开启 `client_sync_wait_sec: 15` 软等待自动转后台（规避 Gemini for Mac `StdioMCPClient` 20s 硬超时与非幂等重跑风险，并支持 `dev_bg(action="wait" | "start" script)`、`dev_fs_edit(op="batch_read" | "batch_patch")` 与 `gateway_status` 缺失工具探测）；如需在菜单栏开启极速模式可点击 **极速**（或按 `⌘4`）。
> 3. 在 Gemini for Mac 的 **自定义 > 关联应用** 中删除旧的 GDG 关联并重新添加一次（使用 `/Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac`），然后**新建一个对话**，即可刷新本地缓存的 MCP 工具 Schema 与描述。

## 安全模型与信任边界

- **工作区信任边界**：自动放行的构建/测试工具链（`go test`、`npm`/`pnpm` 脚本、`swift build`、`dotnet test`）与 Git 钩子（`.git/hooks`）会执行仓库内的代码。请仅将受信任的项目目录加入 `workspaces`，切勿添加整个用户主目录（`~`）或不可信的下载目录。
- **极速模式边界（`TURBO`）**：`TURBO` 为显式按需开启模式（默认保持 `AUTO_DEV`）。虽然网关在 Shell/参数层仍强制内核硬拒绝、`hard_deny_paths` 校验、Git 远端审批与输出/审计脱敏，但 Python/Node 等通用解释器脚本代码体本身以当前 macOS 用户权限运行，应用层无法拦截脚本内部发起的运行时系统调用。请仅在受信任工作区按需使用，并可配合定时恢复自动模式或 Kill Switch 随时收回权限。
- **本机同用户访问边界**：未配置 `GDG_AUTH_TOKEN` 时，`Host`/`Origin` 校验可阻断浏览器 CSRF 与 DNS Rebinding，但本机同用户的其他非浏览器进程仍可直接访问 `127.0.0.1:8770/mcp`（详情见 [SECURITY.md](SECURITY.md)）。
- **默认拒绝（Fail-Closed）**：未配置 `workspaces` 时拒绝全部工作区操作；敏感路径（`~/.ssh/**`、`~/.aws/**`、`.env*`、私钥文件）在双通道均被硬拒绝，且命令输出与 `audit.jsonl` 自动脱敏。

## 开发与验证

```bash
make vet
make test
make swift
```

重新生成矢量 macOS 应用图标（`AppIcon.icns` + `AppIcon.png`）：

```bash
swift scripts/generate-icon.swift macos/GDGMenuBar/Resources
```

更多技术文档请参阅 [架构设计文档](DESIGN.md)（[English](docs/DESIGN.en.md)）、[安全与工程审查整改清单](docs/REMEDIATION_PLAN.md)、[v0.4.0 UI/UX 深度优化方案](docs/UI_OPTIMIZATION_PLAN.md)、[v0.5.0 上线复盘与深度治理方案](docs/V050_REMEDIATION_PLAN.md)、[v0.6.0 产品体验评审与架构演进 RFC](docs/RFC_V060_EVOLUTION.md) 与 [v0.8.0 单回合步数降耗与软等待转后台 RFC](docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md)。

## 社区与治理

- [CHANGELOG.md](CHANGELOG.md) — 版本变更记录
- [docs/RELEASE_NOTES.md](docs/RELEASE_NOTES.md) — 当前版本发布说明
- [docs/RELEASE_WORKFLOW.md](docs/RELEASE_WORKFLOW.md) — 开发、提交与标准化发版规范
- [CONTRIBUTING.md](CONTRIBUTING.md)（[English](docs/CONTRIBUTING.en.md)）— 贡献指南与核心安全不变量
- [SECURITY.md](SECURITY.md)（[English](docs/SECURITY.en.md)）— 威胁模型与漏洞披露策略
- [LICENSE](LICENSE) — MIT 开源许可证

## 卸载

```bash
bash scripts/uninstall.sh          # 保留 ~/.config/gdg/policy.yaml
bash scripts/uninstall.sh --purge  # 一并清理配置与审计日志
```
