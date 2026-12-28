package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreUpdateModePersistsAndPreservesComments(t *testing.T) {
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	initial := `# GDG policy header comment
version: 1
mode: AUTO_DEV # inline mode comment
workspaces:
  - ` + dir + `
`
	if err := os.WriteFile(policyFile, []byte(initial), 0o600); err != nil {
		t.Fatalf("write initial policy: %v", err)
	}

	store, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	if err := store.UpdateMode(ModeReadOnly); err != nil {
		t.Fatalf("UpdateMode(READ_ONLY): %v", err)
	}
	if store.Get().Mode != ModeReadOnly {
		t.Fatalf("expected in-memory mode READ_ONLY, got %s", store.Get().Mode)
	}

	// Verify file permissions remain 0600 and comments survive AST rewrite.
	info, err := os.Stat(policyFile)
	if err != nil {
		t.Fatalf("stat policy: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected policy.yaml perm 0600, got %o", perm)
	}
	raw, err := os.ReadFile(policyFile)
	if err != nil {
		t.Fatalf("read policy: %v", err)
	}
	if !strings.Contains(string(raw), "# GDG policy header comment") {
		t.Fatalf("expected header comment preserved, got:\n%s", string(raw))
	}

	// Simulate daemon restart by creating a brand new Store from the same file.
	reloaded, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore after UpdateMode: %v", err)
	}
	if reloaded.Get().Mode != ModeReadOnly {
		t.Fatalf("expected persisted mode READ_ONLY after reload, got %s", reloaded.Get().Mode)
	}

	// Switch back to REVIEW_ALL and verify again.
	if err := reloaded.UpdateMode(ModeReviewAll); err != nil {
		t.Fatalf("UpdateMode(REVIEW_ALL): %v", err)
	}
	reloaded2, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore after REVIEW_ALL: %v", err)
	}
	if reloaded2.Get().Mode != ModeReviewAll {
		t.Fatalf("expected persisted mode REVIEW_ALL, got %s", reloaded2.Get().Mode)
	}

	// Switch to TURBO and verify persistence + reload.
	if err := reloaded.UpdateMode(ModeTurbo); err != nil {
		t.Fatalf("UpdateMode(TURBO): %v", err)
	}
	reloaded3, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore after TURBO: %v", err)
	}
	if reloaded3.Get().Mode != ModeTurbo {
		t.Fatalf("expected persisted mode TURBO, got %s", reloaded3.Get().Mode)
	}

	// After UpdateMode persists to disk, manual edits to mode in policy.yaml must hot-reload cleanly
	// on the same Store instance that executed UpdateMode (overrideMode was cleared on persist).
	done := make(chan struct{})
	defer close(done)
	if err := reloaded.Watch(done); err != nil {
		t.Fatalf("Watch: %v", err)
	}
	manual := "version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + dir + "\n"
	if err := os.WriteFile(policyFile, []byte(manual), 0o600); err != nil {
		t.Fatalf("write manual policy: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if reloaded.Get().Mode == ModeAutoDev {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if reloaded.Get().Mode != ModeAutoDev {
		t.Fatalf("expected manual edit to AUTO_DEV hot-reloaded after UpdateMode, got %s", reloaded.Get().Mode)
	}
}

func TestStoreWatchRecordsAndClearsReloadError(t *testing.T) {
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	valid := "version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + dir + "\n"
	if err := os.WriteFile(policyFile, []byte(valid), 0o600); err != nil {
		t.Fatalf("write initial policy: %v", err)
	}

	store, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	done := make(chan struct{})
	defer close(done)
	if err := store.Watch(done); err != nil {
		t.Fatalf("Watch: %v", err)
	}

	// Write invalid YAML -> hot-reload must fail, preserve previous policy, and record lastReloadError.
	if err := os.WriteFile(policyFile, []byte("mode: INVALID_MODE\n"), 0o600); err != nil {
		t.Fatalf("write invalid policy: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var reloadErr string
	var reloadAt time.Time
	for time.Now().Before(deadline) {
		reloadErr, reloadAt = store.LastReloadStatus()
		if reloadErr != "" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if reloadErr == "" || reloadAt.IsZero() {
		t.Fatalf("expected LastReloadStatus to record invalid YAML error, got err=%q at=%v", reloadErr, reloadAt)
	}
	if store.Get().Mode != ModeAutoDev {
		t.Fatalf("expected previous policy preserved on reload failure, got %s", store.Get().Mode)
	}

	// Fix policy.yaml -> hot-reload succeeds and clears lastReloadError.
	if err := os.WriteFile(policyFile, []byte(valid), 0o600); err != nil {
		t.Fatalf("write valid policy: %v", err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		reloadErr, _ = store.LastReloadStatus()
		if reloadErr == "" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if reloadErr != "" {
		t.Fatalf("expected LastReloadStatus error cleared after valid reload, still got %q", reloadErr)
	}
}
