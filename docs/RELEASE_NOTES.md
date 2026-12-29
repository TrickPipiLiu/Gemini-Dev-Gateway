## 🐛 v0.7.1 补丁版本更新说明

### 修复与优化
- **修复 macOS 菜单栏 Popover 窗口高度无法随内容紧凑自适应的问题**：
  - 在 `GDGMenuBarCore` 新增纯计算模块 `PopoverLayoutMetrics.swift`，并在 `GDGMenuBar/Views` 新增 `PopoverWindowSizer.swift`（`NSViewRepresentable`），实时测量 SwiftUI 内容高度并同步底层 `MenuBarExtra` `NSWindow`/`NSPanel` 尺寸（`contentMinSize`/`contentMaxSize`），固定顶边锚点（`maxY`）向下伸缩且按当前屏幕可视高度夹紧上限，彻底消除展开/收起审计流、切换模式或查看后台日志时的上下多余留白与高度卡死。
  - 将「最近活动」滚动区（`28–220pt`）和「后台任务日志抽屉」（`28–120pt`）改为内容自适应夹紧高度，为多行告警文案与工作区横条补齐 `.fixedSize(horizontal: false, vertical: true)`，并移除模式卡切换动画抖动。
  - 在 `GDGMenuBarCoreTests` 补充 3 组布局与窗口锚点边界单元测试（`testClampedScrollHeightAdaptsToContentAndBounds`、`testTargetWindowHeightRejectsInvalidAndClampsToScreen`、`testTopAnchoredFramePreservesTopEdgeAndRespectsVisibleBottom`），共 12 项 Swift 单测全绿。

---

### ⚡ 升级与生效方式

- **已安装 `v0.6.0+` / `v0.7.0` 的用户（推荐：应用内自动更新）**：
  - 点击菜单栏 **Gemini Dev Gateway** → 设置齿轮 → **检查更新… → 下载更新 → 重启并更新**（配置与审计日志自动保留）。
  - 从 `v0.7.0` 升级至 `v0.7.1` **无需重新配置 MCP**，重启应用后新的 Popover 自适应高度立即生效。
  - 若从 `< v0.7.0` 跨版本升级并计划启用 **极速（`TURBO` · `⌘4`）** 模式，请在升级重启后前往 **Gemini for Mac → 自定义 > 关联应用** 重新关联一次 GDG 并**新建对话**，以刷新本地缓存的 MCP 工具描述。
- **终端一行命令安装 / 升级**：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
  ```
  > 如需本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。
- **手动安装（DMG / ZIP）**：
  1. 下载并打开 `Gemini-Dev-Gateway.dmg`（或解压 `Gemini-Dev-Gateway-v0.7.1.zip`）。
  2. 将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）** 后启动。
  > **Gatekeeper 提示（ad-hoc 签名 / 未公证版本）**：若系统拦截首次打开，可在「系统设置 → 隐私与安全性」点击 **「仍要打开」**，或执行：
  > ```bash
  > xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
  > ```

---

### 🔐 资产校验

每个发布资产均附带同名 `.sha256` 文件，可执行：

```bash
shasum -a 256 -c Gemini-Dev-Gateway-v0.7.1.zip.sha256
shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
```

**本版本仍为 ad-hoc 签名（未使用 Apple Developer ID 公证）**，代码签名与 SHA-256 随版本完整校验发布。
