package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"sync"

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
	Version              string        `json:"version,omitempty"`
	Mode                 config.Mode   `json:"mode"`
	PolicyPath           string        `json:"policy_path"`
	Workspaces           []string      `json:"workspaces"`
	AuditLogPath         string        `json:"audit_log_path"`
	ActiveBGJobs         int           `json:"active_bg_jobs"`
	RecentBlocked        []audit.Event `json:"recent_blocked"`
	EffectiveSyncWaitSec int           `json:"effective_sync_wait_sec"`
	MissingBins          []string      `json:"missing_bins,omitempty"`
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

type FSReadItem struct {
	Path        string `json:"path" jsonschema:"Absolute path inside a configured workspace"`
	StartLine   int    `json:"start_line,omitempty" jsonschema:"Optional 1-indexed inclusive start line"`
	EndLine     int    `json:"end_line,omitempty" jsonschema:"Optional 1-indexed inclusive end line"`
	LineNumbers bool   `json:"line_numbers,omitempty" jsonschema:"Optional prefix each line with 'N: '"`
}

type FSFilePatch struct {
	Path  string               `json:"path" jsonschema:"Absolute path inside a configured workspace"`
	Edits []runner.FSEditChunk `json:"edits" jsonschema:"Ordered list of unique text replacements for this file"`
}

type DevFSEditInput struct {
	Op          string               `json:"op" jsonschema:"Operation: read, write, patch, multi_patch, batch_read, or batch_patch"`
	Path        string               `json:"path,omitempty" jsonschema:"Absolute path inside a configured workspace (required for single-file ops; forbidden for batch_*)"`
	Content     string               `json:"content,omitempty" jsonschema:"Full file content for op=write"`
	OldText     string               `json:"old_text,omitempty" jsonschema:"Unique target text to replace for op=patch"`
	NewText     string               `json:"new_text,omitempty" jsonschema:"Replacement text for op=patch"`
	StartLine   int                  `json:"start_line,omitempty" jsonschema:"Optional 1-indexed inclusive start line for op=read (supports files up to 10 MB)"`
	EndLine     int                  `json:"end_line,omitempty" jsonschema:"Optional 1-indexed inclusive end line for op=read"`
	LineNumbers bool                 `json:"line_numbers,omitempty" jsonschema:"Optional prefix each line with 'N: ' for op=read"`
	Edits       []runner.FSEditChunk `json:"edits,omitempty" jsonschema:"Ordered list of unique text replacements (max 20, all-or-nothing) for op=multi_patch"`
	Reads       []FSReadItem         `json:"reads,omitempty" jsonschema:"Ordered list of file/range reads (max 10 items, 256 KB total inline cap) for op=batch_read"`
	FileEdits   []FSFilePatch        `json:"file_edits,omitempty" jsonschema:"Cross-file atomic patch set (max 10 files, 40 total edits, 10 MB total file size) for op=batch_patch"`
}

