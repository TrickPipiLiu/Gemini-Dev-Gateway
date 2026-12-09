package policy

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/security"
)

type Decision string

const (
	DecisionAllow    Decision = "AUTO_ALLOW"
	DecisionEscalate Decision = "ESCALATION_REQUIRED"
	DecisionDeny     Decision = "HARD_DENY"
)

type EvalResult struct {
	Decision        Decision `json:"status"`
	RiskLevel       string   `json:"risk_level,omitempty"`
	RuleID          string   `json:"rule_id,omitempty"`
	Reason          string   `json:"reason,omitempty"`
	RecommendedTool string   `json:"recommended_tool,omitempty"`
	CanonicalCWD    string   `json:"-"`
}

type Evaluator struct {
	store *config.Store
}

func NewEvaluator(store *config.Store) *Evaluator {
	return &Evaluator{store: store}
}

func (e *Evaluator) PathGuard() *security.PathGuard {
	p := e.store.Get()
	return security.NewPathGuard(p.Workspaces, p.HardDenyPaths)
}

// EvaluateExec evaluates a Lane A dev_exec request.
func (e *Evaluator) EvaluateExec(bin string, args []string, cwd string) EvalResult {
	p := e.store.Get()
	pg := security.NewPathGuard(p.Workspaces, p.HardDenyPaths)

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
			Reason:    "gateway is in READ_ONLY mode",
		}
	}

	// Check hard_deny_paths on all arguments before anything else.
	for _, arg := range args {
		// Bare tokens that resolve to nothing on disk are search patterns or plain
		// names, not filesystem references (e.g. `grep -rn id_rsa .`), so they must
		// not be matched against hard_deny_paths.
		if security.IsBareNonExistentToken(arg, canonCWD) {
			continue
		}
		for _, cand := range security.ExtractPathCandidates(arg) {
			if denied, pat := pg.IsHardDenied(cand, canonCWD); denied {
				return EvalResult{
					Decision:  DecisionDeny,
					RiskLevel: "CRITICAL",
					RuleID:    "security.hard_deny_path",
					Reason:    fmt.Sprintf("argument %q hits hard_deny_paths (%s)", arg, pat),
				}
			}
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

	bin = strings.TrimSpace(bin)
	if bin == "" || strings.Contains(bin, "/") || strings.Contains(bin, "\\") {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "HIGH",
			RuleID:          "exec.non_bare_binary",
			Reason:          fmt.Sprintf("binary %q must be an allowlisted command name without path separators", bin),
			RecommendedTool: "elevated_exec",
			CanonicalCWD:    canonCWD,
		}
	}

	rule, ok := p.Binaries.AutoAllow[bin]
	if !ok {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "HIGH",
			RuleID:          "exec.binary_not_allowlisted",
			Reason:          fmt.Sprintf("binary %q is not in binaries.auto_allow", bin),
			RecommendedTool: "elevated_exec",
			CanonicalCWD:    canonCWD,
		}
	}

	if flagged := matchDenyFlag(args, rule.DenyFlags); flagged != "" {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "HIGH",
			RuleID:          "exec.denied_flag",
			Reason:          fmt.Sprintf("flag %q is disallowed in Lane A for %s", flagged, bin),
			RecommendedTool: "elevated_exec",
			CanonicalCWD:    canonCWD,
		}
	}

	if !rule.AllowAllSubcommands {
		sub, subIdx := extractSubcommand(args, rule.LeadingValueFlags)
		if sub == "" {
			return EvalResult{
				Decision:        DecisionEscalate,
				RiskLevel:       "MEDIUM",
				RuleID:          "exec.missing_subcommand",
				Reason:          fmt.Sprintf("%s requires an allowlisted subcommand", bin),
				RecommendedTool: "elevated_exec",
				CanonicalCWD:    canonCWD,
			}
		}
		if sub == "run" && len(rule.AllowedScripts) > 0 {
			scriptName := ""
			if subIdx+1 < len(args) {
				scriptName = args[subIdx+1]
			}
			if !slices.Contains(rule.AllowedScripts, scriptName) {
				return EvalResult{
					Decision:        DecisionEscalate,
					RiskLevel:       "HIGH",
					RuleID:          "exec.script_not_allowlisted",
					Reason:          fmt.Sprintf("%s run %q is not in allowed_scripts", bin, scriptName),
					RecommendedTool: "elevated_exec",
					CanonicalCWD:    canonCWD,
				}
			}
		} else if !slices.Contains(rule.Subcommands, sub) {
			return EvalResult{
				Decision:        DecisionEscalate,
				RiskLevel:       "HIGH",
				RuleID:          "exec.subcommand_not_allowlisted",
				Reason:          fmt.Sprintf("%s subcommand %q is not in auto_allow", bin, sub),
				RecommendedTool: "elevated_exec",
				CanonicalCWD:    canonCWD,
			}
		}
	}

	if len(rule.AllowHosts) > 0 {
		if err := validateURLHosts(args, rule.AllowHosts); err != nil {
			return EvalResult{
				Decision:        DecisionEscalate,
				RiskLevel:       "HIGH",
				RuleID:          "exec.host_not_allowlisted",
				Reason:          err.Error(),
				RecommendedTool: "elevated_exec",
				CanonicalCWD:    canonCWD,
			}
		}
	}

	return EvalResult{
		Decision:     DecisionAllow,
		RuleID:       "exec.allow." + bin,
		CanonicalCWD: canonCWD,
	}
}

