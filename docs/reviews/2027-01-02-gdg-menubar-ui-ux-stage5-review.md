---
title: "Gemini Dev Gateway (GDGMenuBar v0.8.0) 交互式界面 阶段5专家评审与演进报告"
date: "2027-01-02"
stage: "阶段5"
tier: "L3"
mode: "变更分层审查"
target_ref: "main@c8ad78f (v0.8.0, macos/GDGMenuBar 5,946 LOC)"
verdict: "带病运行，下迭代必须优先清债（P0 治理项）"
counts: { p0: 3, p1: 4, p2: 4, deferred: 3 }
previous_review: "docs/reviews/2027-01-02-gdg-step-budget-and-async-handoff-stage3-review.md"
status: "Closed"
---

### 门禁自检回执
- `[N/A-文档或复盘阶段]` **Diff 100% 对账**：阶段 5 上线复盘与交互界面演进评审，基于已发布基线 `main@c8ad78f`（`v0.8.0`），当前工作区无代码变更 Diff（`0/0`）｜未解释夹带：无
- `[PASS]` **4 类熔断反证**：安全权限（命中：高并发后台任务下 Kill Switch 被溢出裁切、`connected` 态 `persist_error` / `lastError` 静默吞错、`HARD_DENY` 未读告警角标 `unreadAlertCount` 未接线成死代码） / 不可逆数据配置（命中：工作区/预设包/客户端 JSON 写入反馈、菜单栏退出按钮与守护进程存活语义混淆） / 资金账务（未触及：本地 macOS 研发策略网关，未激活财务专项） / 并发契约（命中：`AuditSearchTabView` 逐字无防抖并发查询乱序、`BGJobDTO`/控制面 `/v1/status` 缺失 v0.8.0 配置与 `missing_bins` 透出） → 最终定级：**L3**
- `[N/A-L1白名单或阶段1或5]` **架构三核心核验**：阶段 5 复盘评审（已附带检查 `GDGMenuBar` 视图/状态边界与 `/v1/status` 契约，识别 `PopoverView.swift` 膨胀至 1,154 行及多处 `GatewayStore` 已发布属性未被视图消费的状态脱节）
- `[PASS]` **源码实读锚点**：`macos/GDGMenuBar/Sources/GDGMenuBar/GDGMenuBarApp.swift:1-38`、`Views/PopoverView.swift:1-1154`、`GatewayStore.swift:1-815`、`L10n.swift:1-276`、`MenuBarIconRenderer.swift:1-84`、`NotificationManager.swift:1-68`、`Views/PopoverWindowSizer.swift:1-112`、`GDGMenuBarCore/PopoverLayoutMetrics.swift:1-72`、`Views/SettingsWindowView.swift:1-74`、`Views/ClientsTabView.swift:1-322`、`Views/AuditSearchTabView.swift:1-157`、`Views/ProfilesTabView.swift:1-131`、`Views/WorkspacesTabView.swift:1-317`、`Views/EventRowView.swift:1-223`、`internal/control/server.go:160-250`
- `[N/A-文档或复盘阶段]` **测试实跑与防作弊**：阶段 5 复盘评审无新代码变更；承接 `v0.8.0` 刚通过的 `swift test`（16/16 全绿）、`swift build -c release` 与 GitHub Actions `CI`/`Release` 双绿基线

---

# Gemini Dev Gateway (`GDGMenuBar v0.8.0`) 交互式界面 阶段 5 专家评审与演进报告

## 零、评审基线与分组配置

- **评审元信息**：
  - **日期**：2027-01-02
  - **评审分级**：`L3`（触发安全权限、不可逆数据/配置交互、并发与控制面契约 3 类熔断红线）
  - **评审模式**：`变更分层审查`（存量交互式界面全景复盘与下一迭代演进评估）
  - **评审阶段**：`阶段 5`（上线复盘、体验暗伤排查与演进评估 / Post-Launch Retro）
  - **评审对象**：`Gemini Dev Gateway.app` 交互式界面全量源码（`macos/GDGMenuBar/Sources/` 共 22 个 Swift 文件 / 5,946 行，联动 `internal/control/server.go` UDS 控制面，基线 `v0.8.0` / `main@c8ad78f`）
  - **体量校准**：`个人/开源工具`（原生 SwiftUI 菜单栏 + 轻量独立设置窗口，零外部依赖；严禁膨胀为重型 IDE / 终端 / 监控大盘）
  - **财务领域专项加审模块**：未涉及资金、账务或财税逻辑，**未激活**

- **已核实事实 vs. 缺失观测项**：
  - **已核实事实（100% 来自源码实读）**：
    1. `GDGMenuBar` 已具备成熟骨架：顶边锚定自适应 Popover（`392pt`）、4 档模式卡 + 定时恢复、零 YAML 工作区管理、4 Tab 独立设置窗口（技术栈预设 / 工作区与安全 / 客户端接入 / 审计检索）、原生自动更新引擎及 v0.8.0 `Service`/`Task` 胶囊展示。
    2. 全量逐行下钻发现 **3 处真实存在于线上 v0.8.0 的高危 UI/安全交互缺陷（P0）**：高并发后台任务下 Popover 溢出裁切 Kill Switch；在线态错误 `store.lastError`（含模式/Kill Switch 持久化失败）被 100% 静默吞掉；`HARD_DENY` 未读告警计数 `unreadAlertCount` 未接至菜单栏图标成死代码。
    3. 全量下钻同时发现 **4 组高杠杆体验/能力断层（P1）**：v0.8.0 新增的软等待阈值/`max_detached_tasks`/`missing_bins` 在 GUI 不可见也不可配；后台任务日志抽屉打开后不自动刷新且不显示所属目录/`job_id`；`AuditSearchTabView` 逐键无防抖乱序竞态且 `ProfilesTabView`/`WorkspacesTabView` 标签布局缺失流式折行；桌面通知硬编码纯英文且退出按钮语义易误解。
  - **缺失线上观测项（阶段 5 诚实披露）**：
    - 尚无外部用户的真实点击热力/留存埋点（本项目零遥测），所有诊断严格基于真实源码路径、窗口几何数学与用户已知真实使用场景（13–14 寸 MacBook + Gemini for Mac + v0.8.0 最多 13 个并发后台任务）。

