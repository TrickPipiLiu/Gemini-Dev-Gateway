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
    var cancelTimer: String { lang == .zh ? "取消定时" : "Cancel" }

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
        case (.en, .autoDev): return "Auto"
        case (.en, .reviewAll): return "Review"
        case (.en, .readOnly): return "Read-Only"
        }
    }

    func modeSummary(_ mode: GatewayMode) -> String {
        switch (lang, mode) {
        case (.zh, .autoDev): return "白名单研发工具零弹窗放行，高危操作自动弹出人工审批卡。"
        case (.zh, .reviewAll): return "全部命令均升级为原生人工审批卡片，逐条确认后执行。"
        case (.zh, .readOnly): return "锁定全部写入、后台任务启动与高危执行通道，仅限只读查询。"
        case (.en, .autoDev): return "Allowlisted dev tools run silently; high-risk asks for approval."
        case (.en, .reviewAll): return "All commands escalate to native human approval cards."
        case (.en, .readOnly): return "Writes, background starts, and elevated commands are locked."
        }
    }

    func shortDecision(_ decision: String) -> String {
        switch decision {
        case "AUTO_ALLOW": return lang == .zh ? "放行" : "ALLOW"
        case "ESCALATION_REQUIRED": return lang == .zh ? "审批" : "ASK"
        default: return lang == .zh ? "拒绝" : "DENY"
        }
    }

    func accessibilityStatus(connected: Bool, mode: GatewayMode) -> String {
        if connected {
            return "\(appTitle): \(modeLabel(mode))"
        }
        return "\(appTitle): \(offline)"
    }
}