type DevBGInput struct {
	Action     string   `json:"action" jsonschema:"Action: start, wait, logs, status, stop, or list"`
	JobID      string   `json:"job_id,omitempty" jsonschema:"Background job ID (required for wait, logs, status, stop)"`
	Bin        string   `json:"bin,omitempty" jsonschema:"Allowlisted binary name for action=start (mutually exclusive with script)"`
	Args       []string `json:"args,omitempty" jsonschema:"Arguments for action=start when bin is used"`
	Script     string   `json:"script,omitempty" jsonschema:"Shell script for action=start (mutually exclusive with bin; evaluated by EvaluateShellSafe)"`
	CWD        string   `json:"cwd,omitempty" jsonschema:"Working directory inside configured workspace (required for start)"`
	TimeoutSec int      `json:"timeout_sec,omitempty" jsonschema:"Optional hard timeout in seconds for action=start (clamped to max_timeout_sec)"`
	WaitSec    int      `json:"wait_sec,omitempty" jsonschema:"Max seconds to block waiting for completion in action=wait (default 15, clamped to client sync_wait cap)"`
	TailLines  int      `json:"tail_lines,omitempty" jsonschema:"Number of trailing log lines to return for action=logs or wait (default 200)"`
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
	Decision        policy.Decision           `json:"status"`
	RiskLevel       string                    `json:"risk_level,omitempty"`
	RuleID          string                    `json:"rule_id,omitempty"`
	Reason          string                    `json:"reason,omitempty"`
	RecommendedTool string                    `json:"recommended_tool,omitempty"`
	AllowedHint     []string                  `json:"allowed_hint,omitempty"`
	Detached        bool                      `json:"detached,omitempty"`
	NextStepHint    string                    `json:"next_step_hint,omitempty"`
	Result          *runner.ExecResult        `json:"result,omitempty"`
	FS              *runner.FSResult          `json:"fs,omitempty"`
	BatchRead       *runner.BatchFSReadResult `json:"batch_read,omitempty"`
	BatchPatch      *runner.BatchFSPatchResult `json:"batch_patch,omitempty"`
	BGJob           *runner.BGJobInfo         `json:"bg_job,omitempty"`
	BGJobs          []runner.BGJobInfo        `json:"bg_jobs,omitempty"`
	BGLogs          string                    `json:"bg_logs,omitempty"`
	BGOverflow      bool                      `json:"bg_log_overflow,omitempty"`
}