- **参会专家名单（7 席，不含主持人）**：
  - **资深产品与体验专家（领衔）**：聚焦信息层级、高频交互摩擦、心智模型消歧与反功能堆砌。
  - **平台底层与端侧分发专家（领衔）**：聚焦 macOS `MenuBarExtra` 窗口几何、`NSWindow`/`Layout` 协议、无障碍与通知权限降级。
  - **资深解决方案架构师（领衔）**：聚焦 `GDGMenuBar` ↔ UDS 控制面契约、模块拆分（1,154 行 `PopoverView`）与演进性价比。
  - **资深安全工程师**：死守 Kill Switch 可达性、`persist_error` 显性告警、`HARD_DENY` 不可遗漏与配置写回安全边界。
  - **资深研发与性能专家**：核查异步竞态、内存缓存清理、轮询负载与 SwiftUI 重绘开销。
  - **资深 QA / 边界测试专家**：审视极端任务数、中文 IME 输入、窄屏裁剪、离线态与 Picker 边界态。
  - **AI 系统与评测专家（特邀）**：聚焦 v0.8.0 软等待/缺失工具/重绑 Schema 对 Agent 协同效率的端侧反馈闭环。

---

## 一、架构三核心与定向源码下钻核查

### 1. 端侧界面骨架与状态流转核验（阶段 5 专项补充）

- **状态与视图脱节（Dead `@Published` Properties）**：`GatewayStore` 维护了 `unreadAlertCount`（`GatewayStore.swift:222`）、`isLoadingAudit`（`GatewayStore.swift:219`）与在线态 `lastError`（`GatewayStore.swift:479,746,775`），但在对应视图层均未消费或仅在离线分支消费，导致“后端/Store 做了防错，用户眼睛完全看不到”。
- **视图单体回潮**：v0.6.0 曾将 `GDGMenuBarApp.swift` 拆分，但迭代至 v0.8.0 后 `PopoverView.swift` 再次膨胀至 **1,154 行**（占全部端侧代码近 20%），且 `BGJobDTO` 仍留在可执行目标中无法被 `GDGMenuBarCoreTests` 直接复用。
- **控制面与端侧能力错配**：v0.8.0 后端新增的 `client_sync_wait_sec`、`max_detached_tasks`、`missing_bins` 仅对 MCP `gateway_status` 透出，UDS `/v1/status`（`internal/control/server.go:208-235`）尚未透传，导致 GUI 无法自省缺失工具或可视化调整并发/软等待参数。

### 2. 高危锚点定向源码下钻清单

| 源码锚点 | 实读核验结论 | 对应分级 |
| :--- | :--- | :--- |
| `Views/PopoverView.swift:92-130,694-825` & `GDGMenuBarCore/PopoverLayoutMetrics.swift:31-36` | 根 `VStack` 带 `.fixedSize(horizontal: false, vertical: true)` 且无 `ScrollView`，`backgroundJobsSection` 亦无滚动上限。v0.8.0 最多同时存在 `5 service + 8 task = 13` 个活跃任务，叠加横幅与展开日志后总高远超 13–14 寸屏 `visibleHeight - 48pt`，`window.contentMaxSize` 硬截断后**底部 Kill Switch 与 Footer 被直接裁出屏幕不可点击** | **P0-1** |
| `Views/PopoverView.swift:98-103,354-365` & `GatewayStore.swift:479-490,745-780` | `store.lastError` **仅在 `!store.connected` 的 `offlineSection` 中渲染**。在线态下 `setMode` / `killAllAndLock` 写 `policy.yaml` 失败（`persist_error`）、`stopJob` 失败或 `toggleLoginItem` 失败写入 `store.lastError` 后**界面零提示，100% 静默吞错** | **P0-2** |
| `GatewayStore.swift:222,250,381-383` & `GDGMenuBarApp.swift:25-28` & `MenuBarIconRenderer.swift:8` | `unreadAlertCount` 在 Popover 关闭时收到 `HARD_DENY` 会自增，作为通知权限关闭时的降级告警角标；但 `GDGMenuBarApp` 调 `MenuBarIconRenderer.icon(connected:mode:)` **从未传入 `unreadAlertCount`**，整套降级角标逻辑形同虚设 | **P0-3** |
| `internal/control/server.go:208-235` & `Views/ProfilesTabView.swift:89-97` & `Views/WorkspacesTabView.swift:12-160` | v0.8.0 的 `client_sync_wait_sec`、`max_detached_tasks`、`missing_bins` 均未透传至 UDS `/v1/status`；用户无法在预设包卡片看到哪些白名单命令在宿主机缺失，也无法在设置窗口查看或调整 `gemini-mac` 软等待与任务池上限 | **P1-1** |
| `Views/PopoverView.swift:59,703-815` & `GatewayStore.swift:339-341,691-708` | 1) 展开日志抽屉仅点击时调一次 `fetchBGLogs`，2.5s 轮询期间**不会自动刷新**运行中日志；2) `bgLogsByID`/`bgPreviewURLsByID` 在任务自然退出后从不清理；3) `expandedJobLogHeight` 跨任务共享不重置；4) 卡片缺少 `cwd` 目录名与 `job_id` 复制按钮 | **P1-2** |
| `Views/AuditSearchTabView.swift:15-24,127-134` & `GatewayStore.swift:219,662-688` & `Views/ProfilesTabView.swift:89-97` & `Views/WorkspacesTabView.swift:302-316` | 1) `AuditSearchTabView` 对 `query` 每次按键立刻发无防抖、无取消、无序号校验的 UDS 请求，中文输入法组合或快打时旧响应会覆盖新结果，且 `isLoadingAudit` 未渲染；2) `ProfilesTabView` 二进制标签用单行 `HStack` 会横向溢出；3) `WorkspacesTabView` `FlowTagList` 实为竖排 `VStack`，20+ 路径拉出冗长单列 | **P1-3** |
| `NotificationManager.swift:37-65` & `Views/PopoverView.swift:49,806,975-985,1009` & `Views/ClientsTabView.swift:92-192` | 1) 桌面通知硬编码纯英文，无视 `gdg.language` 中文设置；2) 底栏电源按钮 `⌘Q` 直接退出 UI 但守护进程继续运行，缺少语义说明易致误以为“已停服”；3) `mcpBannerDismissed` 未持久化，关闭弹窗即复位；4) 日志/菜单复制缺少“已复制”轻提示；5) `ClientsTabView` 缺少 v0.8.0 升级重绑 Schema 引导提示 | **P1-4** |
| `Views/EventRowView.swift:23,121-155` & `Views/SettingsWindowView.swift:12-65` | 1) 耗时显示 `24800ms` 而非 `24.8s`；2) Popover 事件无法一键跳至审计检索；3) `EventRow` 用 `.onTapGesture` 且 `WorkspacePill` 删除键仅 `isHovering` 可见，键盘/VoiceOver 不可达；4) `SettingsWindow` 缺 `⌘1`–`⌘4` 切页与离线提示 | **P2-1 / P2-2** |

