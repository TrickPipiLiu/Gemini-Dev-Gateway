# Gemini Dev Gateway (GDG) 架构设计文档（v1.9）

**简体中文** | [English](docs/DESIGN.en.md)

- **项目名称**：`gemini-dev-gateway`（CLI / 守护进程二进制名：`gdg`，macOS 应用：`Gemini Dev Gateway.app`）
- **版本**：`v1.9`（已同步 v0.9.0 控制面 `POST /v1/limits` 限额原子写回、未启用 Profile 缺失工具预检、主弹窗顶底固定防裁切模块化架构与 `GatewayStateReconciler` 状态机加固；历史 `v0.8.0` 设计基线见 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md`）
- **目标平台**：macOS（Apple Silicon 优先）
- **核心定位**：面向 Gemini for Mac 的本地 MCP 策略网关（Policy-Gateway Bridge），在不与 Antigravity 混用额度的前提下，提供「常规研发零弹窗自动放行 + 高危操作原生人工审批 + 宿主机完整工具链与网络 + 确定性代码级安全边界」的工程代理底座。

---

## 1. 背景、目标与非目标

### 1.1 问题背景
Gemini for Mac 内置的本地执行能力存在两难限制：
1. **离线沙箱（`RequiresNetworkAccess: false`）**：免审批但完全断网，且文件系统仅限 Connected Folders 与代理沙箱目录，导致 `dotnet restore`、`pnpm install`、`git pull/fetch`、Docker Socket、宿主机 `ssh-agent` 与本地数据库调试频繁受阻。
2. **联网执行（`RequiresNetworkAccess: true`）**：每次调用均强制人工弹窗确认，缺乏白名单与分级审批机制，研发主循环被打断。
3. **通用 MCP（如 `desktop-commander`）**：工具数量多（Token 占用高），且将所有写入与进程执行粗粒度标为 `destructiveHint: true`，依然频繁弹窗，同时缺少针对研发命令的 AST 级安全护栏。

### 1.2 设计目标
- **分级自动审批**：通过 MCP 双通道（`destructiveHint: false` vs `true`）结合本地确定性策略引擎，实现 `AUTO_ALLOW`（零弹窗）、`REQUIRE_APPROVAL`（原生确认卡人工审核）、`HARD_DENY`（网关直接拦截）三级管控。
- **确定性安全边界**：安全约束由 Go 代码内核与 AST 解析器强制执行，不依赖大模型提示词自觉，抵御误操作与间接 Prompt 注入。
- **原生研发体验**：完整访问宿主机工具链（`.NET`、`Swift/Xcode`、`Node/pnpm`、`Git`、`Docker`）与网络，支持后台开发服务托管（`dev_bg`）、输出防爆截断与密钥脱敏。
- **低开销与高可用**：单文件 Go 二进制常驻（`< 20 MB` RSS），通过 `launchd` 开机自启，支持策略热重载。

### 1.3 非目标（Non-Goals）
- **不替代 Connected Folders 内置文件工具**：Connected Folders 内的常规读、搜、单文件编辑继续使用 Gemini 原生 `client:view_file` / `client:grep_search` / `client:replace_file_content`。
- **不接管生产数据库 MCP**：`prod-finance-ro` 保持独立隔离与严格人工确认，不并入研发网关。
- **不做远端/多租户网关**：严格限定本机回环（`127.0.0.1`）与本地单用户使用。

---

## 2. 技术选型与权衡

| 模块 | 选型 | 核心理由 |
| :--- | :--- | :--- |
| **核心守护进程** | **Go 1.23+（单文件静态 arm64 二进制）** | 零运行时依赖、内存占用极低、冷启动毫秒级；原生 `syscall.SysProcAttr{Setpgid: true}` 精准回收进程组；`launchd` 托管简单可靠。 |
| **MCP SDK 与传输** | **官方 `github.com/modelcontextprotocol/go-sdk` + Streamable HTTP (`127.0.0.1:8770/mcp`)** | 与现有本机 MCP（`8765`/`8766`）模式一致；支持跨会话持久托管后台进程、配置热重载、审计流聚合。Phase 0 优先验证 Streamable HTTP 与 Gemini for Mac 兼容性（若官方 SDK 有协议差异可无缝切换 `mark3labs/mcp-go`）。 |
| **Shell AST 与路径匹配** | **`mvdan.cc/sh/v3/syntax` + `github.com/bmatcuk/doublestar/v4`** | Go 标准库 `filepath.Match` 不支持 `**` 通配符，必须使用 `doublestar/v4` 确保黑名单生效；`mvdan.cc/sh` 提供完整 POSIX/Bash AST 白名单校验。 |
| **策略配置** | **YAML (`~/.config/gdg/policy.yaml`) + Go 安全内核** | 声明式规则易读易维护，支持 `fsnotify` 热加载与 `atomic.Pointer` 无锁切换；核心安全不变量硬编码在内核中防止误配（全部采用 Fail-Closed 默认拒绝语义）。 |
| **本机伴侣端（Phase 3）** | **SwiftUI `MenuBarExtra` + Unix Socket (`0600`)** | 极低功耗常驻菜单栏，提供 `Auto / Review / Read-Only` 模式切换、实时审计流、Kill Switch 及可选 Touch ID 本机二次确认。 |

---

## 3. 系统分层架构

```mermaid
flowchart TB
    subgraph Client["客户端层"]
        GM["Gemini for Mac"]
        MB["SwiftUI 菜单栏伴侣端 (Phase 3)"]
    end

    subgraph Transport["接入与防伪层 (127.0.0.1:8770)"]
        SEC["Host 白名单 + Origin 拒绝 + Bearer Token"]
        ROT["双通道 MCP 路由 (Lane A / Lane B)"]
    end

    subgraph PDP["策略决策层 (PDP)"]
        MODE["全局模式闸门 (AUTO_DEV / REVIEW_ALL / READ_ONLY / TURBO)"]
        HD["内核硬拒绝检查 (Hard Deny AST / 路径 / sudo)"]
        AST["白名单 AST 解析 (mvdan.cc/sh) + realpath 归一化"]
        RULE["规则评估器 (policy.yaml + 信任仓库覆盖)"]
    end

    subgraph PEP["受控执行层 (PEP)"]
        EXEC["Direct execve / 受控执行器"]
        BG["后台进程托管器 (PGID 隔离 + 1MB 环形缓冲)"]
        REDACT["输出截断 (4KB+12KB) + 密钥脱敏"]
    end

    subgraph Obs["审计与状态层 (0700/0600)"]
        LOG["轮转审计日志 (audit.jsonl) + 溢出日志"]
    end

    GM --> SEC --> ROT
    MB -->|"Unix Socket (~/.local/run/gdg.sock)"| MODE
    ROT -->|"Lane A (destructiveHint=false)"| MODE
    ROT -->|"Lane B (destructiveHint=true, 已通过原生审批卡)"| MODE
    MODE -->|"READ_ONLY 阻断写入与 Lane B"| HD
    HD -->|"HARD_DENY"| LOG
    HD -->|"Lane B 通过内核红线"| EXEC
    HD -->|"Lane A 继续白名单校验"| AST --> RULE
    RULE -->|"AUTO_ALLOW"| EXEC
    RULE -->|"ESCALATE"| ROT
    RULE -->|"HARD_DENY"| LOG
    EXEC --> BG
    EXEC --> REDACT --> GM
    EXEC --> LOG
