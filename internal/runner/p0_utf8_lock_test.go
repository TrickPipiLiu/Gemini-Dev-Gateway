package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestTruncateHeadTailUTF8Safety(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	// Configure tight limits with non-multiples of 3/4 bytes to force cuts inside CJK and Emoji runes.
	yamlStr := `
version: 1
mode: AUTO_DEV
workspaces:
  - ` + ws + `
env_passthrough:
  - PATH
  - HOME
limits:
  max_inline_output_bytes: 200
  head_bytes: 61
  tail_bytes: 82
  default_timeout_sec: 10
  max_timeout_sec: 30
`
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	r, err := runner.NewRunner(config.NewStaticStore(p), stateDir)
	if err != nil {
		t.Fatal(err)
	}

	// Write a >20 KB UTF-8 file containing Chinese characters (3 bytes) and Emojis (4 bytes).
	payload := strings.Repeat("中文编译报错日志🚀🧪🔥测试输出", 600)
	srcFile := filepath.Join(ws, "utf8.txt")
	if err := os.WriteFile(srcFile, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}

	res := r.RunBinary(context.Background(), "cat", []string{srcFile}, ws, 5)
	if res.ExitCode != 0 {
		t.Fatalf("unexpected exit %d: %s", res.ExitCode, res.Stderr)
	}
	if !res.Truncated {
		t.Fatalf("expected Truncated=true for >20KB UTF-8 output")
	}
	if !utf8.ValidString(res.Stdout) {
		t.Fatalf("truncated stdout contains invalid UTF-8 bytes: %q", res.Stdout)
	}
	if strings.ContainsRune(res.Stdout, utf8.RuneError) {
		t.Fatalf("truncated stdout contains replacement rune U+FFFD: %q", res.Stdout)
	}
}

func TestRepoLockSerialization(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	subA := filepath.Join(ws, "pkg", "a")
	subB := filepath.Join(ws, "pkg", "b")
	if err := os.MkdirAll(subA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(subB, 0o755); err != nil {
		t.Fatal(err)
	}

	r, err := runner.NewRunner(newTestStore(t, ws), stateDir)
	if err != nil {
		t.Fatal(err)
	}

	// Two concurrent callers locking different subdirs of the same git repo must serialize.
	var active int
	var maxActive int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, dir := range []string{subA, subB} {
		wg.Add(1)
		go func(d string) {
			defer wg.Done()
			unlock := r.LockRepo(d)
			defer unlock()
			mu.Lock()
			active++
			if active > maxActive {
				maxActive = active
			}
			mu.Unlock()
			time.Sleep(30 * time.Millisecond)
			mu.Lock()
			active--
			mu.Unlock()
		}(dir)
	}
	wg.Wait()
	if maxActive != 1 {
		t.Fatalf("expected repo lock to serialize concurrent writers, got maxActive=%d", maxActive)
	}
}
