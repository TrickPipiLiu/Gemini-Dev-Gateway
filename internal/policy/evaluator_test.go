package policy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/security"
)

func testPolicy(t *testing.T, ws string, mode config.Mode) *config.Store {
	t.Helper()
	yamlStr := `
version: 1
mode: ` + string(mode) + `
server:
  listen: "127.0.0.1:8770"
workspaces:
`
	if ws != "" {
		yamlStr += "  - " + ws + "\n"
	}
	yamlStr += `
binaries:
  auto_allow:
    dotnet:
      subcommands: ["restore", "build", "test"]
    pnpm:
      leading_value_flags: ["--filter", "-F"]
      subcommands: ["install", "build", "test"]
      allowed_scripts: ["build", "test", "lint"]
    cat:
      allow_all_subcommands: true
    grep:
      allow_all_subcommands: true
    curl:
      allow_all_subcommands: true
      allow_hosts: ["localhost", "127.0.0.1"]
      deny_flags: ["-L", "--location", "-d", "--data"]
git:
  auto_allow: ["status", "diff", "commit", "fetch", "pull"]
  escalate: ["push", "reset", "rebase"]
  deny_flags: ["-c", "-C", "--config-env"]
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse test policy: %v", err)
	}
	return config.NewStaticStore(p)
}

func TestEmptyWorkspacesFailClosed(t *testing.T) {
	store := testPolicy(t, "", config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	res := eval.EvaluateExec("dotnet", []string{"build"}, t.TempDir())
	if res.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY when workspaces is empty, got %s (%s)", res.Decision, res.Reason)
	}
}

func TestSymlinkEscapeBlocked(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("top-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(ws, "escape_link")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Fatal(err)
	}

	store := testPolicy(t, ws, config.ModeAutoDev)
	pg := policy.NewEvaluator(store).PathGuard()

	if _, err := pg.ValidateWorkspacePath(filepath.Join(linkPath, "secret.txt"), ws); err == nil {
		t.Fatalf("expected symlink escape outside workspace to be rejected")
	}
}

func TestHardDenyPathsAndFlagValue(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	// A bare relative token is only treated as a filesystem reference when it
	// actually exists on disk, so create the secret file for the .env case.
	if err := os.WriteFile(filepath.Join(ws, ".env"), []byte("TOKEN=x"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := [][]string{
		{".env"},
		{"sub/.env.production"},
		{"--config=" + filepath.Join(ws, ".env")},
		{"~/.ssh/id_ed25519"},
	}
	for _, args := range cases {
		res := eval.EvaluateExec("cat", args, ws)
		if res.Decision != policy.DecisionDeny {
			t.Errorf("expected HARD_DENY for cat %v, got %s (%s)", args, res.Decision, res.Reason)
		}
	}
}

func TestBareSearchPatternNotTreatedAsPath(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	// `id_rsa` here is a grep pattern, not a path, and nothing named id_rsa exists.
	if res := eval.EvaluateExec("grep", []string{"-rn", "id_rsa", "."}, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for grep pattern that looks like a denied name, got %s (%s)", res.Decision, res.Reason)
	}

	// The very same token must fail closed once it resolves to a real file.
	if err := os.WriteFile(filepath.Join(ws, "id_rsa"), []byte("PRIVATE"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := eval.EvaluateExec("grep", []string{"-rn", "id_rsa", "."}, ws); res.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY once the token exists as a denied file, got %s (%s)", res.Decision, res.Reason)
	}

	// Glob metacharacters may be expanded by a shell lane, so they stay fail-closed.
	if res := eval.EvaluateExec("cat", []string{"*.pem"}, ws); res.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY for glob token matching a denied pattern, got %s (%s)", res.Decision, res.Reason)
	}
}

func TestLeadingValueFlagsAndAllowedScripts(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	if res := eval.EvaluateExec("pnpm", []string{"--filter", "web", "build"}, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for pnpm --filter web build, got %s (%s)", res.Decision, res.Reason)
	}
	if res := eval.EvaluateExec("pnpm", []string{"run", "lint"}, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for pnpm run lint, got %s (%s)", res.Decision, res.Reason)
	}
	if res := eval.EvaluateExec("pnpm", []string{"run", "evil-script"}, ws); res.Decision != policy.DecisionEscalate {
		t.Fatalf("expected ESCALATION_REQUIRED for non-allowlisted script, got %s", res.Decision)
	}
	if res := eval.EvaluateExec("node", []string{"-e", "process.exit(0)"}, ws); res.Decision != policy.DecisionEscalate {
		t.Fatalf("expected ESCALATION_REQUIRED for node, got %s", res.Decision)
	}
}

func TestCurlHostAndRedirectValidation(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	if res := eval.EvaluateExec("curl", []string{"-s", "http://127.0.0.1:8080/health"}, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for localhost curl, got %s (%s)", res.Decision, res.Reason)
	}
	if res := eval.EvaluateExec("curl", []string{"-sL", "http://127.0.0.1:8080/redirect"}, ws); res.Decision != policy.DecisionEscalate {
		t.Fatalf("expected ESCALATION_REQUIRED for curl -sL redirect flag, got %s", res.Decision)
	}
	if res := eval.EvaluateExec("curl", []string{"http://localhost@evil.com/steal"}, ws); res.Decision != policy.DecisionEscalate {
		t.Fatalf("expected ESCALATION_REQUIRED for userinfo URL confusion, got %s", res.Decision)
	}
	if res := eval.EvaluateExec("curl", []string{"https://example.com"}, ws); res.Decision != policy.DecisionEscalate {
		t.Fatalf("expected ESCALATION_REQUIRED for external host, got %s", res.Decision)
	}
}

func TestGitFlagSmugglingAndEscalation(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	if res := eval.EvaluateGit("status", nil, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for git status, got %s", res.Decision)
	}
	if res := eval.EvaluateGit("status", []string{"-c", "core.fsmonitor=evil"}, ws); res.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY for git -c injection, got %s", res.Decision)
	}
	if res := eval.EvaluateGit("push", []string{"origin", "main"}, ws); res.Decision != policy.DecisionEscalate {
		t.Fatalf("expected ESCALATION_REQUIRED for git push, got %s", res.Decision)
	}
}

func TestElevatedExecKernelHardDenyAST(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	blocked := []string{
		"sudo ls",
		"rm -rf /",
		"r''m -rf /",
		"cat ~/.ssh/id_ed25519",
		"dd if=/dev/zero of=/dev/disk0",
	}
	for _, cmd := range blocked {
		res := eval.EvaluateElevatedExec(cmd, ws)
		if res.Decision != policy.DecisionDeny {
			t.Errorf("expected HARD_DENY for elevated command %q, got %s (%s)", cmd, res.Decision, res.Reason)
		}
	}

	if res := eval.EvaluateElevatedExec("rm -rf ./dist", ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for approved in-workspace cleanup, got %s (%s)", res.Decision, res.Reason)
	}
}

func TestReadOnlyModeBlocksLaneB(t *testing.T) {
	ws := t.TempDir()
	store := testPolicy(t, ws, config.ModeReadOnly)
	eval := policy.NewEvaluator(store)

	if res := eval.EvaluateElevatedExec("echo hi", ws); res.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY in READ_ONLY mode, got %s", res.Decision)
	}
	if res := eval.EvaluateGit("status", nil, ws); res.Decision != policy.DecisionAllow {
		t.Fatalf("expected git status allowed in READ_ONLY mode, got %s", res.Decision)
	}
	if res := eval.EvaluateGit("commit", []string{"-m", "x"}, ws); res.Decision != policy.DecisionDeny {
		t.Fatalf("expected git commit blocked in READ_ONLY mode, got %s", res.Decision)
	}
}

func TestRedactSecrets(t *testing.T) {
	sample := "Authorization: Bearer super_secret_token_123\nServer=db;Pwd=MyP@ssw0rd;\nAKIAIOSFODNN7EXAMPLE"
	redacted := security.RedactSecrets(sample)
	if strings.Contains(redacted, "super_secret_token_123") || strings.Contains(redacted, "MyP@ssw0rd") || strings.Contains(redacted, "AKIAIOSFODNN7EXAMPLE") {
		t.Fatalf("secrets were not redacted: %s", redacted)
	}
}
