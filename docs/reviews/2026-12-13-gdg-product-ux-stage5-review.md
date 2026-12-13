---
title: "Gemini Dev Gateway (GDG) 阶段5 产品体验与演进专家评审报告"
date: "2026-12-13"
stage: "阶段5"
mode: "标准全量评审"
target_ref: "main@d61e52e (v0.5.0+ Unreleased)"
verdict: "健康达标，转入常规迭代"
counts: { p0: 2, p1: 4, p2: 4, deferred: 3 }
previous_review: "docs/V050_REMEDIATION_PLAN.md"
status: "Open"
---

# Gemini Dev Gateway (GDG) 阶段 5 专家评审报告：使用感、实用感与产品演进深度复盘

## 0. 评审基线与组局清单

- **评审元信息**：
  - **日期**：2026-12-13
  - **评审模式**：`标准全量评审`（阶段 5：上线复盘与演进评审 / Post-Launch & Evolution Retro）
  - **评审对象**：`Gemini Dev Gateway (GDG)` 全仓库（分支 `main`，最新提交 `d61e52e`，处于 `v0.5.0` 完成并叠加 `Unreleased` 原生本地 MCP 适配后节点）
  - **项目体量校准**：`个人/开源工具`（单二进制 Go 守护进程 + 原生 SwiftUI macOS 菜单栏伴侣应用，零云端依赖、单人/小规模维护；严禁引入重型分布式架构或高维护成本前端框架）
  - **专项模块状态**：不涉及资金、账务、凭证或财税业务，**未激活【财务领域专项加审模块】**
- **材料来源与事实基线**：
  - **已核实事实**：
    1. 网关提供 8 个正交 MCP 工具（`gateway_status`、`dev_exec`、`dev_shell_safe`、`dev_git`、`dev_fs_edit`、`dev_bg`、`elevated_exec`、`elevated_git_remote`），按 Lane A/B 拆分，支持 Streamable HTTP（`127.0.0.1:8770/mcp`）与 `gdg proxy-stdio` 桥接（`internal/mcpserver/server.go`、`cmd/gdg/main.go`）。
    2. `dev_fs_edit` 当前仅支持全量 `read`（上限 1 MB，无行号/分段读取）、全量 `write` 与单处唯一匹配 `patch`（`internal/runner/fs.go`）。
    3. 菜单栏应用仅提供固定 `392pt` 宽度的 `MenuBarExtra(.window)` Popover（`macos/GDGMenuBar/Sources/GDGMenuBar/GDGMenuBarApp.swift`），具备模式切换、工作区增删、后台日志抽屉与最近 15 条审计流，但**无独立设置/策略管理窗口**，也不提供工具白名单可视化配置、热重载错误 UI 提示或原生系统通知。
    4. `policy.yaml` 支持 `fsnotify` 热重载，但解析失败仅写后台日志（`internal/config/policy.go:349`），且 `SetMode` 仅驻留内存（`overrideMode`），守护进程重启后模式会回落为磁盘值。
    5. 首次接入仍需用户手动处理两道外部硬墙：未公证应用触发 Gatekeeper `xattr` 拦截；Gemini for Mac `1.153.4+` 要求用户手动在客户端界面内完成本地 MCP 注册，且与 `~/.gemini/config/mcp_config.json` 存在同名 ID 覆盖冲突风险（`README.md`、`DaemonBootstrapper.swift`）。
