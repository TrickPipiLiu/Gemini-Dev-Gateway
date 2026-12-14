## 🐛 v0.6.1 补丁版本更新说明

### 修复与优化
- **修复 `dev_exec` 与 `dev_bg` 未按 `extra_paths` 解析可执行文件的问题**：`launchd` 守护进程（`com.local.gdg`）默认运行在精简系统 `PATH` 下，原先 `os/exec.Command` 在启动子进程前使用守护进程自身 `PATH` 查找裸命令名，导致位于 `policy.yaml` `extra_paths`（如 `~/.local/bin`、`~/.dotnet`、`~/.cargo/bin`）中的白名单二进制/脚本报 `executable file not found in $PATH`。现已改为优先按合成后的子进程 `PATH`（前置 `extra_paths`）解析可执行文件路径，并补充回归单测 `TestRunBinaryResolvesFromExtraPaths`。

---

### ⚡ 推荐：终端一行命令安装 / 升级

```bash
curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
```

> 已安装 **v0.6.0** 的用户也可直接在菜单栏点击 **「检查更新 → 立即重启更新」** 完成后台自动升级；配置与审计日志默认保留。如需本机证书重签，可追加 `-s -- --sign-identity "你的证书名称"`。

### 📦 手动安装（DMG / ZIP）

1. 下载并打开 `Gemini-Dev-Gateway.dmg`，或将 `Gemini-Dev-Gateway-v0.6.1.zip` 解压。
2. 将 **Gemini Dev Gateway.app** 拖入 **Applications（应用程序）**。
3. 首次启动会自动初始化 `~/.config/gdg/policy.yaml`、注册 `com.local.gdg` LaunchAgent，并把 `gdg` 同步至 `~/.local/bin/gdg`（Gemini for Mac 默认沙盒可执行白名单内）。

> **Gatekeeper 提示（ad-hoc 签名 / 未公证版本）**：若系统拦截首次打开，可在「系统设置 → 隐私与安全性」点击 **「仍要打开」**，或执行：
> ```bash
> xattr -dr com.apple.quarantine "/Applications/Gemini Dev Gateway.app"
> ```

### 🔐 资产校验

每个发布资产均附带同名 `.sha256` 文件，可执行：

```bash
shasum -a 256 -c Gemini-Dev-Gateway-v0.6.1.zip.sha256
shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
```

**本版本仍为 ad-hoc 签名（未使用 Apple Developer ID 公证）**，代码签名与 SHA-256 由本仓库 CI 在 macOS Runner 上完成。