---

## 二、核心争议交锋实录

### 议题 1：Popover 高度治理——v0.7.1 刚做完顶边锚定自适应，为何 v0.8.0 反而出现了裁切 Kill Switch 的风险？

- **平台底层与端侧分发专家**：`PopoverLayoutMetrics` 把 `activitySection`（220pt）和 `expandedJobLog`（120pt）分别做了夹紧，却唯独漏了 `backgroundJobsSection`。v0.7.1 时代最多 5 个长驻服务，勉强撑得住；但 v0.8.0 引入 `max_detached_tasks: 8`，最多 13 个并发任务全堆在无滚动的 `ForEach` 里，根 `VStack` 会直接飙破 1,000pt，超过 13 寸屏 `visibleHeight - 48pt` 后，被锁死的 `window.contentMaxSize` 直接把下方的 Kill Switch 和 Footer 切掉。
- **资深安全工程师**：**Kill Switch 在最需要它的时刻（大量失控后台任务并发时）反而被挤出屏幕点不到**，这是实打实的安全可用性 P0！必须给 `backgroundJobsSection` 单独套上 `ScrollView` + 自适应夹紧上限（如 `maxBGJobsScrollHeight = 160–200pt`），并把 Kill Switch 固定保留在可见视口内（甚至极端窄屏下给主内容区保底外层可滚、Footer 与 Kill Switch 吸底）。
- **资深产品与体验专家**：赞成给 `backgroundJobsSection` 增加自适应高度 `ScrollView`（默认紧凑贴合、超 3–4 个任务平滑滚动），既零破坏 v0.7.1“无留白”手感，又彻底保住 Kill Switch 100% 永远可达。

> **【主持人收敛结论】**
> 定级 **`P0-1`**：为 `backgroundJobsSection` 补齐基于 `PopoverLayoutMetrics` 的自适应夹紧 `ScrollView`（上限 `~180pt`），并确保极端高度下 Kill Switch 与 Footer 永远不被窗口上限裁切。

### 议题 2：静默吞错与未读角标——在线态 `lastError` 与 `unreadAlertCount` 是否值得列 P0？

- **资深安全工程师**：看看 `GatewayStore.swift:481` 和 `775`：用户拍下 Kill Switch 或切到 `READ_ONLY`，如果 `policy.yaml` 权限异常导致 `persist_error`，`GatewayStore` 辛苦把报错写进了 `self.lastError`，结果 `PopoverView` 只在 `!store.connected` 时显示 `lastError`！用户以为只读模式已落盘持久化，结果下次重启守护进程又弹回 `AUTO_DEV` 或 `TURBO`。
- **资深 QA / 边界测试专家**：`unreadAlertCount` 更离谱：`GatewayStore.swift:381-383` 都写完计数逻辑了，菜单栏图标压根没接。很多开发者日常开着专注模式或关闭系统通知，AI 后台连续撞 `HARD_DENY` 墙时菜单栏图标纹丝不动。
- **资深产品与体验专家**：补一个可关闭的在线态轻量错误条（复用于 `persist_error` / `stopJob` / `loginItem` 失败）和在 `MenuBarIconRenderer` 上加一个 4pt 未读告警角标点（打开 Popover 即清零），改动不到 60 行，直接堵住两处信任漏口。

> **【主持人收敛结论】**
> 全部定级 P0：**`P0-2`**（在线态 `store.lastError` 显性告警条，可手动关闭，杜绝 `persist_error` 与控制面操作失败静默吞错）与 **`P0-3`**（将 `unreadAlertCount` 接通 `MenuBarIconRenderer` 渲染未读安全告警角标并同步更新 `accessibilityLabel`）。

