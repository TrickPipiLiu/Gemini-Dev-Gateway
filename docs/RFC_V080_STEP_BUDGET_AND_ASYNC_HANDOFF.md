# RFC-008：Gemini Dev Gateway (GDG) v0.8.0 单回合步数降耗与软等待转后台设计

> **状态**：Approved（已完成 L3 阶段 2 专家复审销项，详见 `docs/reviews/2027-01-02-gdg-step-budget-and-async-handoff-stage2-review.md`）  
> **基线版本**：`main@c4dcabe`（`v0.7.1`）  
> **目标版本**：`v0.8.0`  
> **目标平台**：macOS 13+（Go 守护进程 `gdg` + SwiftUI 菜单栏伴侣 `GDGMenuBar` 同步升级）  
> **核心目标**：在严守 Fail-Closed 安全内核、8 工具正交面与无状态 HTTP 协议前提下，消除 Gemini for Mac `StdioMCPClient` 20s 硬超时引发的断联重试与非幂等重放风险，将串行 1/1 客户端的单回合步数消耗降低 40%–60%，对标 Antigravity 极速流转体验。

---

## 1. 背景、不可控边界与范围

### 1.1 外部硬边界（不可改写，仅可顺应优化）
1. **Gemini 服务端单回合步数上限（~150 步）**：平台级防失控硬配额。
2. **Gemini for Mac 100% 串行单发（`batch=1`）**：历史实测 2,908/2,908 次调用全部单发，每次工具调用严格占用 1 步。
3. **Gemini for Mac `StdioMCPClient` 20.0 秒硬超时**：超过 20s 即报错 `MCP.MCPError code=4` 并强杀 `gdg proxy-stdio` 子进程，但后端命令仍继续跑完，既浪费用查产物/重跑的步数，又带来非幂等写库命令“前端报超时、后端已写入”的安全风险。
4. **Gemini for Mac 静态缓存本地 MCP Schema**：工具输入 Schema 与描述更新后，需用户在 Gemini for Mac 中删掉并重新添加一次 `GDG-Mac` 刷新缓存（已获负责人确认接受）。

### 1.2 纳入范围（全部 P0 整改 + P1 方案 A + 端侧联动）
- **P0-1 + P1-3（方案 A）**：Managed-From-Birth 统一托管执行引擎 + `client_sync_wait_sec` 软等待自动转后台 + `StreamSink` 分流/4MB 封顶/`0600 spill_log`/终态审计闭环 + Kill Switch 全覆杀。
- **P0-2**：`BGJobInfo` 入池即脱敏与长脚本摘要化 + `kind`（`service` vs `task`）双池配额隔离 + `GDGMenuBar` 同步改造（过滤 `task` 退出通知、展示脱敏摘要与类型标签）。
- **P0-3**：`DevFSEditInput.Path` 改为 `omitempty` + 严格参数互斥校验 + Auto-Detach 兼容未刷新旧 Schema 客户端（降级 `status`/`logs`）。
- **P0-4 + P1-1（方案 A）**：`dev_fs_edit` 扩展 `batch_read`（策略违规整批 `HARD_DENY`，良性 `ENOENT` 单项报错）与 `batch_patch`（规范化去重 + 字典序全锁 + 锁内全检 + 预写 `fsync` + 批量 `os.Rename` 回滚）。
- **P0-5 + P1-4（方案 A）**：`policy.yaml` 新增 `sync_wait_sec`/`client_sync_wait_sec`/`max_detached_tasks` 兼容默认注入（默认仅 `gemini-mac: 15`，支持显式 `0` 关闭）+ 修复 `DaemonBootstrapper.swift:51` 补齐 `--client gemini-mac` + `dev_bg(wait)` 夹紧与 `dev_bg(start)` `bin`/`script` 互斥。
- **P1-2（方案 A）**：阶段 1 `dev_git` 保持纯同步，不跨协程持 `LockRepo`。
- **P1-5（方案 A）**：`gateway_status` 新增 `effective_sync_wait_sec` 与缓存化 `missing_bins`（仅限 `binaries.auto_allow` 缺失的裸名）。