```

### 3.1 控制面与数据面职责
1. **接入与防伪层**：
   - 仅绑定 `127.0.0.1:8770`（禁止 `0.0.0.0`）。
   - 强制校验 `Host` 头部必须为 `127.0.0.1:8770` 或 `localhost:8770`。
   - **硬拒绝任何携带 `Origin` 头的请求**，彻底防御浏览器标签页 CSRF 与 DNS Rebinding 攻击。
   - 支持可选静态 `Authorization: Bearer <token>` 校验。
2. **双通道升级协议（全路径经过 PDP）**：
   - **全局模式闸门**：
     - `AUTO_DEV`（默认）：Lane A 命中白名单自动放行，高危升级至 Lane B；Lane B 过内核 `Hard Deny` 后执行。
     - `REVIEW_ALL`：Lane A 一律返回 `ESCALATION_REQUIRED`，强制所有执行走 Lane B 人工审批。
     - `READ_ONLY`：仅放行 `gateway_status` 及只读查询，**硬阻断所有写入与全部 Lane B 调用**（Kill Switch 一键切换至此模式并覆盖 `TURBO`）。
     - `TURBO`（极速审批，按需显式开启）：Lane A 的 `dev_exec` 与 `dev_shell_safe` 跳过严格白名单/AST 节点白名单，改为执行工作区边界 + 内核硬拒绝（`CheckHardDenyCommand` / `CheckHardDenyScript`）+ Git 远端审批守护（`InspectShellGitCalls`，`git push`/`reset`/`rebase`/`clean`/`tag`/`cherry-pick` 仍返回 `ESCALATION_REQUIRED` 引导至 `elevated_git_remote`，`git.deny_flags` 仍 `HARD_DENY`），从而实现工作区内任意研发脚本（含 `python3 - << 'EOF'` heredoc）零弹窗流转。
   - **Lane A（自动通道，`destructiveHint: false`）**：经 PDP 完整流水线裁决；若命中高危规则，拒绝执行并返回结构化升级载荷：
     ```json
     {
       "status": "ESCALATION_REQUIRED",
       "risk_level": "HIGH",
       "rule_id": "git.remote_mutation",
       "reason": "git push 会修改远端分支，需人工确认",
       "recommended_tool": "elevated_git_remote"
     }
     ```
   - **Lane B（审批通道，`destructiveHint: true`）**：Gemini 收到升级响应后改调 Lane B，由 Gemini for Mac 弹出原生审批卡片，清晰呈现 `reason`、`command`、`cwd`。用户点击放行后，**仍必须经过 PDP 模式闸门与内核 `Hard Deny` AST 校验**（阻断 `sudo`、`rm -rf /`、读取 `~/.ssh` 私钥等），通过后才进入执行器。
   - **客户端策略变更兜底（Phase 3 预留）**：若未来 Gemini for Mac 客户端收紧 `destructiveHint: false` 的免审逻辑，可在网关层开启 `native_approval_fallback`，挂起高危 HTTP 请求（默认 60s 超时）并通过 Unix Socket 唤起 SwiftUI 原生审批浮窗（支持「本次允许 / 本会话允许 / 拒绝 + Touch ID」）。
3. **受控执行层（PEP）**：
   - **Direct `execve`**：`dev_exec` 接收 `bin` + `args[]`，绝不隐式拼接 `/bin/sh -c`。
   - **显式环境变量与 `PATH` 合成**：解决 macOS `launchd` 默认 `PATH` 残缺问题，按 `env_passthrough` + `env_static` + `extra_paths` 合成干净的执行环境。
   - **进程组隔离**：子进程统一设置 `Setpgid: true`，超时或停止时向 `-pgid` 发送 `SIGTERM`，宽限 3 秒后发 `SIGKILL`，杜绝孤儿进程。
   - **输出防爆截断与私密落盘**：单次工具返回内联上限默认 `16 KB`（保留头部 `4 KB` + 尾部 `12 KB`，中间附截断提示）；完整输出写入 `~/.local/state/gdg/logs/<trace_id>.log`（目录 `0700`、文件 `0600`，避免 `/tmp` 全局可读泄露，24 小时自动清理）。
   - **密钥脱敏**：stdout/stderr 返回 LLM 前统一通过正则过滤器脱敏（Private Key 块、Bearer/JWT、常见云 API Key、数据库连接串 `Password=`/`Pwd=` 字段）。

---

## 4. MCP 工具契约规范

收敛为 **8 个强语义正交工具**，最大化策略校验精度并压缩工具定义 Token 开销。

### 4.1 Meta 工具（只读状态）
| 工具名 | 注解 | 参数 | 说明 |
| :--- | :--- | :--- | :--- |
| `gateway_status` | `readOnlyHint: true`, `destructiveHint: false` | 无 | 返回当前运行模式（`TURBO` / `AUTO_DEV` / `REVIEW_ALL` / `READ_ONLY`）、允许的工作区路径、活跃后台进程计数、当前客户端生效的 `effective_sync_wait_sec`、按策略代数缓存的裸名 `missing_bins` 与最近 5 条拦截记录。 |

### 4.2 Lane A 工具（自动放行通道，`destructiveHint: false`）
| 工具名 | 参数 | 核心校验规则 |
| :--- | :--- | :--- |
| `dev_exec` | `bin: string`, `args: string[]`, `cwd: string`, `timeout_sec?: int` | `cwd` 必须在工作区内；`AUTO_DEV` 模式下按 `leading_value_flags` 精准提取子命令后匹配 `binaries.auto_allow`（Fail-Closed）、校验 `deny_flags` 与 `hard_deny_paths`；`TURBO` 模式下跳过白名单限制并支持工作区相对路径可执行文件（如 `.venv/bin/python`，由 `resolveExecutable` 按 `cwd` 解析），强制执行 `CheckHardDenyCommand` 与 Git 远端审批/禁用参数守护；经 Managed-From-Birth 托管并在超过客户端 `client_sync_wait_sec` 时自动转入 `task` 池（`detached: true`）。 |
| `dev_shell_safe` | `script: string`, `cwd: string`, `timeout_sec?: int` | 零弹窗首选 Shell 工具：`AUTO_DEV` 模式下采用**严格 AST 节点白名单**（`mvdan.cc/sh/v3/syntax`，仅允许 `\|`/`&&`/`\|\|`、纯字面量参数与工作区内安全重定向，Here-Doc/循环/变量展开一律返回 `ESCALATION_REQUIRED`）；`TURBO` 模式下切为 `CheckHardDenyScript` + `InspectShellGitCalls`，允许工作区内任意脚本（含 `python3 - << 'EOF'` heredoc）零弹窗执行，同时仍硬拒绝内核红线并将 `git push`/`reset`/`rebase`/`clean`/`tag`/`cherry-pick` 升级至 `elevated_git_remote`；超客户端软等待时间自动转入 `task` 池。 |
| `dev_git` | `action: enum`, `args?: string[]`, `cwd: string` | `action` 仅限 `status/diff/log/show/add/commit/fetch/pull/branch/checkout/switch/stash`；硬屏蔽 `-c`、`-C`（强制走 `cwd`）、`--config-env`、`--upload-pack` 等参数；保持纯同步执行（不跨后台协程持 `LockRepo`），强制注入 `GIT_TERMINAL_PROMPT=0` 与 `GIT_SSH_COMMAND="ssh -o BatchMode=yes"` 防止交互挂起，并通过透传 `SSH_AUTH_SOCK` 复用宿主机 `ssh-agent` 认证。 |
| `dev_fs_edit` | `op: "read"\|"write"\|"patch"\|"multi_patch"\|"batch_read"\|"batch_patch"`, `path?: string`, `reads?: FSReadItem[]`, `file_edits?: FSFilePatch[]` 等 | `Path` 改为 `omitempty` 并严格互斥校验；经 `realpath` 与 `os.Lstat` 严禁逃逸出 `workspaces`、命中 `hard_deny_paths` 或跟随软链；`batch_read` 支持最多 10 项 / `256 KB` 共享预算（安全违例整批 `HARD_DENY` 零返回，良性 `ENOENT` 单项报错）；`batch_patch` 支持最多 10 文件 / 40 处唯一替换 / 原文件与改后累计均限 `10 MB`，采用规范路径去重 + 字典序 `LockRepos` + Phase-1 全检 + Phase-2a 预写 `fsync` + Phase-2b 异常自动回滚。 |
| `dev_bg` | `action: "start"\|"wait"\|"logs"\|"status"\|"stop"\|"list"`, `job_id?: string`, `bin?: string`, `args?: string[]`, `script?: string`, `cwd?: string`, `timeout_sec?: int`, `wait_sec?: int`, `tail_lines?: int` | 双配额池隔离长驻 `service`（默认 5 个、空闲 TTL 2 小时）与瞬态 `task`（默认 8 个、硬截止 `timeout_sec`）；`start` 强制 `bin`/`script` 互斥并拒绝负 `timeout_sec`（`script` 经 `EvaluateShellSafe` 校验）；`wait` 按客户端软等待上限夹紧并完成态去重 `BGLogs`；`LogsWithResult` 强制 `MaxInlineOutputBytes`（16 KB）字节封顶；`BGJobInfo` 入池即脱敏摘要化。 |

### 4.3 Lane B 工具（高危人工审批通道，`destructiveHint: true`）
| 工具名 | 参数 | 核心校验规则 |
| :--- | :--- | :--- |
| `elevated_exec` | `command: string`, `cwd: string`, `reason: string`, `timeout_sec?: int` | 高危回落通道（仅在 Lane A 返回 `ESCALATION_REQUIRED` 后调用），必定触发原生审批卡；用户放行后先经 `READ_ONLY` 模式检查，再由 `mvdan.cc/sh` AST 解析执行内核 `hard_deny` 检查（阻断 `sudo`、`rm -rf /`、`mkfs`、`dd`、读取 `~/.ssh` 私钥等）；支持超过客户端软等待窗口后自动转入 `task` 池并保留 `lane: "B"` 终态审计（后续 `dev_bg(wait)` 零二次弹窗）。 |
| `elevated_git_remote` | `action: "push"\|"reset"\|"rebase"\|"clean"\|"tag"`, `args?: string[]`, `cwd: string`, `reason: string` | 触发原生审批卡；同样注入 `GIT_TERMINAL_PROMPT=0` 与 `BatchMode=yes`；对 `--force` 推送至 `main`/`master` 在卡片 `reason` 与审计日志中显式标记 `CRITICAL`。 |

---

## 5. 策略配置规范（`~/.config/gdg/policy.yaml`）

配置遵循 **Fail-Closed（默认拒绝）** 原则：必须显式声明 `allow_all_subcommands: true` 或非空 `subcommands` 列表，空配置一律拒绝。

```yaml
version: 1
mode: AUTO_DEV # AUTO_DEV | REVIEW_ALL | READ_ONLY | TURBO

