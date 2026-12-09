package policy

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/config"
)

func TestWorkspacePathsOnlyBlocksReadsOutsideWorkspace(t *testing.T) {
	ws := t.TempDir()
	okFile := filepath.Join(ws, "hello.txt")
	if err := os.WriteFile(okFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	p := &config.Policy{
		Mode:       config.ModeAutoDev,
		Workspaces: []string{ws},
		Binaries: config.BinariesConfig{
			AutoAllow: map[string]config.BinaryRule{
				"cat": {AllowAllSubcommands: true, WorkspacePathsOnly: true},
				"ls":  {AllowAllSubcommands: true, WorkspacePathsOnly: true},
				"rg":  {AllowAllSubcommands: true, WorkspacePathsOnly: true},
			},
		},
	}
	eval := NewEvaluator(config.NewStaticStore(p))

	// Outside workspace must be HARD_DENY with RecommendedTool pointing to elevated_exec
	res := eval.EvaluateExec("cat", []string{"/etc/passwd"}, ws)
	if res.Decision != DecisionDeny || res.RuleID != "workspace.arg_boundary" || res.RecommendedTool != "elevated_exec" {
		t.Fatalf("expected HARD_DENY workspace.arg_boundary + elevated_exec for cat /etc/passwd, got %+v", res)
	}
	res2 := eval.EvaluateExec("ls", []string{"-la", "~/"}, ws)
	if res2.Decision != DecisionDeny || res2.RuleID != "workspace.arg_boundary" || res2.RecommendedTool != "elevated_exec" {
		t.Fatalf("expected HARD_DENY workspace.arg_boundary + elevated_exec for ls ~/, got %+v", res2)
	}

	// Inside workspace & /dev/null & bare search tokens must AUTO_ALLOW
	if r := eval.EvaluateExec("cat", []string{"./hello.txt"}, ws); r.Decision != DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for workspace file, got %+v", r)
	}
	if r := eval.EvaluateExec("cat", []string{"/dev/null"}, ws); r.Decision != DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for /dev/null, got %+v", r)
	}
	if r := eval.EvaluateExec("rg", []string{"-n", "some_nonexistent_symbol", "."}, ws); r.Decision != DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for bare search token, got %+v", r)
	}
}

func TestGrepAndRGPatternWithLeadingSlashAllowedWhilePathStillBlocked(t *testing.T) {
	ws := t.TempDir()
	p := &config.Policy{
		Mode:       config.ModeAutoDev,
		Workspaces: []string{ws},
		Binaries: config.BinariesConfig{
			AutoAllow: map[string]config.BinaryRule{
				"grep": {AllowAllSubcommands: true, WorkspacePathsOnly: true},
				"rg":   {AllowAllSubcommands: true, WorkspacePathsOnly: true},
			},
		},
	}
	eval := NewEvaluator(config.NewStaticStore(p))

	// Patterns with leading slash searching inside workspace must AUTO_ALLOW
	if r := eval.EvaluateExec("grep", []string{"-rn", "/Users/", "."}, ws); r.Decision != DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for grep pattern /Users/, got %+v", r)
	}
	if r := eval.EvaluateExec("rg", []string{"/api/v1/users", "."}, ws); r.Decision != DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for rg pattern /api/v1/users, got %+v", r)
	}
	if r := eval.EvaluateExec("grep", []string{"-rn", "-e", "/Users/", "."}, ws); r.Decision != DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for grep -e /Users/, got %+v", r)
	}

	// Out-of-workspace path target or -f pattern file must still be HARD_DENY
	if r := eval.EvaluateExec("grep", []string{"-rn", "root", "/etc/passwd"}, ws); r.Decision != DecisionDeny || r.RuleID != "workspace.arg_boundary" {
		t.Fatalf("expected HARD_DENY workspace.arg_boundary for grep /etc/passwd, got %+v", r)
	}
	if r := eval.EvaluateExec("grep", []string{"-rn", "-f", "/etc/passwd", "."}, ws); r.Decision != DecisionDeny || r.RuleID != "workspace.arg_boundary" {
		t.Fatalf("expected HARD_DENY workspace.arg_boundary for grep -f /etc/passwd, got %+v", r)
	}
}
