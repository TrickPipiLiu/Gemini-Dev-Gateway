# RFC-006：Gemini Dev Gateway (GDG) v0.6.0 产品与架构演进设计

> **状态**：Approved（已对齐阶段 5 专家评审结论 `docs/reviews/2026-12-13-gdg-product-ux-stage5-review.md`）  
> **基线版本**：`main@d61e52e`（v0.5.0+）  
> **目标版本**：`v0.6.0`  
> **目标平台**：macOS 13+（Apple Silicon 优先，`CFBundleIdentifier: com.local.gdg.app`）  
> **产品定位升级**：从“面向 Gemini for Mac 的单端补丁网关”演进为 **“跨 AI 客户端、跨语言栈的 macOS 本地研发安全执行中枢”**

---

## 1. 范围与非目标

### 1.1 纳入范围
- **P0 可靠性与可观测收口**：`P0-1`（模式/Kill Switch 持久化落盘）、`P0-2`（`policy.yaml` 热重载失败透传与 UI 告警）。
- **P1 核心体验跃迁**：
  - `P1-1`：`dev_fs_edit` v2（分段带行号只读 + 原子多处 `multi_patch`）。
  - `P1-2`：原生独立 `SettingsWindow`（`⌘,`）与 Go 后端驱动的「技术栈预设包（Stack Profiles）」。
  - `P1-3`：多客户端探测/Diff 预览接入向导 + 参考 `MacAppCleaner` 的**纯原生零依赖自动更新引擎**、`install.sh` 与 `scripts/release.sh`（暂不使用 Homebrew Tap Cask）。
  - `P1-4`：拦截响应 `allowed_hint` 自愈提示 + `proxy-stdio --client` 多客户端审计溯源。
- **P2 轻量化体验打磨**：工作区多选/重名消歧/撤销（`P2-1`）、`HARD_DENY`/后台崩溃桌面通知与红点降级（`P2-2`）、严管模式定时自动恢复（`P2-3`）、后台任务 loopback 预览链接（`P2-4`）。

### 1.2 明确不做（Non-Goals）
- 不做菜单栏审计流“一键永久加白任意被拦命令”（防 RCE 破防）。
- 不做仓库级 `.gdg.yaml` / `trusted_repo_overrides`（全局技术栈预设包已覆盖 90% 诉求）。
- 不做 Homebrew Tap Cask、不做 Windows/Linux 跨平台、不做 IDE/终端替代品。

### 1.3 架构总览

```mermaid
flowchart LR
    subgraph Clients["多 AI 客户端"]
        GM["Gemini for Mac"]
        OC["Cursor / Claude / Antigravity / CLI"]
    end

    subgraph Daemon["gdg 守护进程 (Go)"]
        BR["proxy-stdio --client"]
        MCP["MCP 8 工具 (dev_fs_edit v2 + allowed_hint)"]
        POL["Policy Store (mode 持久化 + reload_error + Stack Profiles)"]
        UDS["0600 UDS 控制面 (/v1/status, /v1/profiles, /v1/audit)"]
    end

    subgraph App["Gemini Dev Gateway.app (SwiftUI)"]
        POP["MenuBar Popover (392pt 极速监控/停机)"]
        SET["独立 SettingsWindow (⌘, 预设/工作区/客户端/审计)"]
        UPD["原生自动更新引擎 (GitHub Releases + SHA-256 + 原子替换)"]
    end

    GM --> BR
    OC --> BR
    BR -->|"X-GDG-Client"| MCP --> POL
    POP <--> UDS
    SET <--> UDS
    UDS <--> POL
    UPD -.->|"重启新 App 后 SHA-256 自动收敛"| Daemon
```

---

## 2. P0 内核可靠性与可观测性契约

