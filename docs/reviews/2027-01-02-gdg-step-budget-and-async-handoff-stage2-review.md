---
title: "Gemini Dev Gateway (GDG) 步数优化与软等待转后台方案 阶段2专家评审报告"
date: "2027-01-02"
stage: "阶段2"
tier: "ReReview"
mode: "复审销项"
target_ref: "docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md (基于 main@c4dcabe)"
verdict: "设计通过，准予开发"
counts: { p0: 0, p1: 0, p2: 3, deferred: 3 }
previous_review: "docs/reviews/2026-12-13-gdg-product-ux-stage5-review.md"
status: "Closed"
---

### 门禁自检回执
- `[N/A-文档或复盘阶段]` **Diff 100% 对账**：阶段 2 架构与设计评审，当前工作区无代码变更 Diff（`0/0`）｜未解释夹带：无
- `[PASS]` **4 类熔断反证**：安全权限（命中：`BGJobInfo.Args` 明文泄露风险、`dev_bg(script)` 新执行面、`elevated_exec` detach 权限边界） / 不可逆数据配置（命中：`batch_patch` 跨文件写与回滚、`policy.yaml` 配置升级兼容、慢写库脚本 20s 假超时重放风险） / 资金账务（未触及：本项目为本地 macOS 研发策略网关，不涉及资金账务） / 并发契约（命中：`Runner.run` 请求 `ctx` 绑定、`batch_patch` 跨仓库锁与 TOCTOU、MCP Schema 必填字段与客户端静态缓存契约） → 最终定级：**L3**
- `[PASS]` **架构三核心核验**：工程骨架与既有分层契合，但模块边界（`Runner` 与 `BGManager` 半途移交割裂、`BGJobInfo` 跨 UDS 污染 `GDGMenuBar` 状态/通知/自更新）及核心依赖契约（`DevFSEditInput.Path` 必填冲突、Gemini for Mac 静态 Schema 缓存、`DaemonBootstrapper` 缺 `--client` 标签）存在 5 项 P0 级设计缺陷
- `[PASS]` **源码实读锚点**：`cmd/gdg/main.go:102-108`、`internal/mcpserver/server.go:51-61,219-222,303-355,375-404`、`internal/mcpserver/stdio_bridge.go:52,78-81`、`internal/mcpserver/server_test.go:108-174`、`internal/config/policy.go:67-79,135-204,268-358`、`internal/runner/exec.go:188-262`、`internal/runner/bg.go:99-110,153-228,443-455`、`internal/runner/fs.go:13-19,210-284`、`internal/security/security.go:24,858-873`、`internal/control/server.go:220-221,391-416`、`internal/audit/logger.go:63-75`、`macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift:90-98,392-397`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverView.swift:106-108,190,695-704,833`、`macos/GDGMenuBar/Sources/GDGMenuBar/DaemonBootstrapper.swift:51`、`macos/GDGMenuBar/Sources/GDGMenuBarCore/ClientConfigDetector.swift:133`、`README.md:85,92,153`
- `[N/A-文档或复盘阶段]` **测试实跑与防作弊**：阶段 2 设计评审尚无代码变更；已核验既有 MCP 契约锁定测试 `internal/mcpserver/server_test.go:108-174` 与 `internal/mcpserver/wave1_test.go:1-141`，并在 P0 DoD 中固化阶段 3 必跑 `-race` 并发/安全/回滚实测门槛

---

# Gemini Dev Gateway (GDG) 步数优化与软等待转后台方案 阶段 2 专家评审报告

## 零、评审基线与分组配置

- **评审元信息**：
  - **日期**：2027-01-02
  - **评审分级**：`L3`（命中安全权限、不可逆数据/配置、并发与核心契约 3 类强制熔断红线）
  - **评审模式**：`变更分层审查`
  - **评审阶段**：`阶段 2`（架构与技术/交互设计评审 / RFC）
  - **评审对象**：针对 Gemini 服务端 ~150 步单回合上限与 Gemini for Mac `StdioMCPClient` 20s 硬超时提出的 4 层协同治理方案（基于 `main@c4dcabe` / `v0.7.1`）：① `client_sync_wait_sec` 混合同步转后台 + `dev_bg(wait/script)`；② `dev_fs_edit` 新增 `batch_read`/`batch_patch`；③ `gateway_status` 环境探测与提示精炼；④ 工作流分期检查点
  - **体量校准**：`个人/开源工具`（单二进制 Go 守护进程 + 原生 SwiftUI macOS 菜单栏伴侣，单人/小规模维护；拒绝持久化任务队列、重型状态机与高耦合扩展）
  - **财务领域专项加审模块**：未涉及资金、账务、凭证或财税逻辑，**未激活**
- **已核实事实 vs. 显式假设**：
  - **已核实事实（来自本地日志与真实源码）**：
    1. GDG 自身无步数限制（`cmd/gdg/main.go:102-108` `Stateless: true`）；单回合 ~150 步上限在 Gemini 服务端，且 Gemini for Mac 实测 2,908/2,908 次调用全部 1/1 串行单发，单次 `StdioMCPClient` 存在精确 `20.0s` 硬超时（`MCP.MCPError code=4`）。
    2. 本次故障回合（148 步）中，`dev_fs_edit` 占 68 步（46%，其中 64 步位于 13 段连续突发），`>=20s` 超时 4 次（GDG 后端进程仍在超时后跑完并写盘/写库，如 `seq=37` 耗时 49.5s、`seq=143` 耗时 24.8s）。
    3. `Runner.run()` 绑定了请求 `ctx` 并使用 4MB `cappedBuffer`（`internal/runner/exec.go:200-212`），而 `BGManager.Start()` 合并 stdout/stderr 到 1MB `RingBuffer` 且 `bgJob.info()` 原样返回未脱敏 `Args`（`internal/runner/bg.go:176-177,443-455`）。
    4. `control.Server.handleKillAll` 仅调用 `s.bg.StopAllActive()`（`internal/control/server.go:398`），不终止 `Runner` 中的同步进程；`GDGMenuBar` 通过 `/v1/status` 轮询 `bg_jobs` 驱动退出通知（`GatewayStore.swift:392-397`）与自更新拦截提示（`PopoverView.swift:190`）。
    5. `DevFSEditInput.Path` 当前缺少 `omitempty`（`internal/mcpserver/server.go:53`）；`DaemonBootstrapper.swift:51` 复制的快捷命令未携带 `--client gemini-mac`；Gemini for Mac 1.153.4+ 会静态缓存本地 MCP 工具 Schema（`README.md:85,153`）。
  - **显式保守假设（阶段 2 严控）**：
    1. 假定 Gemini for Mac 更新 GDG 二进制后**不会**自动刷新已缓存的工具 Schema（与 `README.md:153` 实证一致），直至用户重新添加本地 MCP 条目。
    2. 假定线上用户中存在大量通过菜单栏快捷按钮配置的 `gdg proxy-stdio`（无 `--client gemini-mac`，来源标签落为 `stdio`）且其本地 `~/.config/gdg/policy.yaml` 尚未包含 `client_sync_wait_sec` 新字段。
    3. 假定本机存在多 MCP 客户端并发操作同一工作区/仓库的场景（Cursor / Antigravity / Gemini for Mac 共用 GDG）。
- **参会专家名单（7 席，不含主持人）**：
  - **资深解决方案架构师（领衔）**：审视工程骨架、模块边界、执行器与后台管理器整合、配置兼容与反过度设计。
  - **资深安全工程师（领衔）**：死守 Fail-Closed、脱敏防泄露、审批通道隔离与跨文件写边界。
  - **资深研发与性能专家（领衔）**：核查 Go `context` 取消、进程组生命周期、锁顺序、内存峰值与 I/O 原子性。
  - **资深 QA / 边界测试专家**：核查 TOCTOU、并发竞态、极端输出、异常退出审计闭环与可测性 DoD。
  - **资深产品与体验专家**：审视 `GDGMenuBar` 通知噪音、自更新交互、DX 与工具描述信噪比。
  - **AI 系统与评测专家（特邀）**：聚焦 1/1 串行模型步数效率、旧 Schema 兼容退化与错误自愈提示。
  - **平台底层与端侧分发专家（特邀）**：聚焦 Gemini for Mac 20s 硬超时、本地 MCP Schema 静态缓存与 `GDGMenuBar` 升级链路。

---

## 一、架构三核心与定向源码下钻核查

### 1. 架构三核心核验

1. **工程骨架（目录与模块职责）**：`通过（局部需收敛）`
   - 方案将改动约束在 `internal/config`、`internal/runner`、`internal/mcpserver`、`internal/control` 与 `macos/GDGMenuBar`，未新增多余包或打破 8 工具正交目录结构。
   - **但**原方案忽略了端侧伴侣 `macos/GDGMenuBar` 的连带改动（`DaemonBootstrapper.swift`、`GatewayStore.swift`），若只改 Go 侧会导致端侧通知轰炸与默认配置不生效。
2. **模块边界（每个模块/函数的权责）**：`存在严重缺陷（触发 P0-1 / P0-2 / P0-4）`
   - **执行态与后台态割裂**：原方案描述“15s 后将运行中进程无缝移交 `BGManager`”，与真实源码实现冲突——`Runner.run()` 既绑定了 HTTP 请求 `ctx`（响应一返回就会触发 `terminateProcessGroup` 杀掉刚转后台的进程），又在启动时绑定了 `cappedBuffer`（Go `os/exec.Cmd` 启动后无法热切换 `Stdout`/`Stderr` 管道）。
   - **控制面与数据面职责串味**：`BGManager` 原先只管长驻开发服务，若直接把瞬态 Auto-Detached 命令塞进同一 `bg_jobs` 视图且未区分 `kind`，会直接打穿 `GDGMenuBar` 的退出通知、更新阻断与未脱敏参数边界。
   - **批量编辑加锁边界倒置**：原方案“先全量校验、落盘时再加锁”把校验与写入拆出锁外，多客户端并发下存在 TOCTOU 覆盖写。
3. **依赖关系（模块调用逻辑）**：`存在契约冲突（触发 P0-3 / P0-5）`
   - `mcpserver` → `go-sdk/jsonschema`：`DevFSEditInput.Path` 当前为必填字段，直接复用给 `batch_read`/`batch_patch` 会触发 Schema 拒收。
   - `gdg` ↔ `Gemini for Mac`：存在单向静态 Schema 缓存依赖，升级后服务端若假定客户端已具备 `dev_bg(wait)` 新 Schema，会产生协议漂移。

```mermaid
flowchart LR
  GM["Gemini for Mac<br/>(StdioMCPClient 20s hard timeout,<br/>Static Schema Cache)"]
  PS["gdg proxy-stdio<br/>(X-GDG-Client)"]
  HTTP["127.0.0.1:8770/mcp<br/>(Stateless Streamable HTTP)"]
  POL["policy.Evaluator<br/>(Lane A / Lane B)"]
  EXEC["Unified Managed Execution<br/>(Managed-From-Birth,<br/>Detached Deadline Ctx + StreamSink)"]
  BGM["BGManager<br/>(Pool 1: service / Pool 2: task)"]
  CTL["control.Server (/v1/status, /v1/kill-all)"]
  MB["GDGMenuBar (SwiftUI)"]

  GM -->|JSON-RPC stdio| PS
  PS -->|HTTP + X-GDG-Client| HTTP
  HTTP --> POL
  POL --> EXEC
  EXEC --> BGM
  CTL -->|StopAllActive kills BOTH pools| BGM
  CTL -->|kind=service vs task, Redacted BGJobInfo| MB
