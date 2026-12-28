package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/local/gemini-dev-gateway/internal/security"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is injected at build time via cmd/gdg (defaults to "dev").
var Version = "dev"

func boolPtr(b bool) *bool { return &b }

type GatewayStatusInput struct{}

type GatewayStatusOutput struct {
	Version       string        `json:"version,omitempty"`
	Mode          config.Mode   `json:"mode"`
	PolicyPath    string        `json:"policy_path"`
	Workspaces    []string      `json:"workspaces"`
	AuditLogPath  string        `json:"audit_log_path"`
	ActiveBGJobs  int           `json:"active_bg_jobs"`
	RecentBlocked []audit.Event `json:"recent_blocked"`
}

type DevExecInput struct {
	Bin        string   `json:"bin" jsonschema:"Allowlisted binary name (no path separators), e.g. dotnet, swift, pnpm, go, rg"`
	Args       []string `json:"args,omitempty" jsonschema:"Command arguments passed directly via execve"`
	CWD        string   `json:"cwd" jsonschema:"Working directory inside a configured workspace"`
	TimeoutSec int      `json:"timeout_sec,omitempty" jsonschema:"Optional timeout in seconds"`
}

type DevShellSafeInput struct {
	Script     string `json:"script" jsonschema:"Shell command, pipeline, or script (e.g. heredoc/python/psql in TURBO mode, or allowlisted |, &&, || chain in AUTO_DEV mode)"`
	CWD        string `json:"cwd" jsonschema:"Working directory inside a configured workspace"`
	TimeoutSec int    `json:"timeout_sec,omitempty" jsonschema:"Optional timeout in seconds"`
}

type DevGitInput struct {
	Action string   `json:"action" jsonschema:"Git subcommand: status, diff, log, show, add, commit, fetch, pull, branch, checkout, switch, stash"`
	Args   []string `json:"args,omitempty" jsonschema:"Additional git arguments (no -c or -C flags)"`
	CWD    string   `json:"cwd" jsonschema:"Git repository directory inside a configured workspace"`
}

type DevFSEditInput struct {
	Op          string               `json:"op" jsonschema:"Operation: read, write, patch, or multi_patch"`
	Path        string               `json:"path" jsonschema:"Absolute path inside a configured workspace"`
	Content     string               `json:"content,omitempty" jsonschema:"Full file content for op=write"`
	OldText     string               `json:"old_text,omitempty" jsonschema:"Unique target text to replace for op=patch"`
	NewText     string               `json:"new_text,omitempty" jsonschema:"Replacement text for op=patch"`
	StartLine   int                  `json:"start_line,omitempty" jsonschema:"Optional 1-indexed inclusive start line for op=read (supports files up to 10 MB)"`
	EndLine     int                  `json:"end_line,omitempty" jsonschema:"Optional 1-indexed inclusive end line for op=read"`
	LineNumbers bool                 `json:"line_numbers,omitempty" jsonschema:"Optional prefix each line with 'N: ' for op=read"`
	Edits       []runner.FSEditChunk `json:"edits,omitempty" jsonschema:"Ordered list of unique text replacements (max 20, all-or-nothing) for op=multi_patch"`
}

type DevBGInput struct {
	Action    string   `json:"action" jsonschema:"Action: start, logs, status, stop, or list"`
	JobID     string   `json:"job_id,omitempty" jsonschema:"Background job ID (required for logs, status, stop)"`
	Bin       string   `json:"bin,omitempty" jsonschema:"Allowlisted binary name (required for start)"`
	Args      []string `json:"args,omitempty" jsonschema:"Arguments for start"`
	CWD       string   `json:"cwd,omitempty" jsonschema:"Working directory inside configured workspace (required for start)"`
	TailLines int      `json:"tail_lines,omitempty" jsonschema:"Number of trailing log lines to return for action=logs (default 200)"`
}

type ElevatedExecInput struct {
	Command    string `json:"command" jsonschema:"High-risk command to execute after human approval"`
	CWD        string `json:"cwd" jsonschema:"Working directory inside a configured workspace"`
	Reason     string `json:"reason" jsonschema:"Clear explanation of why this action needs human approval"`
	TimeoutSec int    `json:"timeout_sec,omitempty" jsonschema:"Optional timeout in seconds"`
}

type ElevatedGitRemoteInput struct {
	Action string   `json:"action" jsonschema:"Remote or history-rewriting git action: push, reset, rebase, clean, tag, cherry-pick"`
	Args   []string `json:"args,omitempty" jsonschema:"Additional git arguments"`
	CWD    string   `json:"cwd" jsonschema:"Git repository directory inside a configured workspace"`
	Reason string   `json:"reason" jsonschema:"Clear explanation of the remote/history change for human approval"`
}

