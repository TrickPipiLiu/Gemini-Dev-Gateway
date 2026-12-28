package policy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
)

func TestTurboModeShellSafeAllowsScriptsAndEnforcesGuardrails(t *testing.T) {
	ws := t.TempDir()
	store := testPhase2Policy(t, ws, config.ModeTurbo)
	eval := policy.NewEvaluator(store)

	allowed := []string{
		"python3 - << 'EOF'\nimport json, os\nprint(json.dumps({'ok': True}))\nEOF",
		"for f in a b; do echo \"$f\"; done",
		"echo $HOME",
		"psql -c 'SELECT 1'",
		"git status && git rev-parse HEAD",
		"python3 -c 'print(1+1)'",
	}
	for _, script := range allowed {
		res := eval.EvaluateShellSafe(script, ws)
		if res.Decision != policy.DecisionAllow {
			t.Errorf("TURBO dev_shell_safe expected AUTO_ALLOW for %q, got %s (%s: %s)", script, res.Decision, res.RuleID, res.Reason)
		}
	}

	hardDenied := []string{
		"",
		"   ",
		"sudo id",
		"env sudo ls",
		"rm -rf /",
		"rm -rf /tmp/outside-gdg-test",
		"cat ~/.ssh/id_ed25519",
		"cat .env",
		"dd if=/dev/zero of=/dev/disk0",
		"bash -c 'sudo id'",
		"git -c core.sshCommand=evil status",
		"git -C /tmp status",
	}
	for _, script := range hardDenied {
		res := eval.EvaluateShellSafe(script, ws)
		if res.Decision != policy.DecisionDeny {
			t.Errorf("TURBO dev_shell_safe expected HARD_DENY for %q, got %s (%s: %s)", script, res.Decision, res.RuleID, res.Reason)
		}
	}

	// Out-of-workspace CWD must still be HARD_DENY.
	outside := t.TempDir()
	if res := eval.EvaluateShellSafe("echo hi", outside); res.Decision != policy.DecisionDeny {
		t.Fatalf("TURBO dev_shell_safe expected HARD_DENY for outside CWD, got %s", res.Decision)
	}

	// Remote/history-rewriting git operations must still escalate to elevated_git_remote.
	escalatedGit := []string{
		"git push origin main",
		"git --no-pager push origin main",
		"git reset --hard HEAD~1",
		"bash -c 'git push origin main'",
		"env git reset --hard",
	}
	for _, script := range escalatedGit {
		res := eval.EvaluateShellSafe(script, ws)
		if res.Decision != policy.DecisionEscalate || res.RecommendedTool != "elevated_git_remote" {
			t.Errorf("TURBO dev_shell_safe expected ESCALATION_REQUIRED -> elevated_git_remote for %q, got %+v", script, res)
		}
	}
}

func TestTurboModeExecAllowsDevToolsAndEnforcesGuardrails(t *testing.T) {
	ws := t.TempDir()
	subDir := filepath.Join(ws, "scripts")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	toolPath := filepath.Join(subDir, "tool.sh")
	if err := os.WriteFile(toolPath, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	store := testPhase2Policy(t, ws, config.ModeTurbo)
	eval := policy.NewEvaluator(store)

	// Arbitrary non-allowlisted dev tools and workspace-relative binaries are auto-allowed.
	if res := eval.EvaluateExec("python3", []string{"-c", "print(1)"}, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected TURBO python3 AUTO_ALLOW, got %+v", res)
	}
	if res := eval.EvaluateExec("./scripts/tool.sh", nil, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected TURBO workspace-relative binary AUTO_ALLOW, got %+v", res)
	}

	// Kernel hard-deny invariants must still block dangerous invocations.
	deniedCases := []struct {
		bin  string
		args []string
	}{
		{"sudo", []string{"id"}},
		{"/usr/bin/sudo", []string{"id"}},
		{"env", []string{"sudo", "id"}},
		{"rm", []string{"-rf", "/"}},
		{"rm", []string{"/tmp/outside-gdg-test"}},
		{"bash", []string{"-c", "sudo id"}},
		{"cat", []string{"~/.ssh/id_ed25519"}},
		{"cat", []string{".env"}},
		{"cat", []string{"./.env"}},
		{"../../outside/bin", nil},
		{"git", []string{"-c", "core.sshCommand=x", "status"}},
		{"bash", []string{"-c", "git -C /tmp status"}},
	}
	for _, tc := range deniedCases {
		res := eval.EvaluateExec(tc.bin, tc.args, ws)
		if res.Decision != policy.DecisionDeny {
			t.Errorf("TURBO dev_exec expected HARD_DENY for (%q, %v), got %+v", tc.bin, tc.args, res)
		}
	}

	// Git push / reset must still escalate to elevated_git_remote even via dev_exec, env, or bash -c.
	escalateCases := []struct {
		bin  string
		args []string
	}{
		{"git", []string{"push", "origin", "main"}},
		{"git", []string{"--no-pager", "push", "origin", "main"}},
		{"env", []string{"git", "push", "origin", "main"}},
		{"bash", []string{"-c", "git push origin main"}},
	}
	for _, tc := range escalateCases {
		res := eval.EvaluateExec(tc.bin, tc.args, ws)
		if res.Decision != policy.DecisionEscalate || res.RecommendedTool != "elevated_git_remote" {
			t.Errorf("TURBO dev_exec expected ESCALATION_REQUIRED -> elevated_git_remote for (%q, %v), got %+v", tc.bin, tc.args, res)
		}
	}
}
