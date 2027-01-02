---
title: "GDGMenuBar 交互式界面改造与控制面扩展 阶段3代码落地专家评审验收报告"
date: "2027-01-02"
stage: "阶段3"
tier: "ReReview"
mode: "复审销项"
target_ref: "main@c8ad78f + 未提交工作区（29 个文件：21 修改 + 8 新增）"
verdict: "准予合入 / 按计划推进"
counts: { p0: 0, p1: 0, p2: 0, deferred: 2 }
previous_review: "docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md"
status: "Closed"
---

# GDGMenuBar 交互式界面改造与控制面扩展 阶段 3 专家评审验收报告

### 复审销项门禁自检回执（2027-01-02 二轮全方位验收复核）
- `[PASS]` **Diff 100% 对账**：`29/29`（21 个 Modified 文件 + 8 个 Untracked 新建文件；在首轮 23 个文件基线上新增修改 `PopoverWindowSizer.swift` 及新增 `GatewayStateReconciler.swift`、`PopoverBannersSectionView.swift`、`PopoverModeAndWorkspacesView.swift`、`PopoverActivityAndFooterView.swift` 与本评审报告，增量 6/6 已在第七章逐一核对）｜未解释夹带：无
- `[PASS]` **4 类熔断反证**：安全权限（`GatewayErrorState` 彻底隔离离线 `connectionError` 与在线 `actionError`，`refresh()` 绝不擦除持久化失败告警；`POST /v1/limits` 精确区分 400/500；MCP `FindMissingAllowlistedBins` 严格口径零放松） / 不可逆数据配置（`UpdateTaskLimits` 保注释、`Parse` 先验、`0600` 原子 `Rename`，只读目录返 `500` 不损坏原文件） / 资金账务（未触及） / 并发契约（`BGLogSelectionState` + `SequencedQueryGate` 阻断退出后 404 回写与乱序覆盖，`go test -race` 0 竞争） → 最终定级：**`ReReview`（L3 全量复审）**
- `[PASS]` **架构三核心核验**：工程骨架达标（`PopoverView.swift` 拆薄至 **354 行** `< 400` 行，核心状态机下沉 `GDGMenuBarCore`）；首轮检出的 2 处模块边界错位已 100% 根治；依赖拓扑单向无环
- `[PASS]` **源码实读锚点**：`GatewayStateReconciler.swift:1-105`、`PopoverLayoutMetrics.swift:1-118`、`GatewayStore.swift:315-555,710-930`、`PopoverView.swift:1-354`、`PopoverBannersSectionView.swift:1-344`、`PopoverModeAndWorkspacesView.swift:1-224`、`PopoverActivityAndFooterView.swift:1-340`、`PopoverWindowSizer.swift:1-120`、`WrappingFlowLayout.swift:1-64`、`AuditSearchTabView.swift:1-216`、`WorkspacesTabView.swift:220-240`、`internal/config/policy.go:577-600`、`internal/runner/exec.go:450-525`、`internal/control/server.go:265-355`、`internal/control/v080_test.go:115-238`、`GDGMenuBarCoreTests.swift:325-495`
- `[PASS]` **测试实跑与防作弊**：复审现场实跑 `go vet ./... && go test -race -count=1 ./... && (cd macos/GDGMenuBar && swift test)`（退出码 `0`：Go 7/7 包全绿、0 data race；Swift **21/21** XCTest 全绿，`0.006s`）及同树 `swift build -c release`（`7.75s` 零错误通过）；新增状态机单测、矮屏 3/4 横幅极值断言、假 `$HOME/.cargo/bin/cargo` 预检测试与只读目录 `500` 测试均直测生产真实逻辑，无 Mock 注水