// EvaluateGit evaluates a Lane A dev_git request.
func (e *Evaluator) EvaluateGit(action string, args []string, cwd string) EvalResult {
	p := e.store.Get()
	pg := security.NewPathGuard(p.Workspaces, p.HardDenyPaths)

	canonCWD, err := pg.ValidateWorkspacePath(cwd, "")
	if err != nil {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "HIGH",
			RuleID:    "workspace.boundary",
			Reason:    err.Error(),
		}
	}

	if flagged := matchDenyFlag(args, p.Git.DenyFlags); flagged != "" {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "CRITICAL",
			RuleID:    "git.denied_flag",
			Reason:    fmt.Sprintf("git flag %q is hard-denied to prevent config/command injection", flagged),
		}
	}

	for _, arg := range args {
		// See EvaluateExec: bare non-existent tokens are names/patterns, not paths.
		if security.IsBareNonExistentToken(arg, canonCWD) {
			continue
		}
		for _, cand := range security.ExtractPathCandidates(arg) {
			if denied, pat := pg.IsHardDenied(cand, canonCWD); denied {
				return EvalResult{
					Decision:  DecisionDeny,
					RiskLevel: "CRITICAL",
					RuleID:    "security.hard_deny_path",
					Reason:    fmt.Sprintf("git argument %q hits hard_deny_paths (%s)", arg, pat),
				}
			}
		}
	}

	if p.Mode == config.ModeReadOnly {
		readOnlyGit := []string{"status", "diff", "log", "show"}
		if !slices.Contains(readOnlyGit, action) {
			return EvalResult{
				Decision:  DecisionDeny,
				RiskLevel: "MEDIUM",
				RuleID:    "mode.read_only",
				Reason:    fmt.Sprintf("git %s is blocked in READ_ONLY mode", action),
			}
		}
		return EvalResult{Decision: DecisionAllow, RuleID: "git.ro." + action, CanonicalCWD: canonCWD}
	}

	if p.Mode == config.ModeReviewAll {
		return EvalResult{
			Decision:        DecisionEscalate,
			RiskLevel:       "MEDIUM",
			RuleID:          "mode.review_all",
			Reason:          "gateway is in REVIEW_ALL mode; human approval required",
			RecommendedTool: "elevated_git_remote",
			CanonicalCWD:    canonCWD,
		}
	}

	if slices.Contains(p.Git.AutoAllow, action) {
		return EvalResult{
			Decision:     DecisionAllow,
			RuleID:       "git.allow." + action,
			CanonicalCWD: canonCWD,
		}
	}

	return EvalResult{
		Decision:        DecisionEscalate,
		RiskLevel:       "HIGH",
		RuleID:          "git.remote_or_rewrite",
		Reason:          fmt.Sprintf("git %s requires human approval via elevated_git_remote", action),
		RecommendedTool: "elevated_git_remote",
		CanonicalCWD:    canonCWD,
	}
}