```

### 2. 高危锚点定向源码下钻清单

| 源码锚点 | 实读核验结论 | 对应分级 |
| :--- | :--- | :--- |
| `internal/runner/exec.go:188-262` | `Runner.run` 以请求 `ctx` 派生 `execCtx`（L200）并绑定双 `cappedBuffer(4MB)`（L209-212）；HTTP 软等待返回后 `ctx` 取消将直接误杀进程，且运行中无法热切管道 | **P0-1** |
| `internal/control/server.go:391-416` | `handleKillAll` 仅调用 `s.bg.StopAllActive()`（L398），不纳管 `Runner` 活跃同步进程，0–15s 内同步失控命令在 Kill Switch 下会逃逸 | **P0-1** |
| `internal/runner/bg.go:99-110,176-177,443-455` | `bgJob.info()` 直接返回原始 `Args: j.args`（L448），**未经 `security.RedactSecrets`**；引入 `dev_shell_safe`/`elevated_exec` 后整段含凭证脚本将明文泄露至 MCP 与 `/v1/status`。且 stdout/stderr 合并至 1MB `RingBuffer`、无 `spill_log` | **P0-2 / P1-3** |
| `macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift:90-98,392-397` & `PopoverView.swift:190` | `detectBGJobExits` 对所有从 `running` 消失的 `bg_jobs` 一律发桌面通知；`active_bg_jobs` 直接驱动自更新弹窗警告；混入瞬态命令将引发通知轰炸与误报 | **P0-2** |
| `internal/mcpserver/server.go:51-61` & `README.md:85,153` | `DevFSEditInput.Path` 无 `omitempty`（L53），Schema 生成必填；Gemini for Mac 静态缓存旧 Schema，升级后若不重绑将看不到 `batch_read`/`batch_patch`/`wait` | **P0-3** |
| `internal/runner/fs.go:13-19,210-284` | `MultiPatchFileAtomic` 仅针对单文件且假设调用方已持 `LockRepo`；扩展跨文件 `batch_patch` 时若锁后置于校验或未去重规范路径，存在 TOCTOU 丢失更新与同文件自覆盖 | **P0-4** |
| `macos/GDGMenuBar/Sources/GDGMenuBar/DaemonBootstrapper.swift:51` & `internal/mcpserver/stdio_bridge.go:52` | 菜单栏快捷复制命令仅输出 `gdg proxy-stdio`（缺 `--client gemini-mac`，落为默认 `stdio`），与 `ClientConfigDetector.swift:133` 不一致；且旧 `policy.yaml` 缺 `client_sync_wait_sec` 字段（`internal/config/policy.go:135-204`） | **P0-5 / P1-4** |
| `internal/mcpserver/server.go:219-222` | `dev_git` 变更动作持有 `run.LockRepo(ev.CanonicalCWD)`，若盲目纳入 Auto-Detach 会导致长耗时 `git pull` 锁死整个仓库的所有 `dev_fs_edit` | **P1-2** |
| `internal/mcpserver/server_test.go:108-174` | `TestMCPToolCatalogAndAnnotations` 硬锁定 8 工具清单与 `destructiveHint`（仅 `elevated_*` 为 `true`），扩展既有工具不破坏该红线但须严防 `dev_bg` 提权 | 架构约束基线 |

---

## 二、核心争议交锋实录

### 议题 1：Auto-Detach 应该做“15s 后半途移交 `BGManager`”，还是“从启动即托管（Managed-From-Birth）”？

- **资深研发与性能专家**：原方案说“15s 没完就无缝移交 `BGManager`”，但实读 `internal/runner/exec.go:200-212` 后发现行不通——HTTP Handler 返回时 `net/http` 会 cancel `r.Context()`，绑在 `ctx` 上的 `execCtx` 会当场把子进程组 SIGTERM 杀掉；而且 `os/exec.Cmd` 一旦 `Start()`，stdout/stderr writer 无法无锁替换。
- **资深安全工程师**：更严重的是 `internal/control/server.go:398` 的 Kill Switch 只杀 `s.bg.StopAllActive()`。如果前 15s 游离在 `BGManager` 之外，用户在第 5 秒拍下 Kill Switch，正在跑危险命令的同步进程完全杀不掉！
- **资深解决方案架构师**：统一成「从启动即托管（Managed-From-Birth）」最干净：启用 `sync_wait_sec > 0`（甚至所有 `Runner` 命令统一注册可取消句柄）时，从 `cmd.Start()` 起就以独立 `context.WithTimeout(context.Background(), timeoutSec)` 启动、挂载统一 `StreamSink`，调用方只在一个 `select { <-done, <-syncWaitTimer }` 上等待；15s 内结束直接同步返回并从活跃池移除，满 15s 直接以既有 `job_id` 暴露为 `kind="task"` 后台任务，零管道热切、零 `ctx` 误杀、Kill Switch 毫秒级全覆杀。

> **【主持人收敛结论】**
> 否决“半途移交”思路，强制采用 **Managed-From-Birth 统一托管架构（P0-1）**：独立 `timeoutSec` 截止上下文 + 启动即注册可被 Kill Switch 终止 + 仅通过 `select` 决定同步直出或返回 `detached` 句柄。

### 议题 2：Auto-Detached 瞬态任务进入 `BGManager` 后，是共用 `bg_jobs` 视图还是分层隔离？

- **资深安全工程师**：实读 `internal/runner/bg.go:443-455` 爆出一枚隐藏 P0 炸弹：`bgJob.info()` 原样把 `Args` 吐给 MCP 和 `/v1/status`，**从未调用 `RedactSecrets`**！以前 `dev_bg` 只跑 `pnpm dev` 这类裸参数，问题没暴露；一旦把 `dev_shell_safe` / `elevated_exec` 的 `/bin/bash -c "<python heredoc 含连接串>"` 放进 `BGManager`，整段脚本里的密码、Token 就会通过 `/v1/status` 和 `dev_bg(list)` 明文泄露！
- **资深产品与体验专家**：而且 `GatewayStore.swift:392-397` 只要看到 `bg_jobs` 里某个 running job 消失，就会弹系统通知「后台任务已退出」；一个 22s 的 `dotnet build` 正常跑完就弹一次通知，用户半小时就会关掉所有告警！同时 `PopoverView.swift:190` 还会把临时编译当成长驻 dev server 拦住自更新。
- **资深解决方案架构师**：给 `BGJobInfo` 加上 `kind`（`"service"` 长驻服务 vs `"task"` 瞬态转后台任务）和脱敏摘要 `display_cmd`（`Args` 创建即脱敏且对超长脚本截断摘要，绝不存/吐原始脚本）。配额池分为 `max_bg_jobs`（长驻服务默认 5）与 `max_detached_tasks`（瞬态任务默认 8），Kill Switch 两池全杀；`GDGMenuBar` 对 `kind="task"` 正常退出（`exit_code==0`）静默不弹崩溃通知，仅对 `service` 退出或异常状态告警。

> **【主持人收敛结论】**
> 判定 **P0-2** 阻断项：`BGJobInfo` 必须立即补齐入池即脱敏与长脚本摘要化，同时引入 `kind: "service" | "task"` 双池隔离，联动修正 `GDGMenuBar` 通知与自更新计数口径。

### 议题 3：Gemini for Mac 静态缓存 MCP Schema，新工具能力会不会升级后直接“失灵”甚至反向报错？

- **平台底层与端侧分发专家**：`README.md:85,153` 已经白纸黑字记录了 Gemini for Mac 的机制——它在注册本地 MCP 时把工具 Schema 持久化到本地数据库。如果你发了新版本，用户只更新了 `Gemini Dev Gateway.app`（`DaemonBootstrapper` 自动替换了 `gdg`），但没在 Gemini for Mac 里删掉重加 `GDG-Mac`：
  1. 模型完全看不到 `batch_read`、`batch_patch` 和 `dev_bg(action="wait")`；
  2. 更糟的是，如果 Auto-Detach 生效并在 15s 返回提示 `"call dev_bg(action='wait', ...)"`，模型对着旧 Schema 调 `wait` 会被客户端校验拦住，或干脆懵掉！
- **AI 系统与评测专家**：而且 `internal/mcpserver/server.go:53` 里 `DevFSEditInput.Path` 没加 `omitempty`，在 `go-sdk` 自动生成的 JSON Schema 里 `path` 是 `required`！即便刷新了 Schema，模型不传 `path` 调 `batch_read` 也会直接被 SDK 拒收！
- **资深 QA / 边界测试专家**：必须双保险：① `DevFSEditInput.Path` 改 `omitempty` 并做严格的 `op` 分支互斥 Fail-Closed 参数检查；② Auto-Detach 返回的引导文案必须写明降级路径（优先 `dev_bg(action="wait", job_id=...)`，若客户端尚未支持 `wait` 则用 `dev_bg(action="status")` / `dev_bg(action="logs")`），且旧 `status`/`logs`/`stop` 原生兼容 `kind="task"` 作业；③ 端侧/发版说明必须明确提示一次重绑以解锁 `batch_read`/`batch_patch`/`wait`。

> **【主持人收敛结论】**
> 判定 **P0-3** 阻断项：修正 `DevFSEditInput` Schema 必填冲突并做严格参数互斥校验，Auto-Detach 必须对未刷新 Schema 的旧客户端向后兼容降级，并把“Gemini for Mac 实机 Schema 刷新验证”列为阶段 3 必做 PoC。

### 议题 4：`batch_patch` 跨文件修改如何避免 TOCTOU、死锁与半写入状态？

- **资深 QA / 边界测试专家**：原方案写了“先全量校验、落盘时再加锁”，这是经典 TOCTOU 漏洞——多客户端并发（如 Antigravity 和 Gemini for Mac 同时操作同一仓库）时，校验完到写盘前的毫秒窗口里文件被外部修改，就会被直接静默覆盖！此外如果请求里 `file_edits` 对同一个文件传了两条记录（或两条软链接/相对路径指向同一规范文件），第二条会把第一条完全覆盖掉。
- **资深研发与性能专家**：如果同时把 10 个 5MB 文件的原内容+新内容都缓存在内存做回滚，单请求峰值就是 100MB 内存。必须加总字节上限（例如 `<=10 MB`），并在**锁内**走三步：
  1. 锁前先做路径规范化、模式/边界校验与**重复规范路径硬拒绝**，按去重排序后的 `resolveRepoLockKey` 逐一加锁（防 AB-BA 死锁）；
  2. 锁内 `os.Lstat` + 读盘 + 全量内存 `edits` 校验（任一失败 0 写盘直接报错）；
  3. 先把所有目标的 `.gdg-tmp-*` 写完并 `fsync`（捕获 `ENOSPC`/`EACCES` 时 0 目标文件受污染），最后再快速批量 `os.Rename`，仅对极端 rename 失败执行内存快照回滚并显式返回 `partial_failure` 明细。

> **【主持人收敛结论】**
> 判定 **P0-4** 阻断项：`batch_patch` 强制采用“先规范化去重与有序全锁 → 锁内全量验证 → 预写 `fsync` 全部临时文件 → 批量 `os.Rename`”协议，并施加单批 `<=10` 文件 / `<=40` edits / `<=10 MB` 硬上限；`batch_read` 任一项触犯策略红线则整批 `HARD_DENY` 零数据返回。

---

## 三、当前阶段专项体检与红线核验表

### 阶段 2 专项体检结论

- **极端负载与容量预估**：`batch_read` 需强制总内联字节硬顶 `256 KB`（防止 10 个 256 KB 文件拼出 2.5 MB 直接打爆模型上下文与 `stdio_bridge` 传输）；`batch_patch` 强制总处理文件字节 `<= 10 MB`；`detached` 瞬态任务池独立上限 `8` 且保留每流 `4 MB` 封顶 + 原 `timeout_sec`（120s/600s）硬超时。
- **信任边界与权限模型**：
  - `X-GDG-Client` 仅用于区分客户端软等待窗口，绝不参与权限提权；`wait_sec` 必须强制夹紧为 `1 <= wait_sec <= min(60, clientCap)`。
  - `dev_bg(start)` 新增 `script` 时严禁与 `bin` 同时传入，且严格走 `EvaluateShellSafe`，`AUTO_DEV` 下仍强制 Bash AST 白名单，`READ_ONLY`/`REVIEW_ALL` 下严格拦截/升级，**绝不降低 Lane A 安全水位**。
  - `elevated_exec`（Lane B）审批放行后触发 Auto-Detach 的任务，在审计日志中必须持续保留 `lane="B"` 与 `rule_id="elevated.approved"`。
- **空状态/降级态与报错引导**：
  - 既有用户升级后 `~/.config/gdg/policy.yaml` 无 `client_sync_wait_sec`，且大量用户通过 `DaemonBootstrapper.swift:51` 复制了无 `--client` 的 `proxy-stdio`，若不通过 `applyDefaults` 注入默认映射并修复快捷命令，升级后零收益（**P0-5**）。
- **高风险假设 PoC 计划**：阶段 3 动工前/初期必须实机验证两项：① Gemini for Mac 更新二进制重启 `StdioMCPClient` 后是否刷新已缓存 Tool Schema；② `gdg` 在 `client_sync_wait_sec=15` 下执行 25s 命令时，Gemini for Mac 全程 0 `MCP.MCPError code=4` 且 `dev_bg(wait)` 正常收回完整输出与 `exit_code`。

### 不可逾越红线核验表

| 红线类别 | 核验状态 | 核验依据（锚点） |
| :--- | :--- | :--- |
| **高危安全缺陷：明文泄露密钥凭证** | `违背（触发 P0-2）` | `internal/runner/bg.go:443-455` 未对 `BGJobInfo.Args` 执行 `RedactSecrets`，纳管 `dev_shell_safe`/`elevated_exec` 脚本参数会明文泄露内联密钥至 MCP 与 `/v1/status` |
| **高危安全缺陷：权限隔离与 Kill Switch 逃逸** | `违背（触发 P0-1）` | `internal/control/server.go:398` Kill Switch 仅停 `BGManager` 不停 `Runner` 同步进程；`exec.go:200` 绑定请求 `ctx` 会误杀刚转后台的进程 |
| **不可逆数据/配置操作：跨文件写竞态与回滚** | `违背（触发 P0-4）` | 原方案 `batch_patch` 先校验后加锁存在多端并发 TOCTOU 覆盖写，且未禁止同批重复规范路径自覆盖 |
| **核心契约与配置升级兼容** | `违背（触发 P0-3 / P0-5）` | `server.go:53` `Path` 无 `omitempty` 导致 `batch_*` Schema 失效；`DaemonBootstrapper.swift:51` 缺 `--client gemini-mac` 导致默认规则失效 |
| **测试造假或未实证放行** | `通过（阶段 2 适用约束已锚定）` | 已锁定阶段 3 必跑 `-race` 并发/安全/脱敏/回滚与实机 PoC DoD |
| **财务领域专项加审红线** | `不适用` | 项目不涉及资金账务 |

---

## 四、历史承诺核查

回溯上一份评审文档 `docs/reviews/2026-12-13-gdg-product-ux-stage5-review.md`（当前文档状态仍为 `Open`，含 2 项 P0、4 项 P1）：

| 历史编号 | 原承诺内容 | 实读源码核验状态 | 核验依据 |
| :--- | :--- | :--- | :--- |
| **2026-12-13 P0-1** | `SetMode` / Kill Switch 持久化写回 `policy.yaml` | `代码已落地（历史文档待销项）` | `internal/config/policy.go:268-358` `UpdateMode` 与 `internal/control/server.go:398-403` 已实现原子写回，但原评审文档未更新为 `Verified`（归入 P2-3） |
| **2026-12-13 P0-2** | `policy.yaml` 热重载失败透传与 UI 告警条 | `代码已落地（历史文档待销项）` | `internal/config/policy.go:236-240`、`internal/control/server.go:211-229`、`GatewayStore.swift:269` 已落地 |
| **2026-12-13 P1-1** | `dev_fs_edit` 分段行号读与原子 `multi_patch` | `代码已落地（历史文档待销项）` | `internal/runner/fs.go:73-157,219-284` 与 `wave1_test.go:20-69` 已落地 |
| **2026-12-13 P1-2** | 独立 `SettingsWindow` 与技术栈预设开关 | `代码已落地（历史文档待销项）` | `SettingsWindowView.swift`、`ProfilesTabView.swift`、`control/server.go:419-460` 已落地 |
| **2026-12-13 P1-3** | 原生自动更新引擎 + `install.sh` + 多客户端接入向导 | `代码已落地（历史文档待销项）` | `AppUpdateChecker.swift`、`install.sh`、`ClientConfigDetector.swift` 已落地 |
| **2026-12-13 P1-4** | `allowed_hint` + `proxy-stdio --client` 审计来源标注 | `部分偏离（关联本次 P0-5）` | `ClientConfigDetector.swift:133` 已带 `--client`，但 `DaemonBootstrapper.swift:51` 的菜单栏一键复制命令仍遗漏 `--client gemini-mac`，直接影响本次按客户端匹配软等待窗口，纳入 **P0-5** 一并根治 |

---

## 五、分级裁决清单（含可验证 DoD）

| 编号 | 优先级 | 所属维度 | 定位锚点 | 具体隐患与触发场景 | 建议方案 | 销项验收标准（DoD） | 主责角色 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **P0-1** | **P0** | 架构 / 并发 / 安全 | `internal/runner/exec.go:188-262`、`internal/runner/bg.go:153-228`、`internal/control/server.go:398` | `Runner.run` 绑定请求 `ctx`（软等待返回即触发 `terminateProcessGroup` 误杀）且启动后无法热切管道；Kill Switch 只停 `BGManager` 不停正在跑的同步命令 | 改为 **Managed-From-Birth 统一托管执行**：启动即用独立 `context.WithTimeout(Background, timeoutSec)` + 统一 `StreamSink` 注册到托管池，由 `select { <-done, <-syncWait }` 决定同步返回或转 `detached`；Kill Switch 同时终止长驻服务池与瞬态任务池 | 修订 RFC 明确状态机与超时/取消/Kill Switch 语义；阶段 3 具备 `-race` 单测证明：① 15s 返回后子进程继续跑完且输出完整；② 超过 `timeoutSec` 整组回收无泄漏；③ 第 2s 触发 Kill Switch 立杀同步与转后台进程 | 架构师 / 研发性能 / 安全 |
| **P0-2** | **P0** | 安全 / 端侧体验 | `internal/runner/bg.go:99-110,443-455`、`internal/control/server.go:220-221`、`GatewayStore.swift:90-98,392-397`、`PopoverView.swift:190` | `bgJob.info()` 原样暴露未脱敏 `Args`，纳管 `dev_shell_safe`/`elevated_exec` 会将脚本内密码/Token 明文泄露至 MCP 与 `/v1/status`；瞬态任务混入 `bg_jobs` 导致菜单栏频繁误弹退出通知并阻断自更新 | 入池时即对 `Args` 执行 `RedactSecrets` 并对多行脚本生成安全摘要（不吐原始长脚本）；`BGJobInfo` 新增 `kind`（`service` vs `task`），分拆配额池（如 `max_bg_jobs: 5`、`max_detached_tasks: 8`）；`GDGMenuBar` 仅对 `service` 退出或异常任务发通知，更新弹窗口径明确区分 | 修订 RFC 锁定 `BGJobInfo` 脱敏字段、双池配额与 `GDGMenuBar` 过滤逻辑；阶段 3 单测覆盖含 `Bearer`/`Password=` 的 `dev_shell_safe` detach 后 `/v1/status` 与 `dev_bg(list/status/wait)` 零明文泄露，Swift 单测覆盖 `task` 退出零误通知 | 安全 / 产品体验 / 端侧分发 |
| **P0-3** | **P0** | 核心契约 / 兼容 | `internal/mcpserver/server.go:51-61,303-355`、`README.md:85,153` | `DevFSEditInput.Path` 缺 `omitempty` 导致 `batch_read`/`batch_patch` 被 JSON Schema 拦截；Gemini for Mac 静态缓存旧 Schema，若仅依赖 `action="wait"` 将导致未重绑客户端报错卡死 | 将 `DevFSEditInput.Path` 改为 `omitempty`，并对单文件 `op` 与批量 `op` 做显式 Fail-Closed 互斥校验（空路径/混传参数一律拒收）；`Auto-Detach` 返回提示兼容 `wait` 与旧版 `status`/`logs` 降级；固化 Gemini for Mac 刷新 Schema 升级指引与 PoC | 修订 RFC 写出完整输入/输出 Schema 与互斥校验表、旧 Schema 降级文案；阶段 3 单测通过 `TestMCPToolCatalogAndAnnotations`（锁 8 工具 + `destructiveHint`）并覆盖全部非法组合参数拒收 | 架构师 / AI 系统 / QA |
| **P0-4** | **P0** | 安全 / 数据一致性 | `internal/runner/fs.go:13-19,210-284`、`internal/mcpserver/server.go:258-292` | `batch_patch` 若先校验后加锁存在多客户端并发 TOCTOU 覆盖写；同批重复规范路径会静默自覆盖；10×5MB 缓存带来 100MB 内存峰值与半写风险；`batch_read` 若混含敏感路径部分放行会违背 Fail-Closed | `batch_patch` 改为：**规范化去重（重路径直接拒收）+ 边界/模式全检 → 按字典序全锁 `resolveRepoLockKey` → 锁内 `os.Lstat`/读盘/内存校验 → 全量写临时文件并 `fsync` → 批量 `os.Rename`（失败按快照回滚并上报 `partial_failure`）**，硬上限 `≤10` 文件 / `≤40` edits / 总大小 `≤10 MB`；`batch_read` 硬上限 `≤10` 项 / 总输出 `≤256 KB`，任一项命中 `HARD_DENY` 整批拒绝且 0 内容返回 | 修订 RFC 固化锁定顺序、容量硬顶与错误语义；阶段 3 覆盖重复规范路径、软链接、跨仓库并发 `-race`、`hard_deny_paths` 整批拒收、以及模拟中途失败零污染单测 | 安全 / 研发性能 / QA |
| **P0-5** | **P0** | 配置兼容 / 边界 | `internal/config/policy.go:67-79,135-204`、`internal/mcpserver/stdio_bridge.go:52`、`DaemonBootstrapper.swift:51` | `DaemonBootstrapper.swift:51` 快捷命令缺 `--client gemini-mac`（退化为 `stdio`）；既有 `policy.yaml` 无 `client_sync_wait_sec` 导致升级不生效；`dev_bg(wait)` 若不夹紧 `wait_sec` 仍会撞 20s 超时；`dev_bg(start)` 混传 `bin`+`script` 行为未定义 | `applyDefaults` 在 YAML 省略对应键时注入安全默认（支持显式 `0` 关闭）；修复 `DaemonBootstrapper.swift:51` 补齐 `--client gemini-mac`；`dev_bg(wait)` 强制 `1 <= wait_sec <= min(60, clientSyncWaitCap)`；`dev_bg(start)` 对 `bin`/`script` 互斥 Fail-Closed，且 `script` 模式严格走 `EvaluateShellSafe` | 修订 RFC 明确默认配置合并规则、夹紧公式与互斥矩阵；阶段 3 覆盖旧 YAML 兼容解析、`wait_sec=999` 夹紧、`bin+script` 同传拒收、`AUTO_DEV` 下 `dev_bg(script)` 拦截非法 AST 与 `READ_ONLY` 拒收单测 | 研发性能 / 端侧分发 / 安全 |
| **P1-1** | **P1** | 契约 / 体验 | `internal/runner/fs.go`、`internal/mcpserver/server.go` | `batch_read` 中全部路径均合法（都在工作区内且非敏感），仅个别文件 `ENOENT` 时如何返回 | **方案 A（推荐）**：策略违规（越界/`hard_deny`/符号链接）整批 `HARD_DENY` 零返回；良性 `ENOENT` 单项标 `error` 字段，其余合法文件照常返回（最大化省步数）。<br>**方案 B**：任何单文件 I/O 失败均整批失败返回空 | 负责人拍板后固化至 RFC 与 `batch_read` 单测 | AI 系统 / QA |
| **P1-2** | **P1** | 并发 / 稳定性 | `internal/mcpserver/server.go:219-222` | 慢 `git fetch`/`git pull` 超过 20s 是否纳入 Auto-Detach | **方案 A（推荐）**：阶段 1 保持 `dev_git` 纯同步，不跨后台协程持有 `LockRepo`（防止卡死 120s 的 `git pull` 阻塞同仓所有 `dev_fs_edit` 引发级联 20s 超时）；慢同步改由 `dev_bg` 显式执行。<br>**方案 B**：将 `LockRepo` 释放移交后台协程并受 `timeout_sec` 硬限制 | 负责人拍板后固化至 RFC，并在 `dev_git` 描述中写明预期行为 | 架构师 / 研发性能 |
| **P1-3** | **P1** | 可观测 / 性能 | `internal/runner/exec.go:244-256`、`internal/runner/bg.go:176-177` | Auto-Detached 任务是否保留 `stdout`/`stderr` 分离、`16 KB` head+tail 截断、`0600 spill_log` 与终态审计闭环 | **方案 A（推荐）**：统一 `StreamSink` 分流 + `4 MB`/流上限 + 退出自动落盘 `0600 spill_log` 并补写终态 `audit.jsonl`（同 `trace_id`/`job_id` 关联，即使模型中途取消不再调 `wait` 也不丢审计）。<br>**方案 B**：直接复用现 `1 MB` 单合并 `RingBuffer`，不落 `spill_log` | 负责人拍板后固化至 RFC，阶段 3 核验退出后 `spill_log` 权限 `0600` 与 `audit.jsonl` 终态记录 | 研发性能 / QA |
| **P1-4** | **P1** | 兼容 / 多客户端 | `internal/config/policy.go`、`DaemonBootstrapper.swift:51` | `client_sync_wait_sec` 默认覆盖哪些客户端标签 | **方案 A（推荐）**：默认仅 `gemini-mac: 15`，同时修复 `DaemonBootstrapper.swift:51` 补齐 `--client gemini-mac`（不误伤 Cursor/Antigravity 等可能用默认 `stdio` 的无 20s 超时客户端）。<br>**方案 B**：默认同时对 `gemini-mac: 15` 与 `stdio: 15` 生效（自动兜底老旧未带 `--client` 的 Gemini Mac 用户） | 负责人拍板后写入 `applyDefaults` 与迁移说明 | 端侧分发 / 产品体验 |
| **P1-5** | **P1** | 体验 / 安全 | `internal/mcpserver/server.go:22-31,115-136` | `gateway_status` 是否返回环境缺失二进制探测字段 | **方案 A（推荐）**：返回 `effective_sync_wait_sec` + 仅限 `binaries.auto_allow` 缺失的裸名 `missing_bins`（按 `store.Generation()` 缓存，绝不暴露宿主机路径/环境变量）。<br>**方案 B**：只返回 `effective_sync_wait_sec`，不做二进制探测，靠本机手动装 `ripgrep`/`fd` | 负责人拍板后更新 `GatewayStatusOutput` 与单测 | AI 系统 / 安全 |
| **P2-1** | **P2** | 端侧体验 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/` | 升级带 MCP Schema 变更的新版后，用户容易忘记在 Gemini for Mac 中重绑本地 MCP | 在 Popover/客户端接入页检测到 GDG Schema 版本升级时展示可关闭的一次性“刷新 Gemini 本地 MCP 关联”提示条 | 实机验证可一键关闭且不常驻打扰 | 产品体验 / 端侧分发 |
| **P2-2** | **P2** | AI 效率 | `internal/mcpserver/server.go` | 模型连续小窗读大文件、在脚本中用 `/tmp` 导致试错 | 精炼 `dev_fs_edit`/`dev_shell_safe`/`dev_bg` 描述，强调批量优先、工作区内 `.tmp` 与 `detached` 续等规范 | 描述总字符增幅可控，实测减少 `dev_fs_edit` 碎片调用 | AI 系统 |
| **P2-3** | **P2** | 治理闭环 | `docs/reviews/2026-12-13-gdg-product-ux-stage5-review.md` | 历史 2026-12-13 评审 6 项 P0/P1 已在 `v0.6.0–v0.7.1` 落地但文档仍挂 `Open` | 在完成 P0-5 对 `DaemonBootstrapper.swift:51` 的补齐后，原地复审销项更新该评审文档状态 | 原文档追踪表全量更新为 `Verified` 并关闭 | QA |
| **DEF-1** | **暂缓** | 反过度设计 | 守护进程状态存储 | 引入 SQLite/磁盘持久化任务队列，在 daemon 重启后恢复 detached 进程 | 否决：个人本地工具重启直接整组回收子进程更安全、无僵尸孤儿隐患 | — | 架构师 |
| **DEF-2** | **暂缓** | 反过度设计 | `cmd/gdg/main.go:102-108` | 放弃 `Stateless: true` + `JSONResponse: true`，改用 MCP `notifications/progress` 赌客户端重置 20s 计时器 | 否决：依赖闭源客户端未公开语义，极其脆弱且放大状态复杂度 | — | 架构师 / 端侧分发 |
| **DEF-3** | **暂缓** | 反过度设计 | `internal/mcpserver/server.go` | 新增 `dev_mega_batch` 将 shell/git/fs 混合打包成单工具调用 | 否决：破坏 Lane A/B 双通道正交隔离、审批边界模糊且半失败态难排障 | — | 安全 / 架构师 |

