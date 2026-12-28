package policy

import (
	"fmt"
	"slices"
	"strings"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/security"
)

// EvaluateShellSafe evaluates a Lane A dev_shell_safe script using the strict AST node allowlist.
// Every parsed subcommand in the pipeline/chain must individually pass EvaluateExec or EvaluateGit.
func (e *Evaluator) EvaluateShellSafe(script, cwd string) EvalResult {
	p := e.store.Get()
	pg := e.PathGuard()

	canonCWD, err := pg.ValidateWorkspacePath(cwd, "")
	if err != nil {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "HIGH",
			RuleID:    "workspace.boundary",
			Reason:    err.Error(),
		}
	}

	if p.Mode == config.ModeReadOnly {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "MEDIUM",
			RuleID:    "mode.read_only",
			Reason:    "dev_shell_safe is blocked in READ_ONLY mode",
		}
	}

	if p.Mode == config.ModeReviewAll {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "MEDIUM",
			RuleID:          "mode.review_all",
			Reason:          "gateway is in REVIEW_ALL mode; human approval required",
			RecommendedTool: "elevated_exec",
			CanonicalCWD:    canonCWD,
		}
	}

	if p.Mode == config.ModeTurbo {
		if strings.TrimSpace(script) == "" {
			return EvalResult{
				Decision:  DecisionDeny,
				RiskLevel: "LOW",
				RuleID:    "shell.empty_script",
				Reason:    "empty script",
			}
		}
		if err := security.CheckHardDenyScript(script, canonCWD, pg); err != nil {
			return EvalResult{
				Decision:  DecisionDeny,
				RiskLevel: "CRITICAL",
				RuleID:    "security.hard_deny_ast",
				Reason:    err.Error(),
			}
		}
		if dec, ruleID, reason := security.InspectShellGitCalls(script, p.Git.Escalate, p.Git.DenyFlags); dec != "" {
			if dec == "HARD_DENY" {
				return EvalResult{
					Decision:  DecisionDeny,
					RiskLevel: "CRITICAL",
					RuleID:    ruleID,
					Reason:    reason,
				}
			}
			return EvalResult{
				Decision:        DecisionEscalate,
				RiskLevel:       "HIGH",
				RuleID:          ruleID,
				Reason:          reason,
				RecommendedTool: "elevated_git_remote",
				AllowedHint:     slices.Clone(p.Git.AutoAllow),
				CanonicalCWD:    canonCWD,
			}
		}
		return EvalResult{
			Decision:     DecisionAllow,
			RuleID:       "shell.turbo_allow",
			CanonicalCWD: canonCWD,
		}
	}

	calls, err := security.ParseSafeShellAST(script, canonCWD, pg)
	if err != nil {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "HIGH",
			RuleID:          "shell.ast_not_allowlisted",
			Reason:          err.Error(),
			RecommendedTool: "elevated_exec",
			CanonicalCWD:    canonCWD,
		}
	}

	for _, call := range calls {
		var subRes EvalResult
		if call.Bin == "git" {
			if len(call.Args) == 0 {
				return EvalResult{
					Decision:        DecisionEscalate,
					RiskLevel:       "MEDIUM",
					RuleID:          "git.missing_subcommand",
					Reason:          "git requires an explicit subcommand",
					RecommendedTool: "elevated_exec",
					CanonicalCWD:    canonCWD,
				}
			}
			subRes = e.EvaluateGit(call.Args[0], call.Args[1:], canonCWD)
		} else {
			subRes = e.EvaluateExec(call.Bin, call.Args, canonCWD)
		}
		if subRes.Decision != DecisionAllow {
			if subRes.Decision == DecisionEscalate {
				subRes.RecommendedTool = "elevated_exec"
			}
			return subRes
		}
	}

	return EvalResult{
		Decision:     DecisionAllow,
		RuleID:       "shell.ast_allow",
		CanonicalCWD: canonCWD,
	}
}

// EvaluateFSEdit evaluates a Lane A dev_fs_edit request (read, write, patch, multi_patch).
func (e *Evaluator) EvaluateFSEdit(op, targetPath string) EvalResult {
	p := e.store.Get()
	pg := e.PathGuard()

	op = strings.ToLower(strings.TrimSpace(op))
	switch op {
	case "read", "write", "patch", "multi_patch":
	default:
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "LOW",
			RuleID:    "fs.invalid_op",
			Reason:    fmt.Sprintf("unsupported op %q (expected read, write, patch, or multi_patch)", op),
		}
	}

	canonPath, err := pg.ValidateWorkspacePath(targetPath, "")
	if err != nil {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "CRITICAL",
			RuleID:    "workspace.boundary",
			Reason:    err.Error(),
		}
	}

	if op == "read" {
		return EvalResult{
			Decision:     DecisionAllow,
			RuleID:       "fs.allow.read",
			CanonicalCWD: canonPath,
		}
	}

	if p.Mode == config.ModeReadOnly {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "MEDIUM",
			RuleID:    "mode.read_only",
			Reason:    fmt.Sprintf("dev_fs_edit %s is blocked in READ_ONLY mode", op),
		}
	}

	if p.Mode == config.ModeReviewAll {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "MEDIUM",
			RuleID:          "mode.review_all",
			Reason:          "gateway is in REVIEW_ALL mode; file writes require approval",
			RecommendedTool: "elevated_exec",
			CanonicalCWD:    canonPath,
		}
	}

	return EvalResult{
		Decision:     DecisionAllow,
		RuleID:       "fs.allow." + op,
		CanonicalCWD: canonPath,
	}
}