### 1.3 明确不做（Non-Goals / DEF）
- 不做 SQLite/磁盘持久化任务队列以在 daemon 重启后恢复进程（`DEF-1`，重启整组回收更安全）。
- 不放弃 `Stateless: true` + `JSONResponse: true` 去赌 MCP `notifications/progress` 重置客户端 20s 计时器（`DEF-2`）。
- 不新增混装 shell/git/fs 的 `dev_mega_batch` 工具（`DEF-3`，死守 8 工具正交面与 Lane A/B 边界）。

---

## 2. 总体架构与模块职责

```mermaid
flowchart LR
    GM["Gemini for Mac<br/>(20s hard timeout / Static Schema)"]
    PS["gdg proxy-stdio --client gemini-mac"]
    HTTP["127.0.0.1:8770/mcp<br/>(Stateless Streamable HTTP)"]
    POL["policy.Evaluator<br/>(Lane A / Lane B Fail-Closed)"]
    MGR["BGManager (Unified Managed Execution)<br/>Pool 1: service (max 5)<br/>Pool 2: task (max 8, hard timeout_sec)"]
    FS["runner/fs.go<br/>(batch_read / batch_patch<br/>Sorted Repo Locks + 2-Stage Write)"]
    CTL["control.Server (0600 UDS)<br/>/v1/status /v1/kill-all"]
    MB["GDGMenuBar (SwiftUI)<br/>DaemonBootstrapper + GatewayStore + PopoverView"]

    GM -->|stdio JSON-RPC| PS
    PS -->|HTTP + X-GDG-Client| HTTP
    HTTP --> POL
    POL -->|dev_exec / dev_shell_safe / elevated_exec / dev_bg| MGR
    POL -->|dev_fs_edit| FS
    CTL -->|StopAllActive kills BOTH pools| MGR
    CTL -->|kind + redacted display_cmd| MB
```

---

## 3. 配置与向后兼容契约（闭合 P0-5 / P1-4）

### 3.1 `LimitsConfig` 扩展（`internal/config/policy.go`）

```go
type LimitsConfig struct {
	MaxInlineOutputBytes int            `yaml:"max_inline_output_bytes"`
	HeadBytes            int            `yaml:"head_bytes"`
	TailBytes            int            `yaml:"tail_bytes"`
	DefaultTimeoutSec    int            `yaml:"default_timeout_sec"`
	MaxTimeoutSec        int            `yaml:"max_timeout_sec"`
	SyncWaitSec          int            `yaml:"sync_wait_sec"`
	ClientSyncWaitSec    map[string]int `yaml:"client_sync_wait_sec"`
	MaxBGJobs            int            `yaml:"max_bg_jobs"`
	MaxDetachedTasks     int            `yaml:"max_detached_tasks"`
	MaxBGLogBytes        int            `yaml:"max_bg_log_bytes"`
	BGIdleTTLMin         int            `yaml:"bg_idle_ttl_min"`
	AuditMaxSizeMB       int            `yaml:"audit_max_size_mb"`
	AuditMaxBackups      int            `yaml:"audit_max_backups"`
	SpillLogTTLHours     int            `yaml:"spill_log_ttl_hours"`
}
```

### 3.2 `applyDefaults` 与 `validate` 规则（老旧 `policy.yaml` 无感升级）
1. `MaxDetachedTasks`：若 `<= 0`，默认设为 `8`（支持用户在 `policy.yaml` 按并发场景随时调优）。
2. `ClientSyncWaitSec`（**P1-4 方案 A**）：
   - 若 `p.Limits.ClientSyncWaitSec == nil`，初始化为 `map[string]int{"gemini-mac": 15}`。
   - 若 map 非空但未包含键 `"gemini-mac"`，补注 `p.Limits.ClientSyncWaitSec["gemini-mac"] = 15`。
   - 若用户显式配置 `gemini-mac: 0`，因键已存在，**尊重为 `0`（禁用自动转后台）**，不覆盖。
   - 其余未命中客户端（如 `cursor`、`antigravity`、`claude-desktop`、`stdio`、`http`）回落至 `SyncWaitSec`（默认 `0`，保持纯同步零退化）。
3. `validate` 强校验：
   - `SyncWaitSec < 0` 或 `SyncWaitSec > MaxTimeoutSec` → 拒绝加载。
   - `MaxDetachedTasks < 0` 或 `MaxDetachedTasks > 64` → 拒绝加载。
   - `ClientSyncWaitSec` 任一 value `< 0` 或 `> MaxTimeoutSec` → 拒绝加载。