server:
  listen: "127.0.0.1:8770"
  auth_token_env: "GDG_AUTH_TOKEN" # 可选，为空时仅做 Host/Origin 校验

workspaces:
  - ~/Projects

hard_deny_paths:
  - ~/.ssh/**
  - ~/.aws/**
  - ~/.kube/**
  - ~/Library/Keychains/**
  - "**/.env"
  - "**/.env.*"
  - "**/*.pem"
  - "**/*.key"
  - "**/*id_rsa*"
  - "**/*id_ed25519*"

# 解决 launchd 默认 PATH 缺失问题，按顺序前置拼接到执行环境 PATH
extra_paths:
  - /opt/homebrew/bin
  - /usr/local/bin
  - ~/.dotnet
  - ~/.local/bin

env_passthrough:
  - PATH
  - HOME
  - USER
  - SHELL
  - LANG
  - LC_ALL
  - TMPDIR
  - SSH_AUTH_SOCK # 供 dev_git 复用宿主机 ssh-agent（禁止工具参数直接读 ~/.ssh/**）
  - DOTNET_ROOT
  - DOTNET_CLI_TELEMETRY_OPTOUT
  - NUGET_PACKAGES
  - NVM_DIR
  - PNPM_HOME
  - DEVELOPER_DIR

env_static:
  GIT_TERMINAL_PROMPT: "0"
  GIT_SSH_COMMAND: "ssh -o BatchMode=yes"

