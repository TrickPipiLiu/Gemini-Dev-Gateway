package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV080LimitsDefaultsAndExplicitZeroOverride(t *testing.T) {
	// 1. Legacy YAML without sync_wait_sec / client_sync_wait_sec / max_detached_tasks.
	legacyYAML := []byte("version: 1\nmode: AUTO_DEV\nworkspaces:\n  - ~/Projects\n")
	p, err := Parse(legacyYAML)
	if err != nil {
		t.Fatalf("Parse legacy yaml: %v", err)
	}
	if p.Limits.SyncWaitSec != 0 {
		t.Fatalf("expected default sync_wait_sec=0, got %d", p.Limits.SyncWaitSec)
	}
	if p.Limits.MaxDetachedTasks != 8 {
		t.Fatalf("expected default max_detached_tasks=8, got %d", p.Limits.MaxDetachedTasks)
	}
	if got := p.Limits.EffectiveSyncWaitSec("gemini-mac"); got != 15 {
		t.Fatalf("expected default gemini-mac sync_wait=15, got %d", got)
	}
	if got := p.Limits.EffectiveSyncWaitSec("cursor"); got != 0 {
		t.Fatalf("expected default cursor sync_wait=0, got %d", got)
	}
	if got := p.Limits.EffectiveSyncWaitSec(""); got != 0 {
		t.Fatalf("expected empty client sync_wait=0, got %d", got)
	}

	// 2. Explicit gemini-mac: 0 disables auto-detach and is NOT overwritten by applyDefaults.
	explicitDisable := []byte(`
version: 1
mode: AUTO_DEV
limits:
  sync_wait_sec: 10
  client_sync_wait_sec:
    gemini-mac: 0
    cursor: 12
  max_detached_tasks: 12
`)
	p2, err := Parse(explicitDisable)
	if err != nil {
		t.Fatalf("Parse explicit override yaml: %v", err)
	}
	if got := p2.Limits.EffectiveSyncWaitSec("gemini-mac"); got != 0 {
		t.Fatalf("expected explicit gemini-mac=0 preserved, got %d", got)
	}
	if got := p2.Limits.EffectiveSyncWaitSec("cursor"); got != 12 {
		t.Fatalf("expected cursor=12, got %d", got)
	}
	if got := p2.Limits.EffectiveSyncWaitSec("antigravity"); got != 10 {
		t.Fatalf("expected fallback to global sync_wait_sec=10, got %d", got)
	}
	if p2.Limits.MaxDetachedTasks != 12 {
		t.Fatalf("expected max_detached_tasks=12, got %d", p2.Limits.MaxDetachedTasks)
	}

	// 3. Partial client_sync_wait_sec without gemini-mac still injects gemini-mac: 15.
	partialClient := []byte(`
version: 1
limits:
  client_sync_wait_sec:
    cursor: 20
`)
	p3, err := Parse(partialClient)
	if err != nil {
		t.Fatalf("Parse partial client map: %v", err)
	}
	if got := p3.Limits.EffectiveSyncWaitSec("gemini-mac"); got != 15 {
		t.Fatalf("expected gemini-mac=15 injected when absent, got %d", got)
	}
	if got := p3.Limits.EffectiveSyncWaitSec("cursor"); got != 20 {
		t.Fatalf("expected cursor=20, got %d", got)
	}
}

func TestV080LimitsValidationRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{"negative sync_wait_sec", "limits:\n  sync_wait_sec: -1\n"},
		{"sync_wait_sec exceeds max_timeout_sec", "limits:\n  max_timeout_sec: 30\n  sync_wait_sec: 31\n"},
		{"negative client_sync_wait_sec", "limits:\n  client_sync_wait_sec:\n    gemini-mac: -5\n"},
		{"client_sync_wait_sec exceeds max_timeout_sec", "limits:\n  max_timeout_sec: 30\n  client_sync_wait_sec:\n    gemini-mac: 45\n"},
		{"negative max_detached_tasks", "limits:\n  max_detached_tasks: -2\n"},
		{"excessive max_detached_tasks", "limits:\n  max_detached_tasks: 65\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.yaml)); err == nil {
				t.Fatalf("expected Parse to reject %s", tc.name)
			}
		})
	}
}

func TestStoreUpdateTaskLimitsPreservesCommentsAndValidatesBounds(t *testing.T) {
	dir := t.TempDir()
	policyPath := filepath.Join(dir, "policy.yaml")
	initial := `# Top-level user comment
version: 1
mode: AUTO_DEV
workspaces:
  - ~/Projects
limits:
  # Keep my limits comment
  max_timeout_sec: 120
  client_sync_wait_sec:
    cursor: 12
    gemini-mac: 15
  max_detached_tasks: 8
`
	if err := os.WriteFile(policyPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(policyPath)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	// Valid update: disable gemini-mac auto-detach (0) and raise pool to 12.
	updated, err := store.UpdateTaskLimits(0, 12)
	if err != nil {
		t.Fatalf("UpdateTaskLimits(0, 12): %v", err)
	}
	if updated.EffectiveSyncWaitSec("gemini-mac") != 0 || updated.EffectiveSyncWaitSec("cursor") != 12 || updated.MaxDetachedTasks != 12 {
		t.Fatalf("unexpected updated limits: %+v", updated)
	}

	// Verify file preserves comments, sibling keys, and 0600 permissions.
	st, err := os.Stat(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 perms, got %o", perm)
	}
	raw, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "# Top-level user comment") || !strings.Contains(text, "# Keep my limits comment") {
		t.Fatalf("expected YAML comments preserved:\n%s", text)
	}
	if !strings.Contains(text, "cursor: 12") {
		t.Fatalf("expected sibling client key preserved:\n%s", text)
	}

	// Re-parse from disk confirms persistence.
	reloaded, err := Load(policyPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if reloaded.Limits.EffectiveSyncWaitSec("gemini-mac") != 0 || reloaded.Limits.MaxDetachedTasks != 12 {
		t.Fatalf("reloaded limits mismatch: %+v", reloaded.Limits)
	}

	// Invalid bounds must fail closed.
	if _, err := store.UpdateTaskLimits(-1, 8); err == nil {
		t.Fatalf("expected negative gemini_sync_wait_sec rejected")
	}
	if _, err := store.UpdateTaskLimits(121, 8); err == nil {
		t.Fatalf("expected gemini_sync_wait_sec > max_timeout_sec rejected")
	}
	if _, err := store.UpdateTaskLimits(15, 0); err == nil {
		t.Fatalf("expected max_detached_tasks=0 rejected")
	}
	if _, err := store.UpdateTaskLimits(15, 65); err == nil {
		t.Fatalf("expected max_detached_tasks=65 rejected")
	}
}
