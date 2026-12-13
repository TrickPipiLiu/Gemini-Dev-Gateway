## ✨ v0.6.0 新版本亮点

### 1. 纯原生零依赖应用内自动更新
- **后台静默更新闭环**：启动 5 秒后自动检查、每 12 小时巡检 GitHub Releases；发现新版本后台静默下载并校验，点击 **「立即重启更新」** 即可完成原子替换与重启，支持「跳过此版本」与启动时清理残留临时目录。
- **Fail-Closed 安全校验**：GitHub HTTPS 域名白名单 + 严格 SHA-256 完整性比对 + Bundle ID 一致性校验 + 替换前 `codesign --deep --strict` 二次复核；禁止官方签名被降级覆盖，本地自签名与 ad-hoc 版本可平滑升级并保留已有权限授权。
- **提权与回滚**：`/Applications` 归 root 所有时通过系统管理员授权替换，失败自动回滚旧版本；存在运行中的后台开发服务时二次确认，避免误中断。

### 2. 多客户端自动探测与一键接入
- 自动识别 **Gemini for Mac、Cursor、Claude Desktop、Antigravity / Gemini CLI** 的安装与 GDG 配置状态，区分「已安装未配置」「已配置」「客户端未安装」。
- 对支持 JSON 配置的客户端提供 **写入前 Diff 预览 + 自动备份 + 原子写入**，并在 `proxy-stdio` 中携带 `--client` 标签，使审计日志可按客户端归因。
- 主动检测 Gemini 原生本地 MCP 与 Antigravity 全局 `mcp_config.json` 的同名 ID 冲突，避免工具缓存被覆盖。

### 3. 策略能力与安全内核增强
- **技术栈预设包（Stack Profile）**：内置 Go / Rust / Swift / Node / .NET / Python / 只读 CLI 等经过安全评审的 AST 允许清单包，可在菜单栏一键启停，并显式剔除 `go run`、`cargo install` 等高危子命令。
- **模式持久化**：`AUTO_DEV / REVIEW_ALL / READ_ONLY` 切换与 Kill Switch 现在会同时写回 `policy.yaml`（`fsync` + `0600` + 原子改名），重启后保持上次模式；磁盘热重载与运行时覆盖冲突时给出明确告警。
- **`dev_fs_edit` v2**：新增 `start_line` / `end_line` / `line_numbers` 区间读取（10 MB 上限、256 KB 内联输出）与最多 20 段按序唯一匹配的 `multi_patch`，保留符号链接防护与原子落盘。
- **内存审计检索**：新增 UDS `GET /v1/audit`，支持按客户端 / 决策 / 关键词过滤，配合菜单栏独立 **审计搜索** 页，无需直接读取 `audit.jsonl` 即可定位放行与拦截记录。

### 4. 菜单栏体验与工程质量
- 将千行单体文件拆分为 `PopoverView`、`WorkspacesTabView`、`ProfilesTabView`、`AuditSearchTabView`、`ClientsTabView`、`EventRowView` 与独立 `SettingsWindowView`。
- 新增系统通知与配置热重载失败告警，审计流支持按客户端筛选与展开完整命令/`cwd`/`rule_id`/`reason`/`trace_id`。
- 新增 `install.sh` 一行命令安装与标准化发版流水线（`docs/RELEASE_WORKFLOW.md`、`release.yml`、`release.sh` 文档一致性门禁）。

---

### ⚡ 推荐：终端一行命令安装

```bash
curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
```

> 自动查询最新 Release、校验 SHA-256 / Bundle ID / 代码签名并原子安装；如需本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。

### 📦 手动安装（DMG / ZIP）

1. 下载并打开 `Gemini-Dev-Gateway.dmg`，或将 `Gemini-Dev-Gateway-v0.6.0.zip` 解压。
2. 将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）**。
3. 首次启动会自动初始化 `~/.config/gdg/policy.yaml`、注册 `com.local.gdg` LaunchAgent，并把 `gdg` 同步至 `~/.local/bin/gdg`（Gemini for Mac 默认沙盒可执行白名单内）。

> **Gatekeeper 提示（ad-hoc 签名 / 未公证版本）**：若系统拦截首次打开，可在「系统设置 → 隐私与安全性」点击 **「仍要打开」**，或执行：
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
> ```

### 🔄 升级说明

- 当前 GitHub 最新 Release 为 **v0.4.0**，发布 v0.6.0 后应用内检查更新将 **直接从 v0.4.0 升级到 v0.6.0**；本次同时包含 v0.5.0 的 `gdg proxy-stdio` 多客户端桥接、MCP 接入可观测性、UTF-8 安全截断与默认 `cargo` 策略模板等能力。
- 已安装版本也可重新执行 `install.sh` 覆盖升级，配置与审计日志默认保留。

### 🔐 资产校验

每个发布资产均附带同名 `.sha256` 文件，可执行：

```bash
shasum -a 256 -c Gemini-Dev-Gateway-v0.6.0.zip.sha256
shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
```

**本版本仍为 ad-hoc 签名（未使用 Apple Developer ID 公证）**，代码签名与 SHA-256 由本仓库 CI 在 macOS Runner 上完成。
