import Foundation

enum AppLanguage: String, CaseIterable, Identifiable {
    case zh = "zh"
    case en = "en"

    var id: String { rawValue }

    static var defaultLanguage: AppLanguage {
        if let first = Locale.preferredLanguages.first, first.lowercased().hasPrefix("zh") {
            return .zh
        }
        return .en
    }

    var toggleLabel: String {
        switch self {
        case .zh: return "EN"
        case .en: return "中文"
        }
    }

    var toggled: AppLanguage {
        self == .zh ? .en : .zh
    }
}

struct L10n {
    let lang: AppLanguage

    var appTitle: String { lang == .zh ? "Gemini 开发网关" : "Gemini Dev Gateway" }
    var offline: String { lang == .zh ? "已离线" : "Offline" }
    var backgroundJobs: String { lang == .zh ? "后台任务" : "Background Jobs" }
    var jobKindService: String { lang == .zh ? "服务" : "Service" }
    var jobKindTask: String { lang == .zh ? "任务" : "Task" }
    var stop: String { lang == .zh ? "停止" : "Stop" }
    var killSwitchIdle: String { lang == .zh ? "停止全部任务并锁定只读" : "Stop All Jobs & Lock (Read-Only)" }
    var killSwitchArmed: String { lang == .zh ? "再次点击确认停止并锁定" : "Click again to confirm Stop & Lock" }
    var recentActivity: String { lang == .zh ? "最近活动" : "Recent Activity" }
    var copied: String { lang == .zh ? "已复制" : "Copied" }
    var noEvents: String { lang == .zh ? "暂无执行记录。" : "No commands recorded yet." }
    var openPolicy: String { lang == .zh ? "打开 policy.yaml" : "Open policy.yaml" }
    var openPolicyFix: String { lang == .zh ? "打开 policy.yaml 修复" : "Open policy.yaml to Fix" }
    var reloadErrorTitle: String { lang == .zh ? "policy.yaml 热重载失败（已保留旧规则）" : "policy.yaml Reload Failed (Previous Policy Kept)" }
    var refresh: String { lang == .zh ? "刷新" : "Refresh" }
    var quit: String { lang == .zh ? "退出" : "Quit" }
    var ruleLabel: String { lang == .zh ? "规则" : "Rule" }
    var reasonLabel: String { lang == .zh ? "原因" : "Reason" }
    var traceLabel: String { lang == .zh ? "追踪" : "Trace" }
    var clientLabel: String { lang == .zh ? "来源" : "Client" }
    var clickToCopy: String { lang == .zh ? "点击复制详情" : "Click to copy details" }
    var switchLangHelp: String { lang == .zh ? "切换为英文界面" : "Switch to Chinese UI" }
    var launchAtLogin: String { lang == .zh ? "开机自启" : "Launch at Login" }
    var approveLoginItem: String { lang == .zh ? "前往系统设置批准" : "Approve in Settings" }
    var startGateway: String { lang == .zh ? "启动网关服务" : "Start Gateway" }
    var startingGateway: String { lang == .zh ? "正在启动…" : "Starting…" }
    var noWorkspacesTitle: String { lang == .zh ? "尚未配置允许的工作区" : "No Workspaces Configured" }
    var noWorkspacesDesc: String {
        lang == .zh
            ? "当前处于安全拒绝状态。点击右侧按钮添加一个或多个受信任的项目目录即可开始使用。"
            : "Fail-closed mode active. Add one or more trusted project folders to get started."
    }
    var configureNow: String { lang == .zh ? "添加目录" : "Add Folder" }
    var addWorkspaceHelp: String { lang == .zh ? "添加允许的工作区目录（支持多选）" : "Add Workspace Folders (Multi-Select)" }
    var addWorkspaceMessage: String {
        lang == .zh
            ? "请选择一个或多个受信任的项目目录，GDG 将允许在其中自动执行白名单研发命令。"
            : "Choose one or more trusted project folders where allowlisted dev commands can run."
    }
    var removeWorkspaceHelp: String { lang == .zh ? "移除此工作区" : "Remove Workspace" }
    var openInFinderHelp: String { lang == .zh ? "在 Finder 中打开" : "Reveal in Finder" }
    var undo: String { lang == .zh ? "撤销" : "Undo" }
    var filterAll: String { lang == .zh ? "全部" : "All" }
    var filterAlerts: String { lang == .zh ? "拦截" : "Alerts" }
    var noAlerts: String { lang == .zh ? "暂无拦截或审批记录。" : "No blocked or escalated events." }
    var copyDetails: String { lang == .zh ? "复制详情" : "Copy Details" }
    var openSpillLog: String { lang == .zh ? "查看完整日志" : "Open Full Log" }
    var cwdLabel: String { lang == .zh ? "目录" : "CWD" }
    var viewLogs: String { lang == .zh ? "日志" : "Logs" }
    var hideLogs: String { lang == .zh ? "收起" : "Hide" }
    var noLogsYet: String { lang == .zh ? "（暂无输出）" : "(No output yet)" }
    var openPreview: String { lang == .zh ? "预览" : "Preview" }
    var settingsMenuHelp: String { lang == .zh ? "更多操作与设置" : "Settings & Actions" }
    var openSettings: String { lang == .zh ? "打开设置窗口…" : "Open Settings…" }
    var settingsTitle: String { lang == .zh ? "Gemini 开发网关 · 设置" : "Gemini Dev Gateway · Settings" }
    var openAuditLog: String { lang == .zh ? "打开审计日志 (audit.jsonl)" : "Open Audit Log (audit.jsonl)" }
    var copyMCPCommandMenu: String { lang == .zh ? "复制 Gemini 本地 MCP 命令" : "Copy Gemini Local MCP Command" }
    var copyStdioConfigMenu: String { lang == .zh ? "复制 stdio JSON 配置" : "Copy stdio JSON Config" }
    var restartGateway: String { lang == .zh ? "重启网关守护进程" : "Restart Gateway Daemon" }
    var copyDiagnostics: String { lang == .zh ? "复制脱敏诊断报告" : "Copy Diagnostics Report" }
    var mcpNotConfiguredTitle: String { lang == .zh ? "尚未接入 Gemini for Mac" : "Not Connected to Gemini for Mac" }
    var mcpNotConfiguredDesc: String {
        lang == .zh
            ? "在 Gemini「自定义 > 关联应用 > 添加自定义应用 > 本地 MCP」中粘贴启动命令完成关联。"
            : "In Gemini > Customize > Connected Apps > Add custom app > Local MCP, paste the startup command."
    }
    var copyCommand: String { lang == .zh ? "复制启动命令" : "Copy Command" }
    var copyJSON: String { lang == .zh ? "复制 stdio JSON" : "Copy stdio JSON" }
    var clientNeverConnectedConfigured: String {
        lang == .zh ? "尚无客户端连接（已配置但未收到请求）" : "No client traffic yet (configured, idle)"
    }
    var clientNeverConnectedUnconfigured: String {
        lang == .zh ? "尚无客户端连接" : "No client requests yet"
    }
    var justNow: String { lang == .zh ? "刚刚" : "just now" }