4. 统一查询方法：
   ```go
   func (l LimitsConfig) EffectiveSyncWaitSec(client string) int {
       if client != "" && l.ClientSyncWaitSec != nil {
           if v, ok := l.ClientSyncWaitSec[client]; ok {
               return v
           }
       }
       return l.SyncWaitSec
   }
   ```

### 3.3 菜单栏快捷命令对齐（`DaemonBootstrapper.swift:51`）
- 将 `DaemonBootstrapper.geminiLocalMCPCommand` 从 `"\(localBinFile.path) proxy-stdio"` 修正为：
  ```swift
  "\(localBinFile.path) proxy-stdio --client gemini-mac"
  ```
- 与 `ClientConfigDetector.swift:133` 和 `README.md:90` 100% 对齐，确保新接入/重绑用户稳定携带 `X-GDG-Client: gemini-mac` 命中 15s 软等待窗口并消除 2026-12-13 P1-4 局部偏离。

---

## 4. Managed-From-Birth 统一托管执行与 `dev_bg` 升级（闭合 P0-1 / P0-2 / P0-3 / P0-5 / P1-2 / P1-3）

### 4.1 统一执行与双池隔离架构（`internal/runner/bg.go` + `internal/runner/exec.go`）

彻底废弃“运行 15s 后再半途移交 `BGManager`”的割裂方案，改为 **Managed-From-Birth**：

1. **双配额池隔离**：
   - **长驻服务池（`kind = "service"`）**：由 `dev_bg(action="start")` 创建，并发上限 `limits.max_bg_jobs`（默认 `5`），按 `bg_idle_ttl_min`（默认 120 分钟）空闲回收。
   - **瞬态任务池（`kind = "task"`）**：由 `dev_exec`、`dev_shell_safe`、`elevated_exec` 创建，并发上限 `limits.max_detached_tasks`（默认 `8`），**不走 120 分钟空闲 TTL，强制受原命令 `timeout_sec`（默认 `120s` / 上限 `600s`）绝对截止定时器约束**；到期仍未退出则整组 `SIGTERM → 3s → SIGKILL` 回收。
   - **Kill Switch 全覆杀（`internal/control/server.go:398`）**：`BGManager.StopAllActive()` 一次遍历并并发终止**两池全部活跃进程组**（涵盖 0–15s 仍在同步等待中的命令及已转后台命令），彻底堵死同步进程逃逸缺口。
2. **上下文解绑与零误杀状态机**：
   - 当 `syncWaitSec > 0`：进程以 `execCtx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec)*time.Second)` 启动（**不派生自 HTTP `r.Context()`**），彻底避免 15s 软等待返回后 `net/http` cancel `r.Context()` 误杀子进程组。
   - 当 `syncWaitSec == 0`（纯同步客户端）：进程同样注册进 `task` 池以受 Kill Switch 管辖，但 `select` 同步监听 `<-job.done` 与 `<-reqCtx.Done()`（客户端主动断开时按既有行为终止进程组）；完成后立即注销，不留痕于 `BGManager.List()`。
   - **竞态消解**：`syncWaitTimer` 触发时调用 `job.TryMarkDetached()`（持 `job.mu` 锁）：
     - 若此时 `job.running == false`（进程恰在毫秒窗口内退出），返回 `false` → 走快路径直接返回最终 `ExecResult`，注销任务，零重复审计。
     - 若 `job.running == true`，原子置 `job.detached = true`，返回 `true` → 立即输出 `Detached: true` 响应与当前截断快照，任务保留于 `task` 池供后续 `dev_bg(wait/status/logs/stop)` 访问。
