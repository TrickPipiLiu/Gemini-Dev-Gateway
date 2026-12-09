package policy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func testPhase2Policy(t *testing.T, ws string, mode config.Mode) *config.Store {
	t.Helper()
	yamlStr := `
version: 1
mode: ` + string(mode) + `
server:
  listen: "127.0.0.1:8770"
workspaces:
  - ` + ws + `
binaries:
  auto_allow:
    go:
      subcommands: ["version", "test", "build"]
    ls:
      allow_all_subcommands: true
    head:
      allow_all_subcommands: true
    cat:
      allow_all_subcommands: true
    echo:
      allow_all_subcommands: true
    sleep:
      allow_all_subcommands: true
git:
  auto_allow: ["status", "diff", "log"]
  escalate: ["push", "reset"]
  deny_flags: ["-c", "-C"]
limits:
  max_bg_jobs: 2
  max_bg_log_bytes: 256
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse phase2 policy: %v", err)
	}
	return config.NewStaticStore(p)
}

func TestShellSafeASTAllowlist(t *testing.T) {
	ws := t.TempDir()
	store := testPhase2Policy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	allowed := []string{
		"go version && ls -la | head -n 5",
		"git status && go version",
		"echo hello > ./out.txt",
		"ls -la 2>&1 | head -n 3",
	}
	for _, script := range allowed {
		if res := eval.EvaluateShellSafe(script, ws); res.Decision != policy.DecisionAllow {
			t.Errorf("expected AUTO_ALLOW for %q, got %s (%s)", script, res.Decision, res.Reason)
		}
	}

	escalatedOrDenied := []string{
		"ls | rm -rf /",
		"echo $(cat ~/.ssh/id_ed25519)",
		"cat <(ls)",
		"echo $((1+1))",
		"echo $HOME",
		"FOO=bar ls",
		"echo hi > /tmp/escape.txt",
		"sleep 1 &",
		"for x in 1 2; do echo $x; done",
		"git push origin main",
	}
	for _, script := range escalatedOrDenied {
		if res := eval.EvaluateShellSafe(script, ws); res.Decision == policy.DecisionAllow {
			t.Errorf("expected non-ALLOW for dangerous shell script %q, got AUTO_ALLOW", script)
		}
	}
}

func TestFSEditAtomicAndUniquePatch(t *testing.T) {
	ws := t.TempDir()
	store := testPhase2Policy(t, ws, config.ModeAutoDev)
	eval := policy.NewEvaluator(store)

	target := filepath.Join(ws, "sub", "hello.txt")
	if ev := eval.EvaluateFSEdit("write", target); ev.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for write inside workspace, got %s (%s)", ev.Decision, ev.Reason)
	}

	if _, err := runner.WriteFileAtomic(target, "alpha\nbeta\nalpha\n"); err != nil {
		t.Fatalf("WriteFileAtomic failed: %v", err)
	}

	// Non-unique patch must fail.
	if _, err := runner.PatchFileAtomic(target, "alpha", "ALPHA"); err == nil {
		t.Fatalf("expected non-unique patch to fail")
	}

	// Unique patch must succeed.
	if _, err := runner.PatchFileAtomic(target, "beta", "BETA"); err != nil {
		t.Fatalf("unique patch failed: %v", err)
	}

	res, err := runner.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if res.Content != "alpha\nBETA\nalpha\n" {
		t.Fatalf("unexpected patched content: %q", res.Content)
	}

	// Secret file read/write must be denied.
	if ev := eval.EvaluateFSEdit("read", filepath.Join(ws, ".env")); ev.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY for .env read, got %s", ev.Decision)
	}

	// READ_ONLY blocks write but allows read.
	roEval := policy.NewEvaluator(testPhase2Policy(t, ws, config.ModeReadOnly))
	if ev := roEval.EvaluateFSEdit("write", target); ev.Decision != policy.DecisionDeny {
		t.Fatalf("expected HARD_DENY for write in READ_ONLY mode, got %s", ev.Decision)
	}
	if ev := roEval.EvaluateFSEdit("read", target); ev.Decision != policy.DecisionAllow {
		t.Fatalf("expected AUTO_ALLOW for read in READ_ONLY mode, got %s", ev.Decision)
	}
}

func TestBGLifecycleAndRingBuffer(t *testing.T) {
	ws := t.TempDir()
	store := testPhase2Policy(t, ws, config.ModeAutoDev)
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()

	// Test ring buffer memory cap directly.
	rb := runner.NewRingBuffer(64)
	_, _ = rb.Write([]byte(strings.Repeat("A", 100)))
	tail, overflow := rb.TailLines(10)
	if !overflow || len(tail) != 64 {
		t.Fatalf("expected ring buffer overflow capped at 64 bytes, got overflow=%v len=%d", overflow, len(tail))
	}

	// Start a short-lived background process, verify status, logs, and clean stop.
	info, err := bg.Start("sleep", []string{"30"}, ws)
	if err != nil {
		t.Fatalf("bg.Start failed: %v", err)
	}
	if !info.Running || info.PID <= 0 {
		t.Fatalf("expected running job with PID, got %+v", info)
	}
	if bg.ActiveCount() != 1 {
		t.Fatalf("expected 1 active bg job, got %d", bg.ActiveCount())
	}

	stopped, err := bg.Stop(info.JobID)
	if err != nil {
		t.Fatalf("bg.Stop failed: %v", err)
	}
	if stopped.Running {
		t.Fatalf("expected job stopped, still running")
	}

	// Ensure process is actually gone.
	time.Sleep(50 * time.Millisecond)
	if _, err := os.FindProcess(info.PID); err == nil && bg.ActiveCount() != 0 {
		t.Fatalf("expected 0 active bg jobs after stop")
	}
}
