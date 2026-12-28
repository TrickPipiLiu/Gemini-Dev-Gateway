## ⚡ v0.7.0 版本更新说明

### 新增亮点
- **`TURBO`（极速审批）运行模式**：新增第四档运行模式 `TURBO`（默认仍为 `AUTO_DEV`）。在 `TURBO` 模式下，Lane A（零弹窗通道）的 `dev_shell_safe` 与 `dev_exec` 跳过严格白名单与 Bash AST 节点白名单限制，工作区内任意研发命令与脚本（含 `python3 - << 'EOF'` heredoc、循环、变量、`psql`、`uv run` 与工作区相对路径脚本如 `.venv/bin/python`）均可**零弹窗自动放行**。
- **确定性内核安全护栏不降级**：`TURBO` 模式下新增 `CheckHardDenyCommand`、`UnwrapCommandArgs`、`ExtractGitSubcommand` 与 `InspectShellGitCalls`，继续强制工作区边界校验、内核硬拒绝红线（拦截 `sudo`/`su`/`mkfs`/`dd of=/dev/`、工作区外 `rm` 与 `rm -rf /`、敏感路径 `~/.ssh`/`.aws`/`.env`/私钥）以及 Git 远端/改写历史审批（`git push`/`reset`/`rebase`/`clean`/`tag`/`cherry-pick` 仍自动升级至 `elevated_git_remote` 弹原生审批卡，`git -c`/`-C` 等禁用参数仍硬拒绝）。
- **菜单栏极速模式 UI 与定时回退**：菜单栏新增第四档 **极速（`⌘4`）** 紫色模式卡、18pt 模板图标右下角闪电角标，以及可选 `30m` / `1h` / `2h` 定时自动恢复回「自动（`AUTO_DEV`）」模式；Kill Switch 仍可一键从 `TURBO` 锁定回 `READ_ONLY`。
- **MCP 工具描述引导升级**：保持 8 个工具清单与 `destructiveHint` 不变量不变，更新 `gateway_status`、`dev_exec`、`dev_shell_safe` 与 `elevated_exec` 描述，引导模型优先走零弹窗 Lane A，仅在收到 `ESCALATION_REQUIRED` 时再回落 `elevated_exec`。

### 修复与优化
- **工作区相对路径可执行文件解析**：`runner.resolveExecutable` 现将带路径分隔符的相对可执行路径（如 `.venv/bin/python`、`./scripts/run.sh`）按 `cwd` 解析（而非守护进程自身工作目录），并补充回归单测 `TestRunBinaryResolvesRelativePathAgainstCWD`。
- **文档全面完善**：补齐中英文 `README` 的前置检查、Gemini for Mac 原生本地 MCP 4 步接入与常见问题排查指南、四档运行模式对比表，并同步更新 `DESIGN` 与 `SECURITY` 信任边界说明。

---

### 🚀 新版本如何操作生效（升级与启用步骤）

#### 第一步：安装或升级至 `v0.7.0`
- **已安装 `v0.6.0+` 的用户（应用内自动更新）**：点击菜单栏 **Gemini Dev Gateway** → 设置齿轮 → **检查更新… → 下载更新 → 重启并更新**（配置与审计日志自动保留）。
- **终端一行命令安装 / 升级（推荐）**：
  ```bash
  curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
  ```
  > 如需本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。
- **手动安装（DMG / ZIP）**：下载并打开 `Gemini-Dev-Gateway.dmg`（或解压 `Gemini-Dev-Gateway-v0.7.0.zip`），将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）** 后启动。
  > **Gatekeeper 提示（ad-hoc 签名 / 未公证版本）**：若首次打开被系统拦截，可在「系统设置 → 隐私与安全性」点击 **「仍要打开」**，或执行：
  > ```bash
  > xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
  > ```

#### 第二步：启动新版网关并切换至「极速模式（可选）」
1. 打开 `/Applications/Gemini Dev Gateway.app`：首次启动会自动升级收敛后台 `com.local.gdg` 守护进程，并将新版实体二进制同步至 `~/.local/bin/gdg`。
2. 确认菜单栏已添加受信任工作区目录（`+`），按需点击菜单栏模式卡的 **极速**（或快捷键 **`⌘4`**）开启极速审批——此时顶部菜单栏图标右下角会显示闪电角标，并可按需点击 `30m` / `1h` / `2h` 定时自动恢复回「自动」模式。

#### 第三步：在 Gemini for Mac 刷新本地 MCP 工具描述缓存（关键！）
Gemini for Mac 会在初次关联时将 MCP 工具描述持久化缓存至本地数据库，升级至 `v0.7.0` 后请完成一次刷新，使模型能主动将 `python3 - << 'EOF'` 等脚本路由至零弹窗的 `dev_shell_safe`：
1. 打开 **Gemini for Mac** → 左侧 **自定义 > 关联应用**（或 `⌘,` **设置 > 关联的应用**）。
2. 删除旧的 GDG 关联项，点击 **添加自定义应用 → 本地 MCP**，填入：
   - **名称**：`GDG`（若本机同时在 `~/.gemini/config/mcp_config.json` 配置了 `gdg`，请改名为 `GDG-Mac`）
   - **命令**：`/Users/<你的用户名>/.local/bin/gdg proxy-stdio --client gemini-mac`（也可在菜单栏 **设置（`⌘,`）→ 客户端接入** 一键复制）
   - **沙盒设置**：保持默认即可
3. 点击 **继续** → 确认列出 **8 个可用函数** → 点击 **关联**。
4. **新建一个对话**，发送 `@GDG 查看当前网关状态` 确认返回 `mode: "TURBO"`（或当前所选模式）后，即可零弹窗执行工作区内 Python heredoc 与研发脚本。

---

### 🔐 资产校验

每个发布资产均附带同名 `.sha256` 文件，可执行：

```bash
shasum -a 256 -c Gemini-Dev-Gateway-v0.7.0.zip.sha256
shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
```

**本版本仍为 ad-hoc 签名（未使用 Apple Developer ID 公证）**，代码签名与 SHA-256 由本仓库 CI 在 macOS Runner 上完成。
