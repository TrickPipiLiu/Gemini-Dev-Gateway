package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStoreProfilesEnableDisableAndPreserveUserDenyFlags(t *testing.T) {
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	initial := `# custom comment preserved
version: 1
mode: AUTO_DEV
workspaces:
  - ` + dir + `
binaries:
  auto_allow:
    swift:
      subcommands: ["build"]
      deny_flags: ["--custom-ban"]
    customtool:
      allow_all_subcommands: true
`
	if err := os.WriteFile(policyFile, []byte(initial), 0o600); err != nil {
		t.Fatalf("write initial policy: %v", err)
	}

	store, err := NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	// Enable swift profile -> should merge subcommands + keep user's --custom-ban deny_flag + add xcodebuild.
	profiles, err := store.SetProfileEnabled("swift", true)
	if err != nil {
		t.Fatalf("SetProfileEnabled(swift, true): %v", err)
	}
	var swiftEnabled bool
	for _, pr := range profiles {
		if pr.ID == "swift" {
			swiftEnabled = pr.Enabled
		}
	}
	if !swiftEnabled {
		t.Fatalf("expected swift profile enabled")
	}
	swiftRule := store.Get().Binaries.AutoAllow["swift"]
	if !slices.Contains(swiftRule.Subcommands, "test") || !slices.Contains(swiftRule.DenyFlags, "--custom-ban") {
		t.Fatalf("expected merged subcommands and preserved user deny_flags, got %+v", swiftRule)
	}
	if _, ok := store.Get().Binaries.AutoAllow["xcodebuild"]; !ok {
		t.Fatalf("expected xcodebuild added by swift profile")
	}

	// Enable python profile -> adds ruff/mypy/pytest/uv + ~/.local/bin extra_path, keeps comment & 0600 perms.
	if _, err := store.SetProfileEnabled("python", true); err != nil {
		t.Fatalf("SetProfileEnabled(python, true): %v", err)
	}
	if !slices.Contains(store.Get().ExtraPaths, "~/.local/bin") {
		t.Fatalf("expected ~/.local/bin added to extra_paths, got %v", store.Get().ExtraPaths)
	}
	raw, _ := os.ReadFile(policyFile)
	if !strings.Contains(string(raw), "# custom comment preserved") {
		t.Fatalf("expected comment preserved after profile edit")
	}
	info, _ := os.Stat(policyFile)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 perm, got %o", info.Mode().Perm())
	}

	// Disable python profile -> removes python binaries only, keeps customtool & swift untouched.
	if _, err := store.SetProfileEnabled("python", false); err != nil {
		t.Fatalf("SetProfileEnabled(python, false): %v", err)
	}
	if _, ok := store.Get().Binaries.AutoAllow["ruff"]; ok {
		t.Fatalf("expected ruff removed on python disable")
	}
	if _, ok := store.Get().Binaries.AutoAllow["customtool"]; !ok {
		t.Fatalf("expected customtool untouched")
	}
	if _, ok := store.Get().Binaries.AutoAllow["swift"]; !ok {
		t.Fatalf("expected swift untouched")
	}

	// Unknown profile returns error.
	if _, err := store.SetProfileEnabled("nonexistent", true); err == nil {
		t.Fatalf("expected error for unknown profile")
	}
}