### 首轮门禁自检回执（历史留档）
- `[PASS]` **Diff 100% 对账**：`23/23`（20 个 Modified 文件，净变更 `+1,289 / -293` 行 + 3 个 Untracked 新建文件：`BackgroundJobsSectionView.swift` 263 行、`WrappingFlowLayout.swift` 53 行、`docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md` 224 行）｜未解释夹带：无（注：`docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md` 第七章未经阶段 3 复核即自行标注全部项为 `Verified`，已在第四章与 `P2-1` 中透明纠正问责）
- `[PASS]` **4 类熔断反证**：安全权限（**命中**：新增 UDS 控制面写接口 `POST /v1/limits`、`policy.yaml` `0600` 原子写回、在线报错告警条 `onlineErrorBanner`、菜单栏未读 `HARD_DENY` 告警点、`missing_bins` 宿主机探测） / 不可逆数据配置（**命中**：`UpdateTaskLimits` 直接改写生产策略文件 `~/.gemini-dev-gateway/policy.yaml`） / 资金账务（**未触及**：实证核验 23 个改动文件全属本地策略网关与 macOS 菜单栏控制面，无资金、金额或账务逻辑） / 并发契约（**命中**：扩展 `GET /v1/status` JSON 契约并新增 `POST /v1/limits`、引入 `binsCacheMu` 读写锁、`GatewayStore` 多异步任务并发写状态） → 最终定级：**`L3`**
- `[PASS]` **架构三核心核验**：工程骨架总体规范（`BGJobDTO` 下沉 `GDGMenuBarCore`、拆分独立视图组件、控制面分层清晰）；**模块边界检出 2 处真实缺陷**（`GatewayStore.lastError` 混用传输连通错误与操作持久化错误导致在线报错被瞬间擦除；`expandedJobID` 滞留 `PopoverView` 脱离 `store.bgJobs` 生命周期且 `fetchBGLogs` 缺并发序号与活跃态校验）；依赖拓扑单向可控、无循环依赖
- `[PASS]` **源码实读锚点**：`internal/config/policy.go:579-684`、`internal/config/profiles.go:38-135`、`internal/control/server.go:240-345`、`internal/runner/exec.go:445-470`、`internal/config/v080_test.go:80-176`、`internal/control/v080_test.go:100-209`、`macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift:320-530,680-901`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverView.swift:1-210,250-420,690-1124`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/BackgroundJobsSectionView.swift:1-120`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/WrappingFlowLayout.swift:1-53`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/WorkspacesTabView.swift:170-295`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/AuditSearchTabView.swift:120-190`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/ProfilesTabView.swift:80-153`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/SettingsWindowView.swift:1-122`、`macos/GDGMenuBar/Sources/GDGMenuBar/Views/EventRowView.swift:1-170`、`macos/GDGMenuBar/Sources/GDGMenuBar/GDGMenuBarApp.swift:24-39`、`macos/GDGMenuBar/Sources/GDGMenuBar/MenuBarIconRenderer.swift:5-88`、`macos/GDGMenuBar/Sources/GDGMenuBar/NotificationManager.swift:30-70`、`macos/GDGMenuBar/Sources/GDGMenuBarCore/PopoverLayoutMetrics.swift:1-63`、`macos/GDGMenuBar/Sources/GDGMenuBarCore/BGJobMonitor.swift:65-146`、`macos/GDGMenuBar/Tests/GDGMenuBarTests/GDGMenuBarCoreTests.swift:230-379`
- `[PASS]` **测试实跑与防作弊**：真实执行 `go vet ./... && go test -race -count=1 ./... && (cd macos/GDGMenuBar && swift test)`（退出码 `0`：Go 7/7 包全绿、0 data race；Swift 18/18 XCTest 全绿，`0.006s`）及此前同树 `swift build -c release`（通过）；**防作弊核查**：无虚假 Mock 或空断言，但 Swift 测试仅覆盖 `GDGMenuBarCore` 纯函数且跳过矮屏多横幅总高断言，未能覆盖 `GatewayStore` 状态机竞态（直接导致 `P0-1`、`P0-2` 带绿灯逃逸）

---

## 零、评审基线与分组配置

### 1. 元信息与体量校准

| 维度 | 核定值 |
| :--- | :--- |
| **评审日期** | `2027-01-02` |
| **评审阶段 / 模式 / 分级** | `阶段 3`（代码落地与验收复核） / `变更分层审查` / **`L3`**（命中安全权限、不可逆配置写回、并发契约 3 类熔断红线） |
| **评审对象** | `main@c8ad78f`（`v0.8.0`）之上的全部未提交工作区变更（23 个文件，承接阶段 5 UI/UX 评审整改 `P0-1..3`、`P1-1..4` 方案 A、`P2-1..4`） |
| **体量校准** | **`个人/开源工具`**（本地策略网关 + macOS 菜单栏原生控制面；整改方案严格保持轻量、原生、低维护成本，否决重型测试或推流框架） |
| **财务领域专项模块** | **未激活**（不涉及资金、账务、税率或清结算） |
| **历史前置评审** | [2027-01-02-gdg-menubar-ui-ux-stage5-review.md](file:///Users/nanhanbeicha/Projects/Gemini-Dev-Gateway/docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md) |

### 2. 《变更清单》100% Diff 对账表（23/23）

| # | 改动文件 | 变更量 | 改动内容与修改理由 | 影响范围 | 涉及数据/接口/配置 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | `internal/config/policy.go` | `+147/-0` | 新增 `Store.UpdateTaskLimits`、`findOrCreateYAMLMap`、`setYAMLIntScalar`，支持保注释原子写回 `limits.client_sync_wait_sec.gemini-mac` 与 `limits.max_detached_tasks`（承接阶段 5 `P1-1`） | Go 配置存储 | 是（写 `policy.yaml`） |
| 2 | `internal/config/v080_test.go` | `+83/-1` | 新增 `TestStoreUpdateTaskLimitsPreservesCommentsAndValidatesBounds` 覆盖注释保留、`0600` 权限与越界拒绝 | Go 配置单测 | 否 |
| 3 | `internal/control/server.go` | `+91/-3` | 扩展 `StatusResponse` 透出限额与缓存 `missing_bins`；新增 `POST /v1/limits` 路由与审计落盘（承接 `P1-1`） | Go UDS 控制面 | 是（扩展 `/v1/status` + 新增 `/v1/limits`） |
| 4 | `internal/control/v080_test.go` | `+97/-0` | 新增 `TestControlStatusLimitsAndMissingBinsAndUpdateLimits` 验证 UDS 状态透出与限额读写 | Go 控制面单测 | 否 |
| 5 | `internal/runner/exec.go` | `+24/-3` | 抽离 `FindMissingBins(p, extraBins)` 复用可执行文件探测逻辑（承接 `P1-1`） | Go 执行器工具函数 | 否 |
| 6 | `macos/GDGMenuBar/Sources/GDGMenuBar/GDGMenuBarApp.swift` | `+10/-2` | 将 `store.unreadAlertCount` 接线至 `MenuBarIconRenderer` 与无障碍标签（承接 `P0-3`） | 菜单栏图标入口 | 否 |
| 7 | `macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift` | `+113/-27` | 复用共享 `BGJobDTO`；接入 limits/`missing_bins`/`updateTaskLimits`；新增 `activeLogJobID`、`pruneCache`、`auditQueryTask`/`auditQuerySeq`、`openAuditSearch`（承接 `P1-1..3`/`P2-1`/`P2-3`） | 端侧核心状态层 | 是（消费 `/v1/status` 新字段 & 调用 `/v1/limits`） |
| 8 | `macos/GDGMenuBar/Sources/GDGMenuBar/L10n.swift` | `+70/-1` | 增补中英文文案（在线报错、未读告警、限额面板、通知双语、退出提示、Toast、Schema 提示） | 国际化资源 | 否 |
| 9 | `macos/GDGMenuBar/Sources/GDGMenuBar/MenuBarIconRenderer.swift` | `+7/-1` | 新增 `hasUnreadAlerts` 参数并于图标右上角绘制独立实心圆点（承接 `P0-3`） | 菜单栏图标绘制 | 否 |
| 10 | `macos/GDGMenuBar/Sources/GDGMenuBar/NotificationManager.swift` | `+11/-4` | 桌面通知读取 `gdg.language` 走 `L10n` 双语输出（承接 `P1-4`） | 系统通知 | 否 |
| 11 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/AuditSearchTabView.swift` | `+35/-2` | 审计搜索增加 250ms 防抖、加载态指示器、`knownClients` 含当前选中项、`pendingAuditSearchQuery` 联动（承接 `P1-3`/`P2-1`/`P2-2`） | 设置页审计检索 | 否 |
| 12 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/ClientsTabView.swift` | `+13/-0` | Gemini 卡片新增 v0.8.0 重绑刷新 Schema 提示条（承接 `P1-4`） | 设置页客户端向导 | 否 |
| 13 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/EventRowView.swift` | `+69/-45` | `EventRow` 改语义 `Button`、`BGJobMonitor.formatDuration` 格式化耗时、新增「在审计中检索」按钮、`WorkspacePill` 增右键菜单（承接 `P2-1`/`P2-2`） | 共享行组件 | 否 |
| 14 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverView.swift` | `+152/-182` | 接入 `sectionBudgets`、`onlineErrorBanner`、`@AppStorage` `mcpBannerDismissed`、`TimelineView` 倒计时、Toast、退出提示与 `BackgroundJobsSectionView`（承接 `P0-1..2`/`P1-4`/`P2-3..4`） | 主弹窗视图 | 是（新增 `@AppStorage("gdg.mcpBannerDismissed")`） |
| 15 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/ProfilesTabView.swift` | `+28/-6` | 接入 `WrappingFlowLayout` 并用橙色虚线徽章标记 `missingBins`（承接 `P1-1`/`P1-3`） | 设置页工具栈预设 | 否 |
| 16 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/SettingsWindowView.swift` | `+48/-0` | 新增 `⌘1`–`⌘4` Tab 快捷键、离线重连横幅与 `requestedSettingsTab` 跳转响应（承接 `P2-1`/`P2-2`） | 设置主窗口 | 否 |
| 17 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/WorkspacesTabView.swift` | `+111/-1` | 新增 `taskLimitsSection`（软等待秒数预设 + 步进器 + `max_detached_tasks` 步进器）并将 `FlowTagList` 改为 `WrappingFlowLayout`（承接 `P1-1`/`P1-3`） | 设置页工作区与限额 | 否 |
| 18 | `macos/GDGMenuBar/Sources/GDGMenuBarCore/BGJobMonitor.swift` | `+78/-0` | 下沉共享 `BGJobDTO` 并新增 `formatDuration`、`shortDirectoryName`、`pruneCache`（承接 `P1-2`/`P2-1`/`P2-3`） | 核心共享库 | 是（共享 DTO 契约） |
| 19 | `macos/GDGMenuBar/Sources/GDGMenuBarCore/PopoverLayoutMetrics.swift` | `+46/-0` | 新增 `PopoverSectionBudgets` 与 `sectionBudgets(...)` 高度预算算法（承接 `P0-1`） | 核心布局计算库 | 否 |
| 20 | `macos/GDGMenuBar/Tests/GDGMenuBarTests/GDGMenuBarCoreTests.swift` | `+56/-15` | 移除镜像 `WireBGJob` 直接测真实 `BGJobDTO`，补 `sectionBudgets`、`formatDuration`、`shortDirectoryName`、`pruneCache` 单测 | Swift 单测 | 否 |
| 21 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/BackgroundJobsSectionView.swift` | 新增 `263` 行 | 抽离后台任务可滚动区块与日志抽屉（承接 `P0-1`/`P1-2`/`P2-3`） | 后台任务子视图 | 否 |
| 22 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/WrappingFlowLayout.swift` | 新增 `53` 行 | macOS 13+ 原生 SwiftUI `Layout` 水平流式折行布局（承接 `P1-3`） | 公共布局组件 | 否 |
| 23 | `docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md` | 新增 `224` 行 | 阶段 5 UI/UX 评审原件与（过早填写的）第七章整改追踪记录 | 评审文档 | 否 |

