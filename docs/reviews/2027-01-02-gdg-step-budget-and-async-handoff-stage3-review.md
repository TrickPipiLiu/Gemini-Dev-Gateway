---
title: "Gemini Dev Gateway (GDG) v0.8.0 步数优化与软等待转后台代码落地 阶段3专家评审报告"
date: "2027-01-02"
stage: "阶段3"
tier: "ReReview"
mode: "复审销项"
target_ref: "main@c4dcabe + uncommitted Waves 1-4 & Stage-3 remediation (21 files + review report)"
verdict: "准予合入 / 按计划推进"
counts: { p0: 0, p1: 0, p2: 2, deferred: 2 }
previous_review: "docs/reviews/2027-01-02-gdg-step-budget-and-async-handoff-stage2-review.md"
status: "Closed"
---

### 门禁自检回执
- `[PASS]` **Diff 100% 对账**：`21/21`（13 个已跟踪修改文件 `+1651/-137` 行 + 8 个新增未跟踪文件 `1629` 行，全部可逐项追溯至 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` Waves 1–4）｜未解释夹带：无
- `[PASS]` **4 类熔断反证**：安全权限（命中：`dev_bg(start, script)` 新执行面、`elevated_exec` Lane B Auto-Detach、`BGJobInfo` 脱敏、`batch_read`/`batch_patch` 越界与符号链接保护） / 不可逆数据配置（命中：`batch_patch` 跨文件原子写与回滚、`policy.yaml` 兼容默认注入与边界校验、`0600 spill_log` 落盘） / 资金账务（未触及：本项目为本地 macOS 研发策略网关，不涉及资金账务，未激活财务专项） / 并发契约（命中：`BGManager.RunManagedTask` 状态机与 `cappedBuffer` 并发读、`Runner.LockRepos` 字典序跨仓库锁、MCP Schema 与 `GDGMenuBar` UDS DTO 契约） → 最终定级：**L3**
- `[PASS]` **架构三核心核验**：工程骨架与单向依赖拓扑清晰、严格遵循既有分层；但模块边界存在 1 处高危输出封顶漏口（`BGManager.LogsWithResult` 绕过 `MaxInlineOutputBytes` 且在 `dev_bg(wait)` 中重复返回终态负载，触发 `P0-1`）与 1 处客户端早断取消语义缺口（`RunManagedTask` 在 `syncWaitSec > 0` 等待期间未监听 `reqCtx.Done()`，触发 `P1-1`）
- `[PASS]` **源码实读锚点**：`internal/config/policy.go:280-320` 与新增配置逻辑、`internal/runner/exec.go:1-340,440-533`、`internal/runner/bg.go:1-941`（全量实读）、`internal/runner/fs.go:1-642`（全量实读）、`internal/mcpserver/server.go:1-858`（全量实读）、`internal/mcpserver/stdio_bridge.go:1-210`、`internal/policy/evaluator.go:1-200,280-669`、`internal/policy/phase2.go:125-195`、`internal/control/server.go:303-325`、`cmd/gdg/main.go:83-88`、`configs/policy.example.yaml:127-136`、`README.md:89-93,147-155`、`macos/GDGMenuBar/Sources/GDGMenuBar/{DaemonBootstrapper,GatewayStore,L10n}.swift`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverView.swift:703-725`、`macos/GDGMenuBar/Sources/GDGMenuBarCore/BGJobMonitor.swift:1-68`、`internal/{config,control,mcpserver,runner}/v080*_test.go`、`macos/GDGMenuBar/Tests/GDGMenuBarTests/GDGMenuBarCoreTests.swift:264-338`
- `[PASS]` **测试实跑与防作弊**：复审实跑 `go vet ./...`（退出码 `0`）、`go test -race -count=1 ./...`（7/7 可测包全部 PASS、0 race：`audit` / `config` / `control` / `mcpserver` / `policy` / `runner` / `security`）、`cd macos/GDGMenuBar && swift test && swift build`（`16/16` PASS、构建成功），全部为真实进程/HTTP/UDS/文件锁/只读目录演练，**无 Mock 造假**；`P0-1`/`P0-2`/`P1-1`/`P1-2` 及 `P2-1`～`P2-3` 对应测试全部补齐实跑通过（`Gate-PoC` 实机 25s 验证登记为阶段 4 发布门禁前置）

---

# Gemini Dev Gateway (GDG) v0.8.0 步数优化与软等待转后台代码落地 阶段 3 专家评审报告

## 零、评审基线与分组配置

- **评审元信息**：
  - **日期**：2027-01-02
  - **评审分级**：`L3`（命中安全权限、不可逆数据/配置、并发与核心契约 3 类强制熔断红线）
  - **评审模式**：`变更分层审查`
  - **评审阶段**：`阶段 3`（代码落地与 PR / 分支变更评审）
  - **评审对象**：基于 `main@c4dcabe`（`v0.7.1`）落地的 v0.8.0 全部工作区未提交变更（Waves 1–4，共 21 个文件：13 个修改 + 8 个新增）
  - **体量校准**：`个人/开源工具`（单二进制 Go 守护进程 + 原生 SwiftUI macOS 菜单栏伴侣，单人/小规模维护；要求零外部重型依赖、简洁确定性语义）
  - **财务领域专项加审模块**：不涉及资金、账务、凭证或财税逻辑，**未激活**

- **已核实事实 vs. 显式假设**：
  - **已核实事实**：
    1. 21/21 变更文件与 `git status -s`、`git diff --stat` 及 `wc -l` 完全对账，零未解释夹带。
    2. 全量实跑结果（2027-01-02 17:24 本地实测）：`go vet ./...` 退出码 `0`；`go test -race -count=1 ./...` 7/7 包全绿、0 data race；`cd macos/GDGMenuBar && swift test` 16/16 全绿。
    3. `internal/config/policy.go:284,292` 证实 `NewStore` 与 `NewStaticStore` 均将 `generation` 初始化为 `1`，因此 `internal/mcpserver/server.go:133-155` 的 `binsCacheGen`（初值 `0`）首调必然穿透计算并缓存 `missing_bins`，无冷启动空缓存缺陷。
    4. `PathGuard.ValidateWorkspacePath`（`internal/security/security.go:228-298`）在进入 `runner/fs.go` 前已沿最深存在祖先解析符号链接并拦截工作区外逃逸与 `hard_deny_paths`，`runner/fs.go` 内的 `os.Lstat` 与既有单文件原语一致充当 TOCTOU 防护。
  - **显式假设**：
    1. 本次评审针对合并前代码态；本地实际安装的 `~/.local/bin/gdg` 与 `/Applications/Gemini Dev Gateway.app` 尚未用本次变更重新构建替换，故 Gemini for Mac 实机 25s 无超时 PoC 尚未执行，须在 P0 整改后（或阶段 4 门禁前）补齐实机日志实证。