    // Settings Tabs
    var tabProfiles: String { lang == .zh ? "技术栈预设" : "Stack Profiles" }
    var tabWorkspaces: String { lang == .zh ? "工作区与安全" : "Workspaces" }
    var tabClients: String { lang == .zh ? "客户端接入" : "Clients" }
    var tabAudit: String { lang == .zh ? "审计检索" : "Audit Search" }

    // Profiles Tab
    var profilesHeaderDesc: String {
        lang == .zh
            ? "按语言栈一键放行经过安全审计的研发子命令，自动保注释写回 policy.yaml，绝不覆盖你自定义的高危禁止参数。"
            : "Enable security-reviewed toolchain subcommands with one click. Writes atomically to policy.yaml while preserving comments and custom deny_flags."
    }
    var excludedLabel: String { lang == .zh ? "安全排除" : "Excluded" }
    var extraPathsLabel: String { lang == .zh ? "补充 PATH" : "Extra PATH" }

    // Workspaces & Security Tab
    var allowedWorkspacesTitle: String { lang == .zh ? "已授权工作区" : "Allowed Workspaces" }
    var hardDenyPathsTitle: String { lang == .zh ? "内核硬拒绝路径（只读）" : "Kernel Hard-Deny Paths (Read-Only)" }
    var desktopNotifications: String { lang == .zh ? "安全拦截与后台退出桌面通知" : "Desktop notifications on HARD_DENY & BG exits" }

    // Audit Search Tab
    var searchPlaceholder: String { lang == .zh ? "搜索命令、工具、路径、规则或原因…" : "Search command, tool, path, rule, or reason…" }
    var allClients: String { lang == .zh ? "全部来源" : "All Clients" }
    var clearFilters: String { lang == .zh ? "重置" : "Reset" }

