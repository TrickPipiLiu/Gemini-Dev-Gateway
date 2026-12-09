# Gemini Dev Gateway (GDG) 架构设计文档（v1.2）

- **项目名称**：`gemini-dev-gateway`（CLI / 守护进程二进制名：`gdg`）
- **版本**：`v1.2`（已整合安全攻防与 Go / macOS 落地审查修订，并按 Phase 2 实测结果补充第 10 节）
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
        MODE["全局模式闸门 (AUTO_DEV / REVIEW_ALL / READ_ONLY)"]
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
     - `AUTO_DEV`：Lane A 命中白名单自动放行，高危升级至 Lane B；Lane B 过内核 `Hard Deny` 后执行。
     - `REVIEW_ALL`：Lane A 一律返回 `ESCALATION_REQUIRED`，强制所有执行走 Lane B 人工审批。
     - `READ_ONLY`：仅放行 `gateway_status` 及只读查询，**硬阻断所有写入与全部 Lane B 调用**。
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
| `gateway_status` | `readOnlyHint: true`, `destructiveHint: false` | 无 | 返回当前运行模式、允许的工作区路径、活跃后台进程摘要、最近 5 条拦截记录。 |

### 4.2 Lane A 工具（自动放行通道，`destructiveHint: false`）
| 工具名 | 参数 | 核心校验规则 |
| :--- | :--- | :--- |
| `dev_exec` | `bin: string`, `args: string[]`, `cwd: string`, `timeout_sec?: int` | `cwd` 必须在工作区内；支持按工具定义的 `leading_value_flags`（如 `pnpm --filter web build`）精准提取子命令后匹配 `binaries.auto_allow`（Fail-Closed）；校验 `deny_flags`；拆解所有独立参数与 `--flag=value` 形式，相对路径基于 `cwd` 归一化后校验不得命中 `hard_deny_paths`。 |
| `dev_shell_safe` | `script: string`, `cwd: string`, `timeout_sec?: int` | 采用**严格 AST 节点白名单**（`mvdan.cc/sh/v3/syntax`）：仅允许 `File -> Stmt -> BinaryCmd (|, &&, ||) -> CallExpr`、纯字面量参数（`Lit`）与目标在工作区内的安全重定向（`>`、`>>`、`2>&1`）。任何 `CmdSubst`、`ProcSubst`（`<(...)`）、`ArithmExp`、Here-Doc、函数/循环/`eval`/`source` 一律返回 `ESCALATION_REQUIRED`。 |
| `dev_git` | `action: enum`, `args?: string[]`, `cwd: string` | `action` 仅限 `status/diff/log/show/add/commit/fetch/pull/branch/checkout/switch/stash`；硬屏蔽 `-c`、`-C`（强制走 `cwd`）、`--config-env`、`--upload-pack` 等参数；执行时强制注入 `GIT_TERMINAL_PROMPT=0` 与 `GIT_SSH_COMMAND="ssh -o BatchMode=yes"` 防止交互挂起，并通过透传 `SSH_AUTH_SOCK` 复用宿主机 `ssh-agent` 认证。 |
| `dev_fs_edit` | `op: "read"\|"write"\|"patch"`, `path: string`, `content?: string`, `old_text?: string`, `new_text?: string` | 仅用于跨出 Connected Folders 的同工作区关联项目；经 `realpath` 校验严禁逃逸出 `workspaces` 或命中 `hard_deny_paths`；写入采用**同目录临时文件 + `fsync` + `os.Rename` 原子写**；`patch` 模式要求 `old_text` 在文件中**唯一匹配**，否则报错拒绝。 |
| `dev_bg` | `action: "start"\|"logs"\|"status"\|"stop"\|"list"`, `job_id?: string`, `bin?: string`, `args?: string[]`, `cwd?: string`, `tail_lines?: int` | `start` 命令必须通过 `dev_exec` 策略校验；并发上限默认 5 个；单 Job 环形日志缓冲上限 `1 MB`；默认空闲 TTL 2 小时自动清理。 |