- **参会专家名单（7 席，含 2 位动态特邀）**：
  - **资深产品与体验专家（领衔）**：聚焦“使用感、实用感”、产品定位边界、防过度设计与全链路用户摩擦。
  - **资深解决方案架构师（领衔）**：聚焦“全能产品”的架构边界、配置面与控制面演进、单 Popover 扩展天花板。
  - **AI 系统与评测专家（特邀·联合领衔）**：填补“AI Agent 实际调用 GDG 工具的 Token 效率、报错自愈率、上下文截断与多客户端协同”盲区。
  - **平台底层与端侧分发专家（特邀）**：填补“macOS Gatekeeper/公证、原生自更新、Seatbelt 沙盒、原生通知与桌面交互范式”盲区。
  - **资深研发与性能专家**：评估新能力的实现复杂度、工具链覆盖与运行态稳定性。
  - **资深安全工程师**：死守确定性安全内核红线，防止“为了好用而打穿安全边界”。
  - **资深 QA / 边界测试专家**：审视极端配置错误、多客户端并发、版本升级与验收门禁缺口。

---

## 一、核心争议交锋实录

### 议题 1：“全能产品”的定位陷阱——GDG 应该做“全能 AI 开发控制台”还是“隐形极客安全阀”？

- **资深产品与体验专家**：GDG 最危险的演进方向，是为了追求“全能”把自己做成半吊子 IDE、进程管理器或重型监控大盘。用户装 GDG 的核心诉求极其纯粹——**常规研发零弹窗、高危操作绝对拦得住、失控一键刹停**。所谓“全能”，绝不是功能堆砌，而是**跨客户端（Gemini / Cursor / Claude / Antigravity / CLI）、跨语言栈、全研发动线（读→改→测→启服务→提交→排障）零断层覆盖**。
- **资深解决方案架构师**：v0.5.0 的 `proxy-stdio` 已经拿到了最稀缺的生态位：**本机所有 AI 编程客户端的统一执行与策略中枢（Unified Local Execution & Policy Bus）**。只要把“一处配置，全本机 AI 客户端共用同一套策略、后台任务、审计流与 Kill Switch”做透，产品价值就不再被单一宿主客户端卡脖子。
- **AI 系统与评测专家**：当前版本偏重“防 AI 干坏事”，却忽略了**“让 AI 高效干好事”**：`dev_fs_edit` 无法分段带行号读大文件、不支持批量原子补丁，拦截报错不提示合法子命令，持续消耗用户 Token 和耐心。

> **【主持人收敛结论】**
> 锁定产品定位为 **“跨 AI 客户端、跨语言栈的本地研发安全执行中枢”**；坚决拒绝向 IDE/重型监控台膨胀，以“使用感降摩擦 + 实用感补断点 + 安全感零妥协”为演进铁三角。

### 议题 2：“实用感”断层——8 个 MCP 工具与策略体系在真实日常编码中哪里最卡手？

- **AI 系统与评测专家**：`dev_fs_edit` 缺少 `start_line`/`end_line` 分段读（>1 MB 硬拒绝且无行号）与批量原子 `edits`；命令被拦时缺少合法子命令提示（`allowed_hint`）；默认模板缺少 Python（`ruff`/`mypy`/`pytest`/`uv`）及扩展只读排查命令（`tree`/`stat`/`file`/`diff`）；`dev_bg` 缺少本地监听端口预览直达。
- **资深安全工程师**：**严禁把 `python3`/`make`/`uv run` 等任意代码执行入口塞进默认 `auto_allow`**。
- **资深产品与体验专家**：通过独立设置窗口提供**「技术栈预设包（Stack Profiles）」**图形化开关，保持 `policy.yaml` 最小默认集的同时，让用户按需一键勾选主流语言栈安全子命令集合并经 UDS 保注释原子写回。

> **【主持人收敛结论】**
> 升级 `dev_fs_edit`（分段带行号读 + 原子多处 `edits`）与拦截 `allowed_hint` 提示；语言生态扩展一律通过图形化“技术栈预设包”按需启用，绝不扩大默认攻击面。

### 议题 3：“使用感”与死墙——哪些“不能提升”，不能提升的怎么办？

- **平台底层与端侧分发专家**：存在 4 堵无法凭空消灭的物理/生态/安全死墙：
  1. 未公证 DMG 的 macOS Gatekeeper 拦截；
  2. Gemini for Mac `1.153.4+` 私有本地 MCP 注册与审批卡控制；
  3. 安全红线禁止“一键永久加白任意被拦命令”；
  4. 单 `392pt` Popover 失焦即关、承载力见顶。