### 议题 3：v0.8.0 能力可视化——应该在设置窗口里做到哪一步，才能兼顾“好用”与“不膨胀”？

- **AI 系统与评测专家**：v0.8.0 落地了 `client_sync_wait_sec`、`max_detached_tasks` 和 `missing_bins`，但现在只有模型调 `gateway_status` 能看到，人类在设置窗口里完全盲人摸象。特别是 `ProfilesTabView`，用户点开 Python 或 Rust 预设包时，如果能直接标出 `ruff (未安装)` 或灰显未命中 `PATH` 的命令，一眼就能知道为什么命令跑不起来。
- **资深解决方案架构师**：支持在 UDS `/v1/status`（或 `/v1/profiles`）透出 `missing_bins`、`sync_wait_sec`、`client_sync_wait_sec` 与 `max_detached_tasks`。至于配置修改，争议在于：是在设置窗口提供一个精简的「长命令自动转后台」步进器写回 `policy.yaml`，还是只做只读展示？
- **资深产品与体验专家**：用户此前明确说过 `max_detached_tasks: 8` 属于“若遇冲突需按需调整”的参数，而且有些用户想临时关闭 `gemini-mac` 的 15s 自动转后台或调成 12s。提供 2 个标准 `Stepper`/开关（`Gemini for Mac 软等待秒数` + `并发任务池上限`）复用现有 `yaml.v3` 保注释原子写回，既克制又不至于做成一个重型 YAML 编辑器。

> **【主持人收敛结论】**
> 定级 **`P1-1`** 交负责人拍板：推荐 **方案 A**（UDS 透出 `missing_bins` + 限额配置，`ProfilesTabView` 高亮缺失工具，并在 `WorkspacesTabView` 增加极简「软等待与并发」保注释写回控件）；备选 **方案 B**（仅只读展示，修改继续引导打开 `policy.yaml`）。

### 议题 4：交互界面的“高级感”边界——还要不要做规则编辑器、内嵌终端或统计图表？

- **资深解决方案架构师**：坚决否决！GDG 定位是“隐形极客安全阀”，不是迷你 IDE 或监控大盘。现在 5,946 行 Swift 代码能保持 0.15s 编译、零第三方依赖、内存十几 MB，正是靠克制边界换来的。
- **资深产品与体验专家**：真正让界面上一个台阶的，不是再塞 5 个新 Tab，而是把已有 4 个 Tab 和 Popover 的**微交互、反馈确定性与视觉呼吸感**打磨到原生苹果工具的水准：日志抽屉自动刷新 + 显示目录/`job_id`、搜索防抖防乱序 + 加载态、真正的流式标签折行（`FlowLayout`）、双语通知、清晰的退出语义与无障碍键盘流转。

> **【主持人收敛结论】**
> 锁定演进方向：**“清 3 个隐藏 P0 债 + 打通 v0.8.0 可观测性 + 精雕高频微交互”**；规则编辑器、内嵌终端、历史图表大盘全部明确归入 `DEF` 永久拒绝过度设计。

---

## 三、当前阶段专项体检与红线核验表

### 1. 交互维度专项体检总结

| 体验维度 | 当前评分 | 实证亮点 | 核心短板（待改进） |
| :--- | :---: | :--- | :--- |
| **安全可视与急停可达** | 6.5 / 10 | 两步防误触 Kill Switch、4 档语义色、热重载失败红条、`Service`/`Task`/Lane B 区分 | 高并发后台任务可把 Kill Switch 挤出屏幕（`P0-1`）；在线态 `persist_error` 静默吞错（`P0-2`）；`unreadAlertCount` 未接图标（`P0-3`） |
| **v0.8.0 能力对齐度** | 7.0 / 10 | `DaemonBootstrapper` 补齐 `--client gemini-mac`、过滤 `task` 退出通知、展示脱敏摘要 | 缺 `missing_bins` 缺失工具标记、缺软等待/任务池上限可视化、`ClientsTabView` 缺 Schema 重绑引导（`P1-1`/`P1-4`） |
| **任务观测与排障流** | 7.2 / 10 | 内联日志抽屉、loopback 预览直达、手风琴审计详情 + `spill_log` 直达 | 展开日志不自动刷新、缺 `cwd` 与 `job_id` 复制、`bgLogsByID` 无退出清理（`P1-2`）；`duration_ms` 未格式化（`P2-1`） |
| **设置窗口与检索流畅度** | 7.5 / 10 | 4 Tab 结构清晰、客户端配置写入前有完整 Diff 预览与 `.bak` 备份 | 搜索逐键无防抖乱序且无加载态、`Profiles` 标签单行溢出、`Workspaces` 竖排冗长（`P1-3`） |
| **中英一致与无障碍** | 7.0 / 10 | 界面内双语切换即时生效、主弹窗配齐 `⌘1`–`⌘4`/`⌘,`/`⌘R`/`⌘Q` | 系统通知纯英文（`P1-4`）；退出按钮未明示“后台守护进程保持运行”（`P1-4`）；`EventRow`/`WorkspacePill` 键盘/VoiceOver 不可达（`P2-2`） |

### 2. 红线核验表