### 4.3 Lane B 工具（高危人工审批通道，`destructiveHint: true`）
| 工具名 | 参数 | 核心校验规则 |
| :--- | :--- | :--- |
| `elevated_exec` | `command: string`, `cwd: string`, `reason: string`, `timeout_sec?: int` | 触发原生审批卡；用户放行后先经 `READ_ONLY` 模式检查，再由 `mvdan.cc/sh` AST 解析执行内核 `hard_deny` 检查（阻断 `sudo`、`rm -rf /`、`mkfs`、`dd`、读取 `~/.ssh` 私钥等），通过后执行并写入高危审计日志。 |
| `elevated_git_remote` | `action: "push"\|"reset"\|"rebase"\|"clean"\|"tag"`, `args?: string[]`, `cwd: string`, `reason: string` | 触发原生审批卡；同样注入 `GIT_TERMINAL_PROMPT=0` 与 `BatchMode=yes`；对 `--force` 推送至 `main`/`master` 在卡片 `reason` 与审计日志中显式标记 `CRITICAL`。 |

---

## 5. 策略配置规范（`~/.config/gdg/policy.yaml`）

配置遵循 **Fail-Closed（默认拒绝）** 原则：必须显式声明 `allow_all_subcommands: true` 或非空 `subcommands` 列表，空配置一律拒绝。

```yaml
version: 1
mode: AUTO_DEV # AUTO_DEV | REVIEW_ALL | READ_ONLY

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

trusted_repo_overrides:
  # 仅显式登记的仓库，其根目录 .gdg.yaml 才允许扩展项目专属脚本白名单
  - ~/Projects/Gemini-Dev-Gateway
```

### 5.1 仓库级覆盖（`.gdg.yaml`）安全原则
- **默认只收紧不放宽**：未在 `trusted_repo_overrides` 登记的仓库，其 `.gdg.yaml` 仅可追加拒绝规则或收紧超时/工作区，**严禁**新增 `auto_allow` 二进制或脚本。
- **绝不突破内核红线**：任何配置（全局或仓库级）都无法绕过 `hard_deny_paths`、路径逃逸校验与 `sudo` 拦截。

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
| **Shell AST 绕过** | `<(...)` 进程替换、`$(...)` 命令替换、`eval`、`r''m -rf /` | `dev_shell_safe` 采用严格 AST 节点白名单；`elevated_exec` 同样过 `mvdan.cc/sh` 内核 `hard_deny` 检查。 |
| **软链逃逸（Symlink Escape）** | 在工作区内建软链指向 `~/.ssh` 后读写 | 相对路径先基于 `cwd` 拼接，再对路径及父目录执行 `filepath.EvalSymlinks`，用 `doublestar/v4` 校验 `hard_deny_paths` 与 `workspaces` 前缀。 |
| **恶意仓库自提权** | 克隆外部仓库自带 `.gdg.yaml` 给自己加白名单 | 放宽规则必须命中全局 `trusted_repo_overrides`，否则忽略放宽项。 |
| **本地 CSRF / DNS Rebinding** | 浏览器网页向 `127.0.0.1:8770/mcp` 发 POST | 强校验 `Host` 头 + 硬拒绝所有带 `Origin` 头的请求 + 可选 Bearer Token。 |
| **网络重定向与数据外泄** | `curl -L http://127.0.0.1:8080/302` 跳转外网或 `http://localhost@evil.com` | `curl` 禁用 `-L`/`--location` 与所有上传参数，并用 Go `net/url` 严格解析 `Hostname()`；stdout/stderr 全量密钥脱敏。 |
| **日志泄露与孤儿进程** | `/tmp` 日志全局可读或后台服务残留占用端口 | 溢出日志与 `audit.jsonl` 存 `~/.local/state/gdg/`（`0700`/`0600`）并自动轮转清理；`Setpgid: true` 整组回收 + 单 Job `1 MB` 环形缓冲上限。 |

---

## 7. Go 工程目录规划