binaries:
  auto_allow:
    dotnet:
      subcommands: ["restore", "build", "test", "format", "tool", "list", "nuget"]
    swift:
      subcommands: ["build", "test", "package"] # swift run 涉及任意代码执行，按需走 elevated 或信任仓库覆盖
    xcodebuild:
      allow_all_subcommands: true
      deny_flags: ["-exportArchive"]
    pnpm:
      leading_value_flags: ["--filter", "-F", "--dir", "-C"]
      subcommands: ["install", "build", "test", "lint", "typecheck", "list"]
      allowed_scripts: ["build", "test", "lint", "typecheck", "dev"] # 仅允许 pnpm run <allowed_scripts>
    npm:
      subcommands: ["ci", "install", "test", "ls"]
      allowed_scripts: ["build", "test", "lint", "typecheck", "dev"]
    docker:
      leading_value_flags: ["--context", "-c"]
      subcommands: ["ps", "logs", "inspect", "images", "stats", "version", "info"]
    rg:
      allow_all_subcommands: true
    fd:
      allow_all_subcommands: true
      deny_flags: ["-x", "--exec", "-X", "--exec-batch"]
    jq:
      allow_all_subcommands: true
    ls:
      allow_all_subcommands: true
    cat:
      allow_all_subcommands: true
    head:
      allow_all_subcommands: true
    tail:
      allow_all_subcommands: true
    wc:
      allow_all_subcommands: true
    which:
      allow_all_subcommands: true
    curl:
      allow_all_subcommands: true
      allow_hosts: ["localhost", "127.0.0.1", "::1"] # 经 net/url 严格解析 Hostname()
      deny_flags: ["-L", "--location", "-d", "--data", "--data-raw", "--data-binary", "-F", "--form", "-T", "--upload-file"]

git:
  auto_allow: ["status", "diff", "log", "show", "add", "commit", "fetch", "pull", "branch", "checkout", "switch", "stash"]
  escalate: ["push", "reset", "rebase", "clean", "tag", "cherry-pick"]
  deny_flags: ["-c", "-C", "--config-env", "--upload-pack", "--receive-pack"]

limits:
  max_inline_output_bytes: 16384
  head_bytes: 4096
  tail_bytes: 12288
  default_timeout_sec: 120
  max_timeout_sec: 600
  max_bg_jobs: 5
  max_bg_log_bytes: 1048576 # 单 Job 环形缓冲上限 1 MB
  bg_idle_ttl_min: 120
  audit_max_size_mb: 20
  audit_max_backups: 5
  spill_log_ttl_hours: 24

# [Future Roadmap（未实现）] 仓库级覆盖（.gdg.yaml）与 trusted_repo_overrides 尚未落地，
# 若旧配置包含该字段，启动时会输出 [warn] 告警并忽略。
```

### 5.1 仓库级覆盖（`.gdg.yaml`）安全原则（Future Roadmap，未实现）
- 当前版本尚未实现仓库根目录 `.gdg.yaml` 与 `trusted_repo_overrides` 加载逻辑（旧配置中若保留该字段，启动时会记录 `[warn]` 日志并忽略，保持 YAML 向后兼容）。
- 未来若引入该机制，必须坚持**默认只收紧不放宽**且**绝不突破内核红线**的原则：未登记仓库严禁新增 `auto_allow`，任何仓库级覆盖都不得绕过 `hard_deny_paths`、路径逃逸校验与 `sudo` 拦截。

---

## 6. 信任边界与安全威胁模型

### 6.1 明确信任边界（Trust Boundary）
GDG 是**应用层代理策略网关**，而非 OS 内核级强隔离容器：
- **防什么**：防止 LLM 幻觉误删/误推、防止间接 Prompt 注入滥用工具读取凭据或外传数据、防止越界访问非工作区目录、防止失控进程与上下文爆炸。
- **不防什么**：不防恶意第三方依赖包在 `pnpm install` / `dotnet build` / `swift test` 执行期间通过构建钩子主动发起的供应链攻击（因为编译器与包管理器本身以当前用户权限运行）。若需对不可信第三方仓库防供应链攻击，应在构建时显式加 `--ignore-scripts` 或在容器/独立沙箱中运行。

### 6.2 威胁向量与代码级缓解措施

| 威胁向量 | 攻击场景示例 | 代码级缓解措施 |
| :--- | :--- | :--- |
| **解释器逃逸（RCE）** | `node -e "..."` 或 `pnpm exec sh -c "..."` 直接绕过所有策略 | 从 `auto_allow` 移除 `node` 与 `pnpm exec`；`pnpm/npm run` 仅放行显式脚本名白名单；`fd` 禁用 `-x`/`-X`。 |
| **参数走私（Flag Smuggling）** | `git -c core.fsmonitor="..."` 或 `--config=~/.env` | 结构化 `dev_git` 禁用 `-c`/`-C`；`dev_exec` 拆解 `--flag=value` 形式并逐一过路径黑名单。 |
| **Shell AST 绕过** | `<(...)` 进程替换、`$(...)` 命令替换、`eval`、`env sudo`、`bash -c "rm -rf /"` | `dev_shell_safe` 采用严格 AST 节点白名单；`elevated_exec` 通过 `CheckHardDenyScript` 解包 `env`/`command`/`nohup`/`xargs`、递归校验静态 `-c` 脚本并对动态 `-c` 严格 fail-closed，同时对所有 `rm`（含非递归）强制工作区校验。 |
| **软链逃逸（Symlink Escape）** | 在工作区内建软链指向 `~/.ssh` 后读写 | 相对路径先基于 `cwd` 拼接，再对路径及父目录执行 `filepath.EvalSymlinks`，用 `doublestar/v4` 校验 `hard_deny_paths` 与 `workspaces` 前缀。 |
| **恶意仓库自提权** | 克隆外部仓库自带 `.gdg.yaml` 给自己加白名单 | 当前版本不加载任何仓库级 `.gdg.yaml`（已收敛至 Future Roadmap）；未来若开启须命中 `trusted_repo_overrides`。 |
| **本地 CSRF / DNS Rebinding** | 浏览器网页向 `127.0.0.1:8770/mcp` 发 POST | 强校验 `Host` 头 + 硬拒绝所有带 `Origin` 头的请求 + 可选 Bearer Token。 |
| **网络重定向与数据外泄** | `curl -L http://127.0.0.1:8080/302` 跳转外网或 `http://localhost@evil.com` | `curl` 禁用 `-L`/`--location` 与所有上传参数，并用 Go `net/url` 严格解析 `Hostname()`；stdout/stderr 全量密钥脱敏。 |
| **日志泄露与孤儿进程** | `/tmp` 日志全局可读或后台服务残留占用端口 | 溢出日志与 `audit.jsonl` 存 `~/.local/state/gdg/`（`0700`/`0600`）并自动轮转清理；`Setpgid: true` 整组回收 + 单 Job `1 MB` 环形缓冲上限。 |

