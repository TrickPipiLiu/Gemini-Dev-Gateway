# Gemini Dev Gateway (GDG) v0.4.0 UI/UX 深度优化落地整改方案

> **目标版本**: `v0.4.0`  
> **涉及范围**: Go 控制面（`internal/config`, `internal/control`）、macOS SwiftUI 菜单栏应用（`macos/GDGMenuBar/Sources/GDGMenuBar/*`）、文档与测试  
> **核心目标**: 围绕**视觉感、使用感、适用感、体验感**四个维度重构交互与控制面能力，消除日常高频操作中的 YAML 手写与终端切换断点，打造原生 macOS 级研发伴侣体验。

---

## 1. 优化总览与分批路线

| 批次 | 主题 | 解决的核心痛点 | 核心交付物 |
| :--- | :--- | :--- | :--- |
| **Phase A（最高感知）** | 零 YAML 工作区管理 + 模式 Hero 卡 + 活动流筛选展开 | 增删项目需手改 YAML；活动流单行截断且放行/拦截混杂；卡片平铺缺视觉重心 | UDS `POST /v1/workspaces`（保留注释原子写回）、`NSOpenPanel` 选目录、语义氛围模式卡、活动流过滤与原地展开抽屉 |
| **Phase B（精致与快捷）** | 定制顶栏矢量图标 + 底部工具栏收敛 + 快捷键 + MCP 接入引导 | 顶栏图标与 App 图标割裂；底部操作零散；首次接入需手动翻文档贴 JSON | `MenuBarIconRenderer.swift`（18pt Template 图标）、紧凑底部栏 + 设置菜单、`⌘1/2/3` 切模式、`mcp_config.json` 状态自检与一键复制 |
| **Phase C（进阶研发）** | 后台任务实时日志抽屉 + 脱敏诊断报告 | 后台任务只能看 PID/停止，排障需切回终端 | UDS `GET /v1/bg/logs`、任务行展开实时尾部日志、设置菜单「复制脱敏诊断信息」 |

---

## 2. Phase A：高感知核心体验升级

### A-1：可视化工作区管理（彻底告别手写 YAML）
- **涉及文件**：
  - Go 后端：`internal/config/policy.go`、`internal/control/server.go`、`internal/control/server_test.go`
  - SwiftUI 端：`GatewayStore.swift`、`GDGMenuBarApp.swift`、`L10n.swift`
- **架构与安全设计**：
  1. **严格仅限 Unix Socket (`0600`) 暴露**：新增 `POST /v1/workspaces`（Body 上限 `64 KB`）：
     ```json
     { "action": "add", "path": "/path/to/project" }
     { "action": "remove", "path": "/path/to/project" }
     ```
     **绝不在 MCP HTTP 端口暴露**，防止 LLM 自我扩大工作区权限。
  2. **服务端安全围栏**：
     - `action == "add"` 时对 `path` 做 `CanonicalizePath` + `os.Stat` 验证必须为已存在目录。
     - **硬拒绝危险目录**：禁止添加 `/`、用户家目录 `~`（`$HOME`）、系统目录（`/System`, `/Library`, `/etc`, `/var`, `/usr`, `/bin`, `/sbin`）及任何命中 `hard_deny_paths` 的路径。
     - 自动去重；规范化保存（位于 `$HOME/` 下时可折叠为 `~/...` 保持可读性）。
  3. **保留注释的 YAML 原子写回**：
     - 使用 `gopkg.in/yaml.v3` 的 `yaml.Node` AST 修改 `workspaces` 序列节点，保留用户手写的注释与排版；通过同目录临时文件 + `fsync` + `os.Rename`（`0600`）原子落盘，并立即触发 `Store` 重载与 `Generation()` 递增。
- **UI 交互设计**：
  - Workspaces 条右侧增加 **`+` 按钮**（空工作区引导卡中的主按钮也升级为「添加工作区目录」），点击调用 `NSOpenPanel`（`canChooseDirectories = true`, `canChooseFiles = false`），需先调用 `NSApp.activate(ignoringOtherApps: true)` 确保文件选择框浮于最前。
  - 已配置的工作区胶囊支持：**单击在 Finder 中打开**，**悬停右侧显现 `×` 一键移除**。

### A-2：模式切换升级为「氛围感 Hero 控制卡」
- **涉及文件**：`GDGMenuBarApp.swift`、`L10n.swift`
- **视觉设计**：
  - 顶部标题栏降噪：品牌小图标 + 标题 + 紧凑状态胶囊（在线时长 / 已离线）+ `中 | EN` 双态胶囊；`PID` 移至底部版本 Tooltip。
  - 核心模式卡片根据当前模式渲染柔和的语义光晕背景与 1px 边框着色：
    - `AUTO_DEV`：翠绿（`Color.green.opacity(0.10)`）
    - `REVIEW_ALL`：琥珀橙（`Color.orange.opacity(0.12)`）
    - `READ_ONLY`：冰蓝（`Color.blue.opacity(0.10)`）
  - 三个分段按钮均搭配清晰 SF Symbol 与文字（自动 / 全审 / 只读），切换时附带 `.animation(.snappy(duration: 0.18))` 微动效。

### A-3：活动流「全部 / 拦截」筛选 + 原地展开抽屉（Accordion）
- **涉及文件**：`GDGMenuBarApp.swift`、`GatewayStore.swift`、`L10n.swift`
- **功能与交互设计**：
  1. 在「最近活动」标题栏右侧增加轻量筛选开关：`全部` / `拦截与审批`（存在 `decision != "AUTO_ALLOW"` 时显示橙红角标数字）。
  2. `AuditEventDTO` 补充解码 `cwd`、`args`、`spill_log`、`error` 字段。
  3. 点击任意活动行**原地平滑展开详情区**（无需悬停等 Tooltip）：
     - 展示完整命令行（可换行等宽字体）、工作目录、命中 `rule_id`、完整 `reason`/`error`、`trace_id` 及耗时。
     - 内置 2 个快捷动作按钮：**「复制详情」**（点击变为绿色勾选反馈）与**「打开溢出日志」**（当 `spill_log` 非空时调用 `NSWorkspace.shared.open`）。