- **资深产品与体验专家 & 端侧分发专家**：采用“降维绕过 + 摩擦转移 + 安全替代”化解 80% 痛感：
  1. **破 Gatekeeper & 手动更新**：参考同作者 `MacAppCleaner` 的成熟方案，采用 **纯原生零依赖应用内自动更新引擎（GitHub Releases + 强制 SHA-256 + 双轨验签 + 位置参数原子替换回滚）+ `install.sh` 一键终端安装脚本**（暂不引入 Homebrew Tap Cask），新 App 重启后复用既有 `DaemonBootstrapper` SHA-256 收敛机制自动平滑切换守护进程与 `~/.local/bin/gdg`。
  2. **破手工接入**：做 3 步多客户端接入向导（标准 JSON 客户端展示 Diff 并备份 `.bak` 后一键写入；Gemini for Mac 提供步进粘贴 + 实时请求脉冲绿勾验证）。
  3. **破“不能一键加白”**：以“技术栈预设包” + “最小安全 YAML 片段复制” + “限时模式自动恢复（15m/30m/1h）”替代。
  4. **破单 Popover 瓶颈**：升级为 **Popover（极速监控/停机）+ 原生独立 `SettingsWindow`（`⌘,`）** 双形态。

> **【主持人收敛结论】**
> 外部死墙与安全红线不硬刚、不妥协，全部转化为原生自更新引擎、`install.sh`、带 Diff 预览的多客户端接入向导、技术栈预设包与 `⌘,` 独立设置窗口。

### 议题 4：v0.5.0 遗留体验暗伤与可观测性缺口

- **资深 QA / 边界测试专家**：发现 4 处隐性缺陷：
  1. `Store.SetMode` / Kill Switch 仅驻留内存 `overrideMode`，重启守护进程后静默恢复磁盘 `AUTO_DEV`（`internal/config/policy.go:205`）；
  2. `policy.yaml` 热重载解析失败仅写日志文件，UI 零提示（`internal/config/policy.go:349`）；
  3. 后台触发 `HARD_DENY` 或 `dev_bg` 异常退出时无主动桌面通知；
  4. 工作区不支持多选目录、重名子目录胶囊无法区分、点击 `×` 删除无撤销。

> **【主持人收敛结论】**
> 第 1、2 项定级 **P0** 立即修复；第 3、4 项纳入 v0.6.0 体验增强包（`P2-1` / `P2-2`）。

---

## 二、当前阶段专项体检与红线核验

| 红线项 | 当前状态 | 核验依据 |
| :--- | :--- | :--- |
| **高危安全缺陷** | `通过` | `CheckHardDenyScript` 绕过封堵、恒定时间鉴权、全字段脱敏与信任边界披露完整。 |
| **不可逆数据/安全态破坏风险** | `存疑（触发 P0-1）` | Kill Switch 触发的 `READ_ONLY` 未持久化到 `policy.yaml`，重启即静默恢复为 `AUTO_DEV`。 |

---

## 三、历史承诺核查（`docs/V050_REMEDIATION_PLAN.md`）

| 历史编号 | 原承诺内容 | 当前状态 | 核验依据 |
| :--- | :--- | :--- | :--- |
| **P0-1 ~ P0-5** | `proxy-stdio`、MCP 接入指标、UTF-8 截断、AST 绕过封堵、幽灵配置收敛 | `已关闭 (Verified)` | 均已在 `bb187df` / `16f4750` 落地并有单测覆盖。 |
| **P1-1 ~ P1-4** | 真循环 `RingBuffer`、`BGManager` 槽位预占、`Runner.Close()`、端侧串行链、`cargo` 模板 | `已关闭 (Verified)` | 均已实现并回归通过。 |
| **发布门禁残留项** | Release 签名验证与多客户端实机勾选归档 | `部分偏离` | 文档末尾 3 项 Checkbox 尚未勾选封板。 |

