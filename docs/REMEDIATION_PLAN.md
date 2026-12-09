# Gemini Dev Gateway (GDG) 全方位审查修复方案

> **版本**: v1.1（已全部实施验收，对应提交 `47256fe` / `v0.3.0-47256fe`）  
> **范围**: Go 网关内核（`cmd/gdg`, `internal/*`）、macOS SwiftUI 伴侣应用（`macos/GDGMenuBar`）、打包与安装脚本（`scripts/*`）、默认策略与文档（`configs/`, `README.md`, `DESIGN.md`）  
> **状态**: **Batch 1（P0）、Batch 2（P1）、Batch 3（P1/P2）及复审补充项已全部落地并通过 `-race` 与实机验证。**

---

## 1. 修复总览与验收状态

| 批次 | 优先级 | 主题 | 状态 | 核心交付物 |
| :--- | :--- | :--- | :--- | :--- |
| **Batch 1** | **P0** | 安全边界加固 | ✅ 已完成 | 读命令工作区隔离（含 `grep`/`rg` 模式位豁免与 `RecommendedTool: elevated_exec`）、Hard-Deny AST/短参/赋值补强、FS 5 MB 上限与符号链接防护、HTTP 恒定时间鉴权与请求体限流、审计日志脱敏 |
| **Batch 2** | **P1** | 架构升级收敛与工程健壮性 | ✅ 已完成 | `version`/`binary_sha256` 单一真相与 `CryptoKit.SHA256` 无时钟依赖升级检测、`BGManager` 已退出任务 GC、`UnixSocketClient` `SO_NOSIGPIPE`/错误处理、`//go:embed` 内嵌模板、`audit.Logger` 降级日志、补齐 `config`/`audit` 与 P0 安全单测 |
| **Batch 3** | **P1/P2** | macOS HIG 体验与开源卫生 | ✅ 已完成 | 空工作区首次引导卡片、`中 \| EN` 双态语言胶囊、`EventRow` Hover 与行内复制反馈、`⌘R`/`⌘,`/`⌘Q` 快捷键与版本号诊断栏、`README.md` 信任边界说明 |

---

## 2. Batch 1：P0 安全边界加固（最高优先级）