---

## 3. Phase B：品牌视觉统一、快捷键与零终端闭环

### B-1：定制 18pt 矢量菜单栏 Template 图标
- **涉及文件**：`macos/GDGMenuBar/Sources/GDGMenuBar/MenuBarIconRenderer.swift`（新增）、`GDGMenuBarApp.swift`
- **视觉设计**：
  - 使用 CoreGraphics 按 `AppIcon` 同源几何（极简线条盾牌 + 中心四芒星）动态绘制 `18×18pt`（`@2x` `36×36px`）`NSImage`，设置 `isTemplate = true` 自动适配 macOS 浅色/深色壁纸与菜单栏透明度。
  - 四种状态一目了然：
    - `AUTO_DEV`：标准盾牌 + 四芒星
    - `REVIEW_ALL`：盾牌 + 右下角实心提醒圆点
    - `READ_ONLY`：盾牌 + 右下角微缩锁扣轮廓
    - `Offline`：45% 透明度盾牌 + 斜杠

### B-2：底部紧凑工具栏 + 设置菜单 + 单手快捷键
- **涉及文件**：`GDGMenuBarApp.swift`、`L10n.swift`
- **交互设计**：
  - 底部收敛为单行紧凑工具栏：
    - 左侧：`开机自启` 复选框（含 `.requiresApproval` 橙色跳转链接）+ 版本号（Tooltip 展示 `PID` 与 `exe_path`）。
    - 右侧：**设置菜单（`Menu` + `gearshape` 图标）**、刷新图标按钮、退出图标按钮。
  - 设置菜单收拢低频动作：
    - 打开 `policy.yaml`（`⌘,`）
    - 打开审计日志 `audit.jsonl`
    - 复制 Gemini MCP 接入配置 JSON
    - 重启网关守护进程（调用 `startGateway()`）
    - 复制脱敏诊断报告（Phase C）
  - 单手快捷键体系：
    - `⌘1` 切换 `AUTO_DEV`、`⌘2` 切换 `REVIEW_ALL`、`⌘3` 切换 `READ_ONLY`
    - `⌘R` 刷新、`⌘,` 打开 `policy.yaml`、`⌘Q` 退出

### B-3：Gemini for Mac 接入状态自检（最后 10 米闭环）
- **涉及文件**：`DaemonBootstrapper.swift`、`GatewayStore.swift`、`GDGMenuBarApp.swift`、`L10n.swift`
- **功能设计**：
  - 只读检查 `~/.gemini/config/mcp_config.json` 是否已包含 `127.0.0.1:8770/mcp` 或 `localhost:8770/mcp`。
  - 未检测到时在面板展示轻量蓝色引导条（可关闭）：提示「尚未接入 Gemini for Mac」，提供**「复制配置 JSON」**与**「打开配置文件」**按钮，并注明修改后需重启 Gemini for Mac 生效。

---

## 4. Phase C：进阶研发提效（后台日志与诊断）

### C-1：后台任务实时尾部日志抽屉
- **涉及文件**：`internal/control/server.go`、`internal/control/server_test.go`、`GatewayStore.swift`、`GDGMenuBarApp.swift`
- **设计**：
  - Unix Socket 控制面新增 `GET /v1/bg/logs?job_id=<id>&tail=20`，复用 `BGManager.Logs`（已自动经 `RedactSecrets` 脱敏且受 1 MB 环形缓冲保护）。
  - 菜单栏后台任务行支持点击展开暗色等宽日志预览区（展示最近 15–20 行），支持手动刷新与一键复制日志。

### C-2：一键复制脱敏诊断报告
- **涉及文件**：`GatewayStore.swift`、`GDGMenuBarApp.swift`、`L10n.swift`
- **设计**：
  - 在设置菜单提供「复制诊断报告」，一键生成 Markdown 摘要（App/Daemon 版本、macOS 版本、运行模式、工作区数量、活跃后台任务数、最近 3 条拦截的 `tool` + `rule_id`），不含任何路径隐私或命令参数，方便开源反馈 Issue。

---

## 5. 安全不变量与验证验收标准

1. **安全红线不退化**：
   - `POST /v1/workspaces` 与 `GET /v1/bg/logs` **严禁注册到 MCP HTTP 路由**，仅挂在 `0600` Unix Domain Socket。
   - `POST /v1/workspaces` 单测覆盖：拒绝 `/`、拒绝 `~`、拒绝 `~/.ssh`、拒绝不存在路径、正常增删并完整保留 `policy.yaml` 原注释。
2. **双端构建与测试**：
   - `go vet ./...` 零警告，`go test -race ./...` 全部 7 个包全绿。
   - `swift build -c release` 零警告，`bash scripts/build-dmg.sh` 分层签名并通过 `codesign --verify --deep --strict`。
3. **本机实测验收**：
   - 顶栏显示定制 18pt 盾牌星光 Template 图标，浅/深色壁纸均清晰锐利。
   - 通过 `+` 选目录成功写入 `policy.yaml` 并即时生效，原注释无损；点 `×` 正常移除。
   - `⌘1`/`⌘2`/`⌘3` 单手瞬切模式且卡片氛围光晕平滑过渡；点击活动行原地展开详情并可一键复制/打开溢出日志。
