## 🚀 v0.8.0 单回合步数降耗与长命令无超时转后台版本更新说明

### 新增
- **Managed-From-Birth 统一托管执行与 `client_sync_wait_sec` 软等待自动转后台**：
  - 面向 `gemini-mac` 客户端默认启用 `15s` 软等待阈值（老旧 `policy.yaml` 自动兼容注入 `client_sync_wait_sec.gemini-mac: 15` 与 `max_detached_tasks: 8`，支持显式配置为 `0` 关闭；Cursor / Antigravity / Claude Desktop 等其他客户端保持纯同步零退化）。
  - 在触发 Gemini for Mac `StdioMCPClient` 20 秒硬超时前自动平稳转入独立 `task` 后台池（默认上限 8 个，与 `max_bg_jobs: 5` 长驻服务池隔离），彻底消除 20s 假超时重试与非幂等写操作重放风险。
  - 完整保留原命令 `timeout_sec` 硬截止定时器、4 MB 并发安全分流捕获、`0600` 权限 `~/.local/state/gdg/logs/<trace_id>.log` 溢出日志落盘、`OnDetach → OnComplete` 严格保序终态审计、`reqCtx` 早断即时回收（0–15s 内主动点停毫秒级终止进程）以及 Kill Switch 双池全覆杀。
  - `elevated_exec`（Lane B）人工审批一次后同样支持超时自动转后台，后续模型调用 `dev_bg(action="wait")` 收回结果零二次弹窗，并完整保留 `lane: "B"` 与 `rule_id: "elevated.approved"` 终态审计记录。
- **`dev_bg` 升级（`action="wait"` 与 `action="start"` 脚本通道）**：
  - 新增 `action="wait"` 阻塞等待并在子进程退出时毫秒级唤醒返回完整 `Result`（`wait_sec` 自动夹紧至客户端软等待上限，完成态 `task` 自动省略重复 `BGLogs` 防双倍上下文消耗；未刷新 Schema 的旧客户端仍可按提示降级使用 `status`/`logs` 收回结果）。
  - `action="start"` 支持与 `bin` 互斥的 `script` 参数（严格经 `EvaluateShellSafe` 与 `TURBO`/`AUTO_DEV`/`READ_ONLY` 模式校验），并 Fail-Closed 拒绝负值 `timeout_sec`。
  - `LogsWithResult` 统一强制 `MaxInlineOutputBytes`（16 KB）字节封顶，防止单行无换行大输出冲爆模型上下文或卡顿菜单栏日志抽屉；`BGJobInfo` 入池即经 `RedactSecrets` 脱敏并折叠为 `<=160` 字符单行 `display_cmd`。
- **`dev_fs_edit` 批量文件原语（`batch_read` 与 `batch_patch`）**：
  - `batch_read`：单步最多读取 10 个文件/行段（共享 `256 KB` 内联预算），任一项命中 `workspace.boundary` / `hard_deny_paths` / 符号链接立即整批 `HARD_DENY` 零内容返回；良性 `ENOENT` 或目录单项报错不阻断其余合法文件，审计日志完整记录全部规范路径。
  - `batch_patch`：单步支持跨最多 10 个文件、40 处唯一替换（原文件与修改后累计均硬限 `10 MB`），内置规范路径去重、字典序 `LockRepos` 跨仓库防死锁加锁、Phase-1 锁内全检 + Phase-2a 预写 `fsync` + Phase-2b 异常自动原位回滚。
  - `DevFSEditInput.Path` 改为 `omitempty` 并严格互斥校验，严守 8 工具正交面与 `destructiveHint` 不变量。
- **`gateway_status` 环境自省**：新增 `effective_sync_wait_sec`（当前客户端生效的软等待阈值）与按策略代数缓存的裸名 `missing_bins`（仅探测 `binaries.auto_allow` 缺失项，不暴露宿主机目录路径）。
- **macOS 菜单栏应用（`GDGMenuBar`）同步升级**：
  - 新增 `GDGMenuBarCore/BGJobMonitor.swift` 核心模块；`DaemonBootstrapper` 快捷复制命令补齐 `--client gemini-mac`；
  - `GatewayStore` 兼容解码可选 `kind` / `lane` / `display_cmd` / `timed_out` 并过滤瞬态 `task` 退出通知（仅长驻 `service` 退出触发桌面通知）；
  - `PopoverView` 展示脱敏单行 `display_cmd` 与 `服务` / `任务`（Lane B 附高危橙色）胶囊标签。

### 验证基线
- `go vet ./...` 零警告；`go test -race -count=1 ./...` 全部 7 个 Go 核心包（`audit`、`config`、`control`、`mcpserver`、`policy`、`runner`、`security`）全绿、0 data race；
- `swift test` 16/16 全绿（含 4 组新增 `BGJobMonitor` 过滤/摘要/兼容解码单测），`swift build -c release` 零警告。

---

### ⚡ 升级与生效方式

- **已安装 `v0.6.0+` / `v0.7.x` 的用户（推荐：应用内自动更新）**：
  - 点击菜单栏 **Gemini Dev Gateway** → 设置齿轮 → **检查更新… → 下载更新 → 重启并更新**（既有 `policy.yaml` 与审计日志自动保留，老配置自动无感注入 `gemini-mac: 15` 与 `max_detached_tasks: 8`）。
  - **重要（Gemini for Mac 用户刷新 MCP Schema）**：升级并重启应用后，请前往 **Gemini for Mac → 自定义 > 关联应用** 删除旧的 GDG 关联并重新添加一次（使用 `/Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac`），然后**新建一个对话**，即可解锁 `batch_read`、`batch_patch` 与 `dev_bg(action="wait" | "start" script)`；未重绑前旧客户端仍可经 `dev_bg(status/logs)` 优雅降级兼容。
- **终端一行命令安装 / 升级**：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
  ```
  > 如需本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。
- **手动安装（DMG / ZIP）**：
  1. 下载并打开 `Gemini-Dev-Gateway.dmg`（或解压 `Gemini-Dev-Gateway-v0.8.0.zip`）。
  2. 将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）** 后启动。
  > **Gatekeeper 提示（ad-hoc 签名 / 未公证版本）**：若系统拦截首次打开，可在「系统设置 → 隐私与安全性」点击 **「仍要打开」**，或执行：
  > ```bash
  > xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
  > ```

---

### 🔐 资产校验

每个发布资产均附带同名 `.sha256` 文件，可执行：

```bash
shasum -a 256 -c Gemini-Dev-Gateway-v0.8.0.zip.sha256
shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
```

**本版本仍为 ad-hoc 签名（未使用 Apple Developer ID 公证）**，代码签名与 SHA-256 随版本完整校验发布。