### 2.1 `P0-1`：模式切换与 Kill Switch 持久化（防重启解除锁死）
- **改动锚点**：`internal/config/policy.go`（`Store.SetMode` / `Store.UpdateMode`）、`internal/control/server.go`（`handleMode`、`handleKillAll`）。
- **行为契约**：
  1. 新增 `Store.UpdateMode(mode Mode) error`，复用 `UpdateWorkspaces` 的 `yaml.v3` AST 保注释原子写回流程（`CreateTemp -> Sync -> Chmod(0600) -> Rename`），更新顶层 `mode:` 节点并同步刷新内存 `current` 与 `generation`。
  2. `handleMode` 与 `handleKillAll` 统一调用 `UpdateMode`：`handleKillAll` 持久化写入 `READ_ONLY`；若磁盘写入失败，仍必须先在内存中锁死 `READ_ONLY` 并终止全部后台任务，同时在响应体中返回 `persisted: false` 与告警错误，绝不静默吞掉。
  3. 仅内存测试场景（`NewStaticStore`，`s.path == ""`）保持纯内存回退，不破坏既有单测。

### 2.2 `P0-2`：策略热重载失败透传与 UI 告警
- **改动锚点**：`internal/config/policy.go`（`Watch`）、`internal/control/server.go`（`StatusResponse`）、`GatewayStore.swift`、`PopoverView.swift`。
- **数据结构增量**：
  - `Store` 新增并发安全字段 `lastReloadError string` 与 `lastReloadAt time.Time`；热重载失败时记录具体解析/校验错误并继续保持旧策略生效，下次重载成功自动清空。
  - `/v1/status` 新增字段：
    ```json
    {
      "last_reload_error": "parse policy yaml: yaml: line 42: could not find expected ':'",
      "last_reload_at": "2026-12-13T08:12:00Z"
    }
    ```
  - 菜单栏 Popover 顶部新增高优红色横幅（位于 `headerSection` 下方），展示报错摘要与 **「打开 policy.yaml 修复」** 直达按钮。

---

## 3. `P1-1`：`dev_fs_edit` v2 接口契约（完全向后兼容）

保持 8 个 MCP 工具总数不变，扩展 `DevFSEditInput` 与 `FSResult`（`internal/mcpserver/server.go`、`internal/runner/fs.go`）。

### 3.1 入参扩展
```go
type FSEditChunk struct {
    OldText string `json:"old_text" jsonschema:"Unique target text to replace"`
    NewText string `json:"new_text" jsonschema:"Replacement text"`
}

type DevFSEditInput struct {
    Op          string        `json:"op" jsonschema:"Operation: read, write, patch, or multi_patch"`
    Path        string        `json:"path" jsonschema:"Absolute path inside a configured workspace"`
    StartLine   int           `json:"start_line,omitempty" jsonschema:"1-indexed inclusive start line for op=read"`
    EndLine     int           `json:"end_line,omitempty" jsonschema:"1-indexed inclusive end line for op=read"`
    LineNumbers bool          `json:"line_numbers,omitempty" jsonschema:"Prefix each line with 1-indexed line number for op=read"`
    Content     string        `json:"content,omitempty" jsonschema:"Full file content for op=write"`
    OldText     string        `json:"old_text,omitempty" jsonschema:"Unique target text for op=patch"`
    NewText     string        `json:"new_text,omitempty" jsonschema:"Replacement text for op=patch"`
    Edits       []FSEditChunk `json:"edits,omitempty" jsonschema:"Ordered atomic replacements for op=multi_patch (max 20 chunks)"`
}
```

### 3.2 返回结构扩展
```go
type FSResult struct {
    Op         string `json:"op"`
    Path       string `json:"path"`
    Bytes      int    `json:"bytes"`
    TotalLines int    `json:"total_lines,omitempty"`
    StartLine  int    `json:"start_line,omitempty"`
    EndLine    int    `json:"end_line,omitempty"`
    Truncated  bool   `json:"truncated,omitempty"`
    Applied    int    `json:"applied,omitempty"`
    Content    string `json:"content,omitempty"`
}
```