### 3. 已核实事实 vs. 显式假设

- **已核实事实**：
  1. 全部 23 个文件已与 `git status -s` 及 `git diff --numstat` 逐一核对，覆盖率 `23/23`。
  2. `go vet ./...`、`go test -race -count=1 ./...`（7/7 包全绿、0 data race）与 `cd macos/GDGMenuBar && swift test`（18/18 全绿）于本轮评审实跑通过。
  3. 本轮对高危状态流转、布局数学边界、控制面缓存与错误分类逐行下钻后，在真实源码中确认 **3 项 P0 阻断缺陷** 与 **3 项 P1 缺陷**。
- **显式假设**：
  1. 当前验收在 macOS 无头/终端环境下完成代码与单测审计，未驱动真实图形窗口截屏（因此窗口几何与状态机风险按最严数学边界与执行路径推导，不做乐观放行）。
  2. 目标用户运行在 macOS 13+（支持 SwiftUI `Layout` 协议）且 `gdg` 守护进程常由 launchd 以最小默认 `PATH` 拉起。

### 4. 参会专家名单（6 席，不含主持人）

- **领衔专家**：
  1. **资深研发与性能专家（领衔）** — 审并发状态机竞态、轮询/缓存生命周期、内存残留与热路径开销。
  2. **资深解决方案架构师（领衔）** — 审架构三核心（骨架/边界/依赖）、控制面契约与端侧状态分层。
  3. **资深 QA / 边界测试专家（领衔）** — 审测试防作弊、边界覆盖盲区、极端屏高与历史 DoD 闭环。
- **常驻专家**：
  4. **资深安全工程师** — 审 `POST /v1/limits` 边界校验、`policy.yaml` 写回原子性、安全告警不静默与探测信息面。
  5. **资深产品与体验专家** — 审错误提示可达性、双语一致性、微交互闭环与误报噪音控制。
- **特邀领域专家**：
  6. **平台底层与端侧分发专家（特邀）** — 本次变更核心位于 macOS 原生 SwiftUI `MenuBarExtra` 窗口布局、`Layout` 协议、launchd `PATH` 隔离与多屏 `NSScreen` 行为，必须引入端侧专项核验。

---

## 一、架构三核心与定向源码下钻核查

### 1. 架构三核心逐项评估

1. **工程骨架（目录与模块职责）**：**总体合格，1 处文档治理/拆分未收口**
   - Go 侧将策略写回放在 `internal/config/policy.go`，可执行文件探测下沉 `internal/runner/exec.go`，HTTP/UDS 装配与缓存留在 `internal/control/server.go`，分层清晰无污染。
   - Swift 侧成功把 `BGJobDTO` 下沉至 `GDGMenuBarCore`，消除了历史测试镜像 `WireBGJob`，并新增 `BackgroundJobsSectionView.swift` 与 `WrappingFlowLayout.swift`。
   - 偏离点：`PopoverView.swift` 仍有 **1,124 行**（仅比改造前 1,154 行减少 30 行），未兑现阶段 5 `P2-3` 承诺的 `< 400 行`（详见 `P2-1`）。
2. **模块边界（每个模块/函数的权责）**：**检出 2 处 P0 级边界错位**
   - **边界错位 A（`GatewayStore.swift:377,510,857`）**：`GatewayStore.lastError` 同时承载“UDS 传输层离线异常”与“在线业务操作/策略落盘失败”，导致 `refresh()` 恢复连通性时越权清除了尚未被用户阅读的业务告警（`P0-1`）。
   - **边界错位 B（`PopoverView.swift:59,175` + `GatewayStore.swift:340-347,747-766`）**：后台任务展开态分散在 `PopoverView.@State expandedJobID` 与 `GatewayStore.activeLogJobID` 两处且缺少单向收敛，导致任务退出后 UI 态滞留并反向复活已死任务的日志轮询；同时 `fetchBGLogs` 无边界守卫允许旧飞行请求回写污染已清理缓存（`P0-2`）。
   - **正向亮点**：`config.Store.UpdateTaskLimits` 严格遵循“先范围校验 → `writeMu` 加锁 → `yaml.Node` 保注释编辑 → `Parse` 二次全量校验 → `CreateTemp` + `Sync` + `Chmod(0600)` + 原子 `Rename` → 保留 `overrideMode`”，写盘安全边界扎实。
3. **依赖关系（模块调用逻辑）**：**通过**
   - 依赖方向严格保持 `Views → GatewayStore → GDGMenuBarCore` 与 `control → config / runner / audit / policy`，无循环依赖、无反向引用，且 `StatusResponse` 新增字段均为 `omitempty` / Swift 可选类型，对老版本守护进程向后兼容。

### 2. 高危锚点定向源码下钻核验表

| 源码锚点 | 对应高危面 | 核验结论 |
| :--- | :--- | :--- |
| `GatewayStore.swift:377,464,508-516,798,856-864` & `PopoverView.swift:88-90,336-380` | 安全告警不静默 / 状态归并 | **失败（`P0-1`）**：`setMode` / `killAllAndLock` 设置 `lastError` 后立即调用 `refresh()`，毫秒内被第 377 行 `self.lastError = nil` 擦除；`stopJob`/`toggleLoginItem` 报错在 ≤2.5s 下次轮询同样被擦除 |
| `PopoverView.swift:59,112-119,174-182` & `BackgroundJobsSectionView.swift:83-90` & `GatewayStore.swift:337-347,747-766` | 并发任务状态机 / 异步写竞态 | **失败（`P0-2`）**：任务退出时 `expandedJobID` 未置 `nil` 导致 `sectionBudgets` 永久误判 `hasExpandedLog = true` 且 `onAppear` 复活死 ID；`fetchBGLogs` 无取消/序号/活跃态校验，飞行中 404 回写污染 `bgLogsByID` |
| `PopoverLayoutMetrics.swift:31-58` & `PopoverView.swift:120-163` | 极端屏高安全控件可达性 | **失败（`P0-3`）**：`max(120, ceiling - fixedChrome)` 在矮屏多横幅下击穿 `ceiling` 上限（如 `710pt` + 3–4 横幅溢出 `58~112pt`），且外层 `VStack` 未固定 Kill Switch/Footer 或提供保底滚动 |
| `internal/config/policy.go:579-684` | 不可逆配置原子写回 | **通过**：`writeMu` 串行化、注释保留、`Parse` 先验、`0600` 权限、临时文件 `Sync` + `Rename`、保留 `overrideMode` 完整无漏 |
| `internal/control/server.go:268-324` & `internal/config/profiles.go:46,59,105,118` | 控制面缓存与 HTTP 契约 | **存在瑕疵（`P1-1`/`P1-2`）**：1) 未启用 Profile 的 `ExtraPaths` 未纳入 `getMissingBins()` 探测导致 launchd 环境下误报且无 TTL；2) `handleLimits` 将磁盘 I/O 错误与校验错误统返 `400` |
| `WrappingFlowLayout.swift:15,38-45` | 自定义布局边界 | **存在瑕疵（`P1-3`）**：`.unspecified` 测量且未夹紧 `size.width <= maxWidth`，超宽路径芯片突破容器右边界 |
| `GDGMenuBarApp.swift:24-39` & `MenuBarIconRenderer.swift:5-88` | `HARD_DENY` 未读角标降级 | **通过**：右上角 `(13.0, 13.0, 4.2, 4.2)` 与右下角模式徽章空间分离，无障碍文案同步播报未读数 |
| `AuditSearchTabView.swift:139-167` & `GatewayStore.swift:712-745` | 搜索并发防乱序 | **基本通过（衍生 `P2-2`）**：`auditQueryTask?.cancel()` + `auditQuerySeq` 有效防止旧响应覆盖；仅深链跳转时会额外触发一次 250ms 冗余查询 |