---

## 六、P1 拍板区与最终准入裁决

- **最终准入裁决**：**`有条件通过（阻断动工，修复 P0 设计隐患、完成 P1 拍板并复审后准予开发）`**
  - **核心依据（3 句）**：
    1. 本方案瞄准的根因（1/1 串行单发、`dev_fs_edit` 占 46% 步数、`StdioMCPClient` 20s 硬超时引发的重试与非幂等隐患）完全真实且方向合理，但在源码级下钻中暴露出 **5 项 P0 级设计阻断缺陷**（`Runner.run` 请求 `ctx` 误杀与 Kill Switch 逃逸、`BGJobInfo.Args` 未脱敏明文泄露密钥及 `GDGMenuBar` 通知轰炸、`DevFSEditInput.Path` 必填 Schema 冲突与静态缓存漂移、`batch_patch` 先验后锁 TOCTOU 竞态、`DaemonBootstrapper` 缺 `--client` 与旧 `policy.yaml` 兼容缺口）。
    2. 依据 Fail-Closed 裁决映射铁律（`P0 = 5 > 0`），**当前严禁直接进入代码开发**。
    3. 须先落地正式 RFC 文档修复全部 5 项 P0 并拍板 5 项 P1，经复审销项清零 P0 后再进入阶段 3 编码与实机 PoC。