    // Timed Review Auto-Restore (P2-3)
    var autoRestorePrefix: String { lang == .zh ? "定时恢复自动：" : "Auto-restore:" }
    var cancelTimer: String { lang == .zh ? "取消" : "Cancel" }

    // Multi-Client Detector & Safe Diff Writer (P1-3)
    var clientsHeaderDesc: String {
        lang == .zh
            ? "自动检测本机 MCP 客户端配置状态；写入前先展示完整 JSON Diff 预览，并自动生成 .bak 备份。"
            : "Detects local MCP clients automatically. Shows a full JSON diff preview and creates a .bak backup before writing."
    }
    var clientConfiguredBadge: String { lang == .zh ? "已配置" : "Configured" }
    var clientInstalledBadge: String { lang == .zh ? "已安装" : "Installed" }
    var clientNotDetectedBadge: String { lang == .zh ? "未检测到" : "Not Found" }
    var clientPreviewAndWrite: String { lang == .zh ? "预览并写入" : "Preview & Write" }
    var clientUpdateConfig: String { lang == .zh ? "更新配置" : "Update Config" }
    var clientDiffTitle: String { lang == .zh ? "配置变更预览" : "Config Diff Preview" }
    var clientDiffBefore: String { lang == .zh ? "写入前" : "Before" }
    var clientDiffAfter: String { lang == .zh ? "写入后（将保留其他所有配置）" : "After (All other keys preserved)" }
    var clientDiffNewFile: String { lang == .zh ? "（将新建配置文件）" : "(Will create new config file)" }
    var clientConfirmWrite: String { lang == .zh ? "确认备份并写入" : "Backup & Write" }
    var clientConflictTitle: String { lang == .zh ? "检测到 Gemini for Mac 与 Antigravity 双重注册" : "Duplicate Gemini for Mac & Antigravity Registration" }
    var clientConflictDesc: String {
        lang == .zh
            ? "Gemini for Mac 原生本地 MCP 与 ~/.gemini/config/mcp_config.json 同时包含 GDG。若客户端同时读取两者，可能导致工具 ID 重复冲突；建议仅保留你实际使用的接入方式。"
            : "Both Gemini for Mac native Local MCP and ~/.gemini/config/mcp_config.json register GDG. If read together, duplicate tool IDs may appear."
    }

    func clientBackupNotice(_ backupName: String) -> String {
        lang == .zh
            ? "写入前将自动备份原文件为 \(backupName)，并采用原子替换防止写入中断损坏。"
            : "Existing file will be backed up as \(backupName) and replaced atomically."
    }

    func clientWriteSuccess(_ clientName: String) -> String {
        lang == .zh ? "已为 \(clientName) 写入 GDG 配置。" : "Wrote GDG config for \(clientName)."
    }

    func clientWriteSuccessWithBackup(_ clientName: String, _ backupName: String) -> String {
        lang == .zh ? "已为 \(clientName) 更新配置（原文件已备份至 \(backupName)）。" : "Updated \(clientName) config (backup saved as \(backupName))."
    }

    // Native Auto-Updater (Wave 3)
    var softwareUpdatesTitle: String { lang == .zh ? "应用更新（纯原生）" : "Software Updates" }
    var autoCheckUpdates: String { lang == .zh ? "自动检查 GitHub Releases 更新" : "Automatically check GitHub Releases for updates" }
    var checkForUpdates: String { lang == .zh ? "检查更新…" : "Check for Updates…" }
    var checkingUpdates: String { lang == .zh ? "正在检查更新…" : "Checking for updates…" }
    var downloadUpdate: String { lang == .zh ? "下载更新" : "Download Update" }
    var restartToUpdate: String { lang == .zh ? "重启并更新" : "Restart & Update" }
    var openReleases: String { lang == .zh ? "前往 Releases" : "Open Releases" }
    var updateVerifyingChecksum: String { lang == .zh ? "正在校验 SHA-256…" : "Verifying SHA-256…" }
    var updateExtracting: String { lang == .zh ? "正在解压安装包…" : "Extracting archive…" }
    var updateVerifyingSig: String { lang == .zh ? "正在校验代码签名…" : "Verifying code signature…" }
    var updateInstalling: String { lang == .zh ? "正在应用更新并重启…" : "Installing and restarting…" }

    func updateAvailableBanner(_ version: String) -> String {
        lang == .zh ? "发现新版本 v\(version)" : "New version v\(version) available"
    }