---

## 二、核心争议交锋实录（L3 委员会辩论）

### 议题 1：Go 7/7 `-race` 与 Swift 18/18 全部绿灯，能否先合入再在后续 Patch 修 `lastError` 与 `fetchBGLogs`？

- **资深产品与体验专家**：本轮 11 项需求大部分功能肉眼已成型，Go/Swift 全量测试和 Release 构建都过了，拖着不合入是否过于教条？
- **资深安全工程师（正面反驳）**：**绝无妥协空间。** 阶段 5 之所以把 `P0-2` 定为安全 P0，核心就是防范 `policy.yaml` 只读/落盘失败时“内存看似切了 `READ_ONLY` 或 `AUTO_DEV`，磁盘持久化却失败”这一高危静默失效。源码实证第 510/857 行写入 `lastError` 后下一行（514/862 行）就调 `refresh()`，第 377 行几毫秒内直接 `lastError = nil`——这不是小瑕疵，而是 **`P0-2` 在真实运行路径下 100% 失效**，等于原封不动带病合入！
- **资深 QA / 边界测试专家**：更致命的是，18/18 全绿恰恰暴露了测试盲区：`GDGMenuBarCoreTests` 没测到 `GatewayStore` 的状态归并。如果今天破例放行，以后每一次状态层竞态都会带着全绿单测溜进主干。
- **【主持人收敛结论】**：**维持 Fail-Closed 阻断，不准“先合后修”。** 立即将 `lastError` 误擦除定性为 **`P0-1`**、`expandedJobID`/`fetchBGLogs` 状态漂移与回写竞态定性为 **`P0-2`**，二者必须修复并把最小状态机逻辑下沉 `GDGMenuBarCore` 补齐单测，经复审销项后方可合入。

### 议题 2：`PopoverLayoutMetrics.sectionBudgets` 只需调小 `120` 下限常数，还是必须改 `PopoverView` 布局结构？

- **资深研发与性能专家**：把 `PopoverLayoutMetrics.swift:40` 的 `max(120, ceiling - fixedChrome)` 改成严格不超 `ceiling - fixedChrome` 只要改 1 行代码，改动面最小。
- **平台底层与端侧分发专家（正面反驳）**：只靠纯数学估算 `fixedChrome = 390 + banners * 54` 永远存在漂移风险！现实中中文换行、`reloadErrorBanner` 3 行报错文本、`modeAutoRestore` 倒计时条、`lastRemovedWorkspace` 撤销条、`workspaceError` 同时出现时，实际非滚动高度轻易超过 `600pt`。一旦 `fixedChrome > ceiling`，单靠缩小 `bgJobsMax`/`activityMax` 到 `0` 依然会把最底部的 Kill Switch 与 Footer 挤出 `window.contentMaxSize`！
- **资深 QA / 边界测试专家**：对照阶段 5 `P0-1` 原 DoD，明确写了“极端矮屏时保底让中部主体可滚动、Kill Switch 与 Footer 始终固定可见”。现在结构上没兑现底栏固定，算公式也不守恒，必须两手同时修。
- **【主持人收敛结论】**：定性为 **`P0-3`（阻断）**。整改必须同时满足两点：(1) 修复 `sectionBudgets` 数学上界不变量（`fixedChrome + bgJobsMax + activityMax <= ceiling` 或清晰声明剩余不足时退化比例）并补矮屏多横幅单测；(2) `PopoverView` 采用“固定 Header + 极端溢出时可滚动中部主体 + 固定底部（Kill Switch + Footer）”结构，从根上消除任何横幅组合裁切 Kill Switch 的可能。

### 议题 3：`missing_bins` 对未启用 Stack Profile 是否应把该 Profile 专属 `ExtraPaths` 纳入探测？

- **资深安全工程师**：注意区分两个场景——MCP `gateway_status` 给 AI 看的 `missing_bins` 必须严格反映**当前已生效的 `policy.ExtraPaths`**，绝不能把未启用的路径伪装成可用，否则 AI 调工具时会 `ENOENT`。
- **资深产品与体验专家**：完全同意 MCP 侧保持严格！但在 GUI `ProfilesTabView` 里，用户正准备决定要不要打开 Rust 或 .NET 开关，宿主机明明在 `~/.cargo/bin` 装了 `cargo`，开启开关时 `SetProfileEnabled` 也会自动把 `~/.cargo/bin` 写进 `extra_paths`；结果打开前界面先亮一个橙色告警“未找到 cargo”，直接误导用户以为自己没装！
- **资深解决方案架构师**：两端解耦最干净：`FindMissingAllowlistedBins(p)` 保持零变动服务 MCP；UDS `control.Server.getMissingBins()` 为每个 BuiltinProfile 探测时并入该 Profile 声明的 `ExtraPaths`（且加 60s TTL 防止装完工具缓存永不刷新）。如果负责人追求更极简的交互，也可只在已启用卡片上显示缺失角标（方案 B）。
- **【主持人收敛结论】**：定性为 **`P1-1`**，输出 **方案 A（推荐：UDS 探测并入对应 Profile `ExtraPaths` + 60s TTL，MCP `gateway_status` 保持原严格口径）** vs. **方案 B（仅已启用 Profile 显示缺失标记）** 交负责人拍板。

### 议题 4：`PopoverView.swift` 仍为 1,124 行违背阶段 5 `P2-3` DoD（`< 400 行`），是否升级为 P0 阻断？

- **资深 QA / 边界测试专家**：阶段 5 `P2-3` 白纸黑字写了 `PopoverView.swift 降至 < 400 行`，但实际只拆了 `BackgroundJobsSectionView`，文件还剩 1,124 行，而且 `stage5-review.md` 第七章还直接写了 `Verified`，存在明显 DoD 偏离！
- **资深解决方案架构师**：先纠正事实：`stage5-review.md` 过早自标 `Verified` 必须撤销并在第四章透明记录；但从体量校准出发，`PopoverView.swift` 行数属于可维护性债务（原级就是 P2），**并非安全/正确性/崩溃风险**。当前阶段为求合入强拆 700 行 SwiftUI 视图反而增加回归风险，不宜升级成 P0 卡死合入。
- **【主持人收敛结论】**：**不升级 P0**，保留为 **`P2-1`** 并在第四章如实将阶段 5 `P2-3` 改标为 `部分偏离`；待本轮 P0 清零复审时，同步刷新 `stage5-review.md` 状态，由负责人决定下个小版本拆薄或正式豁免 `< 400 行` 指标。