---

## 四、分级裁决清单

| 编号 | 优先级 | 所属维度 | 定位锚点 | 具体隐患与触发场景 | 建议方案 | 销项验收标准（DoD） | 主责角色 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **P0-1** | **P0** | 安全/可靠性 | `internal/config/policy.go:205`、`internal/control/server.go:292` | `SetMode` / Kill Switch 仅写内存，重启或升级后静默恢复磁盘 `AUTO_DEV`。 | 复用 `yaml.v3` AST 原子写回持久化 `mode:` 字段至 `policy.yaml`（保留注释与 `0600` 权限）。 | 单测与实机重启守护进程后仍保持 `READ_ONLY`。 | 研发 / 安全 |
| **P0-2** | **P0** | 可观测/体验 | `internal/config/policy.go:349`、`GDGMenuBarApp.swift` | 手改 `policy.yaml` 出错时热重载静默失败，UI 仍绿灯。 | `Store` 记录 `LastReloadError` 经 `/v1/status` 透传；UI 顶部弹出红色告警条与“打开修复”按钮。 | 单测注入非法 YAML 透出报错；UI 3 秒内弹出告警条。 | 研发 / 产品体验 |
| **P1-1** | **P1** | 实用感/AI体验 | `internal/runner/fs.go`、`internal/mcpserver/server.go:53` | `dev_fs_edit` 仅支持 1 MB 内全量读与单处补丁，费 Token。 | **已拍板方案 A**：支持 `start_line`/`end_line` 分段带行号读 + 原子多处 `multi_patch`（`edits`）。 | 覆盖 >2 MB 分段读与多处补丁原子回滚单测。 | AI 系统 / 研发 |
| **P1-2** | **P1** | 使用感/架构 | `GDGMenuBarApp.swift`、`internal/control/server.go` | 单 `392pt` Popover 过载且单文件 39 KB，难以承载预设开关与审计检索。 | **已拍板方案 A**：拆分为 Popover + 原生独立 `SettingsWindow` (`⌘,`) 含技术栈预设开关与审计检索。 | 拆分 Swift 视图；`⌘,` 可一键开关语言栈预设并保注释写回。 | 产品体验 / 架构师 |
| **P1-3** | **P1** | 使用感/分发 | `README.md`、`DaemonBootstrapper.swift`、`scripts/` | 未公证 DMG 触发 Gatekeeper 拦截，且缺少自动更新与多客户端接入向导。 | **已拍板修订方案**：参考 `MacAppCleaner` 落地纯原生零依赖自动更新引擎 + `install.sh` + `scripts/release.sh`（暂不使用 Homebrew Tap Cask）+ 多客户端探测/Diff 写入向导。 | 自动更新安全单测全绿；`install.sh` 跑通；JSON 写入前必出 Diff 与 `.bak`。 | 端侧分发 / 产品体验 |
| **P1-4** | **P1** | 实用感/可观测 | `internal/policy/evaluator.go`、`stdio_bridge.go` | 拦截缺乏可自愈子命令提示；多客户端共用时审计流分不清来源。 | **已拍板方案 A**：拦截返回 `allowed_hint` + `proxy-stdio --client` 透传 `X-GDG-Client` 写入审计。 | 单测验证子命令提示与多端来源审计标签。 | AI 系统 / 安全 |
| **P2-1** | **P2** | 使用感/端侧 | `GDGMenuBarApp.swift` | 工作区仅单选、重名难分、删除无撤销。 | 多选目录 + 重名展示末两级路径 + 4 秒撤销轻提示条。 | 实机验证三项交互闭环。 | 产品体验 |
| **P2-2** | **P2** | 使用感/告警 | `GatewayStore.swift`、`MenuBarIconRenderer.swift` | `HARD_DENY` 与后台崩溃无主动感知。 | 原生桌面通知（可关），无权限自动降级菜单栏告警角标。 | 触发 `HARD_DENY` 3 秒内收到通知或红点。 | 端侧分发 / QA |
| **P2-3** | **P2** | 实用感/安全 | `internal/control/server.go`、`GDGMenuBar` | 严管模式切换后易忘记切回。 | 增加 15m / 30m / 1h 定时自动恢复并写审计日志。 | 单测验证到期切回与审计落盘。 | 产品体验 / 研发 |
| **P2-4** | **P2** | 实用感/后台 | `internal/runner/bg.go`、`GDGMenuBarApp.swift` | dev server 启动后不便打开本地端口。 | 识别日志中 loopback URL 并在任务卡片提供可点击链接。 | 仅对 loopback 渲染可点击链接。 | 研发 / 安全 |
| **DEF-1** | **暂缓** | 反过度设计 | 菜单栏审计流 | 一键永久加白任意被拦命令。 | 否决，防 RCE 破防，由 P1-2 技术栈预设包替代。 | — | 安全 |
| **DEF-2** | **暂缓** | 反过度设计 | `DESIGN.md` Roadmap | 仓库级 `.gdg.yaml` 精细差异化策略。 | 全局预设包已覆盖 90% 诉求，后续按需演进。 | — | 架构师 |
| **DEF-3** | **暂缓** | 反过度设计 | 跨平台支持 | 扩展 Windows / Linux 桌面端。 | 聚焦 macOS 原生体验护城河，短期不做。 | — | 架构师 / 产品 |