| 核验维度 | 红线条款 | 核验状态 | 实证依据 |
| :--- | :--- | :--- | :--- |
| 通用高危红线 1 | 安全状态可见性与告警零静默丢弃 | **违背（触发 `P0-2` / `P0-3`）** | 在线态 `persist_error` 写入 `store.lastError` 但从未渲染；`HARD_DENY` 未读告警计数 `unreadAlertCount` 未接至菜单栏图标 |
| 通用高危红线 2 | 急停保护与不可逆操作防误触可达性 | **违背（触发 `P0-1`）** | 6–13 个并发任务场景下 `backgroundJobsSection` 无滚动上限，导致 Kill Switch 被窗口高度上限裁出屏幕 |
| 通用高危红线 3 | 既有发布版本验证与防回归基线 | **通过** | `v0.8.0` 实跑 `swift test` 16/16 全绿且 CI/Release 全通；下轮改造须补充 `PopoverLayoutMetrics` 与搜索/日志核心逻辑单测 |

---

## 四、历史承诺核查

对照 [2026-12-13 阶段 5 产品体验评审](file:///Users/nanhanbeicha/Projects/Gemini-Dev-Gateway/docs/reviews/2026-12-13-gdg-product-ux-stage5-review.md) 与 [2027-01-02 阶段 3 复审报告](file:///Users/nanhanbeicha/Projects/Gemini-Dev-Gateway/docs/reviews/2027-01-02-gdg-step-budget-and-async-handoff-stage3-review.md)：

| 历史项编号 | 原承诺内容 | 当前核查状态 | 实证说明 |
| :--- | :--- | :--- | :--- |
| 2026-12-13 `P2-2` | `HARD_DENY` 原生桌面通知，无权限自动降级菜单栏告警角标 | **未完全兑现（升级为 `P0-3`）** | 桌面通知已上线，但 `unreadAlertCount` 仅自增未接线至 `MenuBarIconRenderer`，无权限降级角标实为死代码 |
| 2026-12-13 `P0-1/P0-2/P1-1..P1-4` | 模式持久化、热重载告警、独立设置窗口、自动更新、客户端向导、`--client gemini-mac` | **已全部落地** | 代码全部就绪（其中 `P0-1` 持久化失败的 `persist_error` 展示因在线态漏渲染衍生 `P0-2`） |
| 2027-01-02 阶段 3 `P2-4` | 将 `BGJobDTO` 下沉至 `GDGMenuBarCore` 消除测试镜像 `WireBGJob` | **待收口（结转本轮 `P2-3`）** | 可与 `PopoverView.swift` 视图拆分一并整理 |

---

## 五、分级裁决清单（含可验证 DoD）

| 编号 | 优先级 | 所属维度 | 定位锚点 | 具体隐患与触发场景 | 建议方案 | 销项验收标准（DoD） | 主责角色 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`P0-1`** | **P0** | 安全可达 / 窗口布局 | `Views/PopoverView.swift:92-130,694-825`<br>`GDGMenuBarCore/PopoverLayoutMetrics.swift:6-36` | v0.8.0 支持最多 `5 service + 8 task = 13` 并发后台任务，`backgroundJobsSection` 无滚动上限，超出屏幕高度后被 `window.contentMaxSize` 截断，**Kill Switch 与底栏被裁出屏幕无法点击** | 1) 在 `PopoverLayoutMetrics` 新增 `maxBGJobsScrollHeight`（如 `180pt`）并给 `backgroundJobsSection` 列表套自适应夹紧 `ScrollView`；2) 极端矮屏时保底让中部主体可滚动、Kill Switch 与 Footer 始终固定可见 | 1) 新增 `GDGMenuBarCoreTests` 覆盖 13 个任务下的高度计算边界；2) 模拟 10 个任务 + 告警横幅在 13 寸分辨率（900pt 高）下 Kill Switch 与 Footer 100% 可见可点 | 平台底层与端侧分发专家 |
| **`P0-2`** | **P0** | 安全可观测 / 错误不静默 | `Views/PopoverView.swift:98-103,354-365`<br>`GatewayStore.swift:479-490,745-780` | `store.lastError` 仅在离线态渲染；在线态下 `setMode`/`killAllAndLock` 的 `persist_error`、`stopJob` 或 `toggleLoginItem` 失败被 100% 静默吞掉，用户误以为安全模式已持久化或任务已停止 | 在 `PopoverView` 顶部（`store.connected` 分支）新增可关闭的紧凑内联告警条展示非空 `store.lastError`（带关闭按钮与“打开 `policy.yaml`”快捷入口若为持久化失败） | 模拟 `policy.yaml` 只读触发 `POST /v1/mode` 返回 `persist_error` 时，在线态 Popover 立即显式弹出告警条且可手动关闭 | 资深安全工程师 |
| **`P0-3`** | **P0** | 安全告警 / 历史承诺闭环 | `GatewayStore.swift:222,250,381-383`<br>`GDGMenuBarApp.swift:25-28`<br>`MenuBarIconRenderer.swift:8-83` | `unreadAlertCount` 已在 `GatewayStore` 维护但从未传入 `MenuBarIconRenderer`，关闭系统通知或专注模式下后台触发 `HARD_DENY` 零视觉提示（2026-12-13 `P2-2` 落地漏接） | `MenuBarIconRenderer.icon(connected:mode:hasUnreadAlerts:)` 新增未读告警角标（如右上角醒目实心圆点，区别于右下角模式角标）并更新 `accessibilityLabel` 播报未读拦截数；打开 Popover 自动清零 | 实测 Popover 关闭时触发 `HARD_DENY`，菜单栏图标立即出现右上角告警点，点击打开 Popover 后清零 | 资深安全工程师 / 端侧分发 |
| **`P1-1`** | **P1** | v0.8.0 能力闭环 / DX | `internal/control/server.go:208-235`<br>`Views/ProfilesTabView.swift:89-97`<br>`Views/WorkspacesTabView.swift:12-160` | v0.8.0 的 `client_sync_wait_sec`、`max_detached_tasks`、`missing_bins` 仅 MCP 可见，GUI 无法排查缺失工具或按需调优并发/软等待阈值 | **方案 A（推荐）**：UDS `/v1/status` 透出 `missing_bins`、`sync_wait_sec`、`client_sync_wait_sec`、`max_detached_tasks`；`ProfilesTabView` 灰显/标记宿主机未安装的二进制（附提示）；`WorkspacesTabView` 新增极简「长命令自动转后台」区（`gemini-mac` 软等待秒数 + `max_detached_tasks` 步进器，保注释原子写回 `policy.yaml`）。<br>**方案 B**：仅做 UDS 只读透出与 `ProfilesTabView` 缺失工具标记，修改阈值仍引导打开 `policy.yaml` | 按所选方案补齐 Go UDS 单测 + Swift 解码与 UI 联动验证，确保老旧 daemon 滚动兼容 | 资深产品与体验专家 / 架构师 |
| **`P1-2`** | **P1** | 后台任务实时可观测 | `Views/PopoverView.swift:59,703-815`<br>`GatewayStore.swift:339-341,691-708` | 1) 展开的日志抽屉不会随 2.5s 轮询自动刷新；2) 已退出任务残留于 `bgLogsByID`/`bgPreviewURLsByID` 缓慢泄漏；3) `expandedJobLogHeight` 切任务不重置；4) 卡片看不出 `cwd` 项目名且无一键复制 `job_id` | **方案 A（推荐）**：`GatewayStore` 跟踪 `activeLogJobID` 并在 Popover 展开的 2.5s 轮询中自动增量拉取日志；任务退出时同步清理对应 `bgLogsByID`/`bgPreviewURLsByID`；切换 `expandedJobID` 重置高度；任务行副标题补充 `cwd` 末级目录名与悬浮/快捷复制 `job_id`。<br>**方案 B**：保留手动点击刷新日志，仅补 `cwd` 展示、缓存清理与高度重置 | 实测长耗时 `task` 展开日志抽屉后无需手点自动更新输出，任务退出后缓存字典为空、高度无残留 | 资深研发与性能专家 |
| **`P1-3`** | **P1** | 设置窗口性能与布局修复 | `Views/AuditSearchTabView.swift:127-134`<br>`GatewayStore.swift:219,662-688`<br>`Views/ProfilesTabView.swift:89-97`<br>`Views/WorkspacesTabView.swift:302-316` | 1) 审计搜索逐键发无防抖并发 UDS 请求，中文 IME 组合/快打易乱序覆盖且未渲染 `isLoadingAudit`；2) `ProfilesTabView` 命令胶囊用单行 `HStack` 易横向截断；3) `WorkspacesTabView` `FlowTagList` 实为竖排 `VStack`，20+ 路径占满整屏 | **方案 A（推荐）**：`AuditSearchTabView` 增加 250ms 防抖 Task + `auditQuerySeq` 防旧响应覆盖 + 顶部紧凑加载指示器；用 macOS 13+ 原生 SwiftUI `Layout` 实现真正的 `WrappingFlowLayout` 同步修复 `ProfilesTabView` 与 `WorkspacesTabView`。<br>**方案 B**：仅修复搜索防抖、序号防乱序与加载态，标签布局维持现状 | 1) 快速连续输入与中文拼音输入无乱序回跳；2) `readonly_cli` 10+ 命令胶囊与 20+ `hard_deny_paths` 在 `660pt` 宽设置窗口内整齐流式折行零截断 | 平台底层与端侧分发专家 |
| **`P1-4`** | **P1** | 交互反馈与心智消歧 | `NotificationManager.swift:37-65`<br>`Views/PopoverView.swift:49,806,975-985,1009`<br>`Views/ClientsTabView.swift:92-192` | 1) 桌面通知纯英文无视中文界面设置；2) 底栏电源按钮 `⌘Q` 未说明“后台守护进程保持运行”，易误解为停服；3) `mcpBannerDismissed` 重开弹窗即复位；4) 复制日志/菜单命令无轻提示反馈；5) `ClientsTabView` 缺 v0.8.0 重绑刷新 Schema 提示 | **方案 A（推荐）**：统一在本轮 UI 打磨中一次性收口上述 5 项微交互（通知读取 `gdg.language` 走 `L10n`；电源按钮 Tooltip 改为“退出菜单栏（后台网关保持运行）”；`mcpBannerDismissed` 改 `@AppStorage`；统一顶部/行内“已复制”轻反馈；Gemini 卡片补充升级刷新 Schema 提示）。<br>**方案 B**：仅修双语通知与退出提示语义，其余 3 项延后 | 切中文/英文分别验证桌面通知文案、持久化关闭横幅、复制提示与退出按钮 Tooltip 清晰无歧义 | 资深产品与体验专家 |
| **`P2-1`** | **P2** | 排障效率 | `Views/EventRowView.swift:121-155`<br>`Views/PopoverView.swift:906-940` | 耗时大于 1 秒仍显示 `24800ms` 不够直观；Popover 仅看最近 15 条，无法从某条告警直接跳到 `Settings → 审计检索` 追溯同类记录 | 耗时 `>= 1000ms` 格式化为 `24.8s`（`>= 60s` 为 `1m 12s`）；展开事件详情增加“在审计中检索”按钮跳转 `SettingsWindow` `audit` Tab 并预填关键词 | 抽离纯格式化函数单测覆盖；点击一键带参跳转审计 Tab | 资深产品与体验专家 |
| **`P2-2`** | **P2** | 无障碍与键盘流 | `Views/EventRowView.swift:23,141`<br>`Views/SettingsWindowView.swift:12-65`<br>`Views/AuditSearchTabView.swift:15-24` | `EventRow` 用 `.onTapGesture` 且 `WorkspacePill` 删除键仅 `isHovering` 可见，键盘/VoiceOver 不可达；`SettingsWindow` 缺 `⌘1`–`⌘4` 切 Tab 与离线恢复横幅；`knownClients` 在 0 命中时丢失当前选中 `clientFilter` | 改用语义 `Button` + 右键菜单；`SettingsWindow` 补 `⌘1`–`⌘4` 快捷键与离线重连提示条；`knownClients` 始终并入当前 `clientFilter` | 全键盘 Tab + VoiceOver 可展开事件与移除工作区；0 命中筛选无 Picker 控制台告警 | 平台底层与端侧分发专家 |
| **`P2-3`** | **P2** | 端侧代码健康度 | `Views/PopoverView.swift`（1,154 行）<br>`GatewayStore.swift:91-114` | `PopoverView.swift` 再次膨胀超千行；`BGJobDTO` 滞留可执行 Target 导致 `GDGMenuBarCoreTests` 只能测镜像 `WireBGJob`（承接阶段 3 `P2-4`） | 将 `PopoverView` 按区块拆分为独立小视图，并将 `BGJobDTO` 下沉至 `GDGMenuBarCore` 供测试直接解码 | `PopoverView.swift` 降至 `< 400` 行；`swift test` 直接解码真实 `BGJobDTO` | 资深解决方案架构师 |
| **`P2-4`** | **P2** | 实时感微调 | `Views/PopoverView.swift:415-425`<br>`MenuBarIconRenderer.swift:8-83` | 定时恢复倒计时依赖 2.5s 轮询被动刷新；后台存在活跃 `task` 时菜单栏图标无微弱运行态感知 | 倒计时改用 `TimelineView(.periodic(from: .now, by: 15))` 轻量刷新；评估在图标顶部/左侧叠加极克制运行态微点（仅不与模式/告警角标冲突时启用） | 倒计时稳定刷新且后台空闲态零额外 CPU 唤醒 | 资深研发与性能专家 |
| **`DEF-1`** | **DEF** | 反过度设计 | `policy.yaml` 策略编辑 | 是否新增全功能可视化 YAML / 正则 / AST 规则编辑器 | 否决：偏离轻量工具定位且增加配置损坏面，复杂定制继续通过 `Open policy.yaml` + 热重载告警闭环 | 暂缓，保持预设包 + 最小开关边界 | 资深解决方案架构师 |
| **`DEF-2`** | **DEF** | 反过度设计 | 后台任务交互 | 是否在菜单栏内置交互式 PTY / 终端模拟器 | 否决：GDG 是策略网关与观察哨，非终端替代品，只读日志抽屉 + 预览链接即最优甜点 | 暂缓 | 资深产品与体验专家 |
| **`DEF-3`** | **DEF** | 反过度设计 | 审计统计大盘 | 是否引入多日趋势图与 SQLite 历史指标仓库 | 否决：200 条内存检索 + `audit.jsonl` 已满足个人/小团队排障，避免无谓存储与内存膨胀 | 暂缓 | 资深解决方案架构师 |