### P1 拍板区（已拍板归档）

- [x] **P1-1（`batch_read` 良性 `ENOENT` 语义）**：采纳方案 A（推荐：策略违规整批 `HARD_DENY`，良性 `ENOENT` 单项报错保留其余结果）｜已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §5.2
- [x] **P1-2（`dev_git` 是否纳入 Auto-Detach）**：采纳方案 A（推荐：阶段 1 保持纯同步，不跨协程持 `LockRepo`）｜已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.5
- [x] **P1-3（Auto-Detached 流捕获与审计闭环）**：采纳方案 A（推荐：统一 `StreamSink` 分流 + `0600 spill_log` + 终态审计）｜已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.1
- [x] **P1-4（`client_sync_wait_sec` 默认匹配范围）**：采纳方案 A（推荐：仅默认 `gemini-mac: 15` 并修复 `DaemonBootstrapper` 补齐 `--client gemini-mac`）｜已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §3.2–§3.3
- [x] **P1-5（`gateway_status` 环境探测粒度）**：采纳方案 A（推荐：返回 `effective_sync_wait_sec` + 缺失白名单裸名 `missing_bins`）｜已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §6

### 致命盲区追问（动工前必须确认）

1. **客户端刷新验证**：你当前本机 Gemini for Mac 登记的 `GDG-Mac` 是通过 `gdg proxy-stdio --client gemini-mac` 接入的（已从 `ps aux` 与 `audit.jsonl` 确认），但本次改动涉及工具 Schema 变更，你是否接受升级新版本后在 Gemini for Mac 界面手动删掉并重新添加一次 `GDG-Mac` 以刷新缓存（或先做一次最小 PoC 验证重启能否自动刷新）？
2. **端侧联动范围**：本次迭代是否同意同步修改 `macos/GDGMenuBar`（修复 `DaemonBootstrapper.swift:51` + 适配 `BGJobDTO.kind` 过滤瞬态任务退出通知）并重新打包菜单栏应用，还是希望先仅发 Go 侧 `gdg` 二进制（若仅发 Go 侧，需在 `/v1/status` 暂时隐藏 `kind="task"` 或延后端侧展示，以规避通知轰炸）？
3. **`elevated_exec` 转后台后的交互预期**：人工点击 Gemini for Mac 原生审批卡放行一条 >15s 的高危命令后，若它自动转入后台并返回 `job_id`，模型随后调用的 `dev_bg(action="wait")` 属于 Lane A（零弹窗）——这能避免二次审批打断，你是否确认“审批一次放行整条高危命令执行、后续仅只读等待/查看日志零弹窗”符合你的安全预期？
4. **遗留长任务并发边界**：当你在同一工作区同时开启 2 个 Gemini for Mac 对话并发跑编译/测试时，瞬态 `detached` 任务独立上限设为 `8`（与长驻 `max_bg_jobs: 5` 隔离）是否足够，或是否需要单客户端/全局并发更严的限额？