- **《变更清单》100% Diff 对账表（21/21）**：

| # | 改动文件/模块 | 改动内容 | 修改理由 | 影响范围 | 涉及数据/接口/配置 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | `internal/config/policy.go` | 新增 `SyncWaitSec`/`ClientSyncWaitSec`/`MaxDetachedTasks`、`EffectiveSyncWaitSec`、兼容默认注入与 `validate` 范围校验 | 闭合阶段 2 `P0-5`/`P1-4`，无感兼容老旧 `policy.yaml` 并支持显式 `0` 关闭 | `config`、`mcpserver`、`runner` | 配置 Schema |
| 2 | `internal/runner/exec.go` | `cappedBuffer` 加锁并发安全 + `Dropped()`、`LogsDir()`、字典序 `LockRepos()`、`FindMissingAllowlistedBins()`、`writeSpillLogToDir()` | 支撑 Managed-From-Birth 并发读取、跨仓库无死锁批写与环境缺失工具自省 | `runner`、`mcpserver` | 内部接口 |
| 3 | `internal/runner/bg.go` | 落地 Managed-From-Birth `RunManagedTask`、`StartService`、`Wait`、`LogsWithResult`、双池配额隔离、入池脱敏摘要与 Kill Switch 全覆杀 | 闭合阶段 2 `P0-1`/`P0-2`/`P1-3` | `runner`、`mcpserver`、`control` | 内部接口 + UDS DTO |
| 4 | `internal/runner/fs.go` | 新增 `ReadFilesBatch`（256 KB 预算 + 符号链接整批拒）与 `BatchPatchFilesAtomic`（Phase 1 全检 + Phase 2a 预写 `fsync` + Phase 2b `renameFile` 回滚） | 闭合阶段 2 `P0-4`/`P1-1`，降低串行客户端 `dev_fs_edit` 步数消耗 | `runner`、`mcpserver` | 内部接口 + 磁盘写 |
| 5 | `internal/mcpserver/server.go` | 接线 `RunManagedTask`、`dev_fs_edit` `Path` `omitempty` 与 `batch_read`/`batch_patch`、`dev_bg` `wait`/`script`、`gateway_status` 扩展与工具提示精炼 | 闭合阶段 2 `P0-3`/`P0-4`/`P0-5`/`P1-5` | MCP 8 工具契约 | 对外 MCP 接口 |
| 6 | `cmd/gdg/main.go` | 启动装配注入 `bgMgr.SetLogsDir(run.LogsDir())` | 确保后台 `task` 溢出日志写入 `0600` `~/.local/state/gdg/logs/` | 守护进程启动路径 | 磁盘日志目录 |
| 7 | `configs/policy.example.yaml` | 补充 `sync_wait_sec`/`client_sync_wait_sec`/`max_detached_tasks` 示例与注释 | 与新配置契约保持示例一致 | 模板配置 | 配置示例 |
| 8 | `README.md` | 更新菜单栏快捷命令说明（带 `--client gemini-mac`）与 v0.8.0 升级重绑步骤 | 消除文档漂移并指引刷新客户端缓存 Schema | 用户文档 | 文档 |
| 9 | `macos/GDGMenuBar/Sources/GDGMenuBar/DaemonBootstrapper.swift` | `geminiLocalMCPCommand` 委托 `BGJobMonitor` 补齐 `--client gemini-mac` | 闭合阶段 2 `P0-5` 与 2026-12-13 `P1-4` 漂移 | macOS 端侧引导 | 客户端启动命令 |
| 10 | `macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift` | `BGJobDTO` 新增可选 `kind`/`lane`/`display_cmd`/`timed_out`；`detectBGJobExits` 仅通知 `.service` | 闭合阶段 2 `P0-2`，消除 `task` 退出通知轰炸并保持滚动升级兼容 | macOS 端侧状态与通知 | UDS DTO 消费 |
| 11 | `macos/GDGMenuBar/Sources/GDGMenuBar/L10n.swift` | 新增 `jobKindService` / `jobKindTask` 中英文案 | 支撑 Popover 区分展示 `服务`/`任务` | macOS 端侧文案 | UI 文案 |
| 12 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverView.swift` | 任务卡片展示脱敏 `display_cmd` 与 `Service`/`Task`（含 Lane B 橙色）胶囊标签 | 闭合阶段 2 `P0-2`，提升后台视图可读性与高危区分度 | macOS 端侧 UI | UI |
| 13 | `macos/GDGMenuBar/Tests/GDGMenuBarTests/GDGMenuBarCoreTests.swift` | 新增 4 组 `BGJobMonitor` 过滤、文案、命令与向后兼容解码测试 | 覆盖端侧新增核心纯逻辑 | Swift 单测 | 测试 |
| 14 | `macos/GDGMenuBar/Sources/GDGMenuBarCore/BGJobMonitor.swift` | 新增独立可测核心类型 `BGJobKind`/`BGJobSummary`/`BGJobMonitor` | 遵循既有 Core/UI 解耦架构以便 `swift test` 直测 | `GDGMenuBarCore` | 端侧内部模块 |
| 15 | `internal/config/v080_test.go` | 新增默认注入、显式 `0` 保留与非法值拒收单测 | 覆盖 RFC §3.2 全部配置边界 | `config` 单测 | 测试 |
| 16 | `internal/control/v080_test.go` | 新增 UDS `/v1/status` 脱敏校验与 `/v1/kill-all` 双池清空集成测试 | 覆盖 RFC §4.1/§4.2 控制面安全契约 | `control` 集成测 | 测试 |
| 17 | `internal/mcpserver/v080_test.go` | 新增 HTTP Auto-Detach、`wait_sec` 夹紧、`gateway_status`、`batch_read`/`batch_patch`、`dev_bg` 互斥集成测试 | 覆盖 RFC §4/§5/§6 MCP 契约（存在 §8.2 漏测，见 `P0-2`） | `mcpserver` 集成测 | 测试 |
| 18 | `internal/runner/v080_test.go` | 新增软等待转后台、取消请求 `ctx` 存活、`0600 spill_log`、硬超时、Kill Switch、双池隔离、并发 `LockRepos` 实测 | 覆盖 RFC §4/§5 真实进程与并发竞态 | `runner` 实测 | 测试 |
| 19 | `internal/runner/v080_whitebox_test.go` | 新增 `renameFile` 故障注入回滚白盒测试（验证权限与内容原位恢复） | 覆盖 RFC §5.3 Phase 2b 回滚分支 | `runner` 白盒测 | 测试 |
| 20 | `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` | 阶段 2 获批正式 RFC-008 设计基线 | 固化架构契约与 DoD | 设计文档 | 文档 |
| 21 | `docs/reviews/2027-01-02-gdg-step-budget-and-async-handoff-stage2-review.md` | 已关闭的阶段 2 L3 评审与复审销项记录 | 历史评审基线 | 评审记录 | 文档 |

- **参会专家名单（7 席，不含主持人）**：
  - **资深研发与性能专家（领衔）**：审查 Go 并发状态机、内存与响应体积上限、锁顺序与进程生命周期。
  - **资深解决方案架构师（领衔）**：审查架构三核心落地保真度、RFC Doc-Code Drift 与反过度设计。
  - **资深 QA / 边界测试专家（领衔）**：审查测试真实性、防作弊、RFC §8.2 DoD 覆盖闭环与故障回滚实证。
  - **资深安全工程师**：审查 `dev_bg(script)`、`elevated_exec` detach、`batch_read`/`batch_patch` 越界与脱敏防线。
  - **资深产品与体验专家**：审查 `GDGMenuBar` 展示/通知、模型可读提示与升级摩擦。
  - **AI 系统与评测专家（特邀）**：审查内联上下文膨胀、步数收益与旧 Schema 降级路径。
  - **平台底层与端侧分发专家（特邀）**：审查 SwiftUI 日志抽屉大文本安全、macOS 进程组回收与 Gemini for Mac 20s 兼容链路。

---

## 一、架构三核心与定向源码下钻核查

### 1. 架构三核心核验

1. **工程骨架（目录与模块职责）**：`通过`
   - Go 侧严格保持 `cmd/gdg` → `internal/{config,policy,runner,mcpserver,control,audit,security}` 既有分层，无目录污染；Swift 侧按既有规范将纯逻辑放入 `GDGMenuBarCore/BGJobMonitor.swift`、UI/Store 保留在 `GDGMenuBar`，与既有 `ClientConfigDetector` / `UpdatePlanner` 骨架高度一致。
2. **模块边界（每个模块/函数的权责）**：`存在缺陷（触发 P0-1 / P1-1 / P1-2）`
   - **正项**：Managed-From-Birth 统一收口于 `BGManager.RunManagedTask`，`StartService` 与 `RunManagedTask` 共享锁/脱敏/进程组终止底座但维持 `service` / `task` 双配额池与独立生命周期；`mcpserver` 严格守住 8 工具正交面与 Lane A/B `destructiveHint`（`TestMCPToolCatalogAndAnnotations` 保持通过）。
   - **失守点 1（P0-1）**：`BGManager.LogsWithResult` 对运行中 `task`（及 `service`）仅按行裁剪（`tailTextLines` / `RingBuffer.TailLines`）而未受 `limits.MaxInlineOutputBytes` 字节约束，导致 `dev_bg(wait/logs)` 与 UDS `/v1/bg/logs` 均可透传最高 8 MB 无换行输出；同时对已完成 `task` 重复把 `finalRes` 的输出再拼一份放进 `BGLogs`。
   - **失守点 2（P1-1）**：`RunManagedTask` 在 `syncWaitSec > 0` 等待窗口内未响应 `reqCtx.Done()`，导致调用方在 0–15s 内取消连接时协程空挂且遗留孤儿任务。
   - **失守点 3（P1-2）**：`BatchPatchFilesAtomic` 限制了原文件累计体积 `<= 10 MB`，但未限制修改后总写入体积（最坏可膨胀至 `10 × 5 MB = 50 MB`）。
3. **依赖关系（模块调用逻辑）**：`通过`
   - 依赖保持严格单向：`cmd/gdg` → `mcpserver`/`control` → `policy`/`runner`/`config`/`audit`/`security`；`runner` 仅依赖 `config` 与 `security`，零循环依赖。`mcpserver.New` 与 `cmd/gdg/main.go` 均做 `bg.SetLogsDir(run.LogsDir())` 双重兜底，防止测试或嵌入调用遗漏 `spill_log` 目录。

```mermaid
flowchart LR
  MCP["mcpserver/server.go<br/>dev_exec / dev_shell_safe / elevated_exec / dev_bg"]
  CTL["control/server.go<br/>/v1/status /v1/bg/logs /v1/kill-all"]
  BGM["runner/bg.go<br/>BGManager (service + task pools)"]
  LWR["LogsWithResult()<br/>[P0-1: 缺 16KB 字节封顶 & wait 重复载荷]"]
  RMT["RunManagedTask()<br/>[P1-1: syncWait 缺 reqCtx.Done()]"]
  FS["runner/fs.go<br/>ReadFilesBatch / BatchPatchFilesAtomic<br/>[P1-2: 缺 updated 总字节上限]"]

  MCP --> RMT
  MCP --> LWR
  MCP --> FS
  CTL --> BGM
  CTL --> LWR
  RMT --> BGM
