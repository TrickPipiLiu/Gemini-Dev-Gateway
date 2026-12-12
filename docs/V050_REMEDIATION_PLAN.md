# Gemini Dev Gateway (GDG) v0.5.0 上线复盘与深度治理修复方案

> **版本**: v1.0（目标发布版本：`v0.5.0`，基于 `v0.4.0-e59fa9c` 阶段 5 专家评审结论制定）  
> **触发背景**: Gemini for Mac（`1.153.4.1690`）在两端二进制与本地配置零变更前提下停止连接 `127.0.0.1:8770/mcp`，暴露单宿主耦合与零接入可观测性盲区；同步完成全量 Go/Swift 源码审计。  
> **范围**: Go 网关内核（`cmd/gdg`, `internal/{config,security,policy,runner,control,mcpserver}`）、macOS 菜单栏伴侣应用（`macos/GDGMenuBar`）、默认策略与文档（`configs/`, `README.md`, `DESIGN.md`, `SECURITY.md`）  
> **状态**: **Batch 1（P0）与 Batch 2（P1）代码实施已完成，待最终全量回归与打包验收**

---

## 1. 修复总览与批次规划

| 批次 | 优先级 | 主题 | 目标 | 核心交付物 |
| :--- | :--- | :--- | :--- | :--- |
| **Batch 1** | **P0** | 架构解耦、可观测性与安全清债 | 解除单宿主死锁、消灭黑盒失联、修复确定性数据/安全缺陷 | `gdg proxy-stdio` 桥接子命令、`/mcp` 接入指标与拒访日志、菜单栏双层连通态、UTF-8 安全截断、`CheckHardDenyScript` 绕过封堵、`trusted_repo_overrides` 承诺收敛 |
| **Batch 2** | **P1** | 性能并发与端侧体验加固 | 消除高负载 CPU 抖动、并发竞态与端侧状态乱序 | 真循环数组 `RingBuffer`、`BGManager.Start` 槽位预占、`Runner.Close()` 优雅退出、`GatewayStore` 指数退避与串行变更、`cargo` 安全模板 |
| **暂缓区** | **Deferred** | 反过度设计边界 | 避免安全回退与低 ROI 改动 | 菜单栏一键加白按钮、`fs.go` `O_NOFOLLOW` 系统调用改造、`GatewayStore` `since_seq` 增量轮询 |

---

## 2. Batch 1：P0 阻塞治理项（最高优先级）

### P0-1：新增 `gdg proxy-stdio` 多客户端桥接子命令（解除单宿主锁死）
- **涉及文件**：`cmd/gdg/main.go`、`internal/proxy/stdio.go`（新增）、`internal/proxy/stdio_test.go`（新增）、`README.md`、`README.en.md`
- **问题根因**：`GDG` 当前仅暴露 Streamable HTTP（`127.0.0.1:8770/mcp`），完全绑定 Gemini for Mac 的私有 `~/.gemini/config/mcp_config.json` 与服务端下发机制。一旦 Gemini 客户端停止发起请求，整个网关即陷入瘫痪，无法平滑切换到 Antigravity、Claude Desktop、Cursor 或 Gemini CLI 等标准 stdio MCP 客户端。
- **修复设计**：
  1. 在 `cmd/gdg/main.go` 新增子命令/模式 `gdg proxy-stdio`（支持 `--endpoint http://127.0.0.1:8770/mcp` 与可选 `--auth-token-env GDG_AUTH_TOKEN`）。
  2. **单守护进程架构不变**：`proxy-stdio` 不独立运行第二套策略引擎或 `BGManager`，而是从 `stdin` 逐行读取 JSON-RPC 请求，透明 POST 转发至常驻的 `127.0.0.1:8770/mcp`（自动附带合法 `Host` 头与 `Content-Type: application/json`，不携带 `Origin` 头），并将响应原样写回 `stdout`，从而**复用同一套审计流、后台任务与菜单栏 Kill Switch**。
  3. 当常驻守护进程未启动时，向 `stderr` 输出清晰指引并返回标准 JSON-RPC 错误（不静默挂死）。
  4. 为后续多客户端并发接入做好铺垫：在 `internal/runner/` 增加按规范化仓库根路径粒度的轻量写互斥锁（`repoWriteMu`），防止两个客户端并发执行 `dev_git commit` / `dev_fs_edit` 导致 `.git/index.lock` 冲突或覆盖。