// EvaluateElevatedExec runs kernel Hard Deny + Mode Gate checks on Lane B elevated_exec.
func (e *Evaluator) EvaluateElevatedExec(command, cwd string) EvalResult {
	p := e.store.Get()
	pg := security.NewPathGuard(p.Workspaces, p.HardDenyPaths)

	if p.Mode == config.ModeReadOnly {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "HIGH",
			RuleID:    "mode.read_only",
			Reason:    "elevated_exec is blocked in READ_ONLY mode",
		}
	}

	canonCWD, err := pg.ValidateWorkspacePath(cwd, "")
	if err != nil {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "HIGH",
			RuleID:    "workspace.boundary",
			Reason:    err.Error(),
		}
	}

	if err := security.CheckHardDenyScript(command, canonCWD, pg); err != nil {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "CRITICAL",
			RuleID:    "security.hard_deny_ast",
			Reason:    err.Error(),
		}
	}

	return EvalResult{
		Decision:     DecisionAllow,
		RiskLevel:    "HIGH",
		RuleID:       "elevated.approved",
		CanonicalCWD: canonCWD,
	}
}

// EvaluateElevatedGit runs kernel Hard Deny + Mode Gate checks on Lane B elevated_git_remote.
func (e *Evaluator) EvaluateElevatedGit(action string, args []string, cwd string) EvalResult {
	p := e.store.Get()
	pg := security.NewPathGuard(p.Workspaces, p.HardDenyPaths)

	if p.Mode == config.ModeReadOnly {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "HIGH",
			RuleID:    "mode.read_only",
			Reason:    "elevated_git_remote is blocked in READ_ONLY mode",
		}
	}

	canonCWD, err := pg.ValidateWorkspacePath(cwd, "")
	if err != nil {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "HIGH",
			RuleID:    "workspace.boundary",
			Reason:    err.Error(),
		}
	}

	if flagged := matchDenyFlag(args, p.Git.DenyFlags); flagged != "" {
		return EvalResult{
			Decision:  DecisionDeny,
			RiskLevel: "CRITICAL",
			RuleID:    "git.denied_flag",
			Reason:    fmt.Sprintf("git flag %q is hard-denied even in elevated lane", flagged),
		}
	}

	risk := "HIGH"
	if action == "push" {
		hasForce := false
		targetsMain := false
		for _, a := range args {
			if a == "-f" || a == "--force" || a == "--force-with-lease" {
				hasForce = true
			}
			if a == "main" || a == "master" || strings.HasSuffix(a, ":main") || strings.HasSuffix(a, ":master") {
				targetsMain = true
			}
		}
		if hasForce && targetsMain {
			risk = "CRITICAL"
		}
	}

	return EvalResult{
		Decision:     DecisionAllow,
		RiskLevel:    risk,
		RuleID:       "elevated.git." + action,
		CanonicalCWD: canonCWD,
	}
}

func matchDenyFlag(args, denyFlags []string) string {
	for _, arg := range args {
		for _, df := range denyFlags {
			if arg == df || strings.HasPrefix(arg, df+"=") {
				return df
			}
			// Catch bundled single-char short flags like -sL containing -L.
			if len(df) == 2 && df[0] == '-' && strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && len(arg) > 2 {
				if strings.ContainsRune(arg[1:], rune(df[1])) {
					return df
				}
			}
		}
	}
	return ""
}

func extractSubcommand(args, leadingValueFlags []string) (string, int) {
	skipNext := false
	for i, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if strings.HasPrefix(a, "-") {
			if slices.Contains(leadingValueFlags, a) {
				skipNext = true
			}
			continue
		}
		return a, i
	}
	return "", -1
}

func validateURLHosts(args, allowHosts []string) error {
	foundURL := false
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if strings.Contains(a, "://") {
			foundURL = true
			u, err := url.Parse(a)
			if err != nil {
				return fmt.Errorf("invalid URL %q: %w", a, err)
			}
			if u.User != nil {
				return fmt.Errorf("URL with userinfo %q is disallowed in Lane A", a)
			}
			host := strings.ToLower(u.Hostname())
			if !slices.Contains(allowHosts, host) {
				return fmt.Errorf("URL host %q is not in allow_hosts (%v)", host, allowHosts)
			}
		}
	}
	if !foundURL {
		return fmt.Errorf("URL must include explicit scheme (http:// or https://) targeting allow_hosts (%v)", allowHosts)
	}
	return nil
}