```

### 2. 高危锚点定向源码下钻清单

| 源码锚点 | 实读核验结论 | 对应分级 |
| :--- | :--- | :--- |
| `internal/runner/bg.go:641-656,669-678` & `internal/mcpserver/server.go:614-639` & `internal/control/server.go:303-325` | `LogsWithResult` 对运行中 `task` 拼接 `stdoutBuf.String()`（最大 4 MB）+ `stderrBuf.String()`（最大 4 MB）后仅调用 `tailTextLines`，**零字节封顶**；对 `service` 调用 `RingBuffer.TailLines` 最高亦可返回 1 MB；对已完成 `task` 在 `dev_bg(wait)` 同时输出 `Result` 与全文拷贝的 `BGLogs`；且 `/v1/bg/logs` 复用了同一入口会直接冲击 SwiftUI 渲染 | **P0-1** |
| `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md:293-322` vs `internal/mcpserver/v080_test.go:88-333` & `internal/runner/v080_test.go:1-358` | RFC §8.2 承诺测试存在 3 类明确漏测：`dev_bg(script)` 缺 `TURBO`/`READ_ONLY`；`batch_patch` 缺 `READ_ONLY`/`REVIEW_ALL`/Phase-1 失配 0 写盘/`>10MB` 拒收/Phase-2a 只读目录暂存失败；HTTP 层缺 Lane A `dev_exec`/`dev_shell_safe` Auto-Detach 与旧 Schema `logs`/`status` 降级实测；且 Gemini for Mac 实机 PoC 未跑 | **P0-2** |
| `internal/runner/bg.go:549-567` | `RunManagedTask` 在 `syncWaitSec > 0` 分支仅 `select { <-job.done, <-syncTimer.C }`，忽略 `<-reqCtx.Done()`；客户端 15s 内取消会空阻塞至 `syncWaitSec` 满并错误转成无人接管的 `detached` 后台任务 | **P1-1** |
| `internal/runner/fs.go:494-514` | `BatchPatchFilesAtomic` 校验 `totalBytes <= 10 MB`（原文件）与单文件 `len(updated) <= 5 MB`，但未校验累计修改后体积 `totalUpdatedBytes <= 10 MB`，极端输入可产生 49 MB 内存与磁盘暂存峰值 | **P1-2** |
| `internal/runner/bg.go:258-262,302-313` | `StartService` 未拒绝负值 `TimeoutSec < 0`，直接落入 `else { err = <-waitDone }` 静默转为无超时 | **P2-1** |
| `internal/runner/bg.go:517-565` & `internal/mcpserver/server.go:234-243` | `tryMarkDetached()` 返回后至 handler 写 `detached` 审计的微秒窗口内若进程退出，`OnComplete` 会先写入 `detached_completed`，造成审计事件时间倒序 | **P2-2** |
| `internal/mcpserver/server.go:432-435` | `batch_read` 放行审计仅记 `CWD: reqs[0].Path` 与 `"batch_read (N files)"`，未记录其余读取文件路径 | **P2-3** |
| `internal/config/policy.go:284,292` & `internal/mcpserver/server.go:133-155` | 实读证实 `Store.Generation()` 初值为 `1`，`binsCacheGen` 初值为 `0`，缓存首调必然命中计算且配置热重载自增生效 | 通过（无隐患） |
| `internal/security/security.go:228-298` & `internal/runner/fs.go:274-306,484-490` | 实读证实 `ValidateWorkspacePath` 先拦外部/敏感路径软链逃逸，`fs.go` `os.Lstat` 守住 TOCTOU 窗口，与既有 `p0_security_test.go` 一致 | 通过（无隐患） |

---

## 二、核心争议交锋实录

### 议题 1：`BGManager.LogsWithResult` 沿用“按行截断”是否足够，还是必须硬施加 16 KB 字节封顶并去除 `wait` 重复载荷？

- **资深研发与性能专家**：`tailTextLines(combined, 200)` 遇到单行无 `\n` 输出（如 `webpack`/`dotnet` `\r` 刷新进度条、压缩 JSON、base64）会彻底失效，直接把 4 MB + 4 MB = 8 MB 塞进单次 JSON-RPC 响应。哪怕只触发一次，就足以冲爆模型上下文、拉高 `proxy-stdio` 序列化耗时，甚至把原本要规避的 Gemini 20s 超时重新打出来。
- **平台底层与端侧分发专家**：更糟的是 `internal/control/server.go:319` 的 `/v1/bg/logs` 也调了 `s.bg.Logs` → `LogsWithResult`。用户点开 `GDGMenuBar` 日志抽屉看一个正在跑的编译任务，如果吐回 8 MB 单行文本，SwiftUI `Text` 视图会当场卡死主线程。
- **AI 系统与评测专家**：另外对已退出的 `task`，`dev_bg(wait)` 同时填了 `Result`（`stdout`/`stderr`）和 `BGLogs`（两者再拼一遍），白白浪费翻倍上下文 Token。`wait` 在 `Result != nil` 时应省略冗余 `BGLogs`，仅在运行中或 `service`（`Result == nil`）时返回字节封顶的 `BGLogs`；`dev_bg(logs)` 保留字节封顶的 `BGLogs` 以兼容旧 Schema 客户端降级读取。

> **【主持人收敛结论】**
> 采纳三方共识，定级 **`P0-1`（阻断合入）**：`LogsWithResult` 必须对所有 `BGLogs` 路径（运行中 `task`、已完成 `task` 及 `service`）强制施加 `limits.MaxInlineOutputBytes` 字节封顶并置 `overflow=true`；`dev_bg(wait)` 在 `Result != nil` 时不再重复填充 `BGLogs`。

### 议题 2：`syncWaitSec > 0` 等待窗口内若客户端提前断开（`reqCtx.Done()`），应该立即终止进程还是顺势转后台？

- **资深研发与性能专家**：当前 `internal/runner/bg.go:549-567` 完全不看 `reqCtx.Done()`。如果用户在第 2 秒觉得命令不对点停了 Gemini，HTTP 连接已断，但 GDG 协程还要干等 13 秒，然后在第 15 秒把命令标成 `detached=true` 丢进后台继续跑到 120s/600s——此时客户端早就收不到 `job_id` 了，妥妥的孤儿进程与槽位泄漏。
- **资深产品与体验专家**：但反过来问，如果某个用户误把自定义客户端超时配成 10s 而 `sync_wait_sec` 还是 15s，第 10s `reqCtx.Done()` 时若直接 `SIGTERM` 杀掉，会不会把半写到一半的非幂等脚本拦腰斩断？如果改为立即转后台，至少用户能在菜单栏 `GDGMenuBar` 里看到它并一键终止。
- **资深安全工程师**：本地工具场景下，正常 `sync_wait_sec`（15s）本就严守小于客户端超时（20s）。15s 内 `reqCtx.Done()` 最常见的真实意图就是**用户主动点“停止”**；用户点停后进程还在后台悄悄跑完删改/写库，违背直觉且风险更大。即使真要留后台，也绝不能空阻塞 13s 协程。

> **【主持人收敛结论】**
> 存在明确的行为取舍，定级 **`P1-1`** 交负责人拍板：推荐 **方案 A**（`syncWaitSec > 0` 期间 `reqCtx.Done()` 立即终止进程并注销，与 `syncWaitSec == 0` 语义统一且尊重用户主动点停）；备选 **方案 B**（`reqCtx.Done()` 立即转后台并退出阻塞协程，不空挂且暴露于菜单栏/Kill Switch）。

### 议题 3：`go test -race ./...` 和 `swift test` 已全绿且无 Mock 作弊，为何仍因 RFC §8.2 漏测判 `P0-2` 阻断合入？

- **资深 QA / 边界测试专家**：全绿只能说明“写出来的测过了”，不能说明“承诺的安全面测全了”。对照 `RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` §8.2：`dev_bg(start, script)` 是本次新增的 Shell 执行面，只测了 `AUTO_DEV`，`READ_ONLY` 和 `TURBO`（含 `sudo` 硬拒绝）一例未测；`batch_patch` 是本次新增的跨文件写原语，`READ_ONLY`/`REVIEW_ALL`/Phase-1 失配 0 写盘/`>10 MB` 拒收/Phase-2a 暂存失败一例未测；HTTP 层只测了 `elevated_exec` 没测主流量 `dev_exec`/`dev_shell_safe`。
- **资深解决方案架构师**：如果这次放过“RFC 承诺了但实现阶段少写几条高危单测”，阶段 2 费大力气锁死的 DoD 就会沦为摆设。补齐这 3 组真实集成测试只需不到 150 行测试代码、运行多花不到 2 秒，性价比极高。
- **平台底层与端侧分发专家**：至于 Gemini for Mac 实机 25s 无超时 PoC，确实需要先编译安装本地 App/二进制再由用户重绑验证，可以与代码合入解耦为阶段 4 发布前强制门禁，但绝不能在阶段 3 报告里冒充已完成。

> **【主持人收敛结论】**
> 坚持跨阶段问责铁律，定级 **`P0-2`（阻断合入）**：3 类代码级安全/模式/回滚漏测必须在本轮复审销项前全部补齐并 `-race` 实跑通过；Gemini for Mac 实机 PoC 明确登记为阶段 4 `Go/No-Go` 前置必过门禁（若本轮一并完成则在复审记录中实证销项）。

### 议题 4：`batch_patch` 修改后总字节上限与 `GDGMenuBar` `WireBGJob` 测试镜像是否需要一并收口？

- **资深研发与性能专家**：`internal/runner/fs.go:494-514` 守住了“原文件总计 ≤ 10 MB”和“单文件改后 ≤ 5 MB”，但漏了“改后总计 ≤ 10 MB”。10 个小文件各插入 4.9 MB 新文本会把峰值推到 ~50 MB，加 3 行累加判断就能闭环。
- **资深 QA / 边界测试专家**：`GDGMenuBarCoreTests.swift:313` 用本地 `struct WireBGJob` 代替真实 `BGJobDTO` 验证解码，是因为 `BGJobDTO` 留在可执行 Target 里。当前字段核对与 `GatewayStore.swift:91-101` 一致，没有造假，但长期有结构体漂移风险，记为 `P2-4` 即可，不必要过度折腾阻断合入。

> **【主持人收敛结论】**
> `batch_patch` 累计修改后字节上限归入 **`P1-2`**（推荐方案 A：与 10 MB 上限对齐；备选方案 B：放宽至独立 20 MB 硬上限）；`WireBGJob` 镜像归入 **`P2-4`** 留待常规整理，严防过度阻塞。

---

## 三、当前阶段专项体检与红线核验表

### 1. 测试实跑与防作弊核查

| 检查项 | 实跑命令 / 核查对象 | 实测输出与结论 |
| :--- | :--- | :--- |
| Go 静态检查 | `go vet ./...` | 退出码 `0`，0 告警 |
| Go 全量竞态测试 | `go test -race -count=1 ./...` | `audit` (3.15s) / `config` (3.79s) / `control` (9.68s) / `mcpserver` (5.23s) / `policy` (3.20s) / `runner` (11.69s) / `security` (3.07s) **7/7 PASS，0 失败，0 data race** |
| Swift 端侧单测 | `cd macos/GDGMenuBar && swift test` | **16/16 PASS**（含 4 个新增 `BGJobMonitor` 用例），0 失败 |
| 防测试注水核查 | 实读 `internal/{config,control,mcpserver,runner}/v080*_test.go` 与 `GDGMenuBarCoreTests.swift` | **通过（无作弊）**：真实拉起 `/bin/bash`/`sleep`/`python3` 子进程、真实 `httptest` HTTP 网关、真实 UDS Socket、真实文件锁与符号链接；仅在白盒测试 `v080_whitebox_test.go` 使用包内 `renameFile` 钩子模拟磁盘 rename EIO 回滚。唯一微瑕：`GDGMenuBarCoreTests.swift:313` 因目标隔离使用镜像 `WireBGJob`（已记 `P2-4`） |
| RFC §8.2 DoD 覆盖度 | 逐项核对 RFC-008 §8.2 清单 | **不通过（触发 `P0-2`）**：缺少 `dev_bg(script)` `TURBO`/`READ_ONLY`、`batch_patch` `READ_ONLY`/`REVIEW_ALL`/Phase-1 失配/`>10MB`/Phase-2a 失败、HTTP 层 Lane A Auto-Detach 实测，及实机 PoC |

### 2. 红线核验表

| 核验维度 | 红线条款 | 核验状态 | 实证依据 |
| :--- | :--- | :--- | :--- |
| 通用高危红线 1 | 高危安全缺陷（越权、注入、密钥明文泄露、不可信输入） | **通过（待 P0-2 补全模式回归实测）** | `BGJobInfo` 入池即脱敏且 `<=160` rune（`bg.go:205-248`）；UDS `/v1/status` 与 `0600 spill_log` 实测零明文密钥；`batch_read` 混 `.env`/软链整批 `HARD_DENY`；`dev_bg(script)` 走 `EvaluateShellSafe`（需补 `TURBO`/`READ_ONLY` 实测闭环） |
| 通用高危红线 2 | 不可逆数据/配置破坏（缺边界校验、缺回滚预案） | **通过（P1-2 建议补齐改后总字节封顶）** | `batch_patch` 具规范路径去重、字典序全锁、Phase 1 内存全检、Phase 2a `fsync` 暂存、Phase 2b 失败回滚及 `PartialFailure` 上报；`policy.yaml` 负值/超限硬拒收；需补 Phase-1/2a 失败实测 |
| 通用高危红线 3 | 测试造假、未实证放行或未解释副作用 | **违背（触发 `P0-2`）** | Diff `21/21` 无夹带且已有测试无 Mock 作弊，但 RFC §8.2 强制承诺的 3 类安全/回滚测试未落地，按跨阶段问责铁律阻断放行 |
| 性能与上下文防爆红线 | 内联输出严守 `MaxInlineOutputBytes` 防冲爆上下文与 UI | **违背（触发 `P0-1`）** | `BGManager.LogsWithResult` 对运行中 `task`（及 `service`）无字节上限，无换行单行输出可返回 8 MB；`dev_bg(wait)` 对已完成 `task` 重复返回 `Result` + `BGLogs` |
| 8 工具正交与权限契约 | 不增删工具、仅 `elevated_*` 为 `destructiveHint=true` | **通过** | `TestMCPToolCatalogAndAnnotations` 实跑通过；`DevFSEditInput.Path` 改为 `omitempty` 且单文件/批量严格互斥 |

---

## 四、历史承诺核查

对照上一轮评审 `docs/reviews/2027-01-02-gdg-step-budget-and-async-handoff-stage2-review.md`（阶段 2 ReReview `Closed`）及 2026-12-13 阶段 5 遗留项：

| 历史项编号 | 原承诺内容 | 本阶段核查状态 | 实证与偏差说明 |
| :--- | :--- | :--- | :--- |
| 阶段 2 `P0-1` | Managed-From-Birth 统一托管、解绑 HTTP `ctx`、`timeout_sec` 硬截止、Kill Switch 全覆杀 | **部分偏离（关联 `P1-1` / `P0-1`）** | 主干机制与 Kill Switch 双池全覆杀已落地并实跑通过；但 `syncWaitSec > 0` 期间未处理 `reqCtx.Done()`（`P1-1`），且 `LogsWithResult` 漏掉内联字节封顶（`P0-1`） |
| 阶段 2 `P0-2` | `BGJobInfo` 入池即脱敏、双池隔离、`GDGMenuBar` 同步过滤 `task` 退出通知与脱敏展示 | **已关闭 (Verified)** | `bg.go:205-248`、`control/v080_test.go`、`BGJobMonitor.swift`、`GatewayStore.swift`、`PopoverView.swift` 及 16/16 Swift 单测均实证通过 |
| 阶段 2 `P0-3` | `DevFSEditInput.Path` 改 `omitempty` + 参数互斥 + 旧 Schema 客户端 `status`/`logs` 降级兼容 | **已关闭 (Verified)**（待 `P0-2` 补 HTTP 降级实测） | `server.go:69,383-485,849-857` 与 `v080_test.go` 均已实现双路径 `NextStepHint` 与严格互斥；需在 `P0-2` 补一条 HTTP 级 `logs`/`status` 降级集成断言 |
| 阶段 2 `P0-4` | `batch_read` 256 KB 硬顶 + 策略违规整批拒；`batch_patch` 去重 + 字典序锁 + 2 阶段写盘回滚 | **部分偏离（关联 `P0-2` / `P1-2`）** | 主体代码及白盒 rename 回滚测试落地扎实；但缺少 RFC §8.2 要求的模式拦截/Phase-1 失配/`>10 MB`/Phase-2a 暂存失败测试（`P0-2`），且未限累计修改后字节数（`P1-2`） |
| 阶段 2 `P0-5` | `policy.yaml` 兼容注入 + `DaemonBootstrapper.swift:51` 补 `--client gemini-mac` + `dev_bg` 互斥与 `wait` 夹紧 | **已关闭 (Verified)**（待 `P0-2` 补 `dev_bg(script)` 模式实测） | `config/v080_test.go`、`DaemonBootstrapper.swift:51`、`clampWaitSec` 均已实证；需在 `P0-2` 补齐 `dev_bg(script)` 在 `TURBO`/`READ_ONLY` 下实测 |
| 阶段 2 `P1-1..P1-5`（全部方案 A） | 良性 `ENOENT` 保留、`dev_git` 纯同步、`StreamSink` 分流 + `0600 spill_log` + 终态审计、`gemini-mac: 15` 兼容默认、`gateway_status` 缓存裸名 `missing_bins` | **已关闭 (Verified)** | 5 项全部按方案 A 落地并通过对应单测与实读核验 |
| 2026-12-13 阶段 5 `P1-4` | `DaemonBootstrapper.swift:51` 快捷命令补齐 `--client gemini-mac` | **代码已修（原文档待阶段 4 统关）** | 代码与 `README.md:92` 已彻底消除漂移；原 2026-12-13 评审文档仍为 `status: "Open"`，建议阶段 4 一并更新关闭（`P2-5`） |

---

## 五、分级裁决清单（含可验证 DoD）

| 编号 | 优先级 | 所属维度 | 定位锚点 | 具体隐患与触发场景 | 建议方案 | 销项验收标准（DoD） | 主责角色 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`P0-1`** | **P0** | 性能与稳定性 / 上下文防爆 | `internal/runner/bg.go:641-656,669-678`<br>`internal/mcpserver/server.go:614-639`<br>`internal/control/server.go:303-325` | 1) 运行中 `task`（最高 8 MB）与 `service`（最高 1 MB）经 `LogsWithResult` 返回 `BGLogs` 时仅按 `\n` 截行，无单行无换行时可内联返回数 MB JSON，冲爆大模型上下文、拉慢 `proxy-stdio` 并卡顿 `GDGMenuBar` 日志抽屉；2) 已完成 `task` 在 `dev_bg(wait)` 中同时输出 `Result` 与全文拷贝的 `BGLogs`，双倍浪费上下文 Token | 1) 在 `LogsWithResult` 中对所有 `BGLogs` 返回值强制应用 `limits.MaxInlineOutputBytes`（复用 `truncateHeadTail`）封顶并在截断时置 `overflow=true`；2) 在 `dev_bg(action="wait")` 中，当 `res != nil`（已完成 `task`）时置 `BGLogs: ""` 仅返回结构化 `Result`，`dev_bg(action="logs")` 保留字节封顶 `BGLogs` 兼容旧客户端 | 1) 新增无换行 200 KB 单行输出实测（覆盖运行中 `task` 与 `service`），验证 `LogsWithResult` / `Wait` 返回 `BGLogs` 严格受限于 `MaxInlineOutputBytes`（含提示开销）且 `overflow=true`；2) 验证已完成 `task` 经 `dev_bg(wait)` 返回 `Result != nil && BGLogs == ""`，经 `dev_bg(logs)` 返回字节受限的 `BGLogs`；3) `go test -race ./...` 全绿 | 资深研发与性能专家 |
| **`P0-2`** | **P0** | 质量门禁 / 历史承诺问责 | `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md:293-322`<br>`internal/mcpserver/v080_test.go:88-333`<br>`internal/runner/v080_test.go:1-358` | 偏离 RFC-008 §8.2 强制测试 DoD：1) `dev_bg(script)` 未测 `TURBO`（heredoc 放行 + `sudo` `HARD_DENY`）与 `READ_ONLY`（`HARD_DENY`）；2) `batch_patch` 未测 `READ_ONLY`/`REVIEW_ALL`/Phase-1 失配 0 写盘/`>10 MB` 拒收/Phase-2a 只读目录暂存失败 0 污染；3) HTTP 层未测 Lane A `dev_exec`/`dev_shell_safe` Auto-Detach 与旧 Schema `logs`/`status` 降级实测 | 在 `internal/mcpserver/v080_test.go` 与 `internal/runner/v080_test.go` 补齐上述 3 类全真实进程/文件集成测试（严禁 Mock 安全评估或文件 I/O）；同时在追踪表保留 Gemini for Mac 实机 25s PoC 作为阶段 4 前置门禁 | 1) 上述全部新增用例写入仓库并以 `go test -race -count=1 ./...` 100% 实跑通过；2) 复审时核对每条 RFC §8.2 代码级 DoD 100% 闭环 | 资深 QA / 边界测试专家 |
| **`P1-1`** | **P1** | 并发与进程生命周期 | `internal/runner/bg.go:549-567` | `RunManagedTask` 在 `syncWaitSec > 0` 等待分支忽略 `<-reqCtx.Done()`。用户在 0–15s 内取消请求时，HTTP 协程仍空挂满 15s，随后将已无人持有 `job_id` 的进程错误标为 `detached=true` 留在后台占用槽位直至 `timeout_sec` | **方案 A（推荐）**：`syncWaitSec > 0` 的 `select` 增加 `case <-reqCtx.Done():`，调用 `job.terminate()` + `m.removeJob(id)` 并返回取消态，与 `syncWaitSec == 0` 统一且尊重用户主动点停。<br>**方案 B**：`case <-reqCtx.Done():` 立即 `tryMarkDetached()` 退出阻塞协程并暴露至 `bg.List()`/`GDGMenuBar`，容忍客户端超时误配 `< sync_wait_sec` 但用户 15s 内点停不会终止进程 | 选定方案后落地并在 `internal/runner/v080_test.go` 增加 `reqCtx` 在 0.3s 提前 cancel 的 `-race` 实测（验证协程毫秒级返回且子进程状态符合所选方案） | 资深研发与性能专家 |
| **`P1-2`** | **P1** | 资源防爆 / 批写边界 | `internal/runner/fs.go:494-514` | `BatchPatchFilesAtomic` 仅校验原文件累计大小 `<= 10 MB`，未限制累计修改后写入字节数，10 个小文件各扩写至 4.9 MB 可造成 ~49 MB 内存与磁盘暂存峰值 | **方案 A（推荐）**：Phase 1 累加 `totalUpdatedBytes += int64(len(updated))`，严格限制 `<= maxBatchPatchTotalBytes`（10 MB），超限 0 写盘拒收。<br>**方案 B**：保持原文件总计 `<= 10 MB`，为修改后总字节数设独立硬上限 `20 MB`（容忍批量代码生成场景） | 选定方案后在 `BatchPatchFilesAtomic` 落地校验并新增边界单测验证超限 0 写盘 | 资深研发与性能专家 |
| **`P2-1`** | **P2** | 输入边界 / Fail-Closed | `internal/runner/bg.go:258-262`<br>`internal/mcpserver/server.go:650-709` | `dev_bg(start)` 传入负值 `timeout_sec < 0` 时静默回落为无超时，而非显式报错 | 在 `dev_bg` `action="start"`（及 `StartService`）校验 `timeout_sec < 0` 返回 `bg.invalid_args` | 单测验证 `timeout_sec: -1` 返回 `HARD_DENY` (`bg.invalid_args`) | 资深安全工程师 |
| **`P2-2`** | **P2** | 审计日志时序一致性 | `internal/runner/bg.go:517-565`<br>`internal/mcpserver/server.go:234-243` | 软等待刚翻 `detached=true` 的微秒窗口内若进程退出，`OnComplete` 写入 `detached_completed` 可能早于 handler 写入 `detached` | `ManagedTaskOptions` 增加可选 `OnDetach` 回调（在解除 `OnComplete` 门闩前同步触发写 `detached` 审计） | 审计流中同 `TraceID` 的 `detached` 始终先于 `detached_completed` | 资深研发与性能专家 |
| **`P2-3`** | **P2** | 审计可追溯性 | `internal/mcpserver/server.go:432-435` | `batch_read` 放行审计仅记录 `reqs[0].Path` 与 `"batch_read (N files)"`，无法从审计日志直接检索同批第 2..N 个被读文件路径 | 将 `reqs` 全部规范路径填入审计事件的 `Args` 字段 | `audit.jsonl` 单条 `batch_read` 事件完整记录所有已读路径 | 资深安全工程师 |
| **`P2-4`** | **P2** | 端侧测试可维护性 | `macos/GDGMenuBar/Tests/GDGMenuBarTests/GDGMenuBarCoreTests.swift:313-336` | 解码兼容测试使用测试内镜像 `WireBGJob` 而非真实 `BGJobDTO`，长期存在字段漂移风险 | 后续将 `BGJobDTO` 下沉至 `GDGMenuBarCore` 供 `GatewayStore` 与单测直接复用 | `swift test` 直接解码真实共享 `BGJobDTO` | 平台底层与端侧分发专家 |
| **`P2-5`** | **P2** | 文档与历史追踪收口 | `DESIGN.md` / `README.en.md` / `CHANGELOG.md` / `docs/reviews/2026-12-13-gdg-product-ux-stage5-review.md` | Wave 4 文档尚未同步 `DESIGN.md`/`README.en.md`/`CHANGELOG.md`；2026-12-13 历史评审仍为 `Open` | 在进入阶段 4 发布门禁前统一刷新上述文档并更新 2026-12-13 `P1-4` 销项状态 | 阶段 4 Day-2 文档与发布版本号 100% 对齐 | 资深产品与体验专家 |
| **`DEF-1`** | **DEF** | 范围控制 / 防过度设计 | `internal/mcpserver/server.go:336-370` | `dev_git` 慢网络 `fetch/pull` 未接入 Auto-Detach | 维持阶段 2 `P1-2` 方案 A 既定裁决，不跨后台协程持 `LockRepo`；大仓库引导走 `dev_bg(start, bin="git")` | 暂缓，视后续实测再评估 | 资深解决方案架构师 |
| **`DEF-2`** | **DEF** | 范围控制 / 容量演进 | `internal/runner/bg.go:400-414` | `max_detached_tasks` 当前由同步在途任务与已转后台任务共享 8 槽位，满 8 个后台任务时新 `dev_exec` 会被拒（`dev_bg`/`dev_fs_edit`/`dev_git` 仍畅通） | 符合个人单机工具 Fail-Closed 防并发耗尽定位，且可通过 `policy.yaml` 调大上限，无需拆分双子池增加复杂度 | 暂缓，若多端并发实测出现拥塞再立项 | 资深解决方案架构师 |

---

## 六、P1 拍板区与最终准入裁决

### 最终准入裁决
**`准予合入 / 按计划推进`**（复审销项已闭环，2027-01-02 更新；原首轮裁决为 `需纠偏`，全部 `P0`/`P1` 已清零并实跑验证）

**核心事实依据（≤3 句）**：
1. 全部 2 项 `P0`（`P0-1` `LogsWithResult` 16 KB 字节封顶 + `dev_bg(wait)` 完成态去重 `BGLogs`；`P0-2` RFC §8.2 3 类安全/模式/回滚/HTTP Lane A 真实集成测试）、2 项负责人拍板方案 A 的 `P1`（`P1-1` `syncWaitSec > 0` 期间监听 `reqCtx.Done()` 立即终止；`P1-2` `batch_patch` 修改后累计写入 `<= 10 MB`）以及 `P2-1`～`P2-3` 均已完成源码落地。
2. 复审实跑 `go vet ./...`、`go test -race -count=1 ./...`（7/7 包全绿、0 race）及 `cd macos/GDGMenuBar && swift test && swift build`（16/16 全绿、构建通过），零 Mock 造假、零夹带无关改动。
3. 依据确定性裁决映射表（门禁全 `[PASS]`、`P0 = 0`、`P1 = 0`），**准予合入 / 按计划推进**；`Gate-PoC`（本地编译安装 + Gemini for Mac 25s 实机无超时验证）与 `P2-4`/`P2-5` 留待阶段 4 发布门禁前收口。

### P1 拍板区（已由负责人确认推荐方案 A）

- **`P1-1`：`syncWaitSec > 0` 等待窗口内客户端提前断开（`reqCtx.Done()`）处理策略**
  - [x] **方案 A（推荐）**：立即终止子进程组并注销任务（与 `syncWaitSec == 0` 对齐，用户 15s 内点停立即生效，零孤儿进程）
  - [ ] **方案 B**：立即转后台并退出阻塞协程（保留后台进程至 `bg.List()`/`GDGMenuBar`，容忍客户端超时误配 `< sync_wait_sec`）
- **`P1-2`：`batch_patch` 修改后累计写入字节上限**
  - [x] **方案 A（推荐）**：修改后累计总字节数硬限 `<= 10 MB`（与原文件上限严格一致，超限 Phase 1 零写盘拒收）
  - [ ] **方案 B**：维持原文件累计 `<= 10 MB`，修改后累计放宽至独立硬上限 `20 MB`

### 致命盲区追问（≤5 项）

1. **实机 PoC 节奏**：本轮修完 `P0-1`/`P0-2` 并通过阶段 3 复审后，是否立即本地编译安装新版本并在 Gemini for Mac 上执行 RFC §8.2 的 25s 实机无超时 PoC，再进入阶段 4 发布评审？
2. **P2 顺手清理范围**：本轮修复 P0/P1 时，是否顺带将成本极低的 `P2-1`（负 `timeout_sec` 拒收）、`P2-2`（审计时序保序）、`P2-3`（`batch_read` 全路径审计）一并收口，还是严格仅改 P0/P1？

---

## 七、整改追踪与复审记录

### 1. 整改项追踪表

| 编号 | 级别 | 整改概要 | 状态 | 责任人 | 复审实证记录 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `P0-1` | P0 | `LogsWithResult` 强制 16 KB 字节封顶 + `dev_bg(wait)` 完成态去重 `BGLogs` + 200 KB 无换行单行实测 | `Verified` | 研发与性能 | `internal/runner/bg.go`（`capLogBytes` 覆盖 `service`/完成态/运行态 `task`）、`internal/mcpserver/server.go`（`dev_bg(wait)` `res != nil` 置空 `BGLogs`）；实跑 `TestLogsWithResultCapsSingleLineOutputForTaskAndService`、`TestV080AutoDetachWaitClampingAndGatewayStatusOverHTTP` 与 `TestV080LaneADetachWaitNoDuplicateLogsLegacyFallbackAndAuditOrderOverHTTP` 全绿 |
| `P0-2` | P0 | 补齐 RFC §8.2 3 类漏测（`dev_bg(script)` `TURBO`/`READ_ONLY`、`batch_patch` 模式/失配/`>10MB`/Phase-2a 失败、HTTP 层 Lane A Auto-Detach & 旧 Schema 降级）并 `-race` 全绿 | `Verified` | QA / 研发 | 新增 `TestV080DevBGScriptModesAndNegativeTimeout`、`TestV080BatchPatchModeGatesAndAuditPaths`、`TestV080LaneADetachWaitNoDuplicateLogsLegacyFallbackAndAuditOrderOverHTTP`、`TestBatchPatchPhase1MismatchOversizeUpdatedAndPhase2aReadOnlyDir`，`go test -race -count=1 ./...` 7/7 包全绿、0 race |
| `P1-1` | P1 | 方案 A：`syncWaitSec > 0` 等待期监听 `reqCtx.Done()` 立即终止并注销 + 提前取消 `-race` 实测 | `Verified` | 研发与性能 | `internal/runner/bg.go`（`RunManagedTask` `case <-reqCtx.Done():`）；实跑 `TestRunManagedTaskEarlyRequestCancelTerminatesImmediately` 在 `<4s` 返回且 `ActiveCount==0` |
| `P1-2` | P1 | 方案 A：`BatchPatchFilesAtomic` 累计修改后写入字节上限 `<= 10 MB` + 边界单测 | `Verified` | 研发与性能 | `internal/runner/fs.go`（`totalUpdatedBytes > maxBatchPatchTotalBytes`）；实跑 `TestBatchPatchPhase1MismatchOversizeUpdatedAndPhase2aReadOnlyDir` Case C 验证超限 0 写盘 |
| `P2-1..3` | P2 | `dev_bg(start)` 负 `timeout_sec` 拒收、`OnDetach`+`detachLogged` 审计严格保序、`batch_read` 全路径记入审计 `Args` | `Verified` | 安全 / 研发 | `internal/runner/bg.go`、`internal/mcpserver/server.go`；实跑 `TestStartServiceRejectsNegativeTimeout`、`TestV080DevBGScriptModesAndNegativeTimeout`、`TestV080BatchPatchModeGatesAndAuditPaths`、`TestV080LaneADetachWaitNoDuplicateLogsLegacyFallbackAndAuditOrderOverHTTP` 全部通过 |
| `Gate-PoC` | 阶段 4 前置 | 编译安装 v0.8.0 并于 Gemini for Mac 重绑 `GDG-Mac` 实测 25s 长命令 0 次 `MCP.MCPError code=4` | `Open` | 端侧分发 / QA | 留待本地构建安装后实机执行，作为阶段 4 发布门禁前置必过项 |

### 2. 复审记录

- **2027-01-02 18:00 复审销项（ReReview）**：
  - **整改 Diff 核验**：本次整改严格收敛于 `internal/runner/bg.go`、`internal/runner/fs.go`、`internal/mcpserver/server.go`、`internal/runner/v080_test.go`、`internal/mcpserver/v080_test.go`（5 个文件），全部精准对应 `P0-1`/`P0-2`/`P1-1`/`P1-2` 及顺手收口的 `P2-1`～`P2-3`，零夹带无关改动。
  - **实跑实证**：
    - `go vet ./...`：退出码 `0`，0 告警；
    - `go test -race -count=1 ./...`：7/7 可测包全部 PASS（`audit` 1.53s / `config` 2.17s / `control` 2.80s / `mcpserver` 6.91s / `policy` 1.63s / `runner` 12.59s / `security` 1.50s），0 失败，0 data race；
    - `cd macos/GDGMenuBar && swift test && swift build`：16/16 用例 PASS，构建成功。
  - **复审结论**：全部 P0（2/2）与 P1（2/2）均满足原定 DoD 并核销为 `Verified`，本文档状态更新为 `Closed`，阶段 3 最终裁决升级为 **`准予合入 / 按计划推进`**（`Gate-PoC` 与 `P2-4`/`P2-5` 结转至阶段 4 发布前收口）。