- **验证标准**：
  - 单测模拟 `stdin -> proxy-stdio -> httptest MCP server -> stdout` 完成 `initialize`、`tools/list`、`tools/call(gateway_status)` 完整闭环。
  - 实机验证在 Antigravity / Claude Desktop / Gemini CLI 中通过 `command: "/Applications/Gemini Dev Gateway.app/Contents/MacOS/gdg", args: ["proxy-stdio"]` 成功拉取全部 8 个工具并共享菜单栏实时审计流。

### P0-2：补齐 MCP 接入可观测性与菜单栏双层状态（消灭“假绿灯”）
- **涉及文件**：`internal/security/security.go`、`cmd/gdg/main.go`、`internal/control/server.go`、`macos/GDGMenuBar/Sources/GDGMenuBar/{GatewayStore.swift,GDGMenuBarApp.swift,L10n.swift}`
- **问题根因**：
  1. `HTTPGuardDynamic` 拒绝非法 `Host`、`Origin` 或 `Authorization` 时仅返回 `403`/`401`，**完全不写日志**，导致排查握手失败时毫无痕迹。
  2. `DaemonBootstrapper.isGeminiMCPConfigured()` 仅检查 `mcp_config.json` 是否包含 `127.0.0.1:8770/mcp` 子串，客户端失联十余小时后菜单栏仍显示健康绿灯。
- **修复设计**：
  1. **接入层原子指标与脱敏拒访日志**：在 `internal/security/security.go` 新增轻量 `MCPStats`（原子计数器：`TotalRequests`、`RejectedRequests`、`LastRequestUnix`、`LastRejectedUnix`、`LastRejectReason`）。每次拒访通过 `log.Printf("[httpguard] rejected %s %s: reason=%s host=%q has_origin=%v", ...)` 记录脱敏日志（严禁打印 `Authorization` 原始值）。
  2. **UDS `/v1/status` 透出真实活跃度**：在 `control.StatusResponse` 新增 `mcp_total_requests`、`mcp_rejected_requests`、`last_mcp_request_at`（RFC3339 或空）、`last_mcp_reject_reason`。
  3. **菜单栏 UI 双层状态展示**：
     - 守护进程状态：运行中 / 未运行。
     - 客户端活跃状态：显示“最近 MCP 请求：X 分钟前”或“尚无客户端连接（已配置但未收到请求）”；若 `mcp_rejected_requests > 0`，显示最近一次拒访原因摘要。
     - 同步写入 `buildDiagnosticsReport()` 脱敏诊断报告。
- **验证标准**：单测验证触发 `Origin` 拒绝、`401` 鉴权失败与正常 `/mcp` 请求后，`/v1/status` 准确反映计数与时间戳，且日志不含任何 Token 明文。

### P0-3：`truncateHeadTail` UTF-8 字符边界安全截断
- **涉及文件**：`internal/runner/exec.go`、`internal/runner/runner_test.go`
- **问题根因**：`truncateHeadTail`（`exec.go:207`）直接使用 `s[:headBytes]` 与 `s[len(s)-tailBytes:]` 按字节硬切。当构建输出包含中文报错、日志或 Emoji 且总长超过 16 KB 时，极易从多字节 UTF-8 字符中间截断，产生非法 UTF-8 序列导致乱码或客户端 JSON 异常。
- **修复设计**：
  1. 新增辅助函数 `trimUTF8Prefix(s string, maxBytes int) string` 与 `trimUTF8Suffix(s string, maxBytes int) string`：
     - 前缀：从 `maxBytes` 向前退至最近的 `utf8.RuneStart(s[i])`（最多回退 3 字节）。
     - 后缀：从 `len(s)-maxBytes` 向后推进至最近的 `utf8.RuneStart(s[i])`（最多推进 3 字节）。
  2. 替换 `truncateHeadTail` 中的原始切片操作。
