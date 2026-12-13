# Gemini Dev Gateway 全链路开发、提交与发版规范

本文档定义本仓库从日常开发、本地自检、代码提交、持续集成（CI）到正式发版、紧急热修复（Hotfix）与异常回滚的完整标准流程，确保每次发布都通过全量 Go/Swift 门禁，并避免 `main` CI 与标签发版同时争抢 macOS Runner。

---

## 1. 日常开发与提交规范

编码约束、分支命名与安全不变量见 [CONTRIBUTING.md](../CONTRIBUTING.md)（[English](CONTRIBUTING.en.md)）。

### Conventional Commits（简体中文）

```text
<type>(<scope>): <简明描述>
```

- `feat`：新增功能（如 `feat(updater): 支持后台静默下载与原子替换`）
- `fix`：缺陷修复（如 `fix(control): 修复模式持久化写回失败`）
- `refactor` / `perf`：重构或性能优化
- `test`：补充或调整单元测试
- `docs`：纯文档更新（`ci.yml` 通过 `paths-ignore` 自动跳过）
- `ci` / `build`：CI、打包脚本或发版配置
- `chore`：版本号升级或杂项维护（如 `chore(release): 准备发布 v0.6.1`）

---

## 2. CI / Release 流水线职责分离

仓库将持续集成与正式发版拆分为两条独立工作流：

| 工作流 | 触发条件 | 并发策略 | 核心职责 |
| --- | --- | --- | --- |
| `.github/workflows/ci.yml` | 推送 `main`（忽略 `docs/**`、`*.md`、`LICENSE`）、PR 到 `main`、手动触发 | 同分支自动取消旧排队（`cancel-in-progress: true`） | Shell 语法校验、`go vet`、`go test -race`、`swift build -c release` 与 `swift test` |
| `.github/workflows/release.yml` | 仅推送 `v*` 标签 | 不取消（`cancel-in-progress: false`） | 校验 Tag / `BASE_VERSION` / `RELEASE_NOTES.md` / `CHANGELOG.md` / 文档版本一致性 → Go 与 Swift 全量测试 → 构建扁平自更新 ZIP 与 DMG → 发布 GitHub Release 的 4 个资产 |

---

## 3. 版本与构建号的单一来源

| 内容 | 唯一来源 | 校验方式 |
| --- | --- | --- |
| 版本号 | `scripts/build-app.sh` 的 `BASE_VERSION` | `release.sh --check` 与 `release.yml` 共同校验 |
| 构建号 | `scripts/build-app.sh` 的 `BASE_BUILD` | 必须与 `AppUpdateChecker` 回退构建号一致 |
| 回退版本/构建号 | `macos/GDGMenuBar/Sources/GDGMenuBarCore/Updater/AppUpdateChecker.swift` | 由 `release.sh --bump` 自动同步 |
| 发布说明 | `docs/RELEASE_NOTES.md` | 必须包含 `vX.Y.Z`，并直接作为标签附注与 Release 正文 |
| 变更日志 | `CHANGELOG.md` | 必须包含 `## [X.Y.Z]` |
| 用户文档版本 | `README.md` / `README.en.md` | 必须包含 `GDG_VERSION=X.Y.Z` |
| 安全支持范围 | `SECURITY.md` / `docs/SECURITY.en.md` | 必须包含当前 `X.Y.x` 支持行 |

日常开发构建仍使用 `<BASE_VERSION>-<git-sha>` 与时间戳构建号；只有 `--release-version` 构建才会固定为 `BASE_VERSION` + `BASE_BUILD`。

---

## 4. 标准发版 4 步流程

### 第一步：统一升级版本号并同步文档

```bash
./scripts/release.sh --bump 0.6.1
# 如需显式指定构建号：
./scripts/release.sh --bump 0.6.1 --build 2
```

该命令会同步 `scripts/build-app.sh` 的 `BASE_VERSION` / `BASE_BUILD` 与 `AppUpdateChecker` 的回退版本/构建号（未指定 `--build` 时自动 +1）。

随后必须按顺序更新以下文档：

1. `docs/RELEASE_NOTES.md`：**必更**，按新版本号撰写本版亮点与安装/升级说明（将直接作为 Git 标签附注和 GitHub Release 正文）。
2. `CHANGELOG.md`：新增 `## [X.Y.Z] - YYYY-MM-DD` 段落，未发布内容从 `[Unreleased]` 移入。
3. `README.md` 与 `README.en.md`：更新 `GDG_VERSION=X.Y.Z` 示例；若有面向用户的新特性、快捷键、安装方式或架构改动，同步更新中英文说明。
4. `SECURITY.md` 与 `docs/SECURITY.en.md`：次版本/大版本发布时更新支持版本表。
5. `DESIGN.md` 与 `docs/DESIGN.en.md`：架构、控制面端点或分发方式变化时同步更新。
6. 如发版流程本身变化，更新本文件。

### 第二步：本地门禁预检并推送 `main`

```bash
./scripts/release.sh --check
git add -A
git commit -m "chore(release): 准备发布 vX.Y.Z"
git push origin main
```

等待 GitHub Actions 中的 **CI** 变绿。`--check` 会执行：

