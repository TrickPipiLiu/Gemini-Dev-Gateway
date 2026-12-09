package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseAppliesDefaultsAndBaselineHardDeny(t *testing.T) {
	raw := []byte(`
version: 1
workspaces:
  - ~/Projects
binaries:
  auto_allow:
    ls:
      allow_all_subcommands: true
      workspace_paths_only: true
`)
	p, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if p.Mode != ModeAutoDev {
		t.Fatalf("expected default mode AUTO_DEV, got %s", p.Mode)
	}
	if p.Server.Listen != "127.0.0.1:8770" {
		t.Fatalf("expected default listen 127.0.0.1:8770, got %s", p.Server.Listen)
	}
	if !p.Binaries.AutoAllow["ls"].WorkspacePathsOnly {
		t.Fatalf("expected ls.workspace_paths_only=true")
	}
	if len(p.HardDenyPaths) < 8 {
		t.Fatalf("expected baseline hard_deny_paths populated, got %v", p.HardDenyPaths)
	}
}

func TestParseRejectsInvalidModeAndNonLoopbackAndEmptyBinaryRule(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "invalid mode",
			yaml: "mode: YOLO\n",
		},
		{
			name: "non-loopback listen",
			yaml: "server:\n  listen: \"0.0.0.0:8770\"\n",
		},
		{
			name: "empty binary rule fail-closed",
			yaml: "binaries:\n  auto_allow:\n    cat: {}\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse([]byte(tc.yaml)); err == nil {
				t.Fatalf("expected Parse to reject %s", tc.name)
			}
		})
	}
}

func TestStoreSetModePreservedAcrossHotReload(t *testing.T) {
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	initial := "version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + dir + "\n"
	if err := os.WriteFile(policyFile, []byte(initial), 0o600); err != nil {
		t.Fatalf("write initial policy: %v", err)
	}

	store, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if store.Generation() != 1 {
		t.Fatalf("expected generation=1, got %d", store.Generation())
	}

	if err := store.SetMode(ModeReadOnly); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	if store.Get().Mode != ModeReadOnly {
		t.Fatalf("expected READ_ONLY, got %s", store.Get().Mode)
	}
	genBeforeReload := store.Generation()

	done := make(chan struct{})
	defer close(done)
	if err := store.Watch(done); err != nil {
		t.Fatalf("Watch: %v", err)
	}

	// Modify policy on disk with AUTO_DEV; runtime override READ_ONLY must be preserved.
	updated := "version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + dir + "\n  - /tmp\n"
	if err := os.WriteFile(policyFile, []byte(updated), 0o600); err != nil {
		t.Fatalf("write updated policy: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if store.Generation() > genBeforeReload {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if store.Generation() <= genBeforeReload {
		t.Fatalf("expected hot-reload to bump generation")
	}
	if store.Get().Mode != ModeReadOnly {
		t.Fatalf("expected runtime mode override READ_ONLY preserved across hot-reload, got %s", store.Get().Mode)
	}
}