3. **统一 `StreamSink` 分流捕获、`spill_log` 与终态审计闭环（P1-3 方案 A）**：
   - 每个 `task` 作业启动时直接挂载独立的 `stdoutBuf := newCappedBuffer(4MB)` 与 `stderrBuf := newCappedBuffer(4MB)`（方法内加 `sync.Mutex` 保护 `Write` 与 `Snapshot()`，彻底支持并发无锁竞态读取）。
   - 单一回收协程在 `cmd.Wait()` 返回后无条件执行收口（即使模型再也不调用 `wait`）：
     1. 计算 `exitCode`、`timedOut`、`durationMS`；
     2. 对 `rawOut` / `rawErr` 执行 `security.RedactSecrets`；
     3. 按 `max_inline_output_bytes`（16KB = 4KB head + 12KB tail）截断；若截断或触发 4MB 上限，写入 `0600` 文件 `~/.local/state/gdg/logs/<trace_id>.log`；
     4. 将最终 `ExecResult` 冻结存入 `job.finalResult`；
     5. 若 `job.detached == true`，触发注册的 `onComplete` 回调补写终态 `audit.jsonl`（携带同一 `TraceID`、`Client`、`Tool`、`Lane`、`RuleID`、终态 `ExitCode`、`DurationMS`、`Truncated`、`SpillLog`）；
     6. 释放 `cancel()` 并 `close(job.done)`（毫秒级唤醒所有阻塞中的 `dev_bg(wait)`）；
     7. 保留于已退出列表供 `dev_bg(wait/status/logs)` 查询，30 分钟或超过 20 条上限后由 `pruneExitedLocked` 自动回收。

### 4.2 `BGJobInfo` 强制入池脱敏与摘要化（闭合 P0-2）

```go
type BGJobKind string

const (
	BGJobKindService BGJobKind = "service"
	BGJobKindTask    BGJobKind = "task"
)

type BGJobInfo struct {
	JobID      string    `json:"job_id"`
	Kind       BGJobKind `json:"kind"`
	Lane       string    `json:"lane,omitempty"`       // "A" | "B"
	TraceID    string    `json:"trace_id,omitempty"`
	Bin        string    `json:"bin"`
	Args       []string  `json:"args,omitempty"`       // 创建时即经 RedactSecrets 脱敏；shell -c 脚本参数截断为 <=160 字符单行摘要
	DisplayCmd string    `json:"display_cmd,omitempty"` // 脱敏单行可读摘要（<=160 字符）
	CWD        string    `json:"cwd"`
	PID        int       `json:"pid"`
	Running    bool      `json:"running"`
	ExitCode   int       `json:"exit_code"`
	TimedOut   bool      `json:"timed_out,omitempty"`
	StartedAt  string    `json:"started_at"`
	UptimeSec  int64     `json:"uptime_sec"`
}
```

- **脱敏铁律**：`BGManager` 在构造 `bgJob` 时即对 `args` 逐项调用 `security.RedactSecrets`；若为 `/bin/bash -c <script>`，绝不把原始多行脚本存入 `j.args`，仅存 `["-c", summarizeRedacted(script, 160)]` 并生成 `DisplayCmd`（如 `shell: python3 - << 'EOF' ...`）。因此 `dev_bg(list/status/wait/logs)` 与 UDS `/v1/status` 均**物理不可能泄露原始脚本中的密钥/口令**。

### 4.3 `elevated_exec`（Lane B）Auto-Detach 权限与审计契约
- 用户通过 Gemini for Mac 原生审批卡批准一次 `elevated_exec` 后，若该命令运行超过 `sync_wait_sec`（15s），同样自动转入 `task` 池（标记 `Lane: "B"`, `RuleID: "elevated.approved"`）。
- 后续模型调用 `dev_bg(action="wait" | "status" | "logs" | "stop", job_id=...)` 均属 Lane A 只读观测或终止操作（零二次弹窗，对标 Antigravity 极速体验），**严禁通过 `job_id` 发起新命令或修改命令参数**；终态审计严格保留 `lane: "B"` 与 `rule_id: "elevated.approved"`。

### 4.4 `dev_bg` 扩展契约与旧 Schema 降级兼容（闭合 P0-3 / P0-5）

```go
type DevBGInput struct {
	Action     string   `json:"action" jsonschema:"Action: start, wait, logs, status, stop, or list"`
	JobID      string   `json:"job_id,omitempty" jsonschema:"Background job ID (required for wait, logs, status, stop)"`
	Bin        string   `json:"bin,omitempty" jsonschema:"Allowlisted binary name for action=start (mutually exclusive with script)"`
	Args       []string `json:"args,omitempty" jsonschema:"Arguments for action=start when bin is used"`
	Script     string   `json:"script,omitempty" jsonschema:"Shell script for action=start (mutually exclusive with bin; evaluated by EvaluateShellSafe)"`
	CWD        string   `json:"cwd,omitempty" jsonschema:"Working directory inside configured workspace (required for start)"`
	TimeoutSec int      `json:"timeout_sec,omitempty" jsonschema:"Optional hard timeout in seconds for action=start (clamped to max_timeout_sec)"`
	WaitSec    int      `json:"wait_sec,omitempty" jsonschema:"Max seconds to block waiting for completion in action=wait (default 15, clamped to client sync_wait cap)"`
	TailLines  int      `json:"tail_lines,omitempty" jsonschema:"Number of trailing log lines to return for action=logs or wait (default 200)"`
}
```

