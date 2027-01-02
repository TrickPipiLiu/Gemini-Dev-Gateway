## 🚀 v0.9.0 交互式界面深度进化与控制面限额配置版本更新说明

### 新增与交互升级
- **控制面软等待与并发任务池可视化配置（`POST /v1/limits` & `/v1/status` 扩展）**：
  - UDS `GET /v1/status` 新增透出 `sync_wait_sec`、`gemini_sync_wait_sec`、`max_detached_tasks`、`max_timeout_sec` 与 `missing_bins`；探测未启用内置 Stack Profile 时自动并入其声明的 `ExtraPaths` 并带 `60s` 缓存 TTL，消除 `launchd` 精简 `PATH` 下对已安装 `cargo`/`dotnet`/`uv` 等工具的误报（MCP `gateway_status` 保持严格生效路径口径）。
  - 新增本地 UDS 端点 `POST /v1/limits`，通过 `yaml.Node` AST 保注释、`Parse` 先验、`0600` 权限与原子改名写回 `policy.yaml`，严格区分参数越界（`400`）与磁盘持久化异常（`500`）并记入审计日志。
  - 设置窗口「工作区」新增 **长命令自动转后台与并发任务池** 配置区（提供 `关闭 / 12s / 15s` 快捷预设与安全步进器）；「工具栈预设」以橙色虚线徽章标记宿主机未安装的二进制工具。
- **主弹窗安全可达性与错误可观测性加固**：
  - 将 `PopoverView` 拆薄至 `< 400` 行的模块化视图（`PopoverBannersSectionView`、`PopoverModeAndWorkspacesView`、`PopoverActivityAndFooterView`、`BackgroundJobsSectionView`），采用「固定顶栏 + 中部自适应 `ScrollView`（`middleBodyMax` 严格守恒）+ 固定底栏（两步式 Kill Switch 与 Footer）」架构，确保并发 13 个后台任务或矮屏叠加多条横幅时，紧急刹车 100% 可见可点。
  - 新增 `GDGMenuBarCore/GatewayStateReconciler.swift`（`GatewayErrorState`），物理隔离离线 `connectionError` 与在线 `actionError`，彻底根治 2.5s 轮询 `refresh()` 擦除模式/Kill Switch `persist_error` 告警的问题。
  - 接线 `unreadAlertCount` 至 `MenuBarIconRenderer`，在菜单栏图标右上角绘制独立未读 `HARD_DENY` 告警点并同步无障碍播报，关闭系统通知或专注模式下仍可即时感知拦截告警。
- **后台任务实时日志抽屉与并发状态门控**：
  - 抽离 `BackgroundJobsSectionView`，展开的日志抽屉随 2.5s 轮询自动增量刷新，副标题新增 `cwd` 末级目录名与一键复制 `job_id`。
  - 引入 `BGLogSelectionState` 与 `SequencedQueryGate`，任务退出同步回收 `expandedJobID` 与缓存，并通过可取消 Task、序列号门控、活跃态校验与安全百分号编码彻底阻断退出后 404/旧响应污染缓存。
- **设置窗口流式布局、搜索防抖与多屏/双语打磨**：
  - 新增 macOS 13+ 原生 SwiftUI `WrappingFlowLayout`（双阶段宽度夹紧防超长路径芯片右边界溢出），同步修复「工具栈预设」命令胶囊截断与「工作区」路径列表竖排占屏问题。
  - `AuditSearchTabView` 增加 250ms 防抖、`SequencedQueryGate` 防乱序、加载态指示器与深链跳转/清除筛选去重查询；`SettingsWindowView` 新增 `⌘1`–`⌘4` 切页与离线恢复横幅；`ClientsTabView` 补充 v0.8.0+ 重绑刷新 MCP Schema 提示。
  - `EventRow` 改用语义 `Button` + 右键菜单，支持耗时人性化格式化（`24.8s` / `1m 12s`）与一键跳转审计检索；`PopoverWindowSizer` 回传实际宿主屏高适配外接双屏；补齐双语桌面通知、`@AppStorage` 持久化关闭引导条、`TimelineView` 倒计时、操作复制 Toast 及退出按钮「退出菜单栏（后台网关保持运行）」语义消歧。

### 验证基线
- `go vet ./...` 零警告；`go test -race -count=1 ./...` 全部 7 个 Go 核心包（`audit`、`config`、`control`、`mcpserver`、`policy`、`runner`、`security`）全绿、0 data race；
- `swift test` **21/21 全绿**（新增状态归并、后台日志门控与矮屏多横幅上界断言），`swift build -c release` 零警告通过。

---

### ⚡ 升级与生效方式

- **已安装 `v0.6.0+` / `v0.8.0` 的用户（推荐：应用内自动更新）**：
  - 点击菜单栏 **Gemini Dev Gateway** → 设置齿轮 → **检查更新… → 下载更新 → 重启并更新**（既有 `policy.yaml` 与审计日志自动保留）。
  - **提示（Gemini for Mac 用户）**：若此前尚未在 `v0.8.0` 重新绑定本地 MCP，升级重启后请前往 **Gemini for Mac → 自定义 > 关联应用** 删除旧关联并重新添加 `/Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac`，再**新建对话**以启用完整工具 Schema。
- **终端一行命令安装 / 升级**：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
  ```
  > 如需本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。
- **手动安装（DMG / ZIP）**：
  1. 下载并打开 `Gemini-Dev-Gateway.dmg`（或解压 `Gemini-Dev-Gateway-v0.9.0.zip`）。
  2. 将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）** 后启动。
  > **Gatekeeper 提示（ad-hoc 签名 / 未公证版本）**：若系统拦截首次打开，可在「系统设置 → 隐私与安全性」点击 **「仍要打开」**，或执行：
  > ```bash
  > xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
  > ```

---

### 🔐 资产校验

每个发布资产均附带同名 `.sha256` 文件，可执行：

```bash
shasum -a 256 -c Gemini-Dev-Gateway-v0.9.0.zip.sha256
shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
```

**本版本仍为 ad-hoc 签名（未使用 Apple Developer ID 公证）**，代码签名与 SHA-256 随版本完整校验发布。