---

## 7. Go 工程目录规划

```text
Gemini-Dev-Gateway/
├── README.md                        # 开源安装、安全信任边界与验证说明（简体中文）
├── README.en.md                     # 开源安装、安全信任边界与验证说明（English）
├── DESIGN.md                        # 本架构设计文档（v1.7，简体中文）
├── docs/
│   ├── DESIGN.en.md                 # 架构设计文档（v1.7，English）
│   ├── CONTRIBUTING.en.md           # 贡献指南（English）
│   ├── SECURITY.en.md               # 安全策略（English）
│   ├── REMEDIATION_PLAN.md          # 四角色全方位审查修复方案与验收清单
│   ├── UI_OPTIMIZATION_PLAN.md      # v0.4.0 菜单栏应用 UI/UX 深度优化方案
│   ├── V050_REMEDIATION_PLAN.md     # v0.5.0 上线复盘与深度治理方案
│   ├── RFC_V060_EVOLUTION.md        # v0.6.0 产品体验评审与架构演进 RFC
│   ├── RELEASE_NOTES.md             # 当前版本发布说明（Git 标签附注与 GitHub Release 正文）
│   └── RELEASE_WORKFLOW.md          # 开发、提交与标准化发版规范
├── LICENSE                          # MIT 开源许可证
├── SECURITY.md                      # 安全威胁模型与漏洞披露策略
├── CONTRIBUTING.md                  # 贡献指南与核心安全不变量
├── CHANGELOG.md                     # 版本变更日志
├── Makefile                         # 标准构建与验证快捷命令
├── install.sh                       # 一行命令安装/升级：白名单 URL + SHA-256 + Bundle ID + codesign
├── .github/
│   ├── workflows/ci.yml             # macOS CI（go vet/test -race + swift build/test）
│   ├── workflows/release.yml        # v* 标签发版：校验版本/文档一致 → 构建 → 发布 4 个资产
│   ├── ISSUE_TEMPLATE/              # Bug Report（含脱敏诊断粘贴栏）与 Feature Request 模板
│   └── PULL_REQUEST_TEMPLATE.md     # PR 验收清单模板
├── go.mod
├── go.sum
├── cmd/
│   └── gdg/
│       └── main.go                  # 启动入口、版本注入、HTTPGuardDynamic、/healthz、信号处理与子进程回收
├── configs/
│   ├── embed.go                     # //go:embed policy.example.yaml（gdg --init-config 零路径依赖）
│   └── policy.example.yaml          # 开箱即用的默认策略模板（含 workspace_paths_only）
├── internal/
│   ├── config/
│   │   ├── policy.go                # policy.yaml 结构、Fail-Closed 校验、默认值与 fsnotify 热加载
│   │   ├── profiles.go              # 技术栈预设包（Stack Profile）AST 允许清单与启停
│   │   └── policy_test.go           # 热重载、模式覆盖保留与非法配置单测
│   ├── security/
│   │   ├── security.go              # HTTPGuardDynamic、PathGuard、密钥脱敏、CheckHardDenyScript/Command 与 InspectShellGitCalls
│   │   ├── ast_allowlist.go         # mvdan.cc/sh 严格 AST 白名单
│   │   ├── security_test.go
│   │   └── p0_security_test.go
│   ├── policy/
│   │   ├── evaluator.go             # Lane A/B 决策引擎（含 TURBO 模式、workspace_paths_only 与 grep/rg 模式位豁免）
│   │   ├── phase2.go                # dev_shell_safe（AUTO_DEV AST 白名单 / TURBO 内核硬拒绝+Git 守护）与 dev_fs_edit 评估
│   │   ├── evaluator_test.go
│   │   ├── phase2_test.go
│   │   ├── turbo_test.go            # TURBO 模式 heredoc/脚本放行、内核硬拒绝与 Git 远端审批单测
│   │   └── p0_security_test.go
│   ├── runner/
│   │   ├── exec.go                  # Direct execve、PATH/环境合成、4MB 捕获上限、超时与 4KB+12KB 截断
│   │   ├── fs.go                    # os.Lstat 防符号链接、5MB 写上限、区间读取与最多 20 段原子 multi_patch
│   │   ├── bg.go                    # PGID 后台进程托管、1MB 环形缓冲与已退出任务自动 GC
│   │   ├── runner_test.go
│   │   └── p0_security_test.go
│   ├── audit/
│   │   ├── logger.go                # 0600 权限 JSONL 审计日志、全字段脱敏、单调 Seq 与轮转
│   │   └── logger_test.go
│   ├── control/
│   │   ├── server.go                # 仅 Unix Socket（0600）：/v1/status、/v1/mode、/v1/workspaces、/v1/profiles、/v1/audit、/v1/bg/stop、/v1/bg/logs、/v1/kill-all
│   │   ├── server_test.go
│   │   └── workspaces_test.go       # 工作区安全边界校验、注释保留原子写回与 /v1/bg/logs 单测
│   └── mcpserver/
│       ├── server.go                # MCP Streamable HTTP 服务端、8 工具注册与注解
│       └── server_test.go
├── deploy/
│   └── launchd/
│       └── com.local.gdg.plist.tmpl # 无 UI 纯 CLI 模式的 LaunchAgent 模板
├── scripts/
│   ├── build-app.sh                 # 编译 Go+Swift、动态版本打标、由内向外分层签名组装自包含 .app
│   ├── build-dmg.sh                 # 生成标准拖拽安装镜像 dist/Gemini-Dev-Gateway.dmg
│   ├── install-menubar.sh           # 停服 + 暂存原子替换安装至 /Applications/Gemini Dev Gateway.app
│   ├── release.sh                   # 标准化发版：--bump 同步版本/构建号、--check 全量门禁、--tag 附注标签
│   ├── install-launchd.sh           # 无 UI 纯 CLI 模式安装脚本（~/.local/bin/gdg）
│   ├── uninstall.sh                 # 清理应用、LaunchAgent 与遗留登录项（支持 --purge）
│   ├── generate-icon.swift          # 零依赖 CoreGraphics 矢量生成 AppIcon.icns 与 AppIcon.png
│   ├── run-probe.sh                 # 仅开发用：手动起停 bin/gdg；launchd 已加载时拒绝启动
│   ├── mcp_call.py                  # 命令行直调单个 MCP 工具（联调/排障）
│   └── tool_matrix.py               # 批量跑工具矩阵，用于客户端行为对照
└── macos/
    └── GDGMenuBar/                  # SwiftUI MenuBarExtra 伴侣端（双语、SHA-256 自动升级收敛、SMAppService 开机自启）
        ├── Package.swift
        ├── Resources/
        │   ├── AppIcon.icns
        │   └── AppIcon.png
        └── Sources/
            ├── GDGMenuBar/
            │   ├── GDGMenuBarApp.swift
            │   ├── GatewayStore.swift
            │   ├── DaemonBootstrapper.swift
            │   ├── NotificationManager.swift
            │   ├── MenuBarIconRenderer.swift
            │   ├── UnixSocketClient.swift
            │   ├── L10n.swift
            │   └── Views/              # Popover / PopoverWindowSizer / Workspaces / Profiles / AuditSearch / Clients / Settings 拆分视图
            └── GDGMenuBarCore/
                ├── ClientConfigDetector.swift  # 四类 MCP 客户端安装/配置探测、Diff 预览与备份写入
                ├── PopoverLayoutMetrics.swift  # Popover 滚动区夹紧高度、屏幕上限与顶边锚定 frame 纯计算模块
                └── Updater/            # AppUpdateChecker / Downloader / Security / Models（原生自动更新引擎）
```

