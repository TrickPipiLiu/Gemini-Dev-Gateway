# 变更日志（Changelog）

本文档记录 **Gemini Dev Gateway (GDG)** 的所有重要变更。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本（Semantic Versioning）](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### 新增与优化
- **自动同步 `~/.local/bin/gdg` 实体二进制**：`DaemonBootstrapper` 启动/升级及 `scripts/install-menubar.sh` 安装时通过 SHA-256 比对自动将内置 `gdg` 原子复制至 `~/.local/bin/gdg`（非软链接，直接命中 Gemini for Mac 默认 Seatbelt 沙盒白名单并杜绝旧版本残留）。
- **适配 Gemini for Mac 原生 Direct Local MCP 接入**：菜单栏配置检测新增识别 `com.google.GeminiMacOS` 本地 MCP 注册开关及实时请求活跃态（消除原生 UI 注册后误弹“尚未接入”引导条）；引导条与设置菜单升级为一键复制本地 MCP 启动命令（`~/.local/bin/gdg proxy-stdio`）及 stdio JSON 配置。
- **同步中英文接入文档**：更新 `README.md`、`README.en.md`、`DESIGN.md` 与 `docs/DESIGN.en.md`，对齐 Gemini for Mac `1.153.4+` 原生本地 MCP UI 注册流程与多客户端共存规范。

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