---

## 六、P1 拍板区与最终准入裁决

### 最终准入裁决
**`带病运行，下迭代必须优先清债（P0 治理项）`**

**核心事实依据（≤3 句）**：
1. `GDGMenuBar v0.8.0` 整体架构清爽、功能完备且 16 项单测全绿，但全量实读发现 3 处隐藏 P0 安全可用性债务：v0.8.0 最多 13 个并发任务可把无滚动限制的 `backgroundJobsSection` 撑出屏幕进而裁切 Kill Switch（`P0-1`）；在线态 `store.lastError`（含模式/Kill Switch `persist_error`）从未渲染导致静默吞错（`P0-2`）；`unreadAlertCount` 未接至菜单栏图标导致无通知权限时的 `HARD_DENY` 降级告警失效（`P0-3`）。
2. 同时存在 4 组直接拉高日常使用感的高杠杆演进项：`v0.8.0` 软等待/`missing_bins` GUI 闭环（`P1-1`）、日志抽屉自动刷新与 `cwd`/`job_id` 补齐（`P1-2`）、审计搜索防抖防乱序与真正流式折行（`P1-3`）、以及双语通知与退出语义消歧（`P1-4`）。
3. 建议在 **`v0.8.1`（或 `v0.9.0` UI 精修版）** 中优先清零 `P0-1`～`P0-3` 并按负责人拍板方案落地 `P1-1`～`P1-4`，坚决不做 `DEF-1`～`DEF-3` 重型膨胀功能。