- **`ToolResponse` 新增向后兼容字段**：
  - `Detached bool` (`json:"detached,omitempty"`)
  - `NextStepHint string` (`json:"next_step_hint,omitempty"`)
  - 保持 `Decision: "AUTO_ALLOW"`，不破坏任何既有断言。
- **`action="start"` 互斥与策略校验**：
  - `Bin != ""` 且 `Script != ""`，或两者均为空 → `DecisionDeny`（`bg.invalid_args`）。
  - `Script != ""` 且 `len(Args) > 0` → `DecisionDeny`（`bg.invalid_args`）。
  - `Script != ""` → 严格走 `eval.EvaluateShellSafe(in.Script, in.CWD)`（`READ_ONLY` 拒绝、`REVIEW_ALL` 升级、`AUTO_DEV` 严格 Bash AST 白名单、`TURBO` 强制 `CheckHardDenyScript` + `InspectShellGitCalls`）。
- **`action="wait"` 边界夹紧与行为**：
  - 允许在所有模式（含 `READ_ONLY`）下执行。
  - `waitSec` 计算：若 `in.WaitSec <= 0` 取 `15`；上限 `maxWait := 60`；若 `cap := p.Limits.EffectiveSyncWaitSec(client); cap > 0 && cap < maxWait` 则 `maxWait = cap`；最终夹紧至 `[1, maxWait]`（确保 `gemini-mac` 单次 `wait` 永远 `<= 15s`，0 概率撞上 20s 硬超时）。
  - 阻塞等待 `select { case <-job.done: 返回终态 Result + BGJob; case <-timer.C: 返回运行中快照 BGLogs + BGJob + NextStepHint; case <-ctx.Done(): 返回当前状态 }`。
- **旧 Schema 客户端优雅降级（P0-3）**：
  - Auto-Detach 返回的 `NextStepHint` 固定携带双路径提示：
    > `Command still running in background (job_id=<id>). Do NOT re-run it. Call dev_bg(action="wait", job_id="<id>", wait_sec=15) to wait for completion and get full output; if your client schema does not yet expose action="wait", use dev_bg(action="status", job_id="<id>") and dev_bg(action="logs", job_id="<id>").`
  - 既有 `status` / `logs` / `stop` / `list` 均透明兼容 `kind="task"`；对已完成的 `task`，`dev_bg(logs)` 返回其脱敏后终态输出并在 `Result` 中携带 `exit_code`/`spill_log`。

### 4.5 `dev_git` 边界（P1-2 方案 A）
- 阶段 1 `dev_git` 保持纯同步执行，不跨后台协程持有 `run.LockRepo(...)`，防止长时间 `git pull`/`fetch` 锁死同仓库全部 `dev_fs_edit` 触发级联 20s 超时。工具描述补充：若遇大仓库慢网络拉取，可改用 `dev_bg(action="start", bin="git", ...)`。

---

## 5. `dev_fs_edit` 批量原语安全与一致性契约（闭合 P0-3 / P0-4 / P1-1）

### 5.1 入参/出参 Schema 修复与严格互斥（`internal/mcpserver/server.go`）