### P0-1：`dev_exec` 读文件类命令强制工作区路径隔离
- **涉及文件**：`internal/policy/evaluator.go`、`configs/policy.example.yaml`、`internal/policy/evaluator_test.go`
- **问题根因**：`dev_fs_edit` 严格限制在 `workspaces` 内，但 `dev_exec` 放行的 `cat`/`head`/`tail`/`ls`/`wc`/`find`/`rg`/`fd` 仅校验了 `cwd` 和 `hard_deny_paths`，导致 `cat /etc/passwd`、`ls ~/` 等工作区外读取直接 `AUTO_ALLOW`。
- **修复设计**：
  1. 在 `config.BinaryRule` 新增可选布尔字段 `workspace_paths_only: bool`（YAML tag：`workspace_paths_only`）。
  2. 在 `configs/policy.example.yaml` 为 `cat`、`head`、`tail`、`ls`、`wc`、`find`、`rg`、`fd` 启用 `workspace_paths_only: true`。
  3. 在 `Evaluator.EvaluateExec` 中，若命中 `rule.WorkspacePathsOnly`，遍历 `args`：
     - 跳过纯 flag（以 `-` 开头且不含 `=`）；对 `--flag=value` 提取 `value`。
     - 允许 `/dev/null` 例外；对 `rg`/`grep`/`find` 等命令，继续兼容 `IsBareNonExistentToken`（不把搜索词误判为路径）。
     - 对所有路径形态参数（含 `/`、`\`、以 `~` 开头、或磁盘上存在）强制调用 `pg.ValidateWorkspacePath(cand, canonCWD)`，越界则直接 `HARD_DENY`（`rule_id: "workspace.arg_boundary"`）。
- **验证标准**：新增单测验证 `cat /etc/passwd`、`ls ~/`、`head -n 5 /etc/hosts` 均返回 `HARD_DENY`，而 `cat ./go.mod`、`grep -rn id_rsa .`、`find . -maxdepth 2 -name *.go` 正常 `AUTO_ALLOW`。

### P0-2：`CheckHardDenyScript` 与 `extractPathCandidates` 补强
- **涉及文件**：`internal/security/security.go`、`internal/security/security_test.go`
- **问题根因**：
  1. `extractPathCandidates` 对无 `=` 的短参粘连（如 `-f~/.ssh/id_rsa`、`-T/Users/.../.env`）因 `strings.HasPrefix(arg, "-")` 返回 `nil`，导致绕过 `hard_deny_paths` 扫描。
  2. `CheckHardDenyScript` 的 `wordToApproxString` 仅展开 `Lit`/`SglQuoted`/`DblQuoted`/`ParamExp`，未处理 `CmdSubst`（`$(...)`）与 `ProcSubst`（`<(...)`）内的字面路径；虽 `syntax.Walk` 会访问子节点，但对 `rm -rf -- /` 中的 `--` 终止符缺少显式处理。
- **修复设计**：
  1. 增强 `extractPathCandidates(arg)`：当 `arg` 以单短横线 `-` 开头（非 `--`）且长度 > 2、不含 `=` 时，若 `arg[2:]` 包含 `/`, `~`, `.` 或磁盘路径特征（如 `-f~/.ssh/id_rsa`），同时提取 `arg[2:]` 作为候选路径。
  2. 在 `CheckHardDenyScript` 的 `rm` 检查中正确识别 `--` 参数结束符，确保 `rm -rf -- /`、`rm -rf -- ~`、`rm -rf -- /tmp/outside` 全部命中 `HARD_DENY`。
  3. 在 `CheckHardDenyScript` 中补充对 `syntax.Assign`（如 `P=~/.ssh/id_rsa; cat "$P"`）右侧值的 `hard_deny_paths` 扫描，阻断最常见的变量赋值间接引用绕过。
- **验证标准**：新增单测覆盖 `-f~/.ssh/id_rsa`、`rm -rf -- /`、`P=~/.ssh/id_rsa; cat "$P"`、`cat $(echo ~/.ssh/id_rsa)` 全部返回 `HARD_DENY`。

### P0-3：`dev_fs_edit` 写/补丁体积限制与符号链接防护
- **涉及文件**：`internal/runner/fs.go`、`internal/runner/runner_test.go`
- **问题根因**：`ReadFile` 有 1 MB 上限，但 `WriteFileAtomic` 与 `PatchFileAtomic` 无体积限制；且 `PatchFileAtomic` 读取目标前未校验 `os.Lstat` 是否为符号链接，存在 TOCTOU 替换风险。
- **修复设计**：
  1. 新增 `const maxWriteBytes = 5 * 1024 * 1024`（5 MB）。`WriteFileAtomic` 校验 `len(content) <= maxWriteBytes`；`PatchFileAtomic` 先 `os.Lstat(canonPath)` 拒绝符号链接并校验 `info.Size() <= maxWriteBytes` 后再读。
  2. `ReadFile` 同步改用 `os.Lstat` 校验目标非符号链接后再读取，消除路径校验后的符号链接替换窗口。
- **验证标准**：单测验证超限写入/补丁被拒、指向工作区外的符号链接读写被拒。

### P0-4：`HTTPGuard` 恒定时间鉴权 + 全链路请求体上限
- **涉及文件**：`internal/security/security.go`、`cmd/gdg/main.go`、`internal/control/server.go`
- **问题根因**：`Authorization` 使用普通字符串比较（时序侧信道）且启动时冻结 env；`/mcp` 与 UDS 控制面均无 `http.MaxBytesReader`。
- **修复设计**：
  1. `HTTPGuard` 使用 `crypto/subtle.ConstantTimeCompare` 校验 `Bearer <token>`，并支持传入 `func() string` 动态读取最新配置中的 `auth_token_env`。
  2. `/mcp` 入口包裹 `http.MaxBytesReader(w, r.Body, 8<<20)`（8 MB，适配大文件 `dev_fs_edit`）；UDS 控制面 `/v1/mode`、`/v1/bg/stop` 包裹 `http.MaxBytesReader(w, r.Body, 64<<10)`（64 KB）。
- **验证标准**：单测验证错误/正确 Token 鉴权、超限 Body 返回 `413` / 错误。

### P0-5：审计日志与 UI 活动流敏感信息脱敏
- **涉及文件**：`internal/audit/logger.go`、`internal/audit/logger_test.go`
- **问题根因**：`audit.Logger.Log` 直接落盘原始 `Command`/`Args`/`Reason`/`Error`，若命令包含 `Bearer` Token、JWT、私钥或连接串密码，会明文写入 `~/.local/state/gdg/audit.jsonl` 并透出到菜单栏面板。
- **修复设计**：在 `Logger.Log(ev)` 入口调用 `security.RedactSecrets` 清洗 `ev.Command`、`ev.Args`（拷贝新切片避免修改调用方）、`ev.Reason`、`ev.Error`。
- **验证标准**：新增 `internal/audit/logger_test.go` 验证含 Token/密码的审计事件落盘与 `RecentEvents()` 均已脱敏为 `[REDACTED_SECRET]`。

---

## 3. Batch 2：P1 架构升级收敛与工程健壮性

### P1-1：单一版本真相 + 二进制 SHA-256 精确升级检测
- **涉及文件**：`cmd/gdg/main.go`、`internal/mcpserver/server.go`、`internal/control/server.go`、`scripts/build-app.sh`、`macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift`、`macos/GDGMenuBar/Sources/GDGMenuBar/DaemonBootstrapper.swift`
- **问题根因**：MCP Server 硬编码 `0.3.0-phase2`；`DaemonBootstrapper` 用 `mtime > daemonStart + 2s` 判断 DMG 拖拽升级，若下载的是旧时间戳预编译 Release DMG 会漏检。
- **修复设计**：
  1. 在 `cmd/gdg/main.go` 定义 `var Version = "dev"`，`scripts/build-app.sh` 通过 `-ldflags="-s -w -X main.Version=${VERSION}"` 注入统一版本，同步透传给 `mcpserver.New`、`control.NewServer` 及启动日志。
  2. `control.Server` 启动时计算当前自身可执行文件（`os.Executable()`）的 `exe_path` 与 `binary_sha256`，通过 `GET /v1/status` 返回 `version`、`exe_path`、`binary_sha256`。
  3. `DaemonBootstrapper.needsDaemonReload(runningExePath:runningSHA256:)` 直接用 `CryptoKit.SHA256` 计算包内 `Contents/MacOS/gdg` 哈希并与运行中守护进程比对——**彻底摆脱 `mtime` 与时钟依赖**，无论 DMG 打包时间早晚、路径是否变化都能 100% 精确触发升级重载。

### P1-2：`BGManager` 已退出任务内存回收
- **涉及文件**：`internal/runner/bg.go`、`internal/runner/runner_test.go`
- **问题根因**：已退出的 `bgJob`（含最高 1 MB `RingBuffer`）永久留在 `m.jobs` map 中，长期运行会缓慢泄漏内存。
- **修复设计**：为 `bgJob` 记录 `exitedAt time.Time`；`reapLoop` 每分钟清理退出超过 30 分钟的已完成任务，并在 `Start()` 时保持已完成历史不超过 20 条（按退出时间淘汰最旧项）。

### P1-3：`UnixSocketClient` 网络健壮性加固
- **涉及文件**：`macos/GDGMenuBar/Sources/GDGMenuBar/UnixSocketClient.swift`
- **问题根因**：缺少 `SO_NOSIGPIPE`（对端断连可能触发 `SIGPIPE` 导致 App 闪退）；`Darwin.read` 遇到 `-1`（`EAGAIN` 超时或 `EINTR`）被静默当作 EOF，可能返回半包 JSON。
- **修复设计**：
  1. 创建 socket 后立即设置 `SO_NOSIGPIPE = 1`。
  2. `write` 与 `read` 循环遇到 `EINTR` 自动重试；`read` 返回 `-1` 且非 `EINTR` 时显式抛出 `UnixSocketError.readFailed(errno)`，杜绝截断半包误解析。

### P1-4：`audit.Logger` 错误可观测性与基础包单测补齐
- **涉及文件**：`internal/audit/logger.go`、`internal/audit/logger_test.go`、`internal/config/policy_test.go`
- **修复设计**：
  1. `audit.Logger.Log` 在 `OpenFile`/`Write`/`Marshal` 失败时通过 `log.Printf("[audit] ...")` 输出降级告警，不再静默吞错。
  2. 新增 `internal/audit/logger_test.go`（覆盖脱敏、`Seq` 单调递增、日志轮转与备份保留）。
  3. 新增 `internal/config/policy_test.go`（覆盖默认值填充、坏 YAML 拒绝、`overrideMode` 热重载保留、`Generation()` 递增）。

---

## 4. Batch 3：P1/P2 UI 体验打磨与开源卫生

### P1-5：首次启动空工作区引导卡片
- **涉及文件**：`macos/GDGMenuBar/Sources/GDGMenuBar/GDGMenuBarApp.swift`、`L10n.swift`
- **修复设计**：当 `store.connected && store.workspaces.isEmpty` 时，渲染醒目的橙色提示卡（图标 + 简明说明："尚未配置允许的工作区，当前所有操作将被安全拦截" + 一键按钮「打开 policy.yaml」），打通 DMG 新用户首次上手闭环。

### P1-6：语言双态高亮胶囊 + `EventRow` Hover 与行内复制反馈
- **涉及文件**：`macos/GDGMenuBar/Sources/GDGMenuBar/GDGMenuBarApp.swift`、`L10n.swift`
- **修复设计**：
  1. 顶部语言切换改为 `中 | EN` 双态分段胶囊，当前激活语言高亮，消除"显示当前语言还是目标语言"的歧义。
  2. 为 `EventRow` 增加 `.onHover` 柔和背景高亮与手型光标；点击复制后在当前行右侧短暂显示绿色 `checkmark` 图标（1.5s），反馈就近可见。

### P2-1：标准快捷键、版本诊断展示与 `GatewayStore` Task 取消
- **涉及文件**：`GDGMenuBarApp.swift`、`GatewayStore.swift`
- **修复设计**：
  1. 为按钮补充 macOS 快捷键：`⌘R` 刷新、`⌘,` 打开 `policy.yaml`、`⌘Q` 退出。
  2. 底部左侧以柔和等宽字体展示版本号（如 `v0.3.0-4ffded3`），Tooltip 显示运行中 `gdg` 路径。
  3. `GatewayStore` 用 `refreshTask: Task<Void, Never>?` 替代手写 `isRefreshing` 布尔锁。

### P2-2：开发调试脚本归档
- **涉及文件**：`run-probe.sh`、`scripts/mcp_call.py`、`scripts/tool_matrix.py`
- **修复设计**：保留现有主路径脚本（`build-app.sh`、`build-dmg.sh`、`install-menubar.sh`、`uninstall.sh`、`generate-icon.swift`、`install-launchd.sh`），在 `README.md` 明确标注 `build-dmg.sh` / `install-menubar.sh` 为标准 macOS 安装入口。

---

## 5. 验证与发布检查清单

- [x] **Go 全量静态检查与竞态测试**：`go vet ./...` 零警告；`go test -race ./...` 全部 7 个核心包（`audit`、`config`、`control`、`mcpserver`、`policy`、`runner`、`security`）全绿。
- [x] **Swift Release 构建与分层签名**：`swift build -c release` 零警告；`bash scripts/build-dmg.sh` 产出同步的 `dist/Gemini Dev Gateway.app` 与 `dist/Gemini-Dev-Gateway.dmg`（`v0.3.0-47256fe`）；`codesign --verify --deep --strict` 校验通过。
- [x] **本机原子升级与 SHA-256 自动热切换实测**：替换 `/Applications/Gemini Dev Gateway.app` 并启动后，`DaemonBootstrapper` 自动检测到包内 `gdg` 哈希变化并重载 `com.local.gdg`，`gateway_status` 确认在线版本 `0.3.0-47256fe`。
- [x] **策略模板对齐与模式位豁免**：`configs/policy.example.yaml` 已对齐 `grep` 与 `find` 9 项 `deny_flags`；`grep -rn /Users/ .` 正常 `AUTO_ALLOW`，`grep -rn root /etc/passwd` 准确 `HARD_DENY`（附 `RecommendedTool: elevated_exec`）。
- [x] **规范 Git 提交**：已提交至 `main`（`47256fe`）。