### 3.3 边界与原子性不变量
1. **大文件分段只读**：
   - 未传 `start_line`/`end_line` 时维持现有 1 MB 全量读上限（`maxReadBytes = 1 MiB`）。
   - 传入 `start_line`/`end_line` 时，允许流式扫描最大 `10 MB` 文件，仅截取目标行区间（单次返回上限 `256 KB`，超出截断并置 `truncated: true`），输出统一执行 `security.RedactSecrets`。
   - `start_line <= 0` 默认按 `1` 处理；`end_line < start_line` 返回参数错误；`start_line > total_lines` 返回空内容与实际 `total_lines`。
2. **`multi_patch` 全有或全无原子性**：
   - 上限 20 块；按顺序在内存副本中逐块校验唯一匹配（`strings.Count == 1`），任意一块为 `0` 或 `>1` 次匹配时立即报错（返回失败块索引 `edit[i]`），**绝不写入磁盘**；全部校验通过后单次调用 `WriteFileAtomic` 落盘。
3. **安全不变量不变**：继续全路径执行 `PathGuard` 规范化、`hard_deny_paths` 阻断、`os.Lstat` 防软链与 `LockRepo` 仓库写锁。

---

## 4. `P1-4`：AI 自愈提示与多客户端审计溯源

### 4.1 拦截自愈提示（`allowed_hint`）
- **改动锚点**：`internal/policy/evaluator.go`（`EvalResult`）、`internal/mcpserver/server.go`（`ToolResponse`）。
- 新增 `AllowedHint []string`（JSON 字段 `allowed_hint,omitempty`）：
  - `exec.subcommand_not_allowlisted` / `exec.missing_subcommand` → 返回该工具已放行的 `rule.Subcommands`（若含 `allowed_scripts` 附带 `"run <script>"`）。
  - `exec.script_not_allowlisted` → 返回 `rule.AllowedScripts`。
  - `exec.host_not_allowlisted` → 返回 `rule.AllowHosts`。
  - `git.remote_or_rewrite` → 返回 `p.Git.AutoAllow`。
  - 安全红线拦截（`security.hard_deny_*`、`workspace.boundary`）**绝不返回 `allowed_hint`**，防止泄露敏感路径规则。

### 4.2 多客户端来源溯源
- **改动锚点**：`internal/mcpserver/stdio_bridge.go`、`internal/security/security.go`、`internal/mcpserver/server.go`、`internal/audit/logger.go`。
- **契约**：
  1. `gdg proxy-stdio` 新增 `--client <name>`（如 `gemini-mac`、`cursor`、`claude-desktop`、`antigravity`、`gemini-cli`，未传默认为 `stdio`），转发请求时附带请求头 `X-GDG-Client: <sanitized-name>`（仅允许 `[a-zA-Z0-9._-]`，长度上限 32）。
  2. `HTTPGuardDynamicWithStats` 提取并清洗 `X-GDG-Client` 注入 `request.Context()`（直连 HTTP 未带该头时记为 `http`）。
  3. `audit.Event` 新增 `Client string`（`json:"client,omitempty"`），菜单栏事件行展示紧凑来源胶囊（例如 `cursor`、`gemini`）。

---

## 5. `P1-2`：原生独立 `SettingsWindow` 与「技术栈预设包」Schema

### 5.1 双形态分工与 Swift 源码拆分
- **Popover（`392pt`，高频秒开）**：顶部双层状态条、热重载错误告警条（按需）、更新就绪提示条（按需）、模式切换卡（含可选 15m/30m/1h 定时自动恢复 `P2-3`）、工作区快捷胶囊（多选/重名消歧/撤销 `P2-1`）、活跃后台任务与 loopback 预览链接（`P2-4`）、Kill Switch、最近 15 条审计流，以及底栏 **`⌘,` 打开设置窗口**。
- **独立 `SettingsWindow`（`⌘,`，`680 × 520pt`）**，设 4 个一级页面：