---

## 五、最终准入裁决与 P1 拍板结果

- **最终准入结论**：`健康达标，转入常规迭代`
- **拍板归档**：
  - [x] **P1-1**：采纳方案 A（升级 `dev_fs_edit` 支持行号分段读 + 原子多处 `edits`）｜已落盘至 `docs/RFC_V060_EVOLUTION.md`
  - [x] **P1-2**：采纳方案 A（Popover + 原生独立 `SettingsWindow` 含技术栈预设开关）｜已落盘至 `docs/RFC_V060_EVOLUTION.md`
  - [x] **P1-3**：采纳修订方案（参考 `MacAppCleaner` 纯原生自动更新引擎 + `install.sh` + 多客户端向导，暂不引入 Homebrew Tap Cask）｜已落盘至 `docs/RFC_V060_EVOLUTION.md`
  - [x] **P1-4**：采纳方案 A（拦截 `allowed_hint` + `X-GDG-Client` 客户端来源标注）｜已落盘至 `docs/RFC_V060_EVOLUTION.md`

---

## 六、整改追踪与复审记录

| 编号 | 优先级 | 核心事项 | 状态 | 责任人 | 复审记录 / 销项依据 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| P0-1 | P0 | `SetMode` / Kill Switch 持久化写回 `policy.yaml` | `Open` | — | 见 `docs/RFC_V060_EVOLUTION.md` §2.1 |
| P0-2 | P0 | `policy.yaml` 热重载失败状态透传与菜单栏告警条 | `Open` | — | 见 `docs/RFC_V060_EVOLUTION.md` §2.2 |
| P1-1 | P1 | `dev_fs_edit` 支持行号分段读与原子多处 `edits` | `Open` | — | 见 `docs/RFC_V060_EVOLUTION.md` §3 |
| P1-2 | P1 | 原生独立 `SettingsWindow` (`⌘,`) 与技术栈预设开关 | `Open` | — | 见 `docs/RFC_V060_EVOLUTION.md` §5 |
| P1-3 | P1 | 原生自动更新引擎 + `install.sh` + 多客户端接入向导 | `Open` | — | 见 `docs/RFC_V060_EVOLUTION.md` §6 |
| P1-4 | P1 | 拦截 `allowed_hint` 提示 + 客户端来源审计标注 | `Open` | — | 见 `docs/RFC_V060_EVOLUTION.md` §4 |