```go
type FSReadItem struct {
	Path        string `json:"path" jsonschema:"Absolute path inside a configured workspace"`
	StartLine   int    `json:"start_line,omitempty" jsonschema:"Optional 1-indexed inclusive start line"`
	EndLine     int    `json:"end_line,omitempty" jsonschema:"Optional 1-indexed inclusive end line"`
	LineNumbers bool   `json:"line_numbers,omitempty" jsonschema:"Optional prefix each line with 'N: '"`
}

type FSFilePatch struct {
	Path  string               `json:"path" jsonschema:"Absolute path inside a configured workspace"`
	Edits []runner.FSEditChunk `json:"edits" jsonschema:"Ordered list of unique text replacements for this file"`
}

type DevFSEditInput struct {
	Op          string               `json:"op" jsonschema:"Operation: read, write, patch, multi_patch, batch_read, or batch_patch"`
	Path        string               `json:"path,omitempty" jsonschema:"Absolute path inside a configured workspace (required for single-file ops; forbidden for batch_*)"`
	Content     string               `json:"content,omitempty" jsonschema:"Full file content for op=write"`
	OldText     string               `json:"old_text,omitempty" jsonschema:"Unique target text to replace for op=patch"`
	NewText     string               `json:"new_text,omitempty" jsonschema:"Replacement text for op=patch"`
	StartLine   int                  `json:"start_line,omitempty" jsonschema:"Optional 1-indexed inclusive start line for op=read"`
	EndLine     int                  `json:"end_line,omitempty" jsonschema:"Optional 1-indexed inclusive end line for op=read"`
	LineNumbers bool                 `json:"line_numbers,omitempty" jsonschema:"Optional prefix each line with 'N: ' for op=read"`
	Edits       []runner.FSEditChunk `json:"edits,omitempty" jsonschema:"Ordered list of unique text replacements (max 20, all-or-nothing) for op=multi_patch"`
	Reads       []FSReadItem         `json:"reads,omitempty" jsonschema:"Ordered list of file/range reads (max 10 items, 256 KB total inline cap) for op=batch_read"`
	FileEdits   []FSFilePatch        `json:"file_edits,omitempty" jsonschema:"Cross-file atomic patch set (max 10 files, 40 total edits, 10 MB total file size) for op=batch_patch"`
}
```

- **Fail-Closed 参数互斥矩阵**：
  - 单文件 `op`（`read`/`write`/`patch`/`multi_patch`）：`Path` 必填；若 `len(Reads) > 0 || len(FileEdits) > 0` → `DecisionDeny`（`fs.invalid_args`）。
  - `batch_read`：`1 <= len(Reads) <= 10`；若 `Path != "" || Content != "" || OldText != "" || NewText != "" || len(Edits) > 0 || len(FileEdits) > 0` → `DecisionDeny`（`fs.invalid_args`）。
  - `batch_patch`：`1 <= len(FileEdits) <= 10`；若 `Path != "" || Content != "" || OldText != "" || NewText != "" || len(Edits) > 0 || len(Reads) > 0` → `DecisionDeny`（`fs.invalid_args`）。
- 8 工具总数与 `destructiveHint`（仅 `elevated_*` 为 `true`）保持零变化，满足 `TestMCPToolCatalogAndAnnotations`。

### 5.2 `batch_read` 执行协议（P0-4 + P1-1 方案 A）
1. **硬上限**：最多 `10` 项；总内联输出字节硬顶 **`256 KB`**（`maxBatchReadOutputBytes = 256 * 1024`）。
2. **Phase 0 整批策略预检（Fail-Closed）**：先对全部 `Reads` 逐一执行 `eval.EvaluateFSEdit("read", item.Path)`。**只要任一项命中 `workspace.boundary` 或 `security.hard_deny_paths`，整批立刻返回 `HARD_DENY`（0 内容返回），并记拦截审计日志。**
3. **Phase 1 逐项读取与安全/良性错误区分**：
   - 若某项 `os.Lstat` 为符号链接 → 属安全越界违例，**中止整批返回 `HARD_DENY`（0 内容返回）**。
   - 若某项文件不存在（`os.IsNotExist`）或为目录（**P1-1 方案 A**）→ 在该项结果中填 `Error`，不阻断同批其余合法文件返回。
   - 正常项按剩余字节预算流式读取（每项均经 `security.RedactSecrets`）；预算耗尽后后续项标 `Truncated: true` 与剩余字节不足提示。

### 5.3 `batch_patch` 执行协议（P0-4：锁内全检 + 预写 `fsync` + 批量 `os.Rename`）
1. **硬上限**：最多 `10` 个文件、总 `edits <= 40`、单文件 `<= 5 MB`、批内原文件总大小 **`<= 10 MB`**（防多并发 OOM）。
2. **Phase 0 策略预检、规范化去重与有序加锁**：
   - 模式检查：`READ_ONLY` → `HARD_DENY`；`REVIEW_ALL` → `ESCALATION_REQUIRED`（0 写入）。
   - 逐项校验 `eval.EvaluateFSEdit("multi_patch", item.Path)` 与 `len(item.Edits) >= 1`、非空 `old_text`；任一失败立即中止（0 写入）。
   - **重复规范路径硬拒绝**：若批内任意两项规范路径相同（含相对路径/别名字面不同但规范路径一致），立即返回 `DecisionDeny`（`fs.duplicate_path`），拒绝静默自覆盖。
   - 收集全部目标去重后的 `resolveRepoLockKey(canonPath)`，**按字典序排序后逐一加锁**（`defer` 逆序解锁），彻底杜绝 AB-BA 死锁，且覆盖全部校验+写盘窗口杜绝多端 TOCTOU。