### P1 拍板区（已由负责人全部确认推荐方案 A）

- **`P1-1`：v0.8.0 能力（`missing_bins` / 软等待 / 任务池上限）GUI 闭环深度**
  - [x] **方案 A（推荐）**：UDS 透出 `missing_bins` 与限额配置，`ProfilesTabView` 标记缺失工具，并在设置窗口提供「软等待秒数 + 并发任务池上限」保注释原子写回控件
  - [ ] **方案 B**：仅做只读展示与缺失工具标记，修改参数仍引导打开 `policy.yaml`
- **`P1-2`：后台任务卡片与日志抽屉实时性**
  - [x] **方案 A（推荐）**：展开日志抽屉后随 2.5s 轮询自动刷新，退出自动清理缓存、重置高度，并补充 `cwd` 目录名与一键复制 `job_id`
  - [ ] **方案 B**：保持手动刷新日志，仅补 `cwd` 展示、退出缓存清理与高度重置
- **`P1-3`：设置窗口搜索竞态与标签流式布局**
  - [x] **方案 A（推荐）**：250ms 防抖 + 序号防乱序 + 加载指示器 + SwiftUI 原生 `Layout` 流式折行修复 `ProfilesTabView` 与 `WorkspacesTabView`
  - [ ] **方案 B**：仅修搜索防抖/防乱序与加载态，标签布局维持现状
