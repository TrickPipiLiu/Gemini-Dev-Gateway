package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// StackProfile defines a curated, security-reviewed language/toolchain allowlist bundle.
type StackProfile struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	RiskLevel   string                `json:"risk_level"` // LOW | STANDARD | TRUSTED_REPO
	Description string                `json:"description"`
	Excluded    []string              `json:"excluded"`
	ExtraPaths  []string              `json:"extra_paths,omitempty"`
	Binaries    map[string]BinaryRule `json:"-"`
}

// ProfileStatus is the UDS /v1/profiles representation of a StackProfile.
type ProfileStatus struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	RiskLevel   string   `json:"risk_level"`
	Description string   `json:"description"`
	Binaries    []string `json:"binaries"`
	Excluded    []string `json:"excluded"`
	ExtraPaths  []string `json:"extra_paths,omitempty"`
	Enabled     bool     `json:"enabled"`
}

// BuiltinProfiles returns the ordered catalog of curated Stack Profiles (single source of truth).
func BuiltinProfiles() []StackProfile {
	return []StackProfile{
		{
			ID:          "go",
			Name:        "Go",
			RiskLevel:   "STANDARD",
			Description: "go build, test, vet, fmt, mod, get, list, version, env",
			Excluded:    []string{"go run"},
			ExtraPaths:  []string{"~/go/bin"},
			Binaries: map[string]BinaryRule{
				"go": {
					Subcommands: []string{"build", "test", "vet", "fmt", "mod", "get", "list", "version", "env"},
				},
			},
		},
		{
			ID:          "rust",
			Name:        "Rust / Cargo",
			RiskLevel:   "STANDARD",
			Description: "cargo check, clippy, test, build, fmt, metadata, tree",
			Excluded:    []string{"cargo run", "cargo install"},
			ExtraPaths:  []string{"~/.cargo/bin"},
			Binaries: map[string]BinaryRule{
				"cargo": {
					Subcommands: []string{"check", "clippy", "test", "build", "fmt", "metadata", "tree"},
				},
			},
		},
		{
			ID:          "swift",
			Name:        "Swift / Xcode",
			RiskLevel:   "STANDARD",
			Description: "swift build/test/package, xcodebuild (denies -exportArchive)",
			Excluded:    []string{"swift run", "xcodebuild -exportArchive"},
			Binaries: map[string]BinaryRule{
				"swift": {
					Subcommands: []string{"build", "test", "package"},
				},
				"xcodebuild": {
					AllowAllSubcommands: true,
					DenyFlags:           []string{"-exportArchive"},
				},
			},
		},
		{
			ID:          "node",
			Name:        "Node / pnpm / npm",
			RiskLevel:   "STANDARD",
			Description: "pnpm & npm safe subcommands (install, test, lint, typecheck, build)",
			Excluded:    []string{"node", "npx", "pnpm exec"},
			Binaries: map[string]BinaryRule{
				"pnpm": {
					Subcommands:    []string{"install", "test", "lint", "typecheck", "build", "run"},
					AllowedScripts: []string{"dev", "build", "test", "lint", "typecheck", "format", "check"},
				},
				"npm": {
					Subcommands:    []string{"ci", "install", "test", "run"},
					AllowedScripts: []string{"dev", "build", "test", "lint", "typecheck", "format", "check"},
				},
			},
		},
		{
			ID:          "dotnet",
			Name:        ".NET",
			RiskLevel:   "STANDARD",
			Description: "dotnet restore, build, test, format, tool, list, nuget",
			Excluded:    []string{"dotnet run"},
			ExtraPaths:  []string{"~/.dotnet"},
			Binaries: map[string]BinaryRule{
				"dotnet": {
					Subcommands: []string{"restore", "build", "test", "format", "tool", "list", "nuget"},
				},
			},
		},
		{
			ID:          "python",
			Name:        "Python (Static & Test)",
			RiskLevel:   "TRUSTED_REPO",
			Description: "ruff, mypy, pytest, uv (sync/lock/tree/pip/version)",
			Excluded:    []string{"python", "python3", "uv run"},
			ExtraPaths:  []string{"~/.local/bin"},
			Binaries: map[string]BinaryRule{
				"ruff": {
					Subcommands: []string{"check", "format", "version"},
				},
				"mypy": {
					AllowAllSubcommands: true,
				},
				"pytest": {
					AllowAllSubcommands: true,
				},
				"uv": {
					Subcommands: []string{"sync", "lock", "tree", "pip", "version"},
				},
			},
		},
		{
			ID:          "readonly_cli",
			Name:        "Read-Only CLI Tools",
			RiskLevel:   "LOW",
			Description: "tree, stat, file, diff (workspace paths only)",
			Excluded:    []string{"any write/delete/exec flags"},
			Binaries: map[string]BinaryRule{
				"tree": {
					AllowAllSubcommands: true,
					WorkspacePathsOnly:  true,
				},
				"stat": {
					AllowAllSubcommands: true,
					WorkspacePathsOnly:  true,
				},
				"file": {
					AllowAllSubcommands: true,
					WorkspacePathsOnly:  true,
				},
				"diff": {
					AllowAllSubcommands: true,
					WorkspacePathsOnly:  true,
				},
			},
		},
	}
}