---

## 8. 部署、运维与工作流融合

### 8.1 标准 macOS 分发与 `launchd` 常驻托管
- **标准安装路径**：`/Applications/Gemini Dev Gateway.app`（自包含包，内置 `Contents/MacOS/GDGMenuBar`、`Contents/MacOS/gdg`、`Contents/Resources/AppIcon.icns` 与 `policy.example.yaml`），可通过 `dist/Gemini-Dev-Gateway.dmg` 拖拽安装或执行 `scripts/install-menubar.sh` 原子覆盖升级。
- **零终端首次引导与自动升级收敛**：首次双击启动时，`DaemonBootstrapper` 自动初始化 `~/.config/gdg/policy.yaml`（权限 `0600`）、注册 `~/Library/LaunchAgents/com.local.gdg.plist`（指向包内 `Contents/MacOS/gdg`，`RunAtLoad=true`、`KeepAlive=true`），并将内置 `gdg` 实体二进制同步至 `~/.local/bin/gdg`（SHA-256 校验原子替换，直接落入 Gemini for Mac 默认沙盒可执行白名单）；后续无论通过 DMG 拖拽还是 `scripts/install-menubar.sh` 升级，菜单栏端均会自动完成守护进程热切换与 `~/.local/bin/gdg` 同步。
- **无 UI 纯 CLI 模式**：如需仅运行守护进程，可使用 `scripts/install-launchd.sh`（安装至 `~/.local/bin/gdg`）或任意目录执行 `gdg --init-config`（基于 `//go:embed` 内嵌模板）。
- **审计与溢出日志**：`~/.local/state/gdg/audit.jsonl` 与 `~/.local/state/gdg/logs/`（目录 `0700`、文件 `0600`）。
- **客户端注册方式**：Gemini for Mac（`1.153.4+` Direct Local MCP Tools 模式）通过客户端 UI（`自定义 > 关联应用 > 添加自定义应用 > 本地 MCP`）填入 `/Users/<用户名>/.local/bin/gdg proxy-stdio` 注册，握手后自动将 8 个工具 Schema 持久化至本地 SwiftData（`custom-local-mcp-servers.store`），在新对话的任务模式或 `@` 提及下触发；若同时使用其他读取 `~/.gemini/config/mcp_config.json` 的客户端（如 Antigravity），应在 Gemini UI 中使用区分名称（如 `GDG-Mac`）或使用客户端独立插件配置，避免 `mcp_config.json` 启动加载时覆盖同名 ID 的工具缓存。

### 8.2 与现有工具栈及 `local-dev-workflow` 融合
- **Connected Folders 内文件操作**：继续优先使用内置 `client:view_file` / `client:grep_search` / `client:replace_file_content`。
- **研发执行、构建、Git、后台服务**：全部路由至 `gdg`（逐步停用 `desktop-commander` 以降低 Token 占用和误弹窗）。
- **技能路由契约**：待 Phase 1 跑通后，更新 `local-dev-workflow` 技能，明确 `dev_*` 优先、遇 `ESCALATION_REQUIRED` 立即切 `elevated_*` 并附清晰风险说明。

---

## 9. 分阶段实施路线与验收标准

### Phase 0：协议与审批机制探针（15 分钟）
- **交付物**：最小 Go MCP Server（监听 `127.0.0.1:8770/mcp`，仅暴露 `probe_safe` 标 `destructiveHint: false`、`probe_safe_ro` 标 `readOnlyHint: true, destructiveHint: false`、`probe_elevated` 标 `destructiveHint: true`）。
- **验收标准**：在 Gemini for Mac 中挂载后实测确认：
  1. `destructiveHint: false`（以及是否必须配合 `readOnlyHint: true`）在 Gemini for Mac 下的真实自动放行行为；
  2. `destructiveHint: true` 触发的原生审批卡片对参数与 `reason` 的展示效果；
  3. 官方 Go MCP SDK 的 Streamable HTTP 握手与会话生命周期无异常。

### Phase 1：核心网关 MVP（半天）
- **交付物**：完整 Go 工程骨架、`httpguard`、`policy.yaml` 解析与热加载、`realpath` + `doublestar/v4` 围栏、`gateway_status` / `dev_exec` / `dev_git` / `elevated_exec` / `elevated_git_remote`、`audit.jsonl` 轮转、`launchd` 配置与单元测试。
- **验收标准**：在真实项目上零弹窗完成 `dotnet restore`、`dotnet build`、`git status/diff/commit/fetch`，且 `git push` / `rm -rf` 准确触发原生审批卡；恶意路径、软链逃逸与 `-c` 参数注入被单元测试与运行时拦截。

### Phase 2：完整研发体验补齐（半天）
- **交付物**：`mvdan.cc/sh` 严格 AST 白名单实现 `dev_shell_safe`、`dev_bg` 后台服务托管（1 MB 环形缓冲）、`dev_fs_edit` 原子读写、输出截断与密钥脱敏、更新 `local-dev-workflow` 技能。
- **验收标准**：支持管道组合命令安全校验、后台拉起并查看服务日志、关闭网关无残留子进程、敏感信息不泄露至上下文。

### Phase 3：macOS 菜单栏控制端（可选，1 天）
- **交付物**：轻量 SwiftUI `MenuBarExtra` 应用，经 Unix Socket 实时切换 `AUTO_DEV / REVIEW_ALL / READ_ONLY`、查看实时命令流、提供紧急 Kill Switch（及按需开启本机 Touch ID 审批兜底）。