- **`P1-4`：双语通知、退出语义与微交互一揽子打磨**
  - [x] **方案 A（推荐）**：本轮一次性收口全部 5 项（双语通知、退出按钮明示守护进程继续运行、`@AppStorage` 持久化横幅关闭、复制轻反馈、Gemini 重绑提示）
  - [ ] **方案 B**：仅修双语通知与退出语义，其余 3 项延后

### 致命盲区追问（≤5 项）

1. **发版节奏偏好**：上述 UI 清债与打磨倾向作为一个紧凑的 **`v0.8.1`（专注 P0 + P1 修复，不改后端大契约）** 快速发布，还是直接打包为 **`v0.9.0`**（含 `P1-1` 写回控制面扩展与 `P2-1`～`P2-3` 架构拆分）？
2. **退出按钮预期行为**：你点击底栏电源图标（`⌘Q`）时，真实心理预期是 **“仅退出菜单栏 UI，让 `gdg` 守护进程继续在后台服务 AI 客户端”**（只需澄清文案），还是希望提供 **“仅退出 UI / 退出并停止守护进程”** 两个选项？

---

## 七、整改追踪与复审记录

### 1. 整改项追踪表

| 编号 | 级别 | 整改概要 | 状态 | 责任人 | 复审实证记录 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `P0-1` | P0 | `backgroundJobsSection` 增加自适应夹紧 `ScrollView` 并确保极端高度下 Kill Switch/Footer 永不裁切 + 边界单测 | `Verified` | 端侧分发 | 经 [阶段 3 复审](file:///Users/nanhanbeicha/Projects/Gemini-Dev-Gateway/docs/reviews/2027-01-02-gdg-menubar-ui-ux-stage3-review.md) `P0-3` 实读与 `840pt+2`/`710pt+3`/`680pt+4` 单测实证闭环 |
| `P0-2` | P0 | 在线态显性渲染可关闭 `store.actionError` 告警条（覆盖 `persist_error`/`stopJob`/`loginItem` 失败） | `Verified` | 安全 / 端侧 | 经阶段 3 复审 `P0-1` 实读 `GatewayErrorState` 物理拆分与 `testGatewayErrorStatePreservesOnlineActionErrorAcrossRefreshes` 实证闭环 |
| `P0-3` | P0 | 将 `unreadAlertCount` 接线至 `MenuBarIconRenderer` 渲染未读 `HARD_DENY` 角标并更新无障碍播报 | `Verified` | 安全 / 端侧 | 阶段 3 评审实读确认 `MenuBarIconRenderer.swift` 与 `GDGMenuBarApp.swift` 闭环完整 |
| `P1-1` | P1 | 方案 A：UDS 透出 `missing_bins` 与软等待/任务池上限 + `POST /v1/limits` 保注释写回 + GUI 展示/配置 | `Verified` | 产品 / 架构 | 经阶段 3 复审 `P1-1`/`P1-2` 实读与 Go `-race`（假 `~/.cargo/bin/cargo` + `400`/`500`）单测实证闭环 |
| `P1-2` | P1 | 方案 A：日志抽屉自动刷新、缓存清理、高度重置 + 任务卡片 `cwd`/`job_id` | `Verified` | 研发与性能 | 经阶段 3 复审 `P0-2` 实读 `BGLogSelectionState` 与 `testBGLogSelectionReconcilesExitedJobsAndRejectsStaleFetches` 实证闭环 |
| `P1-3` | P1 | 方案 A：审计搜索 250ms 防抖/防乱序/加载态 + SwiftUI `WrappingFlowLayout` | `Verified` | 端侧分发 | 经阶段 3 复审 `P1-3`/`P2-2` 实读超宽夹紧与深链去重查询实证闭环 |
| `P1-4` | P1 | 方案 A：双语通知、退出语义消歧、`@AppStorage` 横幅、复制反馈、Schema 刷新提示 | `Verified` | 产品体验 | 阶段 3 评审实读确认 5 项微交互全部落地 |
| `P2-1..4` | P2 | 耗时格式化、一键跳转审计、无障碍按钮与右键菜单、`Settings` `⌘1`–`⌘4`、拆薄 `PopoverView.swift` 至 `< 400` 行、`BGJobDTO` 下沉、`TimelineView` 倒计时 | `Verified` | 全端 | 经阶段 3 复审确认 `PopoverView.swift` = `354` 行（`< 400`）及 21/21 Swift 单测全绿闭环 |

### 2. 复审记录

- **2027-01-02 18:31 首轮整改落地**：完成全部阶段 5 `P0-1..3`、`P1-1..4`（方案 A）与 `P2-1..4` 初版实现。
- **2027-01-02 阶段 3 L3 验收复核与二轮补强**：阶段 3 评审纠正了本表过早标注 `Verified` 的流程偏离，并针对检出的 `P0-1..3`、`P1-1..3`（方案 A）及 `P2-1..4`（含 `PopoverView.swift < 400` 行拆薄）完成二轮代码整改与补测。
- **2027-01-02 阶段 3 全方位复审销项关闭（ReReview）**：阶段 3 复审全项核验通过（`P0=0, P1=0, P2=0`，Go 7/7 `-race` + Swift 21/21 + Release 构建全绿），本报告全部治理项正式销项为 `Verified` 并置 `status: Closed`。