    func updateReadyBanner(_ version: String) -> String {
        lang == .zh ? "v\(version) 已就绪，点击重启更新" : "v\(version) ready — restart to update"
    }

    func upToDateStatus(_ version: String) -> String {
        lang == .zh ? "已是最新版本 (v\(version))" : "Up to date (v\(version))"
    }

    func removedWorkspaceToast(_ name: String) -> String {
        lang == .zh ? "已移除工作区「\(name)」" : "Removed workspace \"\(name)\""
    }

    func autoRestoreCountdown(_ remainingSec: Int) -> String {
        let mins = max(1, (remainingSec + 59) / 60)
        return lang == .zh ? "\(mins) 分钟后恢复自动模式" : "Restores Auto in \(mins)m"
    }

    func auditCountSummary(_ count: Int) -> String {
        lang == .zh ? "匹配 \(count) 条（内存窗口最多 200 条）" : "\(count) matches (up to 200 recent in memory)"
    }

    func relativeTime(_ date: Date) -> String {
        let elapsed = max(0, Int(Date().timeIntervalSince(date)))
        if elapsed < 60 { return justNow }
        let mins = elapsed / 60
        if mins < 60 { return lang == .zh ? "\(mins) 分钟前" : "\(mins)m ago" }
        let hrs = mins / 60
        if hrs < 24 { return lang == .zh ? "\(hrs) 小时前" : "\(hrs)h ago" }
        let days = hrs / 24
        return lang == .zh ? "\(days) 天前" : "\(days)d ago"
    }

    func clientLastRequest(_ date: Date, total: Int64) -> String {
        let rel = relativeTime(date)
        return lang == .zh ? "最近 MCP 请求：\(rel)（共 \(total) 次）" : "Last MCP request: \(rel) (\(total) total)"
    }

    func clientRejectedSummary(count: Int64, reason: String) -> String {
        let r = reason.isEmpty ? "rejected" : reason
        return lang == .zh ? "拦截 \(count) 次（\(r)）" : "\(count) rejected (\(r))"
    }

    func runningCount(_ count: Int) -> String {
        lang == .zh ? "\(count) 个运行中" : "\(count) running"
    }

    func modeLabel(_ mode: GatewayMode) -> String {
        switch (lang, mode) {
        case (.zh, .autoDev): return "自动"
        case (.zh, .reviewAll): return "全审"
        case (.zh, .readOnly): return "只读"
        case (.zh, .turbo): return "极速"
        case (.en, .autoDev): return "Auto"
        case (.en, .reviewAll): return "Review"
        case (.en, .readOnly): return "Read-Only"
        case (.en, .turbo): return "Turbo"
        }
    }

    func modeSummary(_ mode: GatewayMode) -> String {
        switch (lang, mode) {
        case (.zh, .autoDev): return "白名单研发工具零弹窗放行，高危操作自动弹出人工审批卡。"
        case (.zh, .reviewAll): return "全部命令均升级为原生人工审批卡片，逐条确认后执行。"
        case (.zh, .readOnly): return "锁定全部写入、后台任务启动与高危执行通道，仅限只读查询。"
        case (.zh, .turbo): return "极速审批：工作区内任意脚本/命令（含 Python heredoc）零弹窗放行；仍强制内核硬拒绝与 Git 远端审批。"
        case (.en, .autoDev): return "Allowlisted dev tools run silently; high-risk asks for approval."
        case (.en, .reviewAll): return "All commands escalate to native human approval cards."
        case (.en, .readOnly): return "Writes, background starts, and elevated commands are locked."
        case (.en, .turbo): return "Turbo: workspace commands & scripts (incl. Python heredocs) run silently; kernel hard-deny & git remote approvals remain enforced."
        }
    }

    func shortDecision(_ decision: String) -> String {
        switch decision {
        case "AUTO_ALLOW": return lang == .zh ? "放行" : "ALLOW"
        case "ESCALATION_REQUIRED": return lang == .zh ? "审批" : "ASK"
        default: return lang == .zh ? "拒绝" : "DENY"
        }
    }

    func accessibilityStatus(connected: Bool, mode: GatewayMode, unreadAlerts: Int = 0) -> String {
        if connected {
            if unreadAlerts > 0 {
                return lang == .zh
                    ? "\(appTitle): \(modeLabel(mode))，\(unreadAlerts) 条未读安全拦截"
                    : "\(appTitle): \(modeLabel(mode)), \(unreadAlerts) unread security alerts"
            }
            return "\(appTitle): \(modeLabel(mode))"
        }
        return "\(appTitle): \(offline)"
    }

