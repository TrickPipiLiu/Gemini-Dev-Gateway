# 变更日志（Changelog）

本文档记录 **Gemini Dev Gateway (GDG)** 的所有重要变更。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本（Semantic Versioning）](https://semver.org/lang/zh-CN/)。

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