---

## 三、当前阶段专项体检与红线核验表

### 1. 阶段 3 专项体检结果

- **《变更清单》一致性与理由充分性**：23/23 全覆盖，改动动机均直接映射阶段 5 既定整改项，无私夹带无关重构。
- **Doc-Code Drift 核查**：发现 3 处偏离——(1) `P0-2` 在线报错条被 `refresh()` 擦除（`P0-1`）；(2) `P0-1` 矮屏保底结构未落地且公式越界（`P0-3`）；(3) `P2-3` `PopoverView.swift < 400 行` 未完成却在 `stage5-review.md` 提前标注 `Verified`（`P2-1`）。
- **并发、内存与状态一致性**：
  - Go 侧 `Store.UpdateTaskLimits` 持 `writeMu`、`Server.getMissingBins` 持 `binsCacheMu`、`go test -race` 0 竞争，并发模型稳健。
  - Swift 侧 `queryAudit` 引入 `auditQueryTask?.cancel()` + `auditQuerySeq` 范式正确；但 `fetchBGLogs` 漏用同等范式导致飞行中 404 回写竞态（`P0-2`），`lastError` 混用引发即时状态覆盖（`P0-1`），`AuditSearchTabView` 深链跳转存在一次多余防抖请求（`P2-2`）。
- **测试实跑与防作弊核查**：
  - **实跑命令**：`go vet ./... && go test -race -count=1 ./... && (cd macos/GDGMenuBar && swift test)`
  - **实跑结果**：退出码 `0`；Go 7/7 包全绿（`audit` 2.8s / `config` 3.4s / `control` 14.6s / `mcpserver` 8.1s / `policy` 2.8s / `runner` 13.9s / `security` 2.7s）；Swift `GDGMenuBarCoreTests` 18/18 通过（`0.006s`）。
  - **防作弊结论**：Go 测试走真实临时磁盘文件、真实 YAML 注释解析与真实 Unix Socket 端到端请求，无注水；Swift 测试无虚假 Mock，但存在**覆盖面缺口**（未测 `GatewayStore` 状态归并、未测 `sectionBudgets` 矮屏 3–4 横幅上界、未测 `POST /v1/limits` 磁盘失败 500 分支）。

### 2. 通用高危红线核验表

| 红线编号 | 红线要求 | 核验状态 | 实证说明 |
| :--- | :--- | :--- | :--- |
| **红线 1** | 高危安全缺陷（越权、注入、密钥泄露、安全告警失效） | **违背（触发 `P0-1`）** | `POST /v1/limits` 走同 UID UDS + `MaxBytesReader` + 范围校验 + 审计落盘本身安全；但 `GatewayStore.refresh()` 瞬间清空 `lastError` 导致 `READ_ONLY`/模式切换持久化失败告警在运行态静默失效，且矮屏多横幅下 Kill Switch 仍有裁切风险（`P0-3`） |
| **红线 2** | 不可逆数据/配置写入保护与回滚预案 | **通过** | `UpdateTaskLimits` 采用 `yaml.Node` 保注释 + `Parse` 先验 + 临时文件 `Sync` + `Chmod(0600)` + 原子 `Rename`，失败不破坏原 `policy.yaml` |
| **红线 3** | 测试造假或未实证放行 | **存疑（触发 `P0-1`/`P0-2` 补测要求）** | 测试均真实运行无作弊，但 `GDGMenuBar` 可执行 Target 状态机与矮屏极值存在测试盲区，须随 P0 修复补齐单测 |
| **财务专项** | 财务 4 条 P0 红线 | **不适用（未激活）** | 本项目不涉及资金与账务 |

---

## 四、历史承诺核查