| 页面 | 核心功能 | 后端交互 |
| :--- | :--- | :--- |
| **1. 技术栈预设（Profiles）** | 按语言栈分组的预设开关卡（展示放行子命令、风险等级、排除的高危入口），支持一键启用/关闭 | `GET /v1/profiles`、`POST /v1/profiles` |
| **2. 工作区与安全（Workspaces）** | 完整路径列表、多选添加、Finder 定位、删除撤销、只读展示 `hard_deny_paths` 与 `extra_paths`、桌面通知与自动检查更新开关 | `POST /v1/workspaces`、`GET /v1/status` |
| **3. 客户端接入中心（Clients）** | 自动探测本机已安装的 5 类客户端，标准 JSON 客户端支持 Diff 预览 + `.bak` 一键写入；Gemini for Mac 提供步进粘贴 + 实时脉冲绿勾检测 | 本地只读探测 + `GET /v1/status` |
| **4. 审计检索（Audit）** | 按关键词、决策类型、客户端来源筛选最近 200 条审计记录，一键复制详情或打开完整日志 | `GET /v1/audit?limit=200&decision=...&client=...&q=...` |

- **Swift 源码目录拆分**（拆解当前 ~39 KB 单文件 `GDGMenuBarApp.swift`）：
  ```text
  macos/GDGMenuBar/Sources/GDGMenuBar/
  ├── GDGMenuBarApp.swift            # @main App 入口（MenuBarExtra + SettingsWindow Scene）
  ├── Views/
  │   ├── PopoverView.swift
  │   ├── EventRowView.swift
  │   ├── SettingsWindowView.swift
  │   ├── ProfilesTabView.swift
  │   ├── WorkspacesTabView.swift
  │   ├── ClientsTabView.swift
  │   └── AuditSearchTabView.swift
  └── Services/
      ├── GatewayStore.swift
      ├── DaemonBootstrapper.swift
      ├── ClientConfigDetector.swift
      ├── NotificationManager.swift
      ├── MenuBarIconRenderer.swift
      ├── UnixSocketClient.swift
      ├── L10n.swift
      └── Updater/
          ├── AppUpdateModels.swift
          ├── AppUpdateSecurity.swift
          ├── AppUpdateDownloader.swift
          └── AppUpdateChecker.swift
  ```

### 5.2 技术栈预设包（Stack Profiles）Schema 与 UDS 契约

预设定义由 Go 后端内置（单一事实源，严禁前端拼写 YAML），写入 `policy.yaml` 复用 `yaml.v3` AST 原子更新 `binaries.auto_allow` 与 `extra_paths`，不引入新配置文件。

| `id` | 名称 | 风险级别 | 注入的 `binaries.auto_allow` 规则 | 补充 `extra_paths` | 明确排除项（安全红线） |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `go` | Go | `STANDARD` | `go`: `build, test, vet, fmt, mod, get, list, version, env` | `~/go/bin` | `go run` |
| `rust` | Rust / Cargo | `STANDARD` | `cargo`: `check, clippy, test, build, fmt, metadata, tree` | `~/.cargo/bin` | `cargo run`、`cargo install` |
| `swift` | Swift / Xcode | `STANDARD` | `swift`: `build, test, package`; `xcodebuild`: all (deny `-exportArchive`) | — | `swift run` |
| `node` | Node / pnpm / npm | `STANDARD` | `pnpm` / `npm`（当前安全子命令与 `allowed_scripts`） | — | `node`、`pnpm exec`、`npx` |
| `dotnet` | .NET | `STANDARD` | `dotnet`: `restore, build, test, format, tool, list, nuget` | `~/.dotnet` | `dotnet run` |
| `python` | Python（静态检查与测试） | `TRUSTED_REPO` | `ruff`: `check, format, version`; `mypy`: all; `pytest`: all; `uv`: `sync, lock, tree, pip, version` | `~/.local/bin` | `python`、`python3`、`uv run` |
| `readonly_cli` | 扩展只读排查工具 | `LOW` | `tree`, `stat`, `file`, `diff`（全部 `workspace_paths_only: true`） | — | 任何写/删/执行参数 |

