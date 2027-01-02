# 变更日志（Changelog）

本文档记录 **Gemini Dev Gateway (GDG)** 的所有重要变更。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本（Semantic Versioning）](https://semver.org/lang/zh-CN/)。

## [Unreleased]

## [0.9.0] - 2027-01-02

### 新增
- **控制面任务限额读写与缺失工具预检（`POST /v1/limits` & `/v1/status` 扩展）**：`GET /v1/status` 新增透出 `sync_wait_sec`、`gemini_sync_wait_sec`、`max_detached_tasks`、`max_timeout_sec` 与 `missing_bins`（探测未启用内置 Stack Profile 时自动并入其 `ExtraPaths` 并带 `60s` 缓存 TTL，避免 `launchd` 最小 `PATH` 误报；MCP `gateway_status` 保持严格生效路径口径）；新增 `POST /v1/limits` 支持保注释、`0600` 原子写回 `policy.yaml` 并严格区分 `400`（`ErrInvalidLimits`）与 `500`（磁盘异常）；设置页「工作区」新增软等待秒数（`0/12s/15s` 快捷预设 + 步进器）与并发任务池上限配置，「工具栈预设」以橙色虚线徽章标记宿主机缺失工具。
- **主弹窗模块化拆分与顶底固定防裁切架构**：将千行 `PopoverView.swift` 拆分为 `PopoverView`（354 行）、`PopoverBannersSectionView`、`PopoverModeAndWorkspacesView`、`PopoverActivityAndFooterView` 与 `BackgroundJobsSectionView`；采用固定顶栏 + 中部自适应 `ScrollView`（`PopoverLayoutMetrics.middleBodyMax` 严格守恒）+ 固定底部两步式 Kill Switch 与 Footer，确保并发 13 个任务与矮屏多横幅叠加时紧急刹车 100% 可见可点。
- **后台任务实时日志与菜单栏未读告警角标**：展开日志抽屉随 2.5s 轮询自动增量刷新并显示 `cwd` 目录名与一键复制 `job_id`；`unreadAlertCount` 接线至 `MenuBarIconRenderer` 在图标右上角渲染未读 `HARD_DENY` 告警点并更新无障碍播报。
- **设置窗口流式布局、搜索防抖与交互打磨**：新增原生 SwiftUI `WrappingFlowLayout`（双阶段宽度夹紧防超宽路径越界）；`AuditSearchTabView` 增加 250ms 防抖、序列号防乱序、加载态与深链去重；支持 `EventRow` 耗时人性化格式化与一键跳审计检索、`SettingsWindowView` `⌘1`–`⌘4` 切页与离线横幅、`PopoverWindowSizer` 多屏宿主高度回传、双语桌面通知、`@AppStorage` 持久化关闭引导条、`TimelineView` 倒计时及退出按钮语义消歧。

### 修复与安全加固
- **物理隔离连接报错与在线持久化报错**：在 `GDGMenuBarCore/GatewayStateReconciler.swift` 新增 `GatewayErrorState`，拆分 `GatewayStore.connectionError` 与 `actionError`，彻底修复健康 `refresh()` 瞬间擦除模式切换/Kill Switch `persist_error` 告警条的隐患。
- **修复后台日志退出残留与并发回写竞态**：新增 `BGLogSelectionState` 与 `SequencedQueryGate`，任务退出自动回收 `expandedJobID` 与缓存，并通过可取消 Task、序列号门控、活跃态校验与安全百分号编码阻断退出后 404/旧响应污染缓存；补齐 Go `-race`（7/7）与 Swift `GDGMenuBarCoreTests`（21/21）全量回归单测。

### 文档与评审
- 新增阶段 5 交互体验评审报告与阶段 3 L3 验收复审闭环报告（`P0=0, P1=0, P2=0`），同步更新 `docs/RELEASE_NOTES.md`、`CHANGELOG.md`、中英文 `README`、`DESIGN` 与 `SECURITY` 至 `v0.9.0`。

## [0.8.0] - 2027-01-02

### 新增
- **Managed-From-Birth 统一托管与 `client_sync_wait_sec` 软等待自动转后台**：新增 `limits.sync_wait_sec`、`limits.client_sync_wait_sec`（默认兼容注入 `gemini-mac: 15`，支持显式 `0` 禁用）与 `limits.max_detached_tasks`（默认 `8`）；长耗时 `dev_exec`、`dev_shell_safe` 与已审批 `elevated_exec` 超软等待窗口后自动平稳转入独立 `task` 池，规避 Gemini for Mac `StdioMCPClient` 20s 硬超时与非幂等重跑风险，完整保留原 `timeout_sec` 硬截止、4 MB 并发安全分流捕获、`0600 spill_log` 与严格保序终态审计。
- **`dev_bg` 支持 `wait` 与 `start(script)`**：新增 `action="wait"`（按客户端上限夹紧 `wait_sec` 并在退出时即时返回终态 `Result` 且省略冗余 `BGLogs`，兼容旧 Schema 客户端降级 `status`/`logs`）与互斥 `script` 参数（严格经 `EvaluateShellSafe` 与四档模式门禁校验）。
- **`dev_fs_edit` 批量文件原语**：新增 `batch_read`（最多 10 项、256 KB 共享预算、策略/软链违例整批 `HARD_DENY` 零返回、良性 `ENOENT` 单项报错、全路径审计）与 `batch_patch`（最多 10 文件 / 40 处替换 / 原文件与改后累计均硬限 10 MB、规范路径去重、字典序 `LockRepos` 跨仓库防死锁、Phase-1 全检 + Phase-2a 预写 `fsync` + Phase-2b 失败自动回滚）。
- **`gateway_status` 环境自省**：新增 `effective_sync_wait_sec` 与按策略代数缓存的裸名 `missing_bins`。
- **macOS 菜单栏应用（`GDGMenuBar`）同步升级**：新增 `GDGMenuBarCore/BGJobMonitor.swift`；`DaemonBootstrapper` 快捷命令补齐 `--client gemini-mac`；`GatewayStore` 兼容解码 `kind`/`lane`/`display_cmd`/`timed_out` 并过滤瞬态 `task` 退出通知；`PopoverView` 展示脱敏单行摘要与 `服务`/`任务` 胶囊标签。

### 安全与稳定性
- **Kill Switch 全覆杀与早断即时回收**：`StopAllActive` 统一覆盖 `service` 与 `task` 双池（含 0–15s 同步在途任务）；`syncWaitSec > 0` 期间客户端提前取消（`reqCtx.Done()`）立即终止子进程组并注销任务。
- **日志字节防爆与入池脱敏**：`LogsWithResult` 对所有 `BGLogs` 返回路径强制执行 `MaxInlineOutputBytes`（16 KB）字节封顶；`BGJobInfo` 入池即经 `RedactSecrets` 脱敏并截断为 `<=160` 字符单行摘要；`dev_bg(start)` 拒收负值 `timeout_sec`。
- **全量竞态与端侧回归测试**：补齐 `config`/`control`/`mcpserver`/`runner` v0.8.0 `-race` 集成/白盒回滚单测及 4 组 Swift `BGJobMonitor` 单测（16/16 全绿）。

### 文档
- 新增 `docs/RFC_V080_STEP_BUDGET_AND_ASYNC_HANDOFF.md` 及阶段 2/3 L3 专家评审与复审闭环记录，同步更新 `docs/RELEASE_NOTES.md`、`configs/policy.example.yaml`、中英文 `README`、`DESIGN` 与 `SECURITY`。

## [0.7.1] - 2026-12-29

### 修复与优化
- **修复 macOS 菜单栏 Popover 窗口高度自适应与留白问题**：新增 `GDGMenuBarCore/PopoverLayoutMetrics.swift` 与 `GDGMenuBar/Views/PopoverWindowSizer.swift`，实时将 SwiftUI 内容高度同步至底层 `MenuBarExtra` 窗口并固定顶边锚点（`maxY`）向下伸缩；将「最近活动」（`28–220pt`）与「后台任务日志抽屉」（`28–120pt`）改为自适应夹紧高度，补齐多行文本垂直布局约束，并补充 3 组窗口与滚动高度边界单测。

## [0.7.0] - 2026-12-28

### 新增
- **`TURBO`（极速审批）运行模式**：新增第四档运行模式 `TURBO`（默认仍为 `AUTO_DEV`）。在 `TURBO` 模式下，Lane A 的 `dev_shell_safe` 与 `dev_exec` 跳过严格白名单/AST 节点限制，支持工作区内任意脚本与 `python3 - << 'EOF'` heredoc 零弹窗放行，同时通过 `CheckHardDenyCommand` / `CheckHardDenyScript` 与 `InspectShellGitCalls` 强制保留工作区边界、内核硬拒绝红线与 Git 远端审批（`push`/`reset`/`rebase`/`clean`/`tag`/`cherry-pick` 仍走 `elevated_git_remote`）；同步更新 MCP 工具描述引导优先走 Lane A，菜单栏新增 **极速（`⌘4`）** 紫色模式卡、右下角闪电角标及可选 `30m`/`1h`/`2h` 定时自动恢复回自动模式。

### 修复与优化
- **支持工作区相对路径可执行文件解析**：`runner.resolveExecutable` 现将带路径分隔符的相对可执行路径（如 `.venv/bin/python`、`./scripts/run.sh`）按 `cwd` 解析（而非守护进程自身工作目录），并补充回归单测 `TestRunBinaryResolvesRelativePathAgainstCWD`。

### 文档
- **完善 MCP 客户端接入与运行模式文档**：补充中英文 `README` 的前置检查、Gemini for Mac 原生本地 MCP 4 步配置与排查指南、四档运行模式对比表，并同步更新 `DESIGN.md`、`docs/DESIGN.en.md`、`SECURITY.md` 与 `docs/SECURITY.en.md`。

## [0.6.1] - 2026-12-14

### 修复与优化
- **修复 `dev_exec` 与 `dev_bg` 未按 `extra_paths` 解析可执行文件的问题**：`Runner.RunBinary` 与 `BGManager.Start` 改为按前置 `extra_paths`（如 `~/.local/bin`、`~/.dotnet`、`~/.cargo/bin`）后的合成子进程 `PATH` 解析裸命令路径，解决 `launchd` 守护进程精简 `PATH` 下找不到用户目录白名单工具/脚本的问题，并补充回归单测 `TestRunBinaryResolvesFromExtraPaths`。

## [0.6.0] - 2026-12-13

### 新增
- **纯原生零依赖应用内自动更新引擎**：`AppUpdateChecker` / `AppUpdateDownloader` / `AppUpdateSecurity` 全链路实现启动 5 秒首检、每 12 小时巡检 GitHub Releases、后台静默下载、强制 SHA-256 完整性校验、Bundle ID 与 `codesign --deep --strict` 复核、签名迁移防降级、`/Applications` 提权替换与失败回滚，并在存在运行中后台任务时二次确认。
- **四类 MCP 客户端自动探测与 Diff 写入**：新增 `MCPClientKind` / `ClientConfigDetector`，自动识别 Gemini for Mac、Cursor、Claude Desktop、Antigravity（Gemini CLI）的安装与配置状态；对支持 JSON 写入的客户端提供写入前 Diff 预览、自动备份与 `--client` 归因标签，并检测 Gemini 原生本地 MCP 与 Antigravity 全局配置的冲突。
- **技术栈预设包（Stack Profile）管理**：新增 `internal/config/profiles.go` 与 UDS `GET/POST /v1/profiles`，内置 Go / Rust / Swift / Node / .NET / Python / 只读 CLI 等经过安全评审的 AST 允许清单包，支持一键启停并显式剔除 `go run`、`cargo install` 等高危子命令。
- **内存审计检索与客户端归因**：`audit.Event` 新增 `client` 字段，审计日志支持按客户端 / 决策 / 关键词过滤的 `GET /v1/audit`；菜单栏新增独立 **审计搜索** 页，可在不读取原始 `audit.jsonl` 的情况下定位拦截与放行记录。
- **菜单栏视图拆分与原生通知**：将 1000+ 行的 `GDGMenuBarApp.swift` 拆分为 `PopoverView`、`WorkspacesTabView`、`ProfilesTabView`、`AuditSearchTabView`、`ClientsTabView`、`EventRowView` 与独立 `SettingsWindowView`，新增 `NotificationManager` 系统通知与配置热重载失败告警。
- **零终端一行命令安装**：新增仓库根目录 `install.sh`，自动查询 `/releases/latest`、校验 URL 白名单 / SHA-256 / Bundle ID / 代码签名，原子替换安装并支持可选本机证书重签。

### 修复与优化
- **运行模式持久化**：`POST /v1/mode` 与 Kill Switch 在切换内存模式的同时将 `mode:` 写回 `policy.yaml`（`fsync` + `0600` + 原子改名），并返回 `persisted` / `persist_error`；磁盘热重载继续保留运行时模式覆盖，冲突时输出告警。
- **`dev_fs_edit` v2**：新增 `start_line` / `end_line` / `line_numbers` 区间读取（10 MB 上限、256 KB 内联输出）与最多 20 段按序唯一匹配的 `multi_patch`，全部保留符号链接防护、写前 `Lstat` 校验与原子落盘。
- **自动同步 `~/.local/bin/gdg` 实体二进制**：`DaemonBootstrapper` 启动/升级及 `scripts/install-menubar.sh` 安装时通过 SHA-256 比对自动将内置 `gdg` 原子复制至 `~/.local/bin/gdg`（非软链接，直接命中 Gemini for Mac 默认 Seatbelt 沙盒白名单并杜绝旧版本残留）。
- **适配 Gemini for Mac 原生 Direct Local MCP 接入**：菜单栏配置检测新增识别 `com.google.GeminiMacOS` 本地 MCP 注册开关及实时请求活跃态（消除原生 UI 注册后误弹“尚未安装”引导条）；引导条与设置菜单升级为一键复制本地 MCP 启动命令（`~/.local/bin/gdg proxy-stdio`）及 stdio JSON 配置。

### 文档与发布
- **中英文文档同步 v0.6.0**：更新 `README.md`、`README.en.md`、`DESIGN.md`、`docs/DESIGN.en.md`、`SECURITY.md` 与 `docs/SECURITY.en.md`，补齐自动更新、多客户端探测、预设包与审计检索说明。
- **发布流程规范化**：新增 `docs/RELEASE_NOTES.md`、`docs/RELEASE_WORKFLOW.md`、标签触发的 `.github/workflows/release.yml` 与 `scripts/release.sh` 文档一致性门禁，`docs/*` 与 `*.md` 改动不再占用 macOS CI Runner。

## [0.5.0] - 2026-12-12

### 新增
- **多客户端 `gdg proxy-stdio` 桥接子命令**：支持 Antigravity、Claude Desktop、Cursor、Gemini CLI 等标准 stdio MCP 客户端透明桥接至常驻 `127.0.0.1:8770/mcp` 守护进程，复用同一套策略引擎、后台任务与菜单栏实时审计流/Kill Switch；守护进程未启动时向 `stderr` 输出指引并返回标准 JSON-RPC 错误。
- **MCP 接入层可观测性与菜单栏双层状态**：新增原子计数器 `MCPStats` 与脱敏拒访日志（严禁打印 `Authorization` 明文），`/v1/status` 透出 `mcp_total_requests`、`mcp_rejected_requests`、`last_mcp_request_at` 与 `last_mcp_reject_reason`；菜单栏顶部新增客户端活跃度状态条并同步写入脱敏诊断报告，消除“已配置但零流量”假绿灯。
- **默认策略模板补充 `cargo` 安全子命令**：`configs/policy.example.yaml` 新增 `cargo`（仅放行 `check`/`clippy`/`test`/`build`/`fmt`/`metadata`/`tree`，不含 `run`/`install`）并在 `extra_paths` 补充 `~/.cargo/bin`。

### 修复与优化
- **UTF-8 字符边界安全截断**：`truncateHeadTail` 改用 `utf8.RuneStart` 对齐边界，彻底消除中文与 Emoji 长输出截断时的乱码与非法 UTF-8 序列。
- **真定长循环 `RingBuffer`**：后台任务日志缓冲区改为固定容量循环数组，满 1 MB 稳态写入降至 `~7.9 ns/op`、`0 B/op`、`0 allocs/op`。
- **并发竞态与生命周期加固**：`BGManager.Start` 新增 `pending` 槽位预占消除并发击穿 `MaxBGJobs` 的 TOCTOU 竞态；`Runner` 新增 `Close()` 优雅退出 `pruneLoop`；为 `dev_git` 变更操作、`elevated_git_remote` 与 `dev_fs_edit` 写入增加按 `.git` 根目录粒度的 `LockRepo` 互斥锁。
- **菜单栏端侧稳定性**：`GatewayStore.startGateway()` 改为有限次指数退避探活（`100ms → 200ms → 400ms → 800ms`），并引入 `enqueueMutation` 串行变更链消除连按 `⌘1`/`⌘2`/`⌘3` 导致的状态乱序覆盖。
- **文档与实现收敛**：将未实现的 `trusted_repo_overrides` / `.gdg.yaml` 明确归入 `DESIGN.md` Future Roadmap，旧配置保留兼容解析并输出 `[warn]` 告警。

### 安全
- **加固 `CheckHardDenyScript` 绕过防护**：对所有 `rm`（含非递归单文件删除）强制工作区校验；新增 `env`/`command`/`nohup`/`xargs` 外壳解包及 `sh`/`bash`/`zsh`/`dash`/`ksh -c` 静态递归校验（动态展开 fail-closed）。
- **信任边界透明化**：在 `SECURITY.md`、`docs/SECURITY.en.md`、`README.md` 与 `README.en.md` 明确披露未设置 `GDG_AUTH_TOKEN` 时的同用户本机非浏览器进程访问边界及 `.git/hooks` 风险。

## [0.4.0] - 2026-12-09

### 新增
- **零 YAML 工作区可视化管理**：在 `0600` UDS 新增 `POST /v1/workspaces`，基于 `yaml.v3` AST 原子写回（保留用户注释，`fsync` + `0600` + `os.Rename`）；菜单栏应用提供原生 `NSOpenPanel` 目录选择器、Finder 定位与悬停一键移除。
- **定制矢量菜单栏图标**：新增 18pt CoreGraphics 单色模板盾牌星芒图标（`MenuBarIconRenderer.swift`），自动适配深浅色模式并叠加离线 / 全审 / 只读角标。
- **沉浸式语义模式卡与快捷键**：为 `AUTO_DEV` / `REVIEW_ALL` / `READ_ONLY` 提供动态语义底色与细边框，支持 `⌘1` / `⌘2` / `⌘3` 一键切换。
- **可筛选手风琴审计流**：支持 **全部 / 拦截（含告警计数徽章）** 筛选，点击展开完整命令、`cwd`、`rule_id`、`reason`/`error`、`trace_id`，支持一键复制详情与直达完整溢出日志。
- **后台任务实时日志抽屉**：在 `0600` UDS 新增 `GET /v1/bg/logs`，支持在菜单栏内联展开可滚动日志抽屉并随时刷新/复制。
- **引导与脱敏诊断**：新增只读 `~/.gemini/config/mcp_config.json` 接入检测引导条、精简单行底栏 + 设置菜单，以及一键复制脱敏诊断报告。

### 安全
- `POST /v1/workspaces` 服务端严格拒绝 `/`、`~`、`/System`、`/Library`、`/etc`、`/var`、`/usr`、`/bin`、`/sbin`、非目录路径及 `hard_deny_paths`。

## [0.3.0] - 2026-12-09

### 新增
- 交付自包含 `Gemini Dev Gateway.app`（内置 `GDGMenuBar`、`gdg` 守护进程、矢量 `AppIcon.icns` 与 `policy.example.yaml`）及标准拖拽式 `Gemini-Dev-Gateway.dmg` 安装镜像。
- 支持零终端首次启动自动引导、原生 `SMAppService` 开机自启与基于 `CryptoKit.SHA256` 的守护进程自动升级收敛。
- 新增 **中文 / EN** 双语切换与 `//go:embed` 零路径依赖的 `gdg --init-config`。

### 安全
- 为读/搜工具（`cat`、`ls`、`head`、`tail`、`wc`、`find`、`grep`、`rg`、`fd`）强制启用 `workspace_paths_only`，支持 `grep`/`rg` 搜索模式位感知并携带 `RecommendedTool: elevated_exec`。
- 加固 `CheckHardDenyScript`（拦截 `rm -rf -- /`、短参粘连路径、变量赋值）、`dev_fs_edit` 全面使用 `os.Lstat` + 5 MB 上限、恒定时间 Bearer 鉴权 + `MaxBytesReader`，以及 `audit.jsonl` 全字段脱敏。