3. **Phase 1 锁内全量验证**：
   - 逐文件 `os.Lstat`（拒符号链接、拒目录、验单文件 `<= 5 MB` 与批总量 `<= 10 MB`）。
   - 读盘保存原始字节 `origBytes` 与权限 `origMode`，在内存中按序校验并替换每一条 `edit`（强制 `strings.Count == 1`）。任一文件匹配失败 → 直接返回 `fs.exec_error`，**磁盘 0 写入**。
4. **Phase 2 预写临时文件 + 批量原子切换**：
   - 先为所有文件在各自同目录创建 `.gdg-tmp-*`，写入新字节、`Sync()`、`Chmod(origMode)`、`Close()`；若此阶段任一文件遇 `ENOSPC`/`EACCES` 失败，清理全部临时文件后报错返回，**目标文件 0 改动**。
   - 执行批量 `os.Rename(tmpPath, canonPath)`；若极端情况下第 `k` 个 rename 失败，清理未用临时文件并对 `0..k-1` 用 `origBytes` 尽力原位回滚，同时在响应体置 `PartialFailure: true` 并返回逐文件状态（`committed` / `rolled_back` / `rollback_failed` / `failed` / `untouched`）。
5. **审计**：为每个实际修改的文件各写一条 `dev_fs_edit` 审计事件（沿用既有检索口径）。

---

## 6. `gateway_status` 环境自省与工具提示精炼（闭合 P1-5 方案 A）

- `GatewayStatusOutput` 新增字段（`internal/mcpserver/server.go:22-31`）：
  ```go
  EffectiveSyncWaitSec int      `json:"effective_sync_wait_sec"`
  MissingBins          []string `json:"missing_bins,omitempty"`
  ```
- `MissingBins` 计算与安全边界：
  - 仅检查当前 `policy.yaml` 的 `binaries.auto_allow` 键集合，使用与 `Runner` 一致的合成 `PATH`（`extra_paths + PATH`）调用 `resolveExecutable` 探测是否存在可执行文件。
  - **按 `store.Generation()` 缓存结果**（避免每次请求重复 `os.Stat`），且**仅返回排序后的裸命令名**（如 `["fd", "pnpm", "rg"]`），绝不泄露宿主机目录路径或环境变量。
- 工具 `Description` 精炼同步引导模型：
  - `dev_fs_edit`：多文件或多段读取优先 `batch_read`，跨文件协同修改优先 `batch_patch`，避免逐 100 行碎片连读。
  - `dev_exec` / `dev_shell_safe`：提示超软等待时间会自动转后台并返回 `job_id`，严禁对 `detached` 任务盲目重跑；工作区外 `/tmp` 写删会被 `HARD_DENY`，临时文件统一使用工作区内路径。

---

## 7. `GDGMenuBar` SwiftUI 端侧同步改造（闭合 P0-2 / P0-5 / 盲区 2）

1. **`DaemonBootstrapper.swift:51`**：`geminiLocalMCPCommand` 改为 `"\(localBinFile.path) proxy-stdio --client gemini-mac"`。
2. **`GatewayStore.swift`**：
   - `BGJobDTO` 新增可选字段：`let kind: String?`、`let display_cmd: String?`、`let lane: String?`、`let timed_out: Bool?`（滚动升级向后兼容）。
   - 抽取纯逻辑过滤函数至 `GDGMenuBarCore`（便于 `swift test` 覆盖）：`detectBGJobExits` **仅对 `(job.kind ?? "service") == "service"` 触发 `NotificationManager.shared.notifyBGJobExited`**，瞬态 `task` 退出静默不弹桌面通知。
   - `activeBGJobs` 仍汇总全部活跃托管进程，确保 Kill Switch 红点计数与更新重启二次确认在长编译运行中准确保护用户任务。