#### 新增 UDS 接口（仅 `0600` Unix Socket）
1. `GET /v1/profiles`：返回全部预设元数据及当前 `enabled` 状态。
2. `POST /v1/profiles`（`{"id": "python", "enabled": true}`）：
   - `enabled: true`：仅合并预设中尚未存在的二进制/子命令，**不覆盖**用户自定义的更严格 `deny_flags`。
   - `enabled: false`：仅移除该预设托管的二进制条目，不影响用户其他手工规则。
3. `GET /v1/audit?limit=200&decision=all|alerts&client=&q=`：`audit.Logger` 内存环形缓存从 `20` 扩至 `200` 条（`< 150 KB`），支持毫秒级筛选。

---

## 6. `P1-3`：多客户端接入向导与纯原生自动更新体系

### 6.1 多客户端探测与安全写入契约（`ClientConfigDetector.swift`）

| 客户端 | 探测目标路径 | 接入模式 |
| :--- | :--- | :--- |
| **Gemini for Mac** | `com.google.GeminiMacOS` 偏好设置 + `/v1/status` | **步进引导 + 实时脉冲验证**（复制 `~/.local/bin/gdg proxy-stdio --client gemini-mac`，收到首条请求即变绿闭环） |
| **Cursor** | `~/.cursor/mcp.json` | **JSON Diff 预览 → 自动生成 `.bak` → 原子合并 `mcpServers.gdg`**（带 `--client cursor`） |
| **Claude Desktop** | `Claude/claude_desktop_config.json` | 同上（带 `--client claude-desktop`） |
| **Antigravity / Gemini CLI** | `~/.gemini/config/mcp_config.json` | 同上；同时检测到 Gemini for Mac 时弹出**同名 ID 冲突提示**并推荐区分名称或独立插件目录 |

### 6.2 纯原生自动更新引擎与分发闭环（参考 `MacAppCleaner` 架构）

暂不引入 Homebrew Tap Cask 与 Sparkle，采用与 `MacAppCleaner` 一致的**零第三方依赖、Fail-Closed 原生自动更新 + `install.sh` + `scripts/release.sh`** 体系，并针对 GDG 的内嵌守护进程架构做 4 项专项适配：

#### 1. 安全更新流水线（`Services/Updater/`）
- **核心常量锚定**：
  - `expectedBundleIdentifier = "com.local.gdg.app"`
  - `githubOwner = "TrickPipiLiu"`，`githubRepo = "Gemini-Dev-Gateway"`
  - `tempDirectoryPrefix = "GDG-Update-"`
- **状态机与触发节奏**：单一 `AppUpdateStatus`（`idle → checking → available → downloading(silent) → verifying(stage, silent) → readyToRestart → installing / failed`）；启动延迟 `8s` 首次静默检查，之后每 `2h` 轮询；支持「跳过此版本」与设置内关闭自动检查。
- **Fail-Closed 校验链**：
  1. 严格 URL 白名单（仅放行 `github.com/TrickPipiLiu/Gemini-Dev-Gateway/releases`、`objects.githubusercontent.com`、`release-assets.githubusercontent.com`，阻断 `..` 与编码穿越）。
  2. 强制同时存在扁平自更新 `.zip`（`Gemini-Dev-Gateway-v<ver>.zip`）与精确配对的 `.zip.sha256`，经 `CryptoKit.SHA256` 流式校验通过后方可进入解压。
  3. `0700` 临时目录 `/usr/bin/ditto` 解压，禁止跟随符号链接，校验 `CFBundleIdentifier == "com.local.gdg.app"`。
  4. 双轨签名过渡裁决（严禁官方 Developer ID / TeamIdentifier 向 Ad-hoc 或陌生证书降级）+ 点击重启前 TOCTOU 二次 `codesign --verify --deep --strict` 复核。
  5. `SecureFileWriter`（`O_CREAT | O_EXCL | O_NOFOLLOW` + `fchmod 0700` + `fsync`）写出位置参数化替换脚本（`$1..$5` 传参防注入）：等待旧 PID 退出 → 备份旧 `.app` → 原子 `mv` 换入新 `.app`（失败立即自动回滚）→ 清除 `quarantine` → 拉起新应用（无 `/Applications` 写权限时提权并以用户态重启）。