逐条对照前序评审 [2027-01-02-gdg-menubar-ui-ux-stage5-review.md](file:///Users/nanhanbeicha/Projects/Gemini-Dev-Gateway/docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md)（并正式纠正该文档第七章未经阶段 3 复核即提前标注全量 `Verified` 的失真记录）：

| 历史项编号 | 原承诺概要 | 本轮实证核查状态 | 实证锚点与说明 |
| :--- | :--- | :--- | :--- |
| Stage-5 `P0-1` | 13 并发后台任务可滚动 + 矮屏保底固定 Kill Switch/Footer + 边界单测 | **部分偏离（升级为本轮 `P0-3`）** | 已增 `BackgroundJobsSectionView` 滚动与 `sectionBudgets`，但 `max(120, ...)` 击穿矮屏多横幅上界，外层 `PopoverView` 未固定 Kill Switch/Footer，且单测漏测矮屏总高断言 |
| Stage-5 `P0-2` | 在线态渲染 `store.lastError` 告警条（`persist_error`/`stopJob`/`toggleLoginItem`）直至用户手动关闭 | **未兑现（升级为本轮 `P0-1`）** | `onlineErrorBanner` UI 已画，但 `setMode`/`killAllAndLock` 立刻调 `refresh()` 触发第 377 行 `lastError = nil`，告警条在 ~2ms 内被自动擦除 |
| Stage-5 `P0-3` | `unreadAlertCount` 接线 `MenuBarIconRenderer` 右上角告警点与无障碍播报 | **已关闭 (`Verified`)** | `GDGMenuBarApp.swift:24-39`、`MenuBarIconRenderer.swift:80-84` 与 `GatewayStore.swift:387-409` 闭环完整 |
| Stage-5 `P1-1` | 方案 A：UDS 透出 `missing_bins` 与限额 + `POST /v1/limits` 保注释写回 + GUI 展示/配置 | **基本落地（衍生 `P1-1`/`P1-2`）** | 核心链路与 Go 单测已全绿，但存在未启用 Profile `ExtraPaths` 误报（`P1-1`）与 400/500 分类及预设按钮禁用缺失（`P1-2`） |
| Stage-5 `P1-2` | 方案 A：日志抽屉自动刷新、退出清理缓存、切换重置高度、`cwd`/`job_id` | **部分偏离（升级为本轮 `P0-2`）** | 卡片展示与 `pruneCache` 已做，但 `expandedJobID` 退出不清空致预算失真，且 `fetchBGLogs` 飞行中 404 回写污染已清理缓存 |
| Stage-5 `P1-3` | 方案 A：审计搜索 250ms 防抖/防乱序/加载态 + SwiftUI `WrappingFlowLayout` | **部分偏离（衍生 `P1-3`/`P2-2`）** | 搜索防抖与 `auditQuerySeq` 有效，但 `WrappingFlowLayout` 超宽芯片溢出（`P1-3`），深链跳转重复触发一次防抖请求（`P2-2`） |
| Stage-5 `P1-4` | 方案 A：双语通知、退出语义、`@AppStorage` 横幅、复制 Toast、Schema 提示 | **已关闭 (`Verified`)** | 5 项微交互全部实读核验落地无偏差 |
| Stage-5 `P2-1` | 耗时人性化格式化 + 一键跳转审计检索 | **已关闭 (`Verified`)** | `BGJobMonitor.formatDuration` 单测全绿，`openAuditSearch` 接线完整（仅深链重复查询记 `P2-2`） |
| Stage-5 `P2-2` | 无障碍 `Button`/右键菜单、`Settings` `⌘1`–`⌘4`、离线横幅、`knownClients` 修复 | **已关闭 (`Verified`)** | `EventRowView.swift`、`SettingsWindowView.swift`、`AuditSearchTabView.swift` 全部实读落地 |
| Stage-5 `P2-3` | `PopoverView.swift < 400 行` + `BGJobDTO` 下沉 `GDGMenuBarCore` | **部分偏离（结转 `P2-1`）** | `BGJobDTO` 已成功下沉并消除 `WireBGJob`；但 `PopoverView.swift` 仍为 1,124 行未达 `< 400 行` DoD |
| Stage-5 `P2-4` | `TimelineView` 倒计时刷新 | **已关闭 (`Verified`)** | `PopoverView.swift` 已改 `TimelineView(.periodic(from: .now, by: 15))` |

---

## 五、分级裁决清单（含可验证 DoD）

| 编号 | 优先级 | 所属维度 | 定位锚点 | 具体隐患与触发场景 | 建议方案 | 销项验收标准（DoD） | 主责角色 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`P0-1`** | **P0** | 安全可观测 / 状态归并 | `GatewayStore.swift:377,464,508-516,798,856-864`<br>`PopoverView.swift:88-90,127-129,336-380` | `setMode`/`killAllAndLock` 写入 `persist_error` 至 `lastError` 后立即调用 `refresh()`，毫秒级 HTTP 200 响应执行 `lastError = nil` 瞬间抹掉 `onlineErrorBanner`；`stopJob`/`toggleLoginItem` 失败亦在 ≤2.5s 下次轮询被抹除 | 拆分 `connectionError`（离线态，healthy `refresh()` 清零）与 `actionError`（在线横幅，`refresh()` 绝不清空，仅用户点 `×` 或下次无错写操作清零）；将最小错误归并状态机下沉 `GDGMenuBarCore` | 1) `PopoverView` 在线横幅绑定 `actionError`，离线区绑定 `connectionError`；2) 新增 `GDGMenuBarCoreTests` 断言：`persist_error` 后连跑多次成功 `refresh` 仍保留 `actionError`，显式 dismiss 后才清零；3) 全量 `swift test` 与 Release 构建通过 | 资深安全工程师 / 研发性能 |
| **`P0-2`** | **P0** | 并发竞态 / 状态机一致性 | `PopoverView.swift:59,112-119,174-182`<br>`BackgroundJobsSectionView.swift:83-90`<br>`GatewayStore.swift:337-347,747-766` | 1) 后台任务退出后 `PopoverView.@State expandedJobID` 永不归零，导致后续 `sectionBudgets` 误判 `hasExpandedLog = true` 且重开弹窗复活死 `activeLogJobID`；2) `fetchBGLogs` 无取消/序号/活跃态校验，飞行中 404/慢响应在 `pruneCache` 后回写脏数据污染 `bgLogsByID` | 1) 在 `PopoverView` 监听 `store.bgJobs`（或统一由单一真相源维护），一旦展开 ID 不在活跃集合立即置 `nil`；2) `fetchBGLogs` 改用可取消 `bgLogFetchTask` + `bgLogFetchSeq` 序号校验 + 活跃态守卫（且改用 `URLComponents` 编码 `job_id`） | 1) 任务退出后 `expandedJobID` 与 `activeLogJobID` 同步归零；2) 模拟飞行中 `fetchBGLogs` 在任务退出后返回 404 或旧日志，均被丢弃不污染 `bgLogsByID`（在 `GDGMenuBarCore` 补纯逻辑单测）；3) `swift test` 全绿 | 资深研发与性能专家 / QA |
| **`P0-3`** | **P0** | 安全可达 / 布局数学不变量 | `PopoverLayoutMetrics.swift:31-58`<br>`PopoverView.swift:120-163`<br>`GDGMenuBarCoreTests.swift:342-352` | `sectionBudgets` 第 40 行 `max(120, ceiling - fixedChrome)` 在矮屏（如 `710pt`）+ 3–4 条顶部横幅下击穿 `ceiling` 上限（溢出 `58~112pt`），且 `PopoverView` 未固定 Kill Switch 与 Footer，极端场景下仍可能被截出窗口 | 1) 修复 `sectionBudgets` 使其在紧缩屏下严格守恒且不超 `ceiling`；2) 调整 `PopoverView` 布局结构，确保极端高度溢出时中部内容可滚动而 `killSwitchButton` 与 `footerSection` 始终可见可点 | 1) `GDGMenuBarCoreTests` 新增 `screenVisibleHeight = 680/710` 且 `extraBannerCount = 3/4` 的上界不变量断言；2) 实读确认 `PopoverView` 极端高度下 Kill Switch 与 Footer 永不被裁切 | 平台底层与端侧分发专家 |
| **`P1-1`** | **P1** | v0.8.0 诊断准确度 | `internal/control/server.go:268-292`<br>`internal/config/profiles.go:46,59,105,118`<br>`ProfilesTabView.swift:95-120` | launchd 最小 `PATH` 下，未启用 Profile（`rust`/`dotnet`/`python`/`go`）的专属 `ExtraPaths` 尚未进 `policy.yaml`，导致已安装工具在未启用卡片上误报橙色“未找到”，且 `binsCache` 缺 TTL 刷新 | **方案 A（推荐）**：`control.Server.getMissingBins()` 探测每个内置 Profile 二进制时，临时并入该 Profile 声明的 `ExtraPaths`（MCP `gateway_status` 的 `FindMissingAllowlistedBins` 保持严格仅看生效配置），并给缓存加 60s TTL。<br>**方案 B**：仅对 `profile.enabled == true` 的卡片展示缺失角标 | 按所选方案补 Go 单测（验证未启用 `rust` 且 `cargo` 位于临时 `~/.cargo/bin` 时不误报，或仅启用态展示）且 `go test -race` 全绿 | 资深产品与体验专家 / 架构师 |
| **`P1-2`** | **P1** | 控制面契约 / 防误操作 | `internal/control/server.go:308-312`<br>`internal/config/policy.go:579-684`<br>`WorkspacesTabView.swift:223-233` | `handleLimits` 将磁盘写失败与参数非法均映射为 `400 Bad Request`；`WorkspacesTabView` 的 `[0, 12, 15]` 快捷预设按钮在离线或保存中未禁用 | **方案 A（推荐）**：在 `config` 定义校验哨兵错误（如 `ErrInvalidLimits`），`handleLimits` 对参数非法返 `400`、磁盘错误返 `500`；并为 `[0, 12, 15]` 预设按钮补 `.disabled(!store.connected \|\| store.isMutatingLimits)`。<br>**方案 B**：保持本地 UDS `400`，仅补 SwiftUI 预设按钮禁用态 | 按所选方案补 `internal/control/v080_test.go` 只读目录 500 断言（方案 A）并核验 SwiftUI 禁用态 | 资深解决方案架构师 |
| **`P1-3`** | **P1** | 自定义布局边界 | `WrappingFlowLayout.swift:15,38-45` | 使用 `.unspecified` 测量且放置时未夹紧 `size.width <= maxWidth`，超长 `hard_deny_paths` 或 `extra_paths` 芯片会横向冲出设置窗口右边界被硬裁切 | **方案 A（推荐）**：在 `WrappingFlowLayout` 中对宽度超过 `maxWidth` 的子视图按 `ProposedViewSize(width: maxWidth, height: nil)` 重测并按夹紧后宽度放置，确保单芯片自动截断/折行永不越界。<br>**方案 B**：仅在 `WorkspacesTabView` `FlowTagList` 给文本加局部 `maxWidth` 限制 | 实读 `WrappingFlowLayout` 保证所有子视图 `frame.maxX <= bounds.maxX`，且 `swift build -c release` 零告警 | 平台底层与端侧分发专家 |
| **`P2-1`** | **P2** | 架构健康度 / 评审治理 | `PopoverView.swift`（1,124 行）<br>`docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage5-review.md:196-224` | `PopoverView.swift` 未达成阶段 5 `P2-3` `< 400 行` DoD；阶段 5 文档第七章在未通过阶段 3 复审前自行全标 `Verified` | 下轮复审整改时同步回刷 `stage5-review.md` 状态，并由负责人决定拆薄 `PopoverView` 或正式 `Waived` 行数门槛 | 两份评审文档状态完全一致 | 资深解决方案架构师 |
| **`P2-2`** | **P2** | 请求节流微瑕疵 | `AuditSearchTabView.swift:141-167` | 从 Popover 跳至审计检索设置 `query` 并立即调 `runQuery()` 后，`.onChange(of: query)` 仍会在 250ms 后重复发一次相同 UDS 请求 | 引入跳过标记（如 `skipNextDebounce`）或由单一路径驱动查询，消除深链跳转时的二次冗余查询 | 深链跳转仅发出 1 次 `/v1/audit` 请求 | 资深研发与性能专家 |
| **`P2-3`** | **P2** | 多屏适配 | `PopoverView.swift:113` | `sectionBudgets` 读取 `NSScreen.main?.visibleFrame.height`，双屏异高场景下可能与 Popover 实际宿主窗口所在屏不一致 | 从 `PopoverWindowSizer` 捕获实际 `window.screen?.visibleFrame.height` 透传回 `PopoverView` | 外接矮屏弹出 Popover 按宿主屏高计算预算 | 平台底层与端侧分发专家 |
| **`P2-4`** | **P2** | 端侧回归测试深度 | `GatewayStore.swift` / `GDGMenuBarCoreTests.swift` | `POST /v1/limits` 失败保留草稿与 `auditQuerySeq` 乱序丢弃逻辑尚无自动化单测 | 随 `P0-1`/`P0-2` 状态归并辅助类型下沉 `GDGMenuBarCore` 一并补充纯逻辑 XCTest | 新增用例纳入 `swift test` 持续回归 | 资深 QA / 边界测试专家 |
| **`DEF-1`** | **DEF** | 反过度设计 | macOS UI 自动化框架 | 是否引入 XCUITest / ViewInspector 驱动真实 GUI 窗口自动化测试 | 否决：个人/开源轻量工具维护成本过高；将状态机与布局数学下沉 `GDGMenuBarCore` 做毫秒级 XCTest 性价比最高 | 暂缓 | 资深解决方案架构师 |
| **`DEF-2`** | **DEF** | 反过度设计 | UDS 通信协议 | 是否将 2.5s 本地 UDS 轮询重构为 WebSocket / SSE 实时推流 | 否决：本地 UDS 延迟 `< 1ms`，轮询无断链重连状态债，当前体量严禁过度设计 | 暂缓 | 资深研发与性能专家 |