---

## 七、整改追踪与复审记录

| 编号 | 优先级 | 核心事项 | 状态 | 责任人 | 复审记录 / 销项依据 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| P0-1 | P0 | 改为 Managed-From-Birth 统一托管执行，解绑请求 `ctx` 并接入 Kill Switch 全覆杀 | `Verified` | 架构师 / 研发性能 / 安全 | 核验 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.1、§8.2：明确独立 `Background` 超时上下文、启动即纳管、竞态消解 `TryMarkDetached` 与 Kill Switch 双池全覆杀 |
| P0-2 | P0 | `BGJobInfo.Args` 入池脱敏与摘要化 + `kind` 双池隔离 + `GDGMenuBar` 通知/自更新口径解耦 | `Verified` | 安全 / 产品体验 / 端侧分发 | 核验 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.2、§7、§8.2：入池即 `RedactSecrets` + `<=160` 字符摘要、新增 `kind`/`display_cmd`、`GDGMenuBar` 过滤 `task` 退出通知 |
| P0-3 | P0 | `DevFSEditInput.Path` 改 `omitempty` + 严格互斥校验 + Auto-Detach 兼容旧 Schema 降级 | `Verified` | 架构师 / AI 系统 / QA | 核验 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.4、§5.1、§8.2：`Path` 改 `omitempty` + 完整互斥校验矩阵 + 旧版 `status`/`logs` 降级文案 + 实机刷新 PoC |
| P0-4 | P0 | `batch_patch` 先规范化去重与有序全锁再校验/预写 `fsync`/rename + 内存硬顶；`batch_read` 策略违规整批 `HARD_DENY` | `Verified` | 安全 / 研发性能 / QA | 核验 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §5.2、§5.3、§8.2：去重拒重、字典序全锁、锁内全检、预写 `fsync`、`<=10` 文件/`<=40` edits/`<=10MB` 与 `256KB` 硬顶全部闭合 |
| P0-5 | P0 | `policy.yaml` 默认注入与 `0` 禁用区分 + 修复 `DaemonBootstrapper.swift:51` + `wait_sec` 夹紧 + `bin`/`script` 互斥 | `Verified` | 研发性能 / 端侧分发 / 安全 | 核验 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §3.1–§3.3、§4.4、§8.2：明确 `applyDefaults` 注入与 `0` 禁用、`DaemonBootstrapper` 补齐 `--client gemini-mac`、`wait_sec` 夹紧与 `bin`/`script` 互斥 |
| P1-1 | P1 | 拍板 `batch_read` 良性 `ENOENT` 失败语义（采纳方案 A） | `Verified` | AI 系统 / QA | 用户拍板方案 A；已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §5.2 |
| P1-2 | P1 | 拍板 `dev_git` 是否纳入 Auto-Detach（采纳方案 A） | `Verified` | 架构师 / 研发性能 | 用户拍板方案 A；已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.5 |
| P1-3 | P1 | 拍板 Auto-Detached 流分离、`spill_log` 与终态审计闭环（采纳方案 A） | `Verified` | 研发性能 / QA | 用户拍板方案 A；已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §4.1 |
| P1-4 | P1 | 拍板 `client_sync_wait_sec` 默认覆盖范围（采纳方案 A） | `Verified` | 端侧分发 / 产品体验 | 用户拍板方案 A；已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §3.2–§3.3 |
| P1-5 | P1 | 拍板 `gateway_status` 环境探测字段粒度（采纳方案 A） | `Verified` | AI 系统 / 安全 | 用户拍板方案 A；已固化至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §6 |