3. **`PopoverView.swift`**：
   - 后台任务卡片展示 `job.display_cmd ?? job.bin`（避免 `/bin/bash` 无信息量展示），并附紧凑胶囊标签区分 `Service` 与 `Task`（若 `lane == "B"` 附高危提示色）。

---

## 8. 阶段 3 实施顺序、测试防作弊 DoD 与实机 PoC 验收计划

### 8.1 分步落地顺序
1. **Wave 1（Config & Runner Core）**：`internal/config/policy.go` 新字段与兼容默认 + `internal/runner/bg.go` & `exec.go` Managed-From-Birth 双池、`StreamSink`、入池脱敏与 `spill_log` + `internal/runner/fs.go` `batch_read`/`batch_patch`。
2. **Wave 2（MCP Server & Control Plane）**：`internal/mcpserver/server.go` 更新 `DevFSEditInput`、`DevBGInput`、`GatewayStatusOutput`、`ToolResponse` 与精炼描述 + `internal/control/server.go` Kill Switch 联调确认。
3. **Wave 3（macOS `GDGMenuBar`）**：更新 `DaemonBootstrapper.swift`、`GatewayStore.swift`、`PopoverView.swift`、`L10n.swift` 与 `GDGMenuBarCoreTests.swift`。
4. **Wave 4（实机 PoC & 文档）**：更新 `README.md` / `DESIGN.md` / `configs/policy.example.yaml`，完成 Gemini for Mac 实机 PoC 验证。

### 8.2 必跑测试与防作弊 DoD（阶段 3 验收门槛）
- **Go 全量竞态检查**：`go vet ./... && go test -race ./...` 100% 通过，**严禁 Mock 进程执行或文件系统安全校验**：
  - `Managed-From-Birth` 实测：真实运行 `sleep 2` 配 `sync_wait_sec=1` → 1s 返回 `detached: true` 且取消模拟 HTTP `ctx` 后子进程继续跑完、`dev_bg(wait)` 拿到 `exit_code=0` 与完整 stdout/stderr；真实运行 `sleep 10` 配 `timeout_sec=2` → 2s 整组被杀 `timed_out=true` 且终态写入 `audit.jsonl`；第 0.5s 触发 `Kill Switch` → 同步与转后台进程全部毫秒级终止。
  - **脱敏红线实测**：`dev_shell_safe` 带 `Bearer sk-test123` 与 `Password=secret` 触发 detach → 验证 `dev_bg(list/status/wait/logs)` 与 UDS `/v1/status` 响应中零明文密钥、`spill_log` 权限严格 `0600`。
  - **Schema 与互斥实测**：`TestMCPToolCatalogAndAnnotations` 保持全绿；覆盖 `batch_read`/`batch_patch` 缺参/混参拒收、`dev_bg(start)` `bin+script` 同传拒收、`dev_bg(wait)` `wait_sec=999` 夹紧至 `15`、`AUTO_DEV` 下 `dev_bg(script)` 拦截非白名单 AST 与 `READ_ONLY` 拦截。
  - **并发与原子性实测**：`batch_patch` 重复规范路径拒收、软链接拒收、跨双目录并发 `-race` 压测无死锁无丢失更新、模拟阶段 1 失败 0 写盘、模拟阶段 2 写临时文件失败 0 目标污染；`batch_read` 混入 `.env` 整批 `HARD_DENY` 0 返回、混入 `ENOENT` 保留其余合法文件结果。
  - **旧配置兼容实测**：解析不含新字段的旧 `policy.yaml` 自动注入 `gemini-mac: 15` 与 `max_detached_tasks: 8`；解析显式 `gemini-mac: 0` 保持 `0`。
- **Swift 测试**：`swift test`（`macos/GDGMenuBar`）全绿，覆盖 `BGJobDTO` 解码兼容、`task` 退出零通知、`service` 退出正常通知、以及 `DaemonBootstrapper.geminiLocalMCPCommand` 包含 `--client gemini-mac`。
- **Gemini for Mac 实机 PoC**：
  1. 重新编译安装并重启 `GDG`，实测验证 Gemini for Mac 在删掉重加 `GDG-Mac` 后模型可见 `batch_read`/`batch_patch`/`dev_bg(wait)`；
  2. 在 Gemini for Mac 中触发一条 25s 命令，验证日志中 **0 次 `MCP.MCPError code=4` / `client.timeout`**，且模型通过 `dev_bg(wait)` 完整收回结果与 `exit_code`。