```text
Gemini-Dev-Gateway/
├── DESIGN.md                        # 本架构设计文档（v1.2）
├── go.mod
├── go.sum
├── run-probe.sh                     # 仅开发用：手动起停；launchd 已加载时拒绝启动
├── cmd/
│   └── gdg/
│       └── main.go                  # 启动入口、HTTPGuard 挂载、/healthz、信号处理与子进程回收
├── internal/
│   ├── config/
│   │   └── policy.go                # policy.yaml 结构、Fail-Closed 校验、默认值与 fsnotify 热加载
│   ├── security/
│   │   ├── security.go              # HTTPGuard（Host/Origin/Token）、PathGuard 围栏、hard_deny、密钥脱敏
│   │   └── ast_allowlist.go         # mvdan.cc/sh 严格 AST 白名单与内核 hard-deny 脚本检查
│   ├── policy/
│   │   ├── evaluator.go             # Lane A/B 决策引擎（Exec / Git / Elevated）
│   │   └── phase2.go                # dev_shell_safe AST 流水线与 dev_fs_edit 评估
│   ├── runner/
│   │   ├── exec.go                  # Direct execve、PATH/环境合成、超时、4KB+12KB 截断
│   │   ├── fs.go                    # 原子文件写入与唯一匹配 patch
│   │   └── bg.go                    # PGID 后台进程托管与 1MB 环形日志缓冲
│   ├── audit/
│   │   └── logger.go                # 0600 权限 JSONL 审计日志与按大小轮转
│   ├── control/
│   │   └── server.go                # 仅 Unix Socket（0600）：/v1/status、/v1/mode、/v1/kill-all
│   └── mcpserver/
│       └── server.go                # MCP Streamable HTTP 服务端、8 工具注册与注解
├── configs/
│   └── policy.example.yaml          # 开箱即用的默认策略模板
├── deploy/
│   └── launchd/
│       └── com.local.gdg.plist.tmpl # macOS LaunchAgent 模板（含完整 PATH）
├── scripts/
│   ├── install-launchd.sh           # 编译 + 安装到 ~/.local/bin + 注册/重载 LaunchAgent + healthz 校验
│   ├── install-menubar.sh          # 菜单栏伴侣端构建安装
│   ├── mcp_call.py                  # 命令行直调单个 MCP 工具（联调/排障）
│   └── tool_matrix.py               # 批量跑工具矩阵，用于客户端行为对照
└── macos/
    └── GDGMenuBar/                  # SwiftUI MenuBarExtra 伴侣端（Phase 3）
```

---

## 8. 部署、运维与工作流融合

### 8.1 `launchd` 常驻托管
- 二进制安装路径：`~/.local/bin/gdg`
- 配置文件路径：`~/.config/gdg/policy.yaml`（权限 `0600`）
- 审计与溢出日志：`~/.local/state/gdg/audit.jsonl` 与 `~/.local/state/gdg/logs/`（目录 `0700`、文件 `0600`）
- 通过 `~/Library/LaunchAgents/com.local.gdg.plist` 配置 `RunAtLoad=true`、`KeepAlive=true` 以及显式 `EnvironmentVariables`（`PATH`、`HOME`），开机无感自启、异常自动拉起。
- **客户端注册方式**：Gemini for Mac 不通过 UI 表单登记本地 MCP，而是读取 `~/.gemini/config/mcp_config.json`，条目形如 `"gdg": {"serverUrl": "http://127.0.0.1:8770/mcp"}`；该文件仅接受回环（loopback）HTTP 地址，且在应用启动时懒加载——**新增或改动条目后必须重启 Gemini 才会生效**，重启后在 MCP 设置里重新拨一次开关以拉取最新的工具清单。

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

## 10. Phase 2 落地状态与实测结论