- **验证标准**：新增单测构造 > 20 KB 的纯中文、中英混排与 4 字节 Emoji 混合字符串，断言截断结果满足 `utf8.ValidString(out) == true` 且头部/尾部不出现 `\uFFFD` 损坏字符。

### P0-4：`CheckHardDenyScript` 绕过封堵与同用户信任边界透明化
- **涉及文件**：`internal/security/security.go`、`internal/security/p0_security_test.go`、`internal/policy/evaluator.go`、`SECURITY.md`、`docs/SECURITY.en.md`、`README.md`
- **问题根因**：
  1. `CheckHardDenyScript` 仅拦带 `-r`/`-R`/`--recursive` 的 `rm`，放行了 `rm -f ~/.zshrc` 等删除工作区外单文件的命令。
  2. 遇到 `env sudo ...`、`/usr/bin/env rm -rf /`、`bash -c "..."`、`sh -c "..."`、`python3 -c "..."` 等套壳命令时，`cmdBase` 命中外壳程序而非真实命令，直接绕过内层检查。
  3. 默认 `LaunchAgent` plist 未注入 `GDG_AUTH_TOKEN`，本机同用户非浏览器进程可直接无鉴权调用 `127.0.0.1:8770/mcp`（含 Lane B `elevated_exec`）。
- **修复设计**：
  1. **收紧 `rm` 校验**：无论是否带 `-r`，`rm` 的所有非 flag 目标参数均须通过 `pg.ValidateWorkspacePath(a, cwd)` 校验（禁止通过 `elevated_exec` 删除工作区外单文件）。
  2. **套壳命令递归/拦截检查**：
     - 对 `env` / `command` / `nohup` / `xargs` 剥离前缀参数后继续检查真实子命令；
     - 对 `sh`/`bash`/`zsh` 的 `-c <script>` 字面量参数递归调用 `CheckHardDenyScript` 进行内层 AST 校验；若 `-c` 后跟非字面量或动态展开，fail-closed 拒绝。
  3. **文档与威胁模型诚实披露**：在 `SECURITY.md` 与 `README.md` 显式说明：若未配置 `GDG_AUTH_TOKEN` 且客户端不支持自定义请求头，本机同用户的其他非浏览器进程可直接访问 `127.0.0.1:8770/mcp`；同步记录对不可信 Git 仓库 `.git/hooks` 的风险提示（并评估为 `dev_git` 提供可选 `disable_repo_hooks: true` 配置，默认开启或由策略控制）。
- **验证标准**：在 `p0_security_test.go` 新增用例验证 `rm -f ~/.zshrc`、`env sudo id`、`bash -c "rm -rf /"`、`sh -c "cat ~/.ssh/id_rsa"` 全部返回 `HARD_DENY`。

### P0-5：`trusted_repo_overrides` 与 `.gdg.yaml` 幽灵承诺收敛
- **涉及文件**：`internal/config/policy.go`、`configs/policy.example.yaml`、`DESIGN.md`、`docs/DESIGN.en.md`
- **问题根因**：`DESIGN.md` 第 5.1 节与 `policy.go:37` 均声明了 `trusted_repo_overrides` 及仓库根目录 `.gdg.yaml` 覆盖机制，但 `internal/policy/` 中完全没有任何实现代码，构成文档与代码的严重漂移。
- **修复设计（默认采用方案 A，反过度设计）**：
  - **方案 A（推荐，低风险高性价比）**：从 `config.Policy` 与 `policy.example.yaml` 移除未生效的 `trusted_repo_overrides` 字段（或在解析时若用户旧配置含该字段打印 `[warn] trusted_repo_overrides is not yet implemented and will be ignored` 以保持 YAML 向后兼容），并在 `DESIGN.md` 明确将其标注为 **Future Roadmap（未实现）**，彻底消除误导。
  - **方案 B（仅当明确需要多仓库差异化脚本白名单时启用）**：在 `Evaluator` 中按 `canonCWD` 向上查找 `.gdg.yaml`，对未命中 `trusted_repo_overrides` 的仓库仅合并 `deny_flags`/`hard_deny_paths`（只收紧），命中仓库才允许扩展 `allowed_scripts`，并配套 10+ 组安全越权单测。