---

## 六、P1 拍板区与最终准入裁决

### 复审最终准入裁决（当前生效）

**`准予合入 / 按计划推进`**

**复审核心事实依据（≤3 句）**：
1. 首轮阻断的 `P0-1`（`connectionError`/`actionError` 物理隔离防 `refresh()` 瞬间擦除）、`P0-2`（任务退出清零 `expandedJobID` + `fetchBGLogs` 序列门控/活跃态守卫/百分号编码）与 `P0-3`（`PopoverLayoutMetrics` 矮屏多横幅数学守恒 + 固定顶底栏确保 Kill Switch 永不裁切）均已通过源码实读与新增单测实证闭环（`P0 = 0`）。
2. 负责人拍板的 `P1-1`～`P1-3`（全部采用方案 A）及 `P2-1`～`P2-4`（含 `PopoverView.swift` 拆薄至 `354` 行 `< 400` 行、`AuditSearchTabView` 深链去重、`PopoverWindowSizer` 宿主屏高回传）同步清零（`P1 = 0, P2 = 0`），`29/29` Diff 100% 对账无夹带。
3. 现场实跑 `go vet ./...`、`go test -race -count=1 ./...`（7/7 包全绿、0 竞争）、`swift test`（21/21 全绿）与 `swift build -c release` 全数通过，符合裁决确定性映射表干脆放行条件。

### 首轮准入裁决（历史留档）

**`需纠偏（阻断合入，修复 P0 并复审后准予合入）`**

**核心事实依据（≤3 句）**：
1. 虽然本轮 23 个文件完成 `23/23` Diff 对账且 Go（7/7 `-race`）与 Swift（18/18）测试全绿，但高危锚点实读检出 **3 项真实 P0 阻断缺陷**：`GatewayStore.refresh()` 在线返回 HTTP 200 时无条件清空 `lastError`，导致 `P0-2` 在线持久化告警条在 ~2ms 内瞬间消失（`P0-1`）；任务退出后 `expandedJobID` 永不清零且 `fetchBGLogs` 存在飞行中 404 回写污染缓存的并发竞态（`P0-2`）；`PopoverLayoutMetrics.sectionBudgets` `max(120, ...)` 硬下限在矮屏多横幅下击穿窗口上限且未固定 Kill Switch/Footer（`P0-3`）。
2. 同时检出 3 项影响真实日常体验的 P1 缺陷：launchd 最小 `PATH` 下未启用 Profile 误报缺失工具（`P1-1`）、`/v1/limits` 错误码混用与预设按钮未禁用（`P1-2`）以及 `WrappingFlowLayout` 超宽路径芯片右边界溢出（`P1-3`）。
3. 严格依据裁决确定性映射表（`P0 = 3 > 0`），**当前禁止合入或打标签发版**；请负责人先拍板下述 P1 选项并完成 `P0-1`～`P0-3`（及选定 P1）整改与补测，通过复审销项后再准予合入并推进新版本发布。

### P1 拍板区（已由负责人全部确认推荐方案 A）

- **`P1-1`：未启用 Stack Profile 的 `missing_bins` 误报与缓存刷新策略**
  - [x] **方案 A（推荐）**：UDS `getMissingBins()` 探测内置 Profile 时并入该 Profile 的 `ExtraPaths` 并增加 60s TTL（MCP `gateway_status` 保持严格仅查生效配置）
  - [ ] **方案 B**：仅在已启用的 Profile 卡片上展示缺失二进制角标，未启用卡片不标缺失
- **`P1-2`：`POST /v1/limits` 400/500 错误码区分与快捷预设禁用态**
  - [x] **方案 A（推荐）**：Go 侧通过哨兵错误区分参数校验失败（`400`）与磁盘持久化故障（`500`）并补单测，同时禁用离线/保存中的 `[0, 12, 15]` 预设按钮
  - [ ] **方案 B**：保持本地 UDS 统一返回 `400`，仅补 SwiftUI 预设按钮禁用态
- **`P1-3`：`WrappingFlowLayout` 超宽路径芯片越界防护**
  - [x] **方案 A（推荐）**：直接在通用 `WrappingFlowLayout` 中约束超宽子视图 `width <= maxWidth` 并重测放置，彻底根治所有复用场景溢出
  - [ ] **方案 B**：仅在 `WorkspacesTabView` 局部限制单芯片宽度