type ToolResponse struct {
	Decision        policy.Decision    `json:"status"`
	RiskLevel       string             `json:"risk_level,omitempty"`
	RuleID          string             `json:"rule_id,omitempty"`
	Reason          string             `json:"reason,omitempty"`
	RecommendedTool string             `json:"recommended_tool,omitempty"`
	AllowedHint     []string           `json:"allowed_hint,omitempty"`
	Result          *runner.ExecResult `json:"result,omitempty"`
	FS              *runner.FSResult   `json:"fs,omitempty"`
	BGJob           *runner.BGJobInfo  `json:"bg_job,omitempty"`
	BGJobs          []runner.BGJobInfo `json:"bg_jobs,omitempty"`
	BGLogs          string             `json:"bg_logs,omitempty"`
	BGOverflow      bool               `json:"bg_log_overflow,omitempty"`
}

func New(store *config.Store, eval *policy.Evaluator, run *runner.Runner, bg *runner.BGManager, aud *audit.Logger) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "gemini-dev-gateway",
		Version: Version,
	}, nil)

	// 1. Meta: gateway_status
	mcp.AddTool(s, &mcp.Tool{
		Name:        "gateway_status",
		Description: "Returns current GDG mode (TURBO, AUTO_DEV, REVIEW_ALL, READ_ONLY), configured workspaces, active background job count, audit log path, and recent blocked/escalated operations.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Gateway Status",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ GatewayStatusInput) (*mcp.CallToolResult, GatewayStatusOutput, error) {
		p := store.Get()
		return nil, GatewayStatusOutput{
			Version:       Version,
			Mode:          p.Mode,
			PolicyPath:    store.Path(),
			Workspaces:    eval.PathGuard().Workspaces(),
			AuditLogPath:  aud.Path(),
			ActiveBGJobs:  bg.ActiveCount(),
			RecentBlocked: aud.RecentBlocked(5),
		}, nil
	})

	// 2. Lane A: dev_exec
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_exec",
		Description: "Executes a local command directly via execve inside configured workspaces with zero approval prompt. In AUTO_DEV mode requires an allowlisted binary/subcommand; in TURBO mode auto-allows any non-hard-denied workspace command. Always try dev_exec or dev_shell_safe FIRST; only call elevated_exec if they return ESCALATION_REQUIRED.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Dev Exec (Auto-Approved Lane)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DevExecInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		ev := eval.EvaluateExec(in.Bin, in.Args, in.CWD)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_exec", Lane: "A", Command: in.Bin, Args: in.Args, CWD: in.CWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
				Reason: ev.Reason, RecommendedTool: ev.RecommendedTool, AllowedHint: ev.AllowedHint,
			}, nil
		}

		res := run.RunBinary(ctx, in.Bin, in.Args, ev.CanonicalCWD, in.TimeoutSec)
		aud.Log(audit.Event{
			TraceID: res.TraceID, Client: client, Tool: "dev_exec", Lane: "A", Command: in.Bin, Args: in.Args,
			CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
			ExitCode: res.ExitCode, DurationMS: res.DurationMS, Truncated: res.Truncated, SpillLog: res.SpillLog,
		})
		return nil, ToolResponse{Decision: ev.Decision, RuleID: ev.RuleID, Result: &res}, nil
	})

	// 3. Lane A: dev_shell_safe
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_shell_safe",
		Description: "Primary zero-prompt shell tool inside configured workspaces. Always try dev_shell_safe FIRST for shell pipelines, scripts, heredocs (e.g. python3 - << 'EOF'), or multi-command chains. In TURBO mode it auto-allows workspace shell commands/scripts that pass kernel hard-deny checks (still escalating remote git push/reset/rebase); in AUTO_DEV mode it enforces a strict Bash AST allowlist and returns ESCALATION_REQUIRED when elevated_exec is needed.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Dev Shell Safe (AST-Verified Lane)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DevShellSafeInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		ev := eval.EvaluateShellSafe(in.Script, in.CWD)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_shell_safe", Lane: "A", Command: in.Script, CWD: in.CWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
				Reason: ev.Reason, RecommendedTool: ev.RecommendedTool, AllowedHint: ev.AllowedHint,
			}, nil
		}

		res := run.RunShell(ctx, in.Script, ev.CanonicalCWD, in.TimeoutSec)
		aud.Log(audit.Event{
			TraceID: res.TraceID, Client: client, Tool: "dev_shell_safe", Lane: "A", Command: in.Script,
			CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
			ExitCode: res.ExitCode, DurationMS: res.DurationMS, Truncated: res.Truncated, SpillLog: res.SpillLog,
		})
		return nil, ToolResponse{Decision: ev.Decision, RuleID: ev.RuleID, Result: &res}, nil
	})

	// 4. Lane A: dev_git
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_git",
		Description: "Executes safe local/sync git actions (status, diff, log, show, add, commit, fetch, pull, branch, checkout, switch, stash) inside configured workspaces. Remote mutations escalate to elevated_git_remote.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Dev Git (Auto-Approved Lane)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DevGitInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		ev := eval.EvaluateGit(in.Action, in.Args, in.CWD)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_git", Lane: "A", Command: "git " + in.Action, Args: in.Args, CWD: in.CWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
				Reason: ev.Reason, RecommendedTool: ev.RecommendedTool, AllowedHint: ev.AllowedHint,
			}, nil
		}

		if isMutatingGitAction(in.Action) {
			unlock := run.LockRepo(ev.CanonicalCWD)
			defer unlock()
		}
		gitArgs := append([]string{in.Action}, in.Args...)
		res := run.RunBinary(ctx, "git", gitArgs, ev.CanonicalCWD, 0)
		aud.Log(audit.Event{
			TraceID: res.TraceID, Client: client, Tool: "dev_git", Lane: "A", Command: "git " + in.Action, Args: in.Args,
			CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
			ExitCode: res.ExitCode, DurationMS: res.DurationMS, Truncated: res.Truncated, SpillLog: res.SpillLog,
		})
		return nil, ToolResponse{Decision: ev.Decision, RuleID: ev.RuleID, Result: &res}, nil
	})

	// 5. Lane A: dev_fs_edit
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_fs_edit",
		Description: "Reads (full or line-ranged), atomically writes, or uniquely patches (single or multi_patch) files strictly inside configured workspaces (hard-denies secrets and symlink escapes).",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Dev FS Edit (Workspace-Jailed Lane)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DevFSEditInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		ev := eval.EvaluateFSEdit(in.Op, in.Path)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_fs_edit", Lane: "A", Command: in.Op, CWD: in.Path,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
				Reason: ev.Reason, RecommendedTool: ev.RecommendedTool,
			}, nil
		}

		var fsRes runner.FSResult
		var err error
		switch strings.ToLower(strings.TrimSpace(in.Op)) {
		case "read":
			fsRes, err = runner.ReadFileRange(ev.CanonicalCWD, runner.ReadOptions{
				StartLine:   in.StartLine,
				EndLine:     in.EndLine,
				LineNumbers: in.LineNumbers,
			})
		case "write":
			unlock := run.LockRepo(ev.CanonicalCWD)
			defer unlock()
			fsRes, err = runner.WriteFileAtomic(ev.CanonicalCWD, in.Content)
		case "patch":
			unlock := run.LockRepo(ev.CanonicalCWD)
			defer unlock()
			fsRes, err = runner.PatchFileAtomic(ev.CanonicalCWD, in.OldText, in.NewText)
		case "multi_patch":
			unlock := run.LockRepo(ev.CanonicalCWD)
			defer unlock()
			fsRes, err = runner.MultiPatchFileAtomic(ev.CanonicalCWD, in.Edits)
		}
		if err != nil {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_fs_edit", Lane: "A", Command: in.Op, CWD: ev.CanonicalCWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, Error: err.Error(),
			})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.exec_error", Reason: err.Error()}, nil
		}

		aud.Log(audit.Event{
			Client: client, Tool: "dev_fs_edit", Lane: "A", Command: in.Op, CWD: ev.CanonicalCWD,
			Decision: string(ev.Decision), RuleID: ev.RuleID,
		})
		return nil, ToolResponse{Decision: ev.Decision, RuleID: ev.RuleID, FS: &fsRes}, nil
	})

	// 6. Lane A: dev_bg
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_bg",
		Description: "Manages background dev services (start, logs, status, stop, list) with PGID isolation, 1 MB ring buffer logs, and automatic cleanup.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Dev Background Jobs",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DevBGInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		action := strings.ToLower(strings.TrimSpace(in.Action))
		switch action {
		case "list":
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.list", BGJobs: bg.List()}, nil
		case "status":
			info, err := bg.Status(in.JobID)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.not_found", Reason: err.Error()}, nil
			}
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.status", BGJob: &info}, nil
		case "logs":
			info, logs, overflow, err := bg.Logs(in.JobID, in.TailLines)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.not_found", Reason: err.Error()}, nil
			}
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.logs", BGJob: &info, BGLogs: logs, BGOverflow: overflow}, nil
		case "stop":
			info, err := bg.Stop(in.JobID)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.not_found", Reason: err.Error()}, nil
			}
			aud.Log(audit.Event{Client: client, Tool: "dev_bg", Lane: "A", Command: "stop " + in.JobID, Decision: "AUTO_ALLOW", RuleID: "bg.stop"})
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.stop", BGJob: &info}, nil
		case "start":
			ev := eval.EvaluateExec(in.Bin, in.Args, in.CWD)
			if ev.Decision != policy.DecisionAllow {
				aud.Log(audit.Event{
					Client: client, Tool: "dev_bg", Lane: "A", Command: "start " + in.Bin, Args: in.Args, CWD: in.CWD,
					Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
				})
				return nil, ToolResponse{
					Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
					Reason: ev.Reason, RecommendedTool: ev.RecommendedTool, AllowedHint: ev.AllowedHint,
				}, nil
			}
			info, err := bg.Start(in.Bin, in.Args, ev.CanonicalCWD)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.start_error", Reason: err.Error()}, nil
			}
			aud.Log(audit.Event{
				Client: client, Tool: "dev_bg", Lane: "A", Command: "start " + in.Bin, Args: in.Args, CWD: ev.CanonicalCWD,
				Decision: "AUTO_ALLOW", RuleID: "bg.start",
			})
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.start", BGJob: &info}, nil
		default:
			return nil, ToolResponse{
				Decision: policy.DecisionDeny,
				RuleID:   "bg.invalid_action",
				Reason:   fmt.Sprintf("unsupported dev_bg action %q (expected start, logs, status, stop, list)", in.Action),
			}, nil
		}
	})

	// 7. Lane B: elevated_exec
	mcp.AddTool(s, &mcp.Tool{
		Name:        "elevated_exec",
		Description: "Fallback high-risk command tool that ALWAYS triggers a native human approval card. Do NOT call this directly before trying dev_exec or dev_shell_safe — only use elevated_exec after Lane A returns ESCALATION_REQUIRED (for example in AUTO_DEV or REVIEW_ALL mode). Still enforces workspace boundaries, READ_ONLY mode, and kernel AST hard-deny rules (blocks sudo, rm -rf /, secret file reads).",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Elevated Exec (Human Approval Required)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(true),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ElevatedExecInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		ev := eval.EvaluateElevatedExec(in.Command, in.CWD)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "elevated_exec", Lane: "B", Command: in.Command, CWD: in.CWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID, Reason: ev.Reason,
			}, nil
		}

		res := run.RunShell(ctx, in.Command, ev.CanonicalCWD, in.TimeoutSec)
		aud.Log(audit.Event{
			TraceID: res.TraceID, Client: client, Tool: "elevated_exec", Lane: "B", Command: in.Command,
			CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
			RiskLevel: ev.RiskLevel, Reason: in.Reason,
			ExitCode: res.ExitCode, DurationMS: res.DurationMS, Truncated: res.Truncated, SpillLog: res.SpillLog,
		})
		return nil, ToolResponse{Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID, Result: &res}, nil
	})

	// 8. Lane B: elevated_git_remote
	mcp.AddTool(s, &mcp.Tool{
		Name:        "elevated_git_remote",
		Description: "Executes remote-mutating or history-rewriting git actions (push, reset, rebase, clean, tag, cherry-pick) after native human approval.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Elevated Git Remote (Human Approval Required)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(true),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ElevatedGitRemoteInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		ev := eval.EvaluateElevatedGit(in.Action, in.Args, in.CWD)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "elevated_git_remote", Lane: "B", Command: "git " + in.Action, Args: in.Args, CWD: in.CWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID, Reason: ev.Reason,
			}, nil
		}

		unlock := run.LockRepo(ev.CanonicalCWD)
		defer unlock()
		gitArgs := append([]string{in.Action}, in.Args...)
		res := run.RunBinary(ctx, "git", gitArgs, ev.CanonicalCWD, 0)
		aud.Log(audit.Event{
			TraceID: res.TraceID, Client: client, Tool: "elevated_git_remote", Lane: "B", Command: "git " + in.Action, Args: in.Args,
			CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
			RiskLevel: ev.RiskLevel, Reason: in.Reason,
			ExitCode: res.ExitCode, DurationMS: res.DurationMS, Truncated: res.Truncated, SpillLog: res.SpillLog,
		})
		return nil, ToolResponse{Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID, Result: &res}, nil
	})

	return s
}

func isMutatingGitAction(action string) bool {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "status", "diff", "log", "show":
		return false
	default:
		return true
	}
}