- **验证标准**：采用方案 A 时，确保旧 `policy.yaml` 仍可零报错加载并输出明确提示日志，且 `DESIGN.md` 与代码能力 100% 对齐。

---

## 3. Batch 2：P1 性能并发与端侧体验加固

### P1-1：`RingBuffer` 升级为真定长循环缓冲区
- **涉及文件**：`internal/runner/bg.go`、`internal/runner/runner_test.go`
- **问题根因**：当前 `RingBuffer.Write` 满 1 MB 后每次写入都执行 `append(rb.buf[:0], rb.buf[excess:]...)`，导致高频日志输出时每次小写入都触发 $O(N)$ 1 MB 内存搬移。
- **修复设计**：改为固定容量 `[]byte` + `writePos` + `full` 双状态循环数组：`Write` 仅做最多两段 `copy`（$O(\text{len}(p))$），`TailLines` 仅在读取时按 `[writePos:max] + [0:writePos]` 拼装顺序视图。
- **验证标准**：单测验证单次超长写入、多次跨回绕边界写入与 `TailLines` 顺序正确性；新增 Benchmark 验证满载下写入耗时稳定在微秒级、零额外大块分配。

### P1-2：`BGManager.Start` 竞态修复与 `Runner` 生命周期收口
- **涉及文件**：`internal/runner/bg.go`、`internal/runner/exec.go`、`cmd/gdg/main.go`、`internal/runner/runner_test.go`
- **问题根因**：
  1. `BGManager.Start` 检查 `activeCount >= MaxBGJobs` 后先 `Unlock()` 再 `cmd.Start()`，并发请求可击穿上限。
  2. `NewRunner` 启动的 `go r.pruneLoop()` 无退出信号，测试和重启场景下永久泄漏 Goroutine。
- **修复设计**：
  1. 在 `BGManager` 增加 `pending int` 计数：持锁判断 `activeCount + pending >= MaxBGJobs`，通过后 `pending++` 再解锁执行 `cmd.Start()`；无论成功或失败均持锁 `pending--`（成功时同步写入 `m.jobs[id]`）。
  2. 为 `Runner` 增加 `stopCh chan struct{}` 与 `Close()` 方法（`select { case <-r.stopCh: return; case <-ticker.C: ... }`），并在 `cmd/gdg/main.go` 优雅停机时 `defer run.Close()`。
- **验证标准**：新增 `go test -race` 并发压测：10 个 goroutine 同时调用 `BGManager.Start`（`MaxBGJobs = 2`），断言严格只有 2 个成功、8 个命中上限拒绝。

### P1-3：`GatewayStore.swift` 指数退避探活与变更串行化
- **涉及文件**：`macos/GDGMenuBar/Sources/GDGMenuBar/GatewayStore.swift`
- **问题根因**：`startGateway()` 盲等 `800ms` 后仅刷新一次（冷启动慢时仍显示离线）；`setMode` / `mutateWorkspace` / `stopJob` 各自 `Task.detached` 并发发出，快速连按 `⌘1`/`⌘2`/`⌘3` 存在后发先至覆盖 UI 的竞态。
- **修复设计**：
  1. `startGateway()` 改为有限次指数退避探活（100ms → 200ms → 400ms → 800ms，总计最多 4 次），探通即刻结束 `isBootstrapping`。
  2. 在 `GatewayStore` 引入串行变更链（追踪 `lastMutationTask` 或采用 `actor` 串行队列），保证模式切换与工作区变更严格按用户操作顺序执行与回写状态。
- **验证标准**：`swift build -c release` 零警告；实机连续快速按 `⌘1`→`⌘2`→`⌘3` 验证最终 UI 与 `/v1/status` 模式完全一致。