func New(store *config.Store, eval *policy.Evaluator, run *runner.Runner, bg *runner.BGManager, aud *audit.Logger) *mcp.Server {
	if run != nil && bg != nil {
		bg.SetLogsDir(run.LogsDir())
	}

	var binsCacheMu sync.RWMutex
	var binsCacheGen uint64
	var binsCacheMissing []string
	getMissingBins := func() []string {
		gen := store.Generation()
		binsCacheMu.RLock()
		if binsCacheGen == gen {
			out := make([]string, len(binsCacheMissing))
			copy(out, binsCacheMissing)
			binsCacheMu.RUnlock()
			return out
		}
		binsCacheMu.RUnlock()

		binsCacheMu.Lock()
		defer binsCacheMu.Unlock()
		gen = store.Generation()
		if binsCacheGen != gen {
			binsCacheMissing = runner.FindMissingAllowlistedBins(store.Get())
			binsCacheGen = gen
		}
		out := make([]string, len(binsCacheMissing))
		copy(out, binsCacheMissing)
		return out
	}

	s := mcp.NewServer(&mcp.Implementation{
		Name:    "gemini-dev-gateway",
		Version: Version,
	}, nil)

	// 1. Meta: gateway_status
	mcp.AddTool(s, &mcp.Tool{
		Name:        "gateway_status",
		Description: "Returns current GDG mode (TURBO, AUTO_DEV, REVIEW_ALL, READ_ONLY), configured workspaces, active background job count, effective sync-wait auto-detach threshold for this client, missing allowlisted binaries (bare names), audit log path, and recent blocked/escalated operations.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Gateway Status",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ GatewayStatusInput) (*mcp.CallToolResult, GatewayStatusOutput, error) {
		p := store.Get()
		client := security.ClientNameFromContext(ctx)
		return nil, GatewayStatusOutput{
			Version:              Version,
			Mode:                 p.Mode,
			PolicyPath:           store.Path(),
			Workspaces:           eval.PathGuard().Workspaces(),
			AuditLogPath:         aud.Path(),
			ActiveBGJobs:         bg.ActiveCount(),
			RecentBlocked:        aud.RecentBlocked(5),
			EffectiveSyncWaitSec: p.Limits.EffectiveSyncWaitSec(client),
			MissingBins:          getMissingBins(),
		}, nil
	})

	// 2. Lane A: dev_exec
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_exec",
		Description: "Executes a local command directly via execve inside configured workspaces with zero approval prompt. In AUTO_DEV mode requires an allowlisted binary/subcommand; in TURBO mode auto-allows any non-hard-denied workspace command. Always try dev_exec or dev_shell_safe FIRST; only call elevated_exec if they return ESCALATION_REQUIRED. If execution exceeds the client's sync_wait window, GDG automatically detaches it into a managed background task (detached=true) with a job_id — NEVER re-run a detached command; call dev_bg(action=\"wait\", job_id=...) instead.",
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

		limits := store.Get().Limits
		syncWait := limits.EffectiveSyncWaitSec(client)
		res, bgInfo, detached, err := bg.RunManagedTask(ctx, runner.ManagedTaskOptions{
			Lane:       "A",
			Bin:        in.Bin,
			Args:       in.Args,
			CWD:        ev.CanonicalCWD,
			TimeoutSec: in.TimeoutSec,
			OnDetach: func(info runner.BGJobInfo, snap runner.ExecResult) {
				aud.Log(audit.Event{
					TraceID: snap.TraceID, Client: client, Tool: "dev_exec", Lane: "A", Command: in.Bin, Args: in.Args,
					CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID, Reason: "detached:" + info.JobID,
					DurationMS: snap.DurationMS, Truncated: snap.Truncated,
				})
			},
			OnComplete: func(info runner.BGJobInfo, finalRes runner.ExecResult, _ bool) {
				aud.Log(audit.Event{
					TraceID: finalRes.TraceID, Client: client, Tool: "dev_exec", Lane: "A", Command: in.Bin, Args: in.Args,
					CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID, Reason: "detached_completed:" + info.JobID,
					ExitCode: finalRes.ExitCode, DurationMS: finalRes.DurationMS, Truncated: finalRes.Truncated, SpillLog: finalRes.SpillLog,
				})
			},
		}, syncWait)
		if err != nil {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_exec", Lane: "A", Command: in.Bin, Args: in.Args,
				CWD: ev.CanonicalCWD, Decision: string(policy.DecisionDeny), RuleID: "bg.task_quota_exceeded", Error: err.Error(),
			})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.task_quota_exceeded", Reason: err.Error()}, nil
		}
		if detached && bgInfo != nil {
			return nil, ToolResponse{
				Decision:     ev.Decision,
				RuleID:       ev.RuleID,
				Detached:     true,
				NextStepHint: buildDetachedHint(bgInfo.JobID, clampWaitSec(syncWait, limits, client)),
				Result:       &res,
				BGJob:        bgInfo,
			}, nil
		}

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
		Description: "Primary zero-prompt shell tool inside configured workspaces. Always try dev_shell_safe FIRST for shell pipelines, scripts, heredocs (e.g. python3 - << 'EOF'), or multi-command chains. In TURBO mode it auto-allows workspace shell commands/scripts that pass kernel hard-deny checks (still escalating remote git push/reset/rebase); in AUTO_DEV mode it enforces a strict Bash AST allowlist and returns ESCALATION_REQUIRED when elevated_exec is needed. Keep temp files inside workspace (not /tmp, as rm outside workspace is hard-denied). Commands exceeding the client sync_wait window auto-detach (detached=true) with a job_id — NEVER re-run; call dev_bg(action=\"wait\", job_id=...).",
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

		limits := store.Get().Limits
		syncWait := limits.EffectiveSyncWaitSec(client)
		res, bgInfo, detached, err := bg.RunManagedTask(ctx, runner.ManagedTaskOptions{
			Lane:       "A",
			RawScript:  in.Script,
			CWD:        ev.CanonicalCWD,
			TimeoutSec: in.TimeoutSec,
			OnDetach: func(info runner.BGJobInfo, snap runner.ExecResult) {
				aud.Log(audit.Event{
					TraceID: snap.TraceID, Client: client, Tool: "dev_shell_safe", Lane: "A", Command: in.Script,
					CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID, Reason: "detached:" + info.JobID,
					DurationMS: snap.DurationMS, Truncated: snap.Truncated,
				})
			},
			OnComplete: func(info runner.BGJobInfo, finalRes runner.ExecResult, _ bool) {
				aud.Log(audit.Event{
					TraceID: finalRes.TraceID, Client: client, Tool: "dev_shell_safe", Lane: "A", Command: in.Script,
					CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID, Reason: "detached_completed:" + info.JobID,
					ExitCode: finalRes.ExitCode, DurationMS: finalRes.DurationMS, Truncated: finalRes.Truncated, SpillLog: finalRes.SpillLog,
				})
			},
		}, syncWait)
		if err != nil {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_shell_safe", Lane: "A", Command: in.Script,
				CWD: ev.CanonicalCWD, Decision: string(policy.DecisionDeny), RuleID: "bg.task_quota_exceeded", Error: err.Error(),
			})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.task_quota_exceeded", Reason: err.Error()}, nil
		}
		if detached && bgInfo != nil {
			return nil, ToolResponse{
				Decision:     ev.Decision,
				RuleID:       ev.RuleID,
				Detached:     true,
				NextStepHint: buildDetachedHint(bgInfo.JobID, clampWaitSec(syncWait, limits, client)),
				Result:       &res,
				BGJob:        bgInfo,
			}, nil
		}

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
		Description: "Executes safe local/sync git actions (status, diff, log, show, add, commit, fetch, pull, branch, checkout, switch, stash) synchronously inside configured workspaces. For slow network fetch/pull on large repos, use dev_bg(action=\"start\", bin=\"git\", ...). Remote mutations escalate to elevated_git_remote.",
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
		Description: "Reads (full up to 1 MB, ranged up to 10 MB, or batch_read up to 10 items / 256 KB total), atomically writes, or uniquely patches (patch, multi_patch, or cross-file batch_patch up to 10 files / 40 edits) files strictly inside configured workspaces (hard-denies secrets and symlink escapes). Prefer batch_read for multi-file/multi-section reads and batch_patch for coordinated multi-file edits to conserve turn steps.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Dev FS Edit (Workspace-Jailed Lane)",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in DevFSEditInput) (*mcp.CallToolResult, ToolResponse, error) {
		client := security.ClientNameFromContext(ctx)
		op := strings.ToLower(strings.TrimSpace(in.Op))

		switch op {
		case "batch_read":
			if strings.TrimSpace(in.Path) != "" || in.Content != "" || in.OldText != "" || in.NewText != "" || len(in.Edits) > 0 || len(in.FileEdits) > 0 {
				reason := "op=batch_read must only provide reads (single-file fields and file_edits are forbidden)"
				aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
			}
			if len(in.Reads) == 0 || len(in.Reads) > 10 {
				reason := fmt.Sprintf("op=batch_read requires 1..10 items in reads (got %d)", len(in.Reads))
				aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
			}
			reqs := make([]runner.BatchReadRequest, 0, len(in.Reads))
			for _, item := range in.Reads {
				ev := eval.EvaluateFSEdit("read", item.Path)
				if ev.Decision != policy.DecisionAllow {
					aud.Log(audit.Event{
						Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: item.Path,
						Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
					})
					return nil, ToolResponse{
						Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
						Reason: ev.Reason, RecommendedTool: ev.RecommendedTool,
					}, nil
				}
				reqs = append(reqs, runner.BatchReadRequest{
					Path:        ev.CanonicalCWD,
					StartLine:   item.StartLine,
					EndLine:     item.EndLine,
					LineNumbers: item.LineNumbers,
				})
			}
			batchRes, isSec, err := runner.ReadFilesBatch(reqs)
			if isSec {
				aud.Log(audit.Event{
					Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op,
					Decision: string(policy.DecisionDeny), RiskLevel: "CRITICAL", RuleID: "security.symlink_denied", Reason: err.Error(),
				})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RiskLevel: "CRITICAL", RuleID: "security.symlink_denied", Reason: err.Error()}, nil
			}
			if err != nil {
				aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, Decision: string(policy.DecisionDeny), RuleID: "fs.exec_error", Error: err.Error()})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.exec_error", Reason: err.Error()}, nil
			}
			readPaths := make([]string, len(reqs))
			for i, r := range reqs {
				readPaths[i] = r.Path
			}
			aud.Log(audit.Event{
				Client: client, Tool: "dev_fs_edit", Lane: "A", Command: fmt.Sprintf("batch_read (%d files)", len(reqs)),
				Args: readPaths, CWD: reqs[0].Path, Decision: string(policy.DecisionAllow), RuleID: "fs.allow.batch_read", Truncated: batchRes.Truncated,
			})
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "fs.allow.batch_read", BatchRead: &batchRes}, nil

		case "batch_patch":
			if strings.TrimSpace(in.Path) != "" || in.Content != "" || in.OldText != "" || in.NewText != "" || len(in.Edits) > 0 || len(in.Reads) > 0 {
				reason := "op=batch_patch must only provide file_edits (single-file fields and reads are forbidden)"
				aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
			}
			if len(in.FileEdits) == 0 || len(in.FileEdits) > 10 {
				reason := fmt.Sprintf("op=batch_patch requires 1..10 entries in file_edits (got %d)", len(in.FileEdits))
				aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
			}

			reqs := make([]runner.BatchPatchFileRequest, 0, len(in.FileEdits))
			canonPaths := make([]string, 0, len(in.FileEdits))
			seenPaths := make(map[string]struct{}, len(in.FileEdits))
			totalEdits := 0
			for i, item := range in.FileEdits {
				ev := eval.EvaluateFSEdit("multi_patch", item.Path)
				if ev.Decision != policy.DecisionAllow {
					aud.Log(audit.Event{
						Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: item.Path,
						Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
					})
					return nil, ToolResponse{
						Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
						Reason: ev.Reason, RecommendedTool: ev.RecommendedTool,
					}, nil
				}
				if _, dup := seenPaths[ev.CanonicalCWD]; dup {
					reason := fmt.Sprintf("duplicate canonical path %q in batch_patch; merge edits for the same file into a single file_edits entry", ev.CanonicalCWD)
					aud.Log(audit.Event{
						Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: ev.CanonicalCWD,
						Decision: string(policy.DecisionDeny), RuleID: "fs.duplicate_path", Reason: reason,
					})
					return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.duplicate_path", Reason: reason}, nil
				}
				seenPaths[ev.CanonicalCWD] = struct{}{}
				if len(item.Edits) == 0 {
					reason := fmt.Sprintf("file_edits[%d] (%s): edits must not be empty", i, ev.CanonicalCWD)
					aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: ev.CanonicalCWD, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
					return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
				}
				totalEdits += len(item.Edits)
				if totalEdits > 40 {
					reason := fmt.Sprintf("too many total edits in batch_patch (%d > max 40)", totalEdits)
					aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: ev.CanonicalCWD, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
					return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
				}
				canonPaths = append(canonPaths, ev.CanonicalCWD)
				reqs = append(reqs, runner.BatchPatchFileRequest{
					Path:  ev.CanonicalCWD,
					Edits: item.Edits,
				})
			}

			unlock := run.LockRepos(canonPaths)
			defer unlock()
			batchRes, err := runner.BatchPatchFilesAtomic(reqs)
			if err != nil {
				aud.Log(audit.Event{
					Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: canonPaths[0],
					Decision: string(policy.DecisionDeny), RuleID: "fs.exec_error", Error: err.Error(),
				})
				var partial *runner.BatchFSPatchResult
				if batchRes.PartialFailure {
					partial = &batchRes
				}
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.exec_error", Reason: err.Error(), BatchPatch: partial}, nil
			}
			for _, f := range batchRes.Files {
				aud.Log(audit.Event{
					Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: f.Path,
					Decision: string(policy.DecisionAllow), RuleID: "fs.allow.batch_patch",
				})
			}
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "fs.allow.batch_patch", BatchPatch: &batchRes}, nil
		}

		// Single-file ops: read, write, patch, multi_patch
		if len(in.Reads) > 0 || len(in.FileEdits) > 0 {
			reason := fmt.Sprintf("op=%s does not accept reads or file_edits", op)
			aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: in.Path, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
		}
		if strings.TrimSpace(in.Path) == "" {
			reason := fmt.Sprintf("op=%s requires a non-empty path", op)
			aud.Log(audit.Event{Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, Decision: string(policy.DecisionDeny), RuleID: "fs.invalid_args", Reason: reason})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.invalid_args", Reason: reason}, nil
		}

		ev := eval.EvaluateFSEdit(op, in.Path)
		if ev.Decision != policy.DecisionAllow {
			aud.Log(audit.Event{
				Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: in.Path,
				Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
			})
			return nil, ToolResponse{
				Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
				Reason: ev.Reason, RecommendedTool: ev.RecommendedTool,
			}, nil
		}

		var fsRes runner.FSResult
		var err error
		switch op {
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
				Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: ev.CanonicalCWD,
				Decision: string(ev.Decision), RuleID: ev.RuleID, Error: err.Error(),
			})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "fs.exec_error", Reason: err.Error()}, nil
		}

		aud.Log(audit.Event{
			Client: client, Tool: "dev_fs_edit", Lane: "A", Command: op, CWD: ev.CanonicalCWD,
			Decision: string(ev.Decision), RuleID: ev.RuleID,
		})
		return nil, ToolResponse{Decision: ev.Decision, RuleID: ev.RuleID, FS: &fsRes}, nil
	})

	// 6. Lane A: dev_bg
	mcp.AddTool(s, &mcp.Tool{
		Name:        "dev_bg",
		Description: "Manages background dev services and auto-detached tasks (start, wait, logs, status, stop, list) with PGID isolation, redacted summaries, and automatic cleanup. Use action=\"wait\" (blocks up to client sync_wait cap and returns early upon exit with full output) to follow up on detached=true jobs without blind polling. action=\"start\" accepts either bin (+args) or script (mutually exclusive).",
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
			info, res, logs, overflow, err := bg.LogsWithResult(in.JobID, in.TailLines)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.not_found", Reason: err.Error()}, nil
			}
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.logs", BGJob: &info, Result: res, BGLogs: logs, BGOverflow: overflow}, nil
		case "wait":
			if strings.TrimSpace(in.JobID) == "" {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.invalid_args", Reason: "job_id is required for action=wait"}, nil
			}
			limits := store.Get().Limits
			waitSec := clampWaitSec(in.WaitSec, limits, client)
			info, res, logs, overflow, err := bg.Wait(ctx, in.JobID, waitSec, in.TailLines)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.not_found", Reason: err.Error()}, nil
			}
			hint := ""
			if info.Running {
				hint = buildDetachedHint(info.JobID, waitSec)
			}
			// Completed task jobs already carry separated stdout/stderr and spill_log in Result;
			// omit duplicate BGLogs to avoid doubling inline context payload.
			if res != nil {
				logs = ""
				overflow = false
			}
			return nil, ToolResponse{
				Decision:     policy.DecisionAllow,
				RuleID:       "bg.wait",
				NextStepHint: hint,
				BGJob:        &info,
				Result:       res,
				BGLogs:       logs,
				BGOverflow:   overflow,
			}, nil
		case "stop":
			info, err := bg.Stop(in.JobID)
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.not_found", Reason: err.Error()}, nil
			}
			aud.Log(audit.Event{Client: client, Tool: "dev_bg", Lane: "A", Command: "stop " + in.JobID, Decision: "AUTO_ALLOW", RuleID: "bg.stop"})
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.stop", BGJob: &info}, nil
		case "start":
			hasBin := strings.TrimSpace(in.Bin) != ""
			hasScript := strings.TrimSpace(in.Script) != ""
			if hasBin == hasScript {
				reason := "dev_bg action=start requires exactly one of bin or script (mutually exclusive)"
				aud.Log(audit.Event{Client: client, Tool: "dev_bg", Lane: "A", Command: "start", CWD: in.CWD, Decision: string(policy.DecisionDeny), RuleID: "bg.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.invalid_args", Reason: reason}, nil
			}
			if hasScript && len(in.Args) > 0 {
				reason := "dev_bg action=start with script must not pass args"
				aud.Log(audit.Event{Client: client, Tool: "dev_bg", Lane: "A", Command: "start", CWD: in.CWD, Decision: string(policy.DecisionDeny), RuleID: "bg.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.invalid_args", Reason: reason}, nil
			}
			if in.TimeoutSec < 0 {
				reason := fmt.Sprintf("dev_bg action=start timeout_sec must be >= 0 (got %d)", in.TimeoutSec)
				aud.Log(audit.Event{Client: client, Tool: "dev_bg", Lane: "A", Command: "start", CWD: in.CWD, Decision: string(policy.DecisionDeny), RuleID: "bg.invalid_args", Reason: reason})
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.invalid_args", Reason: reason}, nil
			}
			if hasScript {
				ev := eval.EvaluateShellSafe(in.Script, in.CWD)
				if ev.Decision != policy.DecisionAllow {
					aud.Log(audit.Event{
						Client: client, Tool: "dev_bg", Lane: "A", Command: "start " + in.Script, CWD: in.CWD,
						Decision: string(ev.Decision), RuleID: ev.RuleID, RiskLevel: ev.RiskLevel, Reason: ev.Reason,
					})
					return nil, ToolResponse{
						Decision: ev.Decision, RiskLevel: ev.RiskLevel, RuleID: ev.RuleID,
						Reason: ev.Reason, RecommendedTool: ev.RecommendedTool, AllowedHint: ev.AllowedHint,
					}, nil
				}
				info, err := bg.StartService(runner.BGServiceOptions{
					RawScript:  in.Script,
					CWD:        ev.CanonicalCWD,
					TimeoutSec: in.TimeoutSec,
				})
				if err != nil {
					return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.start_error", Reason: err.Error()}, nil
				}
				aud.Log(audit.Event{
					TraceID: info.TraceID, Client: client, Tool: "dev_bg", Lane: "A", Command: "start " + in.Script, CWD: ev.CanonicalCWD,
					Decision: "AUTO_ALLOW", RuleID: "bg.start.script",
				})
				return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.start.script", BGJob: &info}, nil
			}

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
			info, err := bg.StartService(runner.BGServiceOptions{
				Bin:        in.Bin,
				Args:       in.Args,
				CWD:        ev.CanonicalCWD,
				TimeoutSec: in.TimeoutSec,
			})
			if err != nil {
				return nil, ToolResponse{Decision: policy.DecisionDeny, RuleID: "bg.start_error", Reason: err.Error()}, nil
			}
			aud.Log(audit.Event{
				TraceID: info.TraceID, Client: client, Tool: "dev_bg", Lane: "A", Command: "start " + in.Bin, Args: in.Args, CWD: ev.CanonicalCWD,
				Decision: "AUTO_ALLOW", RuleID: "bg.start",
			})
			return nil, ToolResponse{Decision: policy.DecisionAllow, RuleID: "bg.start", BGJob: &info}, nil
		default:
			return nil, ToolResponse{
				Decision: policy.DecisionDeny,
				RuleID:   "bg.invalid_action",
				Reason:   fmt.Sprintf("unsupported dev_bg action %q (expected start, wait, logs, status, stop, list)", in.Action),
			}, nil
		}
	})

	// 7. Lane B: elevated_exec
	mcp.AddTool(s, &mcp.Tool{
		Name:        "elevated_exec",
		Description: "Fallback high-risk command tool that ALWAYS triggers a native human approval card. Do NOT call this directly before trying dev_exec or dev_shell_safe — only use elevated_exec after Lane A returns ESCALATION_REQUIRED (for example in AUTO_DEV or REVIEW_ALL mode). Still enforces workspace boundaries, READ_ONLY mode, and kernel AST hard-deny rules (blocks sudo, rm -rf /, secret file reads). Once approved, commands exceeding the client sync_wait window auto-detach (detached=true) so you can wait via dev_bg(action=\"wait\", job_id=...) without triggering a second approval prompt.",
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

		limits := store.Get().Limits
		syncWait := limits.EffectiveSyncWaitSec(client)
		res, bgInfo, detached, err := bg.RunManagedTask(ctx, runner.ManagedTaskOptions{
			Lane:       "B",
			RawScript:  in.Command,
			CWD:        ev.CanonicalCWD,
			TimeoutSec: in.TimeoutSec,
			OnDetach: func(info runner.BGJobInfo, snap runner.ExecResult) {
				aud.Log(audit.Event{
					TraceID: snap.TraceID, Client: client, Tool: "elevated_exec", Lane: "B", Command: in.Command,
					CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
					RiskLevel: ev.RiskLevel, Reason: in.Reason + " (detached:" + info.JobID + ")",
					DurationMS: snap.DurationMS, Truncated: snap.Truncated,
				})
			},
			OnComplete: func(info runner.BGJobInfo, finalRes runner.ExecResult, _ bool) {
				aud.Log(audit.Event{
					TraceID: finalRes.TraceID, Client: client, Tool: "elevated_exec", Lane: "B", Command: in.Command,
					CWD: ev.CanonicalCWD, Decision: string(ev.Decision), RuleID: ev.RuleID,
					RiskLevel: ev.RiskLevel, Reason: in.Reason + " (detached_completed:" + info.JobID + ")",
					ExitCode: finalRes.ExitCode, DurationMS: finalRes.DurationMS, Truncated: finalRes.Truncated, SpillLog: finalRes.SpillLog,
				})
			},
		}, syncWait)
		if err != nil {
			aud.Log(audit.Event{
				Client: client, Tool: "elevated_exec", Lane: "B", Command: in.Command,
				CWD: ev.CanonicalCWD, Decision: string(policy.DecisionDeny), RuleID: "bg.task_quota_exceeded",
				RiskLevel: ev.RiskLevel, Error: err.Error(),
			})
			return nil, ToolResponse{Decision: policy.DecisionDeny, RiskLevel: ev.RiskLevel, RuleID: "bg.task_quota_exceeded", Reason: err.Error()}, nil
		}
		if detached && bgInfo != nil {
			return nil, ToolResponse{
				Decision:     ev.Decision,
				RiskLevel:    ev.RiskLevel,
				RuleID:       ev.RuleID,
				Detached:     true,
				NextStepHint: buildDetachedHint(bgInfo.JobID, clampWaitSec(syncWait, limits, client)),
				Result:       &res,
				BGJob:        bgInfo,
			}, nil
		}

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

func clampWaitSec(requested int, limits config.LimitsConfig, client string) int {
	w := requested
	if w <= 0 {
		w = 15
	}
	maxWait := 60
	if capSec := limits.EffectiveSyncWaitSec(client); capSec > 0 && capSec < maxWait {
		maxWait = capSec
	}
	if w > maxWait {
		w = maxWait
	}
	if w < 1 {
		w = 1
	}
	return w
}

func buildDetachedHint(jobID string, waitSec int) string {
	if waitSec <= 0 {
		waitSec = 15
	}
	return fmt.Sprintf(
		"Command still running in background (job_id=%s). Do NOT re-run it. Call dev_bg(action=\"wait\", job_id=%q, wait_sec=%d) to wait for completion and collect full output; if your client schema does not yet expose action=\"wait\", use dev_bg(action=\"status\", job_id=%q) and dev_bg(action=\"logs\", job_id=%q).",
		jobID, jobID, waitSec, jobID, jobID,
	)
}