### 致命盲区追问（≤5 项）

1. **`P2-1`（`PopoverView.swift` 1,124 行 vs `< 400 行` DoD）口径确认**：本轮修复 P0 后，是否顺带把 `PopoverView.swift` 继续拆薄至 `< 400 行`，还是正式在复审记录中对该历史 P2 行数指标标记 `Waived`？
2. **新版本发布口径**：P0 清零并通过复审后，本批 UI/UX 清债与 `POST /v1/limits` 控制面扩展计划发布为 **`v0.8.1`**（补丁/体验精修版）还是 **`v0.9.0`**（含新控制面写接口 `POST /v1/limits` 与 UDS 状态契约扩展的次版本）？

---

## 七、整改追踪与复审记录

### 1. 二轮增量《变更清单》对账补充表（#24–#29，累计 `29/29`）

| # | 改动文件 | 变更量 | 改动内容与修改理由 | 影响范围 | 涉及数据/接口/配置 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 24 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverWindowSizer.swift` | `+11/-3` | 回传宿主窗口实际 `window.screen?.visibleFrame.height`（解决 `P2-3` 多屏异高预算偏差） | 窗口尺寸同步器 | 否 |
| 25 | `macos/GDGMenuBar/Sources/GDGMenuBarCore/GatewayStateReconciler.swift` | 新增 `105` 行 | 下沉 `GatewayErrorState`、`BGLogSelectionState`、`SequencedQueryGate` 纯状态机供生产与 XCTest 共用（解决 `P0-1`/`P0-2`/`P2-4`） | 核心共享库 | 否 |
| 26 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverBannersSectionView.swift` | 新增 `344` 行 | 拆出更新/热重载/在线报错/客户端状态条/离线恢复/MCP 引导子视图，绑定 `store.actionError` 与 `store.connectionError`（解决 `P0-1`/`P2-1`） | 主弹窗子视图 | 否 |
| 27 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverModeAndWorkspacesView.swift` | 新增 `224` 行 | 拆出模式切换卡片（含 `TimelineView` 倒计时）与工作区管理子视图（解决 `P2-1`） | 主弹窗子视图 | 否 |
| 28 | `macos/GDGMenuBar/Sources/GDGMenuBar/Views/PopoverActivityAndFooterView.swift` | 新增 `340` 行 | 拆出固定底部两段式 Kill Switch、可筛选最近动态手风琴与底栏菜单（解决 `P0-3`/`P2-1`） | 主弹窗子视图 | 否 |
| 29 | `docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage3-review.md` | 新增评审文档 | 阶段 3 首轮验收报告与本轮复审销项记录 | 评审文档 | 否 |

### 2. 整改项追踪表

| 编号 | 级别 | 整改概要 | 状态 | 责任人 | 复审实证记录 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `P0-1` | P0 | 拆分 `GatewayStore.connectionError` 与 `actionError`，防止 `refresh()` 擦除在线持久化/操作报错并补核心单测 | `Verified` | 安全 / 研发性能 | 实读 `GatewayStateReconciler.swift:5-47`、`GatewayStore.swift:187-188,269-278,414-431,506-553,885-928`、`PopoverBannersSectionView.swift:141-196,238-267`；实跑 `testGatewayErrorStatePreservesOnlineActionErrorAcrossRefreshes` 通过 |
| `P0-2` | P0 | 后台任务退出时同步清零 `expandedJobID`；为 `fetchBGLogs` 增加可取消 Task、序号校验、活跃态守卫与安全编码并补单测 | `Verified` | 研发性能 / QA | 实读 `GatewayStateReconciler.swift:49-87`、`GatewayStore.swift:279-289,792-842`、`PopoverView.swift:208-219,296-302`；实跑 `testBGLogSelectionReconcilesExitedJobsAndRejectsStaleFetches`（含 `task+1&foo=bar#x` 编码断言）通过 |
| `P0-3` | P0 | 修复 `sectionBudgets` 矮屏多横幅数学上界溢出并补单测；调整 `PopoverView` 确保极端高度下 Kill Switch 与 Footer 始终可见可点 | `Verified` | 端侧分发 | 实读 `PopoverLayoutMetrics.swift:27,34-89`、`PopoverView.swift:87-186`（顶底固定 + 中部自适应 `ScrollView`）；实跑 `testSectionBudgetsProtectKillSwitchUnderHighConcurrencyAndShortScreens`（覆盖 `840pt+2`/`710pt+3`/`680pt+4`）通过 |
| `P1-1` | P1 | 方案 A：UDS `getMissingBins()` 为未启用内置 Profile 并入其 `ExtraPaths` 探测 + 60s TTL（MCP 保持原严格口径） | `Verified` | 产品 / 架构 | 实读 `internal/runner/exec.go:495-525`、`internal/control/server.go:275-322`；实跑 `TestControlStatusLimitsAndMissingBinsAndUpdateLimits`（验证未启用 `rust` 下 fake `~/.cargo/bin/cargo` 不误报）通过 |
| `P1-2` | P1 | 方案 A：`ErrInvalidLimits` 区分 `POST /v1/limits` 400/500 并补只读目录 500 单测 + `WorkspacesTabView` 预设按钮补禁用态 | `Verified` | 架构师 | 实读 `internal/config/policy.go:578-598`、`internal/control/server.go:336-343`、`WorkspacesTabView.swift:232`；实跑 `TestControlStatusLimitsAndMissingBinsAndUpdateLimits`（越界 `400` + `0500` 只读目录 `500`）通过 |
| `P1-3` | P1 | 方案 A：`WrappingFlowLayout` 约束超宽子视图 `width <= maxWidth` 并重测放置 | `Verified` | 端侧分发 | 实读 `WrappingFlowLayout.swift:9-59`（`measuredSize` 在测量与放置双阶段夹紧 `maxWidth`），`swift build -c release` 通过 |
| `P2-1..4` | P2 | `PopoverView.swift` 拆薄至 `< 400` 行、评审文档状态对齐、审计深链去重查询、多屏宿主高度回传、序列门控单测 | `Verified` | 全端 | `wc -l PopoverView.swift` = `354` 行；实读 `AuditSearchTabView.swift:4-25,180-200`、`PopoverWindowSizer.swift:83-88`；实跑 `testSequencedQueryGateDropsOutOfOrderResponses` 通过 |

### 3. 复审记录

- **2027-01-02 首轮阶段 3 验收评审（L3）**：完成 23/23 Diff 对账、高危源码锚点下钻与全量 Go `-race` / Swift 单测实跑核验，检出 `P0=3`、`P1=3`、`P2=4`、`DEF=2`，裁决 **`需纠偏（阻断合入，修复 P0 并复审后准予合入）`**。
- **2027-01-02 二轮全方位复审销项（L3 ReReview）**：完成 `29/29` 全量文件对账、新增与修改源码逐行复核，并现场实跑 `go vet ./...`、`go test -race -count=1 ./...`（7/7 包全绿、0 data race）与 `cd macos/GDGMenuBar && swift test`（21/21 全绿），确认 `P0-1..3`、`P1-1..3`、`P2-1..4` 全部满足原定 DoD 且未引入新回归风险，全部销项为 `Verified`，文档状态置为 `Closed`，正式改判 **`准予合入 / 按计划推进`**。