### P1-4：默认策略模板补充 `cargo` 只读与构建安全子命令
- **涉及文件**：`configs/policy.example.yaml`、`internal/config/policy_test.go`
- **问题根因**：实际开发 Rust 项目（如 `Facet/core`）时 `cargo clippy` 被 `exec.binary_not_allowlisted` 拦截，造成高频中断。
- **修复设计**：在 `configs/policy.example.yaml` 的 `binaries.auto_allow` 新增 `cargo` 规则：
  ```yaml
  cargo:
    subcommands: ["check", "clippy", "test", "build", "fmt", "metadata", "tree"]
  ```
  严禁默认放行 `cargo run` / `cargo install`（保持任意可执行入口走 Lane B 人工审批）。
- **验证标准**：单测验证 `cargo clippy --workspace` 返回 `AUTO_ALLOW`，`cargo run` 返回 `ESCALATION_REQUIRED`。

---

## 4. 暂缓项与反过度设计边界

以下项目经专家评审明确**不纳入 v0.5.0**，避免扩大攻击面或投入低性价比改造：

1. **菜单栏审计流“一键将拦截命令加入白名单”**：缺乏命令级风险分级前，极易误将 `cargo run`/`node`/`python3` 等 RCE 入口一键加入 `AUTO_ALLOW`，击穿安全边界。
2. **`internal/runner/fs.go` 改用底层 `syscall.O_NOFOLLOW`**：当前已有 `realpath` + `os.Lstat` + 同目录原子重命名，单机同用户场景下剩余 TOCTOU 窗口极窄，收益远低于跨平台维护成本。
3. **`GatewayStore` 增量审计游标 `since_seq`**：当前 15 条事件 JSON 载荷不足 4 KB，2.5s 轮询开销可忽略，暂无需引入游标同步复杂度。

---

## 5. 实施顺序与发布验证清单

### 推荐执行节奏
1. **第一步（核心止血）**：`P0-2`（可观测性与双层状态）+ `P0-1`（`gdg proxy-stdio` 多客户端桥接）——立刻解决“无法连接 Gemini 时网关不可用”及“失联无感知”两大痛点。
2. **第二步（内核清债）**：`P0-3`（UTF-8 安全截断）+ `P0-4`（`CheckHardDenyScript` 绕过封堵与文档透明化）+ `P0-5`（幽灵配置收敛）。
3. **第三步（P1 加固与打包）**：`P1-1` → `P1-2` → `P1-3` → `P1-4` → 全量回归与 DMG 打包。

### 发布前强制验收门禁
- [x] **Go 静态检查与竞态测试**：`go vet ./...` 零警告；`go test -race ./...` 全包全绿（含新增 `stdio_bridge`、UTF-8 截断、`BGManager` 并发上限压测、`CheckHardDenyScript` 绕过、`cargo` 模板单测；`BenchmarkRingBufferWriteSteadyState` 稳态 `7.884 ns/op, 0 allocs/op`）。
- [x] **文档与实现 100% 对齐核查**：`DESIGN.md`、`README.md`、`README.en.md`、`SECURITY.md`、`docs/SECURITY.en.md`、`CHANGELOG.md` 与实际代码能力完全一致。
- [ ] **Swift Release 构建与签名验证**：`swift build -c release` 已零警告通过；待执行 `make install` / `bash scripts/build-dmg.sh` 并通过 `codesign --verify --deep --strict`。
- [ ] **多客户端实机验收**：
  - [ ] `gdg proxy-stdio` 在至少 1 个 stdio MCP 客户端（如 Antigravity / Claude Desktop / Gemini CLI）中成功执行 `gateway_status`、`dev_exec`、`dev_git`。
  - [ ] 菜单栏正确区分「守护进程运行中」与「最近客户端请求时间 / 未收到请求」，并能在触发 `Origin` 拒绝时展示脱敏拒访状态。
- [ ] **规范提交**：完成预提交代码审查，使用规范简体中文 Conventional Commits 信息提交（已更新 `CHANGELOG.md`）。