---

## 10. v0.4.0（Phase 3 + 安全加固 + UI/UX 深度优化）落地状态与实测结论

### 10.1 已交付能力
- **8 个正交 MCP 工具全部上线并经实测**：`gateway_status` / `dev_exec` / `dev_shell_safe` / `dev_git` / `dev_fs_edit` / `dev_bg` / `elevated_exec` / `elevated_git_remote`。
- **安全边界全面加固**：`workspace_paths_only: true` 封堵读文件命令工作区外读取（并针对 `grep`/`rg` 豁免搜索模式位、越界时通过 `RecommendedTool: elevated_exec` 引导人工审批）；`CheckHardDenyScript` 补齐 `rm -rf -- /`、短参粘连路径与变量赋值拦截；`fs.go` 全面使用 `os.Lstat` 防符号链接与 5 MB 写入上限；`HTTPGuardDynamic` 恒定时间鉴权与 `MaxBytesReader`；`audit.Logger` 全字段敏感信息脱敏。
- **v0.4.0 原生 macOS 菜单栏伴侣端与 UDS 控制面扩展**：
  - 仅在 `0600` UDS 暴露 `POST /v1/workspaces`（`yaml.v3` AST 保留注释原子写回 + 拒绝 `/`/`~`/系统目录/`hard_deny_paths`）与 `GET /v1/bg/logs`。
  - 新增 18pt CoreGraphics 定制矢量单色模板图标（`MenuBarIconRenderer`）、语义氛围模式卡（`⌘1`/`⌘2`/`⌘3`）、零 YAML 原生目录选择与一键移除、手风琴审计流 + 拦截筛选、后台任务内联日志抽屉、只读 Gemini MCP 接入检测引导条、精简单行底栏 + 设置菜单与一键脱敏诊断报告。

### 10.2 Gemini for Mac 审批行为的实测结论
第 9 节 Phase 0 遗留的三个问题已有确定性答案：
1. **只有 `destructiveHint` 影响弹窗决策**：`false` 零弹窗直接执行；`true` 弹出原生审批卡，确认后网关返回 `AUTO_ALLOW`（`elevated.approved`，`risk_level=HIGH`）。
2. **`openWorldHint` 对弹窗没有任何影响**：`dev_exec`/`dev_git`/`dev_bg`/`elevated_*` 标为 `true`、`dev_fs_edit` 标为 `false`，客户端行为毫无差异。
3. **`readOnlyHint: true` 不是免弹窗的前提**：`dev_exec` 的 `readOnlyHint` 为 `false`，依然零弹窗。

结论：**注解正确性是客户端侧唯一的安全闸门**，真正的强制力来自网关内部的 fail-closed 策略；而 MCP 规范中 `destructiveHint` 缺省值为 `true`，漏写等价于把工具标成高危。

因此该不变量由 `internal/mcpserver/server_test.go` 的 `TestMCPToolCatalogAndAnnotations` 以命名约定锁定：`destructiveHint == true` 当且仅当工具名以 `elevated_` 开头；每个工具必须显式设置 `destructiveHint` 与 `openWorldHint`；`readOnlyHint` 仅允许 `gateway_status`；read-only 与 destructive 不得共存。新增 Lane B 工具若漏标，测试会直接失败。

### 10.3 已知边界与演进项
1. **搜索类工具依赖本机安装状态**：`rg` / `fd` / `pnpm` 按需安装即自动生效；内置 `policy.example.yaml` 已默认配置 `grep`（`workspace_paths_only: true`）与 `find`（`workspace_paths_only: true` + 禁用 `-delete`/`-exec`/`-execdir`/`-ok`/`-okdir`/`-fprint`/`-fprint0`/`-fprintf`/`-fls` 9 个高危参数）。
2. **裸词 hard-deny 豁免**：不含路径分隔符、且磁盘上并不存在的裸词参数不做 `hard_deny_paths` 匹配（否则 `grep -rn id_rsa .` 的搜索串会被当成路径而误拦）；一旦同名文件真实存在，规则重新生效。含 `*` `?` `[` `]` `{` `}` `!` 的 glob 参数仍然 fail-closed。
3. **供应链风险不在防护范围**：见 6.1；`README.md` 已明确提示仅将信任的代码仓库目录加入 `workspaces`。

### 10.4 v0.5.0 上线复盘深度治理增量
- **多客户端解耦**：新增 `gdg proxy-stdio`（`internal/mcpserver/stdio_bridge.go`）与按 `.git` 根目录粒度的 `LockRepo` 写互斥锁，Antigravity / Claude Desktop / Cursor / Gemini CLI 可复用同一守护进程、审计流与 Kill Switch。
- **接入可观测性与双层状态**：`HTTPGuardDynamicWithStats` 维护原子 `MCPStats` 与脱敏拒访日志，经 `/v1/status` 透出至菜单栏客户端活跃度状态条与脱敏诊断报告。
- **内核与并发加固**：`truncateHeadTail` 改用 `utf8.RuneStart` 边界对齐；`CheckHardDenyScript` 收紧全部 `rm` 工作区校验并封堵 `env`/`command`/`nohup`/`xargs` 与 `sh`/`bash`/`zsh`/`dash`/`ksh -c` 绕过；`RingBuffer` 升级为真定长循环缓冲区（满载稳态 `~7.9 ns/op, 0 allocs/op`）；`BGManager.Start` 补齐 `pending` 槽位预占；`Runner.Close()` 收口 `pruneLoop`；`GatewayStore` 改为指数退避探活与 FIFO 串行变更链；默认策略模板补充 `cargo` 安全子命令。

### 10.5 质量与运维基线
- **单元测试与静态检查**：`go vet ./...` 零警告；`go test -race ./...` 全部 7 个核心包（`audit`、`config`、`control`、`mcpserver`、`policy`、`runner`、`security`）全绿。
- **构建与签名**：`swift build -c release` 零警告；`scripts/build-dmg.sh` 由内向外分层签名并通过 `codesign --verify --deep --strict`。
- **单实例与升级收敛**：LaunchAgent `KeepAlive=true`；`scripts/install-menubar.sh` 采用「先 `bootout` 停服 + 暂存原子替换 + 拉起新版 App」流程，Finder DMG 拖拽覆盖后由 `DaemonBootstrapper` 通过 `CryptoKit.SHA256` 自动检测旧 inode 并平滑重启守护进程。
- **变更生效方式**：仅改策略无需重启（`fsnotify` 热重载且保留运行时模式覆盖）；二进制更新可通过 DMG 拖拽、`scripts/install-menubar.sh` 或应用内自动更新生效；客户端工具清单变更需重启 Gemini for Mac。