### 10.1 已交付能力
8 个工具全部上线并经真实客户端调用验证：`gateway_status` / `dev_exec` / `dev_shell_safe` / `dev_git` / `dev_fs_edit` / `dev_bg` / `elevated_exec` / `elevated_git_remote`。另含：launchd 常驻（`SIGKILL` 后由 `KeepAlive` 实测自动拉起）、`policy.yaml` 的 fsnotify 热重载（150 ms 去抖）、Unix Socket 控制面（模式切换与 Kill Switch）、`audit.jsonl` 轮转与溢出日志、菜单栏伴侣端骨架。

### 10.2 Gemini for Mac 审批行为的实测结论
第 9 节 Phase 0 遗留的三个问题已有确定性答案：
1. **只有 `destructiveHint` 影响弹窗决策**：`false` 零弹窗直接执行；`true` 弹出原生审批卡，确认后网关返回 `AUTO_ALLOW`（`elevated.approved`，`risk_level=HIGH`）。
2. **`openWorldHint` 对弹窗没有任何影响**：`dev_exec`/`dev_git`/`dev_bg`/`elevated_*` 标为 `true`、`dev_fs_edit` 标为 `false`，客户端行为毫无差异。
3. **`readOnlyHint: true` 不是免弹窗的前提**：`dev_exec` 的 `readOnlyHint` 为 `false`，依然零弹窗。

结论：**注解正确性是客户端侧唯一的安全闸门**，真正的强制力来自网关内部的 fail-closed 策略；而 MCP 规范中 `destructiveHint` 缺省值为 `true`，漏写等价于把工具标成高危。

因此该不变量由 `internal/mcpserver/server_test.go` 的 `TestMCPToolCatalogAndAnnotations` 以命名约定锁定：`destructiveHint == true` 当且仅当工具名以 `elevated_` 开头；每个工具必须显式设置 `destructiveHint` 与 `openWorldHint`；`readOnlyHint` 仅允许 `gateway_status`；read-only 与 destructive 不得共存。新增 Lane B 工具若漏标，测试会直接失败。

### 10.3 已知缺口与待决策项
1. **`dev_exec` 的参数路径不受工作区约束**：只有 `cwd` 会做工作区校验，因此 `grep -l root /etc/hosts` 这类调用会在零弹窗下读取工作区外任意当前用户可读文件（命中 `hard_deny_paths` 者除外）。这是当前最大的暴露面；收紧为「只读二进制的路径参数也必须在工作区内」需要以牺牲部分便利性为代价，尚未决策。
2. **搜索类工具依赖本机安装状态**：`rg` / `fd` / `pnpm` 未在本机安装，对应策略规则暂为惰性；当前搜索能力由 `grep`（`allow_all_subcommands`）与 `find`（禁用 `-exec` / `-execdir` / `-ok` / `-delete` / `-fprint*` / `-fls`）提供。
3. **裸词 hard-deny 豁免**：不含路径分隔符、且磁盘上并不存在的裸词参数不做 `hard_deny_paths` 匹配（否则 `grep -rn id_rsa .` 的搜索串会被当成路径而误拦）；一旦同名文件真实存在，规则重新生效。含 `*` `?` `[` `]` `{` `}` `!` 的 glob 参数仍然 fail-closed。
4. **供应链风险不在防护范围**：见 6.1。

### 10.4 质量与运维基线
- 单元测试：`go test ./...` 全绿；语句覆盖率 control 68.9%、mcpserver 64.8%、policy 76.0%、runner 78.0%。`internal/security` 中 `HTTPGuard` 已直接覆盖 100%（Host 白名单含 DNS rebinding 变体、任意 `Origin` 拒绝、Bearer Token 各分支），其余函数经 policy 测试间接覆盖约 70%。
- `gofmt -l` 与 `go vet` 均无输出。
- 单实例保障：LaunchAgent `KeepAlive=true`；`run-probe.sh` 在服务已加载时拒绝 `start`，其 `stop` 会先用 `ps` 校验 pid 确实属于 `bin/gdg` 才执行 kill，避免 PID 回收后误杀无关进程。
- 变更生效方式：仅改策略无需重启（热重载）；二进制变更需重新执行 `scripts/install-launchd.sh`；客户端工具清单变更需重启 Gemini for Mac。