    // MARK: - Stage-5 UI/UX Remediation & v0.8.0 GUI Closure

    var onlineErrorTitle: String { lang == .zh ? "操作提示" : "Action Notice" }
    var dismiss: String { lang == .zh ? "关闭" : "Dismiss" }
    var quitTooltip: String {
        lang == .zh ? "退出菜单栏（后台网关保持运行）" : "Quit Menu Bar (Daemon Keeps Running)"
    }
    var copiedCommandToast: String { lang == .zh ? "已复制启动命令" : "Command copied" }
    var copiedJSONToast: String { lang == .zh ? "已复制 stdio JSON" : "stdio JSON copied" }
    var copiedDiagnosticsToast: String { lang == .zh ? "已复制脱敏诊断报告" : "Diagnostics copied" }
    var copiedJobIDHelp: String { lang == .zh ? "复制任务 ID (job_id)" : "Copy Job ID" }
    var copiedLogsHelp: String { lang == .zh ? "已复制日志" : "Logs copied" }
    var liveRefreshBadge: String { lang == .zh ? "实时" : "Live" }
    var searchInAudit: String { lang == .zh ? "在审计中检索" : "Search in Audit" }
    var loadingAudit: String { lang == .zh ? "检索中…" : "Searching…" }
    var settingsOfflineTitle: String {
        lang == .zh ? "网关守护进程当前离线，配置变更需先启动网关。" : "Gateway daemon is offline. Start it to apply changes."
    }

    // Desktop Notifications (Localized)
    var notifyHardDenyTitle: String {
        lang == .zh ? "GDG 安全拦截 (HARD_DENY)" : "GDG Security Block (HARD_DENY)"
    }
    var notifyHardDenyDefaultBody: String {
        lang == .zh ? "操作已被网关安全策略拦截。" : "Operation blocked by gateway security policy."
    }
    var notifyBGExitTitle: String {
        lang == .zh ? "GDG 后台服务已退出" : "GDG Background Service Exited"
    }
    func notifyBGExitBody(_ name: String, _ pid: Int) -> String {
        lang == .zh ? "\(name) (PID \(pid)) 已停止运行。" : "\(name) (PID \(pid)) is no longer running."
    }

    // Missing Binaries & v0.8.0 Task Limits
    func missingBinTooltip(_ bin: String) -> String {
        lang == .zh
            ? "未在当前网关 PATH 中检测到「\(bin)」，请安装该工具或在 policy.yaml 补充 extra_paths。"
            : "\"\(bin)\" was not found in the gateway PATH. Install it or add its directory to extra_paths."
    }
    var taskLimitsTitle: String {
        lang == .zh ? "长命令自动转后台与并发上限" : "Auto-Detach & Task Concurrency"
    }
    var taskLimitsDesc: String {
        lang == .zh
            ? "针对 Gemini for Mac 20s 硬超时自动转入后台任务池，修改后保注释原子写回 policy.yaml。"
            : "Auto-detaches long commands before Gemini for Mac's 20s hard timeout. Saves atomically to policy.yaml preserving comments."
    }
    var geminiSyncWaitLabel: String {
        lang == .zh ? "Gemini for Mac 软等待（秒）" : "Gemini for Mac soft-wait (sec)"
    }
    var geminiSyncWaitOff: String { lang == .zh ? "0s (关)" : "0s (Off)" }
    var maxDetachedTasksLabel: String {
        lang == .zh ? "并发任务池上限" : "Max concurrent tasks"
    }
    var saveLimits: String { lang == .zh ? "保存并生效" : "Save & Apply" }
    var limitsSaved: String { lang == .zh ? "已保存至 policy.yaml 并立即生效" : "Saved to policy.yaml and applied" }

    // Gemini for Mac Schema Refresh Hint
    var geminiSchemaRefreshTip: String {
        lang == .zh
            ? "升级至 v0.8.0+ 后，请在 Gemini「自定义 > 关联应用」删掉并重加一次 GDG 再新建对话，以刷新缓存的 batch_read / batch_patch / dev_bg(wait) Schema。"
            : "After upgrading to v0.8.0+, remove and re-add GDG once in Gemini > Connected Apps and start a new chat to refresh cached batch_read / batch_patch / dev_bg(wait) schemas."
    }
}