#### 2. GDG 专属适配（4 项关键差异）
1. **内嵌 `launchd` 守护进程无缝收敛**：替换脚本无需触碰 `launchctl`；新版 `Gemini Dev Gateway.app` 拉起后，直接复用现有 `DaemonBootstrapper.needsDaemonReload(runningSHA256:)` 与 `syncLocalBinIfNeeded()`，自动完成 `com.local.gdg` 守护进程热切换与 `~/.local/bin/gdg` 实体二进制同步。
2. **活跃后台任务守卫（对标清理守卫）**：点击「立即重启更新」前检查 `store.activeBGJobs > 0`；若有运行中的受管后台服务，弹出轻量确认框提示“更新会重启守护进程并终止当前 N 个后台任务”，由用户决定立即更新或稍后。
3. **零 Gatekeeper `install.sh`（默认免弹窗）**：提供仓库根目录一键终端安装脚本，完整执行 GitHub API 查询 + 强制 SHA-256 + `codesign --verify` + 原子安装与回滚 + 清除 `quarantine`。因 GDG 无需 TCC 完全磁盘访问权限，默认**不强制创建本机 10 年自签证书**（以可选 `--local-cert` 保留）。
4. **Go + Swift 双端版本号单一真源**：新增 `scripts/release.sh`（`--bump <X.Y.Z>` / `--check` / `--tag`），统一同步版本基线（Go `main.Version`、`Info.plist` 与 `AppUpdateChecker` 回退常量），并规定 GitHub Release 标准化 4 项资产：
   - `Gemini-Dev-Gateway-v<ver>.zip` + `Gemini-Dev-Gateway-v<ver>.zip.sha256`（顶层扁平 `.app`，供应用内自更新与 `install.sh`）
   - `Gemini-Dev-Gateway.dmg` + `Gemini-Dev-Gateway.dmg.sha256`（供手动拖拽安装）

#### 3. 菜单栏 UI 集成
- Popover 顶部仅在 `readyToRestart` 或 `available` 时显示紧凑提示条：**「新版本 vX.Y.Z 已就绪 · 立即重启更新 / 跳过」**（静默下载期间零打扰）。
- 设置齿轮菜单与 `SettingsWindow` 提供 **「检查更新…」**、自动检查开关与当前版本/签名状态展示。

---

## 7. 分波次实施路线与验收门禁

| 波次 | 范围 | 核心交付物 | 强制门禁 |
| :--- | :--- | :--- | :--- |
| **Wave 1：内核可靠性与 AI 实用感** | `P0-1`、`P0-2`、`P1-1`、`P1-4` | 模式持久化、`LastReloadError` 透传、`dev_fs_edit` v2（分段读 + `multi_patch`）、`allowed_hint` + `X-GDG-Client` 溯源 | `go vet ./...`、`go test -race ./...` 全绿，新增重启持久化、大文件分段读、批量补丁原子回滚与多端来源单测 |
| **Wave 2：设置窗口与技术栈预设** | `P1-2`、`P2-1`、`P2-2`、`P2-3`、`P2-4` | UDS `/v1/profiles` & `/v1/audit`、SwiftUI 视图拆分、`SettingsWindow`（`⌘,`）、工作区多选/撤销、原生通知与 loopback 链接 | `swift build -c release` 零警告；实机验证勾选预设保注释写回、坏 YAML 3 秒内弹出告警条 |
| **Wave 3：多客户端向导与原生自更新** | `P1-3` + `v0.6.0` 文档同步 | `ClientConfigDetector`（Diff + `.bak`）、`Services/Updater/` 原生自更新引擎、`install.sh`、`scripts/release.sh`、扁平自更新 ZIP 打包 | `AppUpdateSecurity` 全量安全单测全绿；`codesign --verify --deep --strict`；实机验证上一版本应用内一键重启更新并自动完成守护进程 SHA-256 收敛 |