### 复审销项记录（2027-01-02 ReReview）

#### 复审门禁自检回执
- `[N/A-文档或复盘阶段]` **Diff 100% 对账**：阶段 2 设计复审，核验新增 RFC 文档 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` 与原 5 项 P0、5 项 P1、4 项盲区答复 100% 对齐，无无关设计扩张或范围夹带
- `[PASS]` **4 类熔断反证**：安全权限（已闭合：入池即 `RedactSecrets` 脱敏、`dev_bg(script)` 复用 `EvaluateShellSafe`、`elevated_exec` 审批一次 + Lane A 只读等待且保留 `lane="B"` 审计、`batch_read` 策略违规整批 `HARD_DENY`） / 不可逆数据配置（已闭合：`batch_patch` 有序全锁 + 锁内全检 + 预写 `fsync` + 回滚明细、旧 `policy.yaml` 兼容默认注入与显式 `0` 关闭） / 资金账务（未触及） / 并发契约（已闭合：Managed-From-Birth 独立 `ctx` + `TryMarkDetached` 竞态消解 + Kill Switch 双池全覆杀 + `DevFSEditInput.Path` `omitempty` 互斥矩阵 + 旧 Schema 降级文案） → 最终定级：**复审销项（ReReview）**
- `[PASS]` **架构三核心核验**：工程骨架、模块边界（双池隔离 + 端侧 `GDGMenuBar` 同步适配）与依赖契约（`DevFSEditInput`、`DevBGInput`、`DaemonBootstrapper`）均已闭环
- `[PASS]` **文档与源码锚点核验**：逐节核验 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §1–§8 与原 L3 评审 16 处源码锚点一致，零未闭合 P0/P1
- `[N/A-文档或复盘阶段]` **测试实跑与防作弊**：阶段 2 设计复审无代码改动；§8.2 已锁定阶段 3 必跑 `go test -race ./...`、`swift test` 与 Gemini for Mac 实机 PoC 验收门禁

#### 盲区确认归档
1. **客户端刷新验证**：用户确认接受升级后在 Gemini for Mac 手动删掉重加一次 `GDG-Mac` 刷新缓存（§1.1、§8.2）。
2. **端侧联动范围**：用户确认同步修改并重打 `macos/GDGMenuBar`（§7、§8.1）。
3. **`elevated_exec` 转后台交互**：用户确认符合安全预期（对标 Antigravity 极速模式，审批一次放行、后续只读等待/查日志零弹窗，§4.3）。
4. **瞬态任务并发上限**：`max_detached_tasks: 8` 暂时符合，已开放为 `policy.yaml` 可配置项（§3.1），若与后续任务细则冲突可低成本重估。

#### 复审最终准入裁决
- **最终准入裁决**：**`设计通过，准予开发`**
- **裁决依据（确定性映射：`P0 = 0`，`P1 = 0` 未拍板项，全部门禁 `[PASS]` / 合法 `N/A`）**：5 项 P0 阻断缺陷已在 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` 中逐条给出架构与代码级闭环方案，5 项 P1 全部按推荐方案 A 拍板固化，4 项盲区全部获负责人确认；阶段 2 评审正式关闭，准予按 RFC §8.1 顺序进入阶段 3 编码落地。