func findProfile(id string) (StackProfile, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, prof := range BuiltinProfiles() {
		if prof.ID == id {
			return prof, true
		}
	}
	return StackProfile{}, false
}

// ListProfiles evaluates all built-in Stack Profiles against the active Policy.
func (s *Store) ListProfiles() []ProfileStatus {
	p := s.Get()
	profiles := BuiltinProfiles()
	out := make([]ProfileStatus, 0, len(profiles))
	for _, prof := range profiles {
		binNames := make([]string, 0, len(prof.Binaries))
		enabled := len(prof.Binaries) > 0
		for bin := range prof.Binaries {
			binNames = append(binNames, bin)
			if p == nil {
				enabled = false
				continue
			}
			if _, ok := p.Binaries.AutoAllow[bin]; !ok {
				enabled = false
			}
		}
		sort.Strings(binNames)
		out = append(out, ProfileStatus{
			ID:          prof.ID,
			Name:        prof.Name,
			RiskLevel:   prof.RiskLevel,
			Description: prof.Description,
			Binaries:    binNames,
			Excluded:    prof.Excluded,
			ExtraPaths:  prof.ExtraPaths,
			Enabled:     enabled,
		})
	}
	return out
}

// SetProfileEnabled atomically enables or disables a curated Stack Profile in policy.yaml
// using yaml.v3 AST editing (preserving comments, 0600 permissions, and stricter user deny_flags).
func (s *Store) SetProfileEnabled(id string, enabled bool) ([]ProfileStatus, error) {
	prof, ok := findProfile(id)
	if !ok {
		return nil, fmt.Errorf("unknown stack profile %q", id)
	}
	if s.path == "" {
		return nil, errors.New("policy store has no backing file")
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		return nil, fmt.Errorf("read policy file: %w", err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse policy yaml: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("policy yaml root must be a mapping")
	}
	root := doc.Content[0]

	binNode := ensureMappingKey(root, "binaries")
	autoAllowNode := ensureMappingKey(binNode, "auto_allow")

	binNames := make([]string, 0, len(prof.Binaries))
	for bin := range prof.Binaries {
		binNames = append(binNames, bin)
	}
	sort.Strings(binNames)

	if enabled {
		for _, bin := range binNames {
			rule := prof.Binaries[bin]
			existing := findMappingValue(autoAllowNode, bin)
			if existing == nil || existing.Kind != yaml.MappingNode {
				setMappingValue(autoAllowNode, bin, buildBinaryRuleNode(rule))
			} else {
				mergeBinaryRuleNode(existing, rule)
			}
		}
		if len(prof.ExtraPaths) > 0 {
			epSeq := ensureSequenceKey(root, "extra_paths")
			for _, ep := range prof.ExtraPaths {
				appendUniqueScalar(epSeq, ep)
			}
		}
	} else {
		for _, bin := range binNames {
			removeMappingKey(autoAllowNode, bin)
		}
	}

	var out strings.Builder
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, fmt.Errorf("encode policy yaml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("close yaml encoder: %w", err)
	}
	encoded := []byte(out.String())

	p, err := Parse(encoded)
	if err != nil {
		return nil, fmt.Errorf("validate updated policy: %w", err)
	}

	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".policy-*.yaml.tmp")
	if err != nil {
		return nil, fmt.Errorf("create temp policy file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("write temp policy: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("sync temp policy: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("chmod temp policy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("close temp policy: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return nil, fmt.Errorf("atomic rename policy: %w", err)
	}
	cleanup = false

	if ov := s.overrideMode.Load(); ov != nil {
		p.Mode = *ov
	}
	s.current.Store(p)
	s.generation.Add(1)
	return s.ListProfiles(), nil
}

func findMappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func ensureMappingKey(parent *yaml.Node, key string) *yaml.Node {
	if v := findMappingValue(parent, key); v != nil {
		if v.Kind != yaml.MappingNode {
			v.Kind = yaml.MappingNode
			v.Tag = "!!map"
			v.Value = ""
			v.Content = nil
		}
		return v
	}
	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	v := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	parent.Content = append(parent.Content, k, v)
	return v
}

func ensureSequenceKey(parent *yaml.Node, key string) *yaml.Node {
	if v := findMappingValue(parent, key); v != nil {
		if v.Kind != yaml.SequenceNode {
			v.Kind = yaml.SequenceNode
			v.Tag = "!!seq"
			v.Value = ""
			v.Content = nil
		}
		return v
	}
	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	v := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	parent.Content = append(parent.Content, k, v)
	return v
}

func setMappingValue(parent *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			parent.Content[i+1] = val
			return
		}
	}
	parent.Content = append(parent.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

func removeMappingKey(parent *yaml.Node, key string) {
	filtered := make([]*yaml.Node, 0, len(parent.Content))
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			continue
		}
		filtered = append(filtered, parent.Content[i], parent.Content[i+1])
	}
	parent.Content = filtered
}

func appendUniqueScalar(seq *yaml.Node, value string) {
	for _, item := range seq.Content {
		if item.Value == value {
			return
		}
	}
	seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}

func buildStringSeqNode(items []string) *yaml.Node {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq", Style: yaml.FlowStyle}
	for _, item := range items {
		seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: item})
	}
	return seq
}

