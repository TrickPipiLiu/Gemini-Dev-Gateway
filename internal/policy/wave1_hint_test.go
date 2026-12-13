package policy_test

import (
	"slices"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
)

func TestAllowedHintPopulatedOnlyOnNonSecurityRejections(t *testing.T) {
	ws := t.TempDir()
	yamlStr := `
version: 1
mode: AUTO_DEV
workspaces:
  - ` + ws + `
binaries:
  auto_allow:
    npm:
      subcommands: ["test", "ci"]
      allowed_scripts: ["build", "lint"]
    curl:
      allow_all_subcommands: true
      allow_hosts: ["localhost", "127.0.0.1"]
      deny_flags: ["-o"]
git:
  auto_allow: ["status", "diff", "log"]
  escalate: ["push", "reset"]
  deny_flags: ["-c", "-C"]
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	eval := policy.NewEvaluator(config.NewStaticStore(p))

	// 1. exec.missing_subcommand -> allowed_hint populated
	ev := eval.EvaluateExec("npm", nil, ws)
	if ev.RuleID != "exec.missing_subcommand" || !slices.Contains(ev.AllowedHint, "test") || !slices.Contains(ev.AllowedHint, "run build") {
		t.Fatalf("expected allowed_hint for missing subcommand, got %+v", ev)
	}

	// 2. exec.subcommand_not_allowlisted -> allowed_hint populated
	ev = eval.EvaluateExec("npm", []string{"publish"}, ws)
	if ev.RuleID != "exec.subcommand_not_allowlisted" || !slices.Contains(ev.AllowedHint, "ci") {
		t.Fatalf("expected allowed_hint for subcommand_not_allowlisted, got %+v", ev)
	}

	// 3. exec.script_not_allowlisted -> allowed_hint populated with allowed_scripts
	ev = eval.EvaluateExec("npm", []string{"run", "deploy"}, ws)
	if ev.RuleID != "exec.script_not_allowlisted" || !slices.Equal(ev.AllowedHint, []string{"build", "lint"}) {
		t.Fatalf("expected allowed_scripts hint, got %+v", ev)
	}

	// 4. exec.host_not_allowlisted -> allowed_hint populated with allow_hosts
	ev = eval.EvaluateExec("curl", []string{"https://example.com"}, ws)
	if ev.RuleID != "exec.host_not_allowlisted" || !slices.Equal(ev.AllowedHint, []string{"localhost", "127.0.0.1"}) {
		t.Fatalf("expected allow_hosts hint, got %+v", ev)
	}

	// 5. git.remote_or_rewrite -> allowed_hint populated with git.auto_allow
	ev = eval.EvaluateGit("push", []string{"origin", "main"}, ws)
	if ev.RuleID != "git.remote_or_rewrite" || !slices.Equal(ev.AllowedHint, []string{"status", "diff", "log"}) {
		t.Fatalf("expected git.auto_allow hint, got %+v", ev)
	}

	// 6. Security rejections MUST NOT expose allowed_hint
	evHardDeny := eval.EvaluateExec("curl", []string{"http://localhost", "~/.ssh/id_rsa"}, ws)
	if evHardDeny.Decision != policy.DecisionDeny || len(evHardDeny.AllowedHint) != 0 {
		t.Fatalf("hard_deny must not include allowed_hint, got %+v", evHardDeny)
	}
	evBoundary := eval.EvaluateExec("npm", []string{"test"}, "/etc")
	if evBoundary.RuleID != "workspace.boundary" || len(evBoundary.AllowedHint) != 0 {
		t.Fatalf("workspace.boundary must not include allowed_hint, got %+v", evBoundary)
	}
	evDenyFlag := eval.EvaluateGit("status", []string{"-c", "core.editor=evil"}, ws)
	if evDenyFlag.RuleID != "git.denied_flag" || len(evDenyFlag.AllowedHint) != 0 {
		t.Fatalf("git.denied_flag must not include allowed_hint, got %+v", evDenyFlag)
	}
}