### 10.6 v0.6.0 产品体验与发布工程增量
- **纯原生自动更新**：新增 `AppUpdateChecker` / `AppUpdateDownloader` / `AppUpdateSecurity` / `AppUpdateModels`，启动 5 秒首检、每 12 小时巡检，后台静默下载并强制 SHA-256 + Bundle ID + `codesign --deep --strict` + 签名迁移防降级校验，经 `/bin/bash` 原子替换脚本完成重启更新，提权失败自动回滚；发版资产固定为 `Gemini-Dev-Gateway-v<ver>.zip` 与精确配对的 `.zip.sha256`。
- **多客户端接入可运维化**：`ClientConfigDetector` 探测 Gemini for Mac / Cursor / Claude Desktop / Antigravity（Gemini CLI）的安装与配置状态，对支持 JSON 的客户端提供 Diff 预览、自动备份与原子写入，`gdg proxy-stdio --client <tag>` 将客户端标识透传至审计事件。
- **控制面与策略能力**：新增 `GET/POST /v1/profiles`（技术栈预设包启停）与 `GET /v1/audit`（按客户端 / 决策 / 关键词检索内存审计）；`POST /v1/mode` 与 Kill Switch 将 `mode:` 原子写回 `policy.yaml` 并返回 `persisted` / `persist_error`；`dev_fs_edit` 新增区间读取（`start_line` / `end_line` / `line_numbers`）与最多 20 段 `multi_patch`。
- **菜单栏工程化**：千行 `GDGMenuBarApp.swift` 拆分为 `PopoverView`、`WorkspacesTabView`、`ProfilesTabView`、`AuditSearchTabView`、`ClientsTabView`、`EventRowView`、`SettingsWindowView`，新增 `NotificationManager` 通知与热重载失败告警。
- **发布工程**：新增 `install.sh` 一行安装、`scripts/release.sh`（`--bump` / `--check` / `--tag`）、`docs/RELEASE_NOTES.md`、`docs/RELEASE_WORKFLOW.md` 与 `.github/workflows/release.yml`；`scripts/build-app.sh` 引入 `BASE_VERSION` + `BASE_BUILD` 单一版本来源，`release.yml` 校验标签、版本、发布说明与文档支持表一致后发布 4 个资产。

### 10.7 v0.8.0 单回合步数降耗与软等待转后台增量
- **Managed-From-Birth 统一托管与双池隔离**：`BGManager.RunManagedTask` 统一承接 `dev_exec`、`dev_shell_safe` 与 `elevated_exec`，独立 `timeout_sec` 硬截止定时器与 `service`（`max_bg_jobs: 5`）/ `task`（`max_detached_tasks: 8`）双配额池隔离；支持 `limits.client_sync_wait_sec`（默认兼容注入 `gemini-mac: 15`，支持显式 `0` 禁用）、`reqCtx.Done()` 早断即时终止、`OnDetach → OnComplete` 严格保序终态审计、`0600 spill_log` 落盘与 Kill Switch 双池全覆杀。
- **`dev_bg` 增强与内联防爆**：新增 `action="wait"`（夹紧 `wait_sec` 且完成态省略重复 `BGLogs`，保留旧 Schema 客户端 `status`/`logs` 降级兼容）与互斥 `start(script)` 通道（拒收负 `timeout_sec`）；`LogsWithResult` 统一施加 `MaxInlineOutputBytes`（16 KB）字节封顶；`BGJobInfo` 入池即脱敏并摘要化为 `<=160` 字符单行 `display_cmd`。
- **`dev_fs_edit` 批量原语与 `gateway_status` 自省**：新增 `batch_read`（10 项 / 256 KB 预算 / 策略与软链违例整批 `HARD_DENY` / 全路径审计）与 `batch_patch`（10 文件 / 40 处编辑 / 原文件与改后累计均硬限 10 MB / 规范路径去重 / 字典序 `LockRepos` / 2 阶段暂存回滚）；`gateway_status` 新增 `effective_sync_wait_sec` 与按策略代数缓存的裸名 `missing_bins`。
- **macOS 端侧协同**：新增 `GDGMenuBarCore/BGJobMonitor.swift`，`DaemonBootstrapper` 快捷命令补齐 `--client gemini-mac`，`GatewayStore` 仅对长驻 `service` 退出触发桌面通知，`PopoverView` 展示脱敏摘要与 `服务`/`任务`（Lane B 橙色）胶囊标签。详细架构与评审记录见 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md`。

### 10.8 v0.9.0 交互式界面深度治理与控制面限额扩展
- **本地控制面限额写回与预检缓存**：`GET /v1/status` 增补 `sync_wait_sec`、`gemini_sync_wait_sec`、`max_detached_tasks`、`max_timeout_sec` 与 `missing_bins`（对未启用内置 Stack Profile 通过 `runner.FindMissingBinsForCandidates` 临时并入其 `ExtraPaths` 探测并带 `60s` TTL；MCP `FindMissingAllowlistedBins` 维持严格生效路径口径）；新增 `POST /v1/limits` 调用 `Store.UpdateTaskLimits`（`yaml.Node` 保注释 + `Parse` 先验 + `0600` 原子重命名），以 `ErrInvalidLimits` 区分 `400` 参数校验与 `500` 磁盘故障并落盘控制面审计。
- **端侧状态机下沉与布局安全保障**：新增 `GDGMenuBarCore/GatewayStateReconciler.swift`（`GatewayErrorState` 物理隔离 `connectionError`/`actionError` 防止 2.5s `refresh()` 擦除 `persist_error`；`BGLogSelectionState` 与 `SequencedQueryGate` 回收已退出任务展开态并阻断飞行中 404/乱序日志回写）；将 `PopoverView` 拆薄为 354 行（抽离 `BackgroundJobsSectionView`、`PopoverBannersSectionView`、`PopoverModeAndWorkspacesView`、`PopoverActivityAndFooterView`），固定顶栏与底部 Kill Switch/Footer 并由 `PopoverLayoutMetrics.middleBodyMax` 严格守恒保护极端矮屏安全可达性。
- **交互细节闭环**：接线 `unreadAlertCount` 至菜单栏右上角未读 `HARD_DENY` 告警点；新增 `WrappingFlowLayout` 双阶段夹紧流式布局、`AuditSearchTabView` 250ms 防抖与深链去重、`PopoverWindowSizer` 多屏宿主高度回传、双语桌面通知与设置页 `⌘1`–`⌘4` 快捷键；通过阶段 5/3 全量 L3 验收与复审关闭（`docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage3-review.md`）。