func buildBinaryRuleNode(rule BinaryRule) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if rule.AllowAllSubcommands {
		setMappingValue(m, "allow_all_subcommands", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	if rule.WorkspacePathsOnly {
		setMappingValue(m, "workspace_paths_only", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	if len(rule.LeadingValueFlags) > 0 {
		setMappingValue(m, "leading_value_flags", buildStringSeqNode(rule.LeadingValueFlags))
	}
	if len(rule.Subcommands) > 0 {
		setMappingValue(m, "subcommands", buildStringSeqNode(rule.Subcommands))
	}
	if len(rule.AllowedScripts) > 0 {
		setMappingValue(m, "allowed_scripts", buildStringSeqNode(rule.AllowedScripts))
	}
	if len(rule.AllowHosts) > 0 {
		setMappingValue(m, "allow_hosts", buildStringSeqNode(rule.AllowHosts))
	}
	if len(rule.DenyFlags) > 0 {
		setMappingValue(m, "deny_flags", buildStringSeqNode(rule.DenyFlags))
	}
	return m
}

func mergeBinaryRuleNode(existing *yaml.Node, rule BinaryRule) {
	if rule.AllowAllSubcommands {
		setMappingValue(existing, "allow_all_subcommands", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	if rule.WorkspacePathsOnly {
		setMappingValue(existing, "workspace_paths_only", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
	}
	mergeSeq := func(key string, items []string) {
		if len(items) == 0 {
			return
		}
		seq := ensureSequenceKey(existing, key)
		for _, item := range items {
			appendUniqueScalar(seq, item)
		}
	}
	mergeSeq("leading_value_flags", rule.LeadingValueFlags)
	mergeSeq("subcommands", rule.Subcommands)
	mergeSeq("allowed_scripts", rule.AllowedScripts)
	mergeSeq("allow_hosts", rule.AllowHosts)
	// Always union deny_flags so user's stricter deny_flags are never weakened.
	mergeSeq("deny_flags", rule.DenyFlags)
}