- 分支必须为 `main`
- `BASE_VERSION` / `BASE_BUILD` 与 `AppUpdateChecker` 一致
- `docs/RELEASE_NOTES.md` 包含当前 `vX.Y.Z`
- `CHANGELOG.md` 包含 `## [X.Y.Z]`
- 中英文 `README` 包含 `GDG_VERSION=X.Y.Z`
- 中英文 `SECURITY` 包含当前 `X.Y.x` 支持行
- `bash -n install.sh scripts/build-app.sh scripts/build-dmg.sh scripts/release.sh`
- `go vet ./...`、`go test -race -count=1 ./...`
- `(cd macos/GDGMenuBar && swift test)`

### 第三步：创建附注标签并单独推送触发发版

```bash
./scripts/release.sh --tag
git push origin vX.Y.Z
```

`--tag` 会再次执行全部门禁（并额外要求工作区干净），以 `docs/RELEASE_NOTES.md` 作为附注内容创建标签。

> **为何不推荐 `git push origin main --tags` 同时推送？**
> 同时推送 `main` 与 `v*` 标签会让 CI 与 Release 流水线同时申请 macOS Runner，在免费配额下容易导致其中一条长时间 `queued`。先推 `main`、待 CI 通过后再推标签可完全错峰执行。

### 第四步：发版后端到端核验

等 **Release** 工作流完成后，核验以下 4 项：

1. GitHub Releases 页面 4 个资产齐全：
   - `Gemini-Dev-Gateway-v<ver>.zip`（扁平自更新包）与 `Gemini-Dev-Gateway-v<ver>.zip.sha256`
   - `Gemini-Dev-Gateway.dmg` 与 `Gemini-Dev-Gateway.dmg.sha256`
2. 下载后校验 SHA-256：

   ```bash
   shasum -a 256 -c Gemini-Dev-Gateway-v<ver>.zip.sha256
   shasum -a 256 -c Gemini-Dev-Gateway.dmg.sha256
   ```

3. `/releases/latest` 已指向新版本：

   ```bash
   gh api repos/TrickPipiLiu/Gemini-Dev-Gateway/releases/latest --jq '.tag_name'
   ```

4. 在上一版本的应用内点击 **「检查更新 → 下载并重启更新」**，验证下载、SHA-256 校验、签名校验、原子替换与重启正常；并验证一行命令安装：

   ```bash
   curl -fsSL https://raw.githubusercontent.com/TrickPipiLiu/Gemini-Dev-Gateway/main/install.sh | bash
   ```

---

## 5. 自动更新兼容性硬约束

应用内自动更新依赖固定的 Release 资产契约，发版时必须遵守：

1. **扁平 ZIP 结构**：`Gemini-Dev-Gateway-v<ver>.zip` 的顶层必须直接包含 `Gemini Dev Gateway.app`，不能多包一层目录。
2. **精确配对校验文件**：ZIP 必须附带同名 `Gemini-Dev-Gateway-v<ver>.zip.sha256`；自动更新器按文件名精确匹配，缺失即拒绝自动安装（Fail-Closed）。
3. **`/releases/latest` 语义**：自动更新器只读取 latest Release。**严禁在新版本发布后再补发旧版本 Release**，否则会把 latest 回退，导致已升级用户被降级拦截或反复提示。
4. **标签不可变**：严禁删除、移动或重新指向已对外发布的标签；已下载用户的 SHA-256 与本地缓存会因此冲突。修复一律通过递增 Patch 版本向前发布。
5. **签名策略**：默认使用 ad-hoc 签名（`CODESIGN_IDENTITY=-`），自动更新器允许 ad-hoc / 本地自签名 → ad-hoc 的平滑升级；若改为 Apple Developer ID，必须在仓库 Secrets 配置签名身份，并注意自动更新器禁止 Developer ID → 其他签名的降级。
6. **DMG 仅用于手动安装**：自动更新只消费扁平 ZIP；DMG 与 ZIP 都必须由同一标签的 `release.yml` 生成，避免内容不一致。

---

## 6. 紧急热修复（Hotfix）与发布异常回滚

### 紧急热修复

1. 在 `main`（或基于最新标签切出的 `fix/<问题名>` 分支）最小化修复缺陷并补充回归单测。
2. 递增 Patch 版本号（如 `0.6.0` → `0.6.1`）：`./scripts/release.sh --bump 0.6.1`。
3. 更新 `docs/RELEASE_NOTES.md` 与 `CHANGELOG.md` 说明修复内容。
4. 按第 4 节第 2–4 步完成正式发布。

### 发布异常回滚

- 若新版本在核验阶段发现严重问题：立即在 GitHub Releases 页面将其标记为 **Pre-release** 或删除该 Release，使 `/releases/latest` 自动回落到上一个稳定版本。
- 待热修复版本验证通过后再正式发布；**不要**通过重新打旧标签或复用版本号的方式回滚。

---

## 7. 发版人检查清单

- [ ] `./scripts/release.sh --bump X.Y.Z` 已执行，版本与构建号同步
- [ ] `docs/RELEASE_NOTES.md` 已按新版本撰写
- [ ] `CHANGELOG.md` 已新增 `## [X.Y.Z] - YYYY-MM-DD`
- [ ] `README.md` / `README.en.md` 的 `GDG_VERSION` 与功能说明已同步
- [ ] `SECURITY.md` / `docs/SECURITY.en.md` 支持版本表已同步
- [ ] `DESIGN.md` / `docs/DESIGN.en.md` 已按需同步
- [ ] `./scripts/release.sh --check` 全绿
- [ ] `main` CI 通过后再推送 `vX.Y.Z` 标签
- [ ] Release 4 个资产齐全且 SHA-256 校验通过
- [ ] 上一版本应用内自动更新与 `install.sh` 安装均已实测
