package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func newTestStore(t *testing.T, ws string) *config.Store {
	t.Helper()
	yamlStr := `
version: 1
mode: AUTO_DEV
workspaces:
  - ` + ws + `
extra_paths:
  - /opt/gdg-custom-test-bin
env_passthrough:
  - PATH
  - HOME
env_static:
  GDG_TEST_STATIC: "enabled"
limits:
  max_inline_output_bytes: 200
  head_bytes: 60
  tail_bytes: 80
  default_timeout_sec: 10
  max_timeout_sec: 30
  max_bg_jobs: 2
  max_bg_log_bytes: 128
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	return config.NewStaticStore(p)
}

func TestRunBinaryEnvSynthesisAndIsolation(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	t.Setenv("GDG_UNLISTED_SECRET_ENV", "should-not-leak")

	store := newTestStore(t, ws)
	r, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}

	res := r.RunShell(context.Background(), `printf "PATH=%s\nSTATIC=%s\nGIT=%s\nSECRET=%s\n" "$PATH" "$GDG_TEST_STATIC" "$GIT_TERMINAL_PROMPT" "$GDG_UNLISTED_SECRET_ENV"`, ws, 5)
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d (stderr=%s)", res.ExitCode, res.Stderr)
	}
	if !strings.Contains(res.Stdout, "/opt/gdg-custom-test-bin") {
		t.Errorf("expected extra_paths in PATH, got: %s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "STATIC=enabled") || !strings.Contains(res.Stdout, "GIT=0") {
		t.Errorf("expected env_static values, got: %s", res.Stdout)
	}
	if strings.Contains(res.Stdout, "should-not-leak") {
		t.Errorf("non-passthrough env var leaked into child process: %s", res.Stdout)
	}
}

func TestRunBinaryTruncationSpillLogAndRedaction(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	store := newTestStore(t, ws)
	r, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}

	// Emit >200 bytes including a secret token.
	cmd := `printf "HEADER_START Bearer secret_token_xyz987 %s TAIL_END" "$(printf 'A%.0s' {1..300})"`
	res := r.RunShell(context.Background(), cmd, ws, 5)
	if res.ExitCode != 0 {
		t.Fatalf("unexpected exit %d: %s", res.ExitCode, res.Stderr)
	}
	if !res.Truncated {
		t.Fatalf("expected Truncated=true for large output")
	}
	if strings.Contains(res.Stdout, "secret_token_xyz987") {
		t.Fatalf("secret leaked into inline stdout: %s", res.Stdout)
	}
	if !strings.Contains(res.Stdout, "HEADER_START") || !strings.Contains(res.Stdout, "TAIL_END") {
		t.Fatalf("expected head and tail preserved in truncated output: %s", res.Stdout)
	}
	if res.SpillLog == "" {
		t.Fatalf("expected spill_log path when truncated")
	}
	info, err := os.Stat(res.SpillLog)
	if err != nil {
		t.Fatalf("stat spill log: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("expected spill log perm 0600, got %o", perm)
	}
	spillBytes, err := os.ReadFile(res.SpillLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(spillBytes), "secret_token_xyz987") {
		t.Errorf("secret leaked into spill log file")
	}
}

func TestRunBinaryTimeoutKillsProcessGroup(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	store := newTestStore(t, ws)
	r, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}

	res := r.RunShell(context.Background(), "sleep 15", ws, 1)
	if !res.TimedOut {
		t.Fatalf("expected TimedOut=true, got %+v", res)
	}
	if res.ExitCode == 0 {
		t.Fatalf("expected non-zero exit code on timeout")
	}
}

func TestFSEdgeCasesAndSecretRedaction(t *testing.T) {
	ws := t.TempDir()
	target := filepath.Join(ws, "nested", "cfg.txt")

	if _, err := runner.ReadFile(ws); err == nil {
		t.Fatalf("expected error reading directory")
	}

	content := "line1\nAuthorization: Bearer my_secret_999\nline3\n"
	wres, err := runner.WriteFileAtomic(target, content)
	if err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	if wres.Op != "write" || wres.Bytes != len(content) {
		t.Fatalf("unexpected write result: %+v", wres)
	}

	rres, err := runner.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(rres.Content, "my_secret_999") {
		t.Fatalf("ReadFile failed to redact secret: %s", rres.Content)
	}

	if _, err := runner.PatchFileAtomic(target, "", "x"); err == nil {
		t.Fatalf("expected error on empty old_text")
	}
	if _, err := runner.PatchFileAtomic(target, "nonexistent", "x"); err == nil {
		t.Fatalf("expected error when old_text not found")
	}
	if _, err := runner.PatchFileAtomic(target, "line1", "LINE_ONE"); err != nil {
		t.Fatalf("unique patch failed: %v", err)
	}
	raw, _ := os.ReadFile(target)
	if !strings.HasPrefix(string(raw), "LINE_ONE\n") {
		t.Fatalf("unexpected patched file content: %q", string(raw))
	}
}

func TestBGManagerMaxJobsAndStopAllActive(t *testing.T) {
	ws := t.TempDir()
	store := newTestStore(t, ws)
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()

	j1, err := bg.Start("sleep", []string{"30"}, ws)
	if err != nil {
		t.Fatalf("start job 1: %v", err)
	}
	if _, err := bg.Start("sleep", []string{"30"}, ws); err != nil {
		t.Fatalf("start job 2: %v", err)
	}
	// Limit is 2; 3rd must fail.
	if _, err := bg.Start("sleep", []string{"30"}, ws); err == nil {
		t.Fatalf("expected error when exceeding max_bg_jobs=2")
	}

	stopped := bg.StopAllActive()
	if stopped != 2 || bg.ActiveCount() != 0 {
		t.Fatalf("expected 2 stopped and 0 active, got stopped=%d active=%d", stopped, bg.ActiveCount())
	}

	// BGManager must remain usable after StopAllActive (unlike ShutdownAll).
	j3, err := bg.Start("echo", []string{"Bearer top_secret_bg"}, ws)
	if err != nil {
		t.Fatalf("start job after StopAllActive: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	_, logs, _, err := bg.Logs(j3.JobID, 50)
	if err != nil {
		t.Fatalf("bg.Logs: %v", err)
	}
	if strings.Contains(logs, "top_secret_bg") {
		t.Fatalf("secret leaked in bg.Logs: %s", logs)
	}
	if _, err := bg.Status(j1.JobID); err != nil {
		t.Fatalf("expected stopped job status still queryable: %v", err)
	}
}

func TestRunBinaryResolvesFromExtraPaths(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	extraBinDir := t.TempDir()

	customBin := filepath.Join(extraBinDir, "gdg-extra-hello")
	script := "#!/bin/sh\nprintf 'EXTRA_OK:%s' \"$1\"\n"
	if err := os.WriteFile(customBin, []byte(script), 0o755); err != nil {
		t.Fatalf("write custom binary: %v", err)
	}

	// Ensure extraBinDir is NOT in the daemon process PATH.
	t.Setenv("PATH", "/usr/bin:/bin")

	yamlStr := `
version: 1
mode: AUTO_DEV
workspaces:
  - ` + ws + `
extra_paths:
  - ` + extraBinDir + `
env_passthrough:
  - PATH
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	r, err := runner.NewRunner(config.NewStaticStore(p), stateDir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	res := r.RunBinary(context.Background(), "gdg-extra-hello", []string{"world"}, ws, 5)
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0 resolving binary from extra_paths, got %d (stderr=%s)", res.ExitCode, res.Stderr)
	}
	if res.Stdout != "EXTRA_OK:world" {
		t.Fatalf("unexpected stdout: %q", res.Stdout)
	}
}

func TestRunBinaryResolvesRelativePathAgainstCWD(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	subDir := filepath.Join(ws, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(subDir, "run.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\nprintf 'REL_OK:%s' \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	yamlStr := `
version: 1
mode: TURBO
workspaces:
  - ` + ws + `
env_passthrough:
  - PATH
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	r, err := runner.NewRunner(config.NewStaticStore(p), stateDir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	res := r.RunBinary(context.Background(), "./sub/run.sh", []string{"turbo"}, ws, 5)
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0 for relative binary against cwd, got %d (stderr=%s)", res.ExitCode, res.Stderr)
	}
	if res.Stdout != "REL_OK:turbo" {
		t.Fatalf("unexpected stdout: %q", res.Stdout)
	}
}
