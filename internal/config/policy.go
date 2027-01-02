package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
	"gopkg.in/yaml.v3"
)

type Mode string

const (
	ModeTurbo     Mode = "TURBO"
	ModeAutoDev   Mode = "AUTO_DEV"
	ModeReviewAll Mode = "REVIEW_ALL"
	ModeReadOnly  Mode = "READ_ONLY"
)

type Policy struct {
	Version              int               `yaml:"version"`
	Mode                 Mode              `yaml:"mode"`
	Server               ServerConfig      `yaml:"server"`
	Workspaces           []string          `yaml:"workspaces"`
	HardDenyPaths        []string          `yaml:"hard_deny_paths"`
	ExtraPaths           []string          `yaml:"extra_paths"`
	EnvPassthrough       []string          `yaml:"env_passthrough"`
	EnvStatic            map[string]string `yaml:"env_static"`
	Binaries             BinariesConfig    `yaml:"binaries"`
	Git                  GitConfig         `yaml:"git"`
	Limits               LimitsConfig      `yaml:"limits"`
	TrustedRepoOverrides []string          `yaml:"trusted_repo_overrides"`
}

type ServerConfig struct {
	Listen       string `yaml:"listen"`
	AuthTokenEnv string `yaml:"auth_token_env"`
}

type BinariesConfig struct {
	AutoAllow map[string]BinaryRule `yaml:"auto_allow"`
}

type BinaryRule struct {
	AllowAllSubcommands bool     `yaml:"allow_all_subcommands"`
	WorkspacePathsOnly  bool     `yaml:"workspace_paths_only"`
	LeadingValueFlags   []string `yaml:"leading_value_flags"`
	Subcommands         []string `yaml:"subcommands"`
	AllowedScripts      []string `yaml:"allowed_scripts"`
	AllowHosts          []string `yaml:"allow_hosts"`
	DenyFlags           []string `yaml:"deny_flags"`
}

type GitConfig struct {
	AutoAllow []string `yaml:"auto_allow"`
	Escalate  []string `yaml:"escalate"`
	DenyFlags []string `yaml:"deny_flags"`
}

type LimitsConfig struct {
	MaxInlineOutputBytes int            `yaml:"max_inline_output_bytes"`
	HeadBytes            int            `yaml:"head_bytes"`
	TailBytes            int            `yaml:"tail_bytes"`
	DefaultTimeoutSec    int            `yaml:"default_timeout_sec"`
	MaxTimeoutSec        int            `yaml:"max_timeout_sec"`
	SyncWaitSec          int            `yaml:"sync_wait_sec"`
	ClientSyncWaitSec    map[string]int `yaml:"client_sync_wait_sec"`
	MaxBGJobs            int            `yaml:"max_bg_jobs"`
	MaxDetachedTasks     int            `yaml:"max_detached_tasks"`
	MaxBGLogBytes        int            `yaml:"max_bg_log_bytes"`
	BGIdleTTLMin         int            `yaml:"bg_idle_ttl_min"`
	AuditMaxSizeMB       int            `yaml:"audit_max_size_mb"`
	AuditMaxBackups      int            `yaml:"audit_max_backups"`
	SpillLogTTLHours     int            `yaml:"spill_log_ttl_hours"`
}

// EffectiveSyncWaitSec returns the configured soft-wait duration in seconds before a
// foreground command automatically detaches into a managed background task for the given client.
// An explicit 0 entry in ClientSyncWaitSec disables auto-detach for that client.
func (l LimitsConfig) EffectiveSyncWaitSec(client string) int {
	if client != "" && l.ClientSyncWaitSec != nil {
		if v, ok := l.ClientSyncWaitSec[client]; ok {
			return v
		}
	}
	return l.SyncWaitSec
}

// ExpandHome expands a leading ~ or ~/ using the current user's home directory.
func ExpandHome(p string) string {
	if p == "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// DefaultConfigPath returns ~/.config/gdg/policy.yaml.
func DefaultConfigPath() string {
	return ExpandHome("~/.config/gdg/policy.yaml")
}

// DefaultStateDir returns ~/.local/state/gdg.
func DefaultStateDir() string {
	return ExpandHome("~/.local/state/gdg")
}

// DefaultControlSockPath returns ~/.local/run/gdg.sock.
func DefaultControlSockPath() string {
	return ExpandHome("~/.local/run/gdg.sock")
}

// Load reads, normalizes, and validates a Policy YAML file.
func Load(path string) (*Policy, error) {
	data, err := os.ReadFile(ExpandHome(path))
	if err != nil {
		return nil, fmt.Errorf("read policy %s: %w", path, err)
	}
	return Parse(data)
}

// Parse unmarshals and validates YAML policy bytes.
func Parse(data []byte) (*Policy, error) {
	var p Policy
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse policy yaml: %w", err)
	}
	if len(p.TrustedRepoOverrides) > 0 {
		log.Printf("[warn] policy field 'trusted_repo_overrides' is not yet implemented and will be ignored (see DESIGN.md Roadmap)")
	}
	applyDefaults(&p)
	if err := validate(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

func applyDefaults(p *Policy) {
	if p.Mode == "" {
		p.Mode = ModeAutoDev
	}
	if p.Server.Listen == "" {
		p.Server.Listen = "127.0.0.1:8770"
	}
	if p.Limits.MaxInlineOutputBytes <= 0 {
		p.Limits.MaxInlineOutputBytes = 16384
	}
	if p.Limits.HeadBytes <= 0 {
		p.Limits.HeadBytes = 4096
	}
	if p.Limits.TailBytes <= 0 {
		p.Limits.TailBytes = 12288
	}
	if p.Limits.DefaultTimeoutSec <= 0 {
		p.Limits.DefaultTimeoutSec = 120
	}
	if p.Limits.MaxTimeoutSec <= 0 {
		p.Limits.MaxTimeoutSec = 600
	}
	if p.Limits.MaxBGJobs <= 0 {
		p.Limits.MaxBGJobs = 5
	}
	if p.Limits.MaxDetachedTasks == 0 {
		p.Limits.MaxDetachedTasks = 8
	}
	if p.Limits.ClientSyncWaitSec == nil {
		p.Limits.ClientSyncWaitSec = map[string]int{"gemini-mac": 15}
	} else if _, exists := p.Limits.ClientSyncWaitSec["gemini-mac"]; !exists {
		p.Limits.ClientSyncWaitSec["gemini-mac"] = 15
	}
	if p.Limits.MaxBGLogBytes <= 0 {
		p.Limits.MaxBGLogBytes = 1048576
	}
	if p.Limits.AuditMaxSizeMB <= 0 {
		p.Limits.AuditMaxSizeMB = 20
	}
	if p.Limits.AuditMaxBackups <= 0 {
		p.Limits.AuditMaxBackups = 5
	}
	if p.Limits.SpillLogTTLHours <= 0 {
		p.Limits.SpillLogTTLHours = 24
	}
	// Always ensure baseline kernel hard-deny paths are present even if omitted in YAML.
	baselineDeny := []string{
		"~/.ssh/**",
		"~/.aws/**",
		"~/.kube/**",
		"~/Library/Keychains/**",
		"**/.env",
		"**/.env.*",
		"**/*.pem",
		"**/*.key",
		"**/*id_rsa*",
		"**/*id_ed25519*",
	}
	seen := make(map[string]struct{}, len(p.HardDenyPaths))
	for _, d := range p.HardDenyPaths {
		seen[d] = struct{}{}
	}
	for _, d := range baselineDeny {
		if _, ok := seen[d]; !ok {
			p.HardDenyPaths = append(p.HardDenyPaths, d)
		}
	}
	if p.EnvStatic == nil {
		p.EnvStatic = map[string]string{}
	}
	if _, ok := p.EnvStatic["GIT_TERMINAL_PROMPT"]; !ok {
		p.EnvStatic["GIT_TERMINAL_PROMPT"] = "0"
	}
	if _, ok := p.EnvStatic["GIT_SSH_COMMAND"]; !ok {
		p.EnvStatic["GIT_SSH_COMMAND"] = "ssh -o BatchMode=yes"
	}
}

func validate(p *Policy) error {
	switch p.Mode {
	case ModeTurbo, ModeAutoDev, ModeReviewAll, ModeReadOnly:
	default:
		return fmt.Errorf("invalid policy mode %q (expected TURBO, AUTO_DEV, REVIEW_ALL, or READ_ONLY)", p.Mode)
	}
	if !strings.HasPrefix(p.Server.Listen, "127.0.0.1:") && !strings.HasPrefix(p.Server.Listen, "localhost:") {
		return fmt.Errorf("refusing non-loopback listen address %q", p.Server.Listen)
	}
	if p.Limits.HeadBytes+p.Limits.TailBytes > p.Limits.MaxInlineOutputBytes {
		p.Limits.MaxInlineOutputBytes = p.Limits.HeadBytes + p.Limits.TailBytes
	}
	if p.Limits.SyncWaitSec < 0 || p.Limits.SyncWaitSec > p.Limits.MaxTimeoutSec {
		return fmt.Errorf("invalid limits.sync_wait_sec %d (must be between 0 and max_timeout_sec=%d)", p.Limits.SyncWaitSec, p.Limits.MaxTimeoutSec)
	}
	if p.Limits.MaxDetachedTasks < 0 || p.Limits.MaxDetachedTasks > 64 {
		return fmt.Errorf("invalid limits.max_detached_tasks %d (must be between 0 and 64)", p.Limits.MaxDetachedTasks)
	}
	for client, sec := range p.Limits.ClientSyncWaitSec {
		if sec < 0 || sec > p.Limits.MaxTimeoutSec {
			return fmt.Errorf("invalid limits.client_sync_wait_sec[%q] = %d (must be between 0 and max_timeout_sec=%d)", client, sec, p.Limits.MaxTimeoutSec)
		}
	}
	// Fail-Closed validation on binary rules: must declare allow_all_subcommands or non-empty subcommands/allowed_scripts.
	for bin, rule := range p.Binaries.AutoAllow {
		if !rule.AllowAllSubcommands && len(rule.Subcommands) == 0 && len(rule.AllowedScripts) == 0 {
			return fmt.Errorf("binary rule %q is empty (fail-closed: set allow_all_subcommands: true or list subcommands)", bin)
		}
	}
	return nil
}

// Store holds the active Policy atomically and supports fsnotify hot-reload.
type Store struct {
	path            string
	writeMu         sync.Mutex
	current         atomic.Pointer[Policy]
	generation      atomic.Uint64
	overrideMode    atomic.Pointer[Mode]
	reloadMu        sync.RWMutex
	lastReloadError string
	lastReloadAt    time.Time
}

func NewStore(path string) (*Store, error) {
	expanded := ExpandHome(path)
	p, err := Load(expanded)
	if err != nil {
		return nil, err
	}
	s := &Store{path: expanded}
	s.current.Store(p)
	s.generation.Store(1)
	return s, nil
}

// NewStaticStore creates an in-memory Store (useful for tests).
func NewStaticStore(p *Policy) *Store {
	s := &Store{}
	s.current.Store(p)
	s.generation.Store(1)
	return s
}

func (s *Store) Get() *Policy {
	return s.current.Load()
}

func (s *Store) Generation() uint64 {
	return s.generation.Load()
}

func (s *Store) Path() string {
	return s.path
}

// LastReloadStatus returns the most recent hot-reload error (empty if last reload succeeded) and timestamp.
func (s *Store) LastReloadStatus() (string, time.Time) {
	s.reloadMu.RLock()
	defer s.reloadMu.RUnlock()
	return s.lastReloadError, s.lastReloadAt
}

func (s *Store) setReloadStatus(errMsg string) {
	s.reloadMu.Lock()
	s.lastReloadError = errMsg
	s.lastReloadAt = time.Now()
	s.reloadMu.Unlock()
}

// SetMode atomically updates the active runtime mode in memory and preserves it across hot-reloads.
func (s *Store) SetMode(mode Mode) error {
	switch mode {
	case ModeTurbo, ModeAutoDev, ModeReviewAll, ModeReadOnly:
	default:
		return fmt.Errorf("invalid mode %q (expected TURBO, AUTO_DEV, REVIEW_ALL, or READ_ONLY)", mode)
	}
	cur := s.current.Load()
	if cur == nil {
		return errors.New("no active policy loaded")
	}
	m := mode
	s.overrideMode.Store(&m)
	next := *cur
	next.Mode = mode
	s.current.Store(&next)
	s.generation.Add(1)
	return nil
}

// UpdateMode updates the active mode in memory immediately and, when backed by a policy.yaml file,
// atomically persists the mode field on disk using yaml.v3 AST editing to preserve comments and 0600 permissions.
func (s *Store) UpdateMode(mode Mode) error {
	if err := s.SetMode(mode); err != nil {
		return err
	}
	if s.path == "" {
		return nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		return fmt.Errorf("read policy file: %w", err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse policy yaml: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return errors.New("policy yaml root must be a mapping")
	}
	root := doc.Content[0]

	found := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "mode" {
			valNode := root.Content[i+1]
			valNode.Kind = yaml.ScalarNode
			valNode.Tag = "!!str"
			valNode.Value = string(mode)
			valNode.Content = nil
			found = true
			break
		}
	}
	if !found {
		keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "mode"}
		valNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: string(mode)}
		root.Content = append([]*yaml.Node{keyNode, valNode}, root.Content...)
	}

	var out strings.Builder
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return fmt.Errorf("encode policy yaml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("close yaml encoder: %w", err)
	}
	encoded := []byte(out.String())

	p, err := Parse(encoded)
	if err != nil {
		return fmt.Errorf("validate updated policy: %w", err)
	}

	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".policy-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("create temp policy file: %w", err)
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
		return fmt.Errorf("write temp policy: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp policy: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp policy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp policy: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return fmt.Errorf("atomic rename policy: %w", err)
	}
	cleanup = false

	// Disk now holds the authoritative mode; clear runtime override so future manual
	// edits to policy.yaml hot-reload cleanly.
	s.overrideMode.Store(nil)
	p.Mode = mode
	s.current.Store(p)
	s.generation.Add(1)
	return nil
}

// UpdateWorkspaces atomically adds or removes a directory in the on-disk policy.yaml
// while preserving existing YAML comments/formatting, then reloads the in-memory policy immediately.
func (s *Store) UpdateWorkspaces(action, targetPath string) ([]string, error) {
	if s.path == "" {
		return nil, errors.New("policy store has no backing file")
	}
	action = strings.ToLower(strings.TrimSpace(action))
	if action != "add" && action != "remove" {
		return nil, fmt.Errorf("invalid action %q (expected add or remove)", action)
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

	var wsSeq *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "workspaces" {
			wsSeq = root.Content[i+1]
			break
		}
	}
	if wsSeq == nil {
		keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "workspaces"}
		wsSeq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, keyNode, wsSeq)
	} else if wsSeq.Kind != yaml.SequenceNode {
		wsSeq.Kind = yaml.SequenceNode
		wsSeq.Tag = "!!seq"
		wsSeq.Value = ""
		wsSeq.Content = nil
	}

	normTarget := normalizeWorkspaceForCompare(targetPath)
	switch action {
	case "add":
		exists := false
		for _, item := range wsSeq.Content {
			if normalizeWorkspaceForCompare(item.Value) == normTarget {
				exists = true
				break
			}
		}
		if !exists {
			display := collapseHome(targetPath)
			wsSeq.Content = append(wsSeq.Content, &yaml.Node{
				Kind:  yaml.ScalarNode,
				Tag:   "!!str",
				Value: display,
			})
		}
	case "remove":
		filtered := make([]*yaml.Node, 0, len(wsSeq.Content))
		for _, item := range wsSeq.Content {
			if normalizeWorkspaceForCompare(item.Value) == normTarget {
				continue
			}
			filtered = append(filtered, item)
		}
		wsSeq.Content = filtered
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

	// Validate before replacing on disk.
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
	return p.Workspaces, nil
}

// ErrInvalidLimits indicates caller-supplied task limits failed bounds validation.
var ErrInvalidLimits = errors.New("invalid task limits")

// UpdateTaskLimits atomically updates limits.client_sync_wait_sec.gemini-mac and
// limits.max_detached_tasks in memory and on disk (preserving YAML comments and 0600 permissions).
func (s *Store) UpdateTaskLimits(geminiSyncWaitSec int, maxDetachedTasks int) (LimitsConfig, error) {
	cur := s.current.Load()
	if cur == nil {
		return LimitsConfig{}, errors.New("no active policy loaded")
	}
	maxTimeout := cur.Limits.MaxTimeoutSec
	if maxTimeout <= 0 {
		maxTimeout = 600
	}
	if geminiSyncWaitSec < 0 || geminiSyncWaitSec > maxTimeout {
		return LimitsConfig{}, fmt.Errorf("%w: gemini_sync_wait_sec (%d) must be in 0..%d", ErrInvalidLimits, geminiSyncWaitSec, maxTimeout)
	}
	if maxDetachedTasks < 1 || maxDetachedTasks > 64 {
		return LimitsConfig{}, fmt.Errorf("%w: max_detached_tasks (%d) must be in 1..64", ErrInvalidLimits, maxDetachedTasks)
	}

	if s.path == "" {
		next := *cur
		clonedMap := make(map[string]int, len(cur.Limits.ClientSyncWaitSec)+1)
		for k, v := range cur.Limits.ClientSyncWaitSec {
			clonedMap[k] = v
		}
		clonedMap["gemini-mac"] = geminiSyncWaitSec
		next.Limits.ClientSyncWaitSec = clonedMap
		next.Limits.MaxDetachedTasks = maxDetachedTasks
		s.current.Store(&next)
		s.generation.Add(1)
		return next.Limits, nil
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	raw, err := os.ReadFile(s.path)
	if err != nil {
		return LimitsConfig{}, fmt.Errorf("read policy file: %w", err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return LimitsConfig{}, fmt.Errorf("parse policy yaml: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return LimitsConfig{}, errors.New("policy yaml root must be a mapping")
	}
	root := doc.Content[0]

	limitsNode := findOrCreateYAMLMap(root, "limits")
	clientWaitNode := findOrCreateYAMLMap(limitsNode, "client_sync_wait_sec")
	setYAMLIntScalar(clientWaitNode, "gemini-mac", geminiSyncWaitSec)
	setYAMLIntScalar(limitsNode, "max_detached_tasks", maxDetachedTasks)

	var out strings.Builder
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return LimitsConfig{}, fmt.Errorf("encode policy yaml: %w", err)
	}
	if err := enc.Close(); err != nil {
		return LimitsConfig{}, fmt.Errorf("close yaml encoder: %w", err)
	}
	encoded := []byte(out.String())

	p, err := Parse(encoded)
	if err != nil {
		return LimitsConfig{}, fmt.Errorf("validate updated policy: %w", err)
	}

	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".policy-*.yaml.tmp")
	if err != nil {
		return LimitsConfig{}, fmt.Errorf("create temp policy file: %w", err)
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
		return LimitsConfig{}, fmt.Errorf("write temp policy: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return LimitsConfig{}, fmt.Errorf("sync temp policy: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return LimitsConfig{}, fmt.Errorf("chmod temp policy: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return LimitsConfig{}, fmt.Errorf("close temp policy: %w", err)
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return LimitsConfig{}, fmt.Errorf("atomic rename policy: %w", err)
	}
	cleanup = false

	if ov := s.overrideMode.Load(); ov != nil {
		p.Mode = *ov
	}
	s.current.Store(p)
	s.generation.Add(1)
	return p.Limits, nil
}

func findOrCreateYAMLMap(parent *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			val := parent.Content[i+1]
			if val.Kind != yaml.MappingNode {
				val.Kind = yaml.MappingNode
				val.Tag = "!!map"
				val.Value = ""
				val.Content = nil
			}
			return val
		}
	}
	kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	vNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	parent.Content = append(parent.Content, kNode, vNode)
	return vNode
}

func setYAMLIntScalar(parent *yaml.Node, key string, value int) {
	strVal := strconv.Itoa(value)
	for i := 0; i+1 < len(parent.Content); i += 2 {
		if parent.Content[i].Value == key {
			v := parent.Content[i+1]
			v.Kind = yaml.ScalarNode
			v.Tag = "!!int"
			v.Value = strVal
			v.Content = nil
			return
		}
	}
	kNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	vNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strVal}
	parent.Content = append(parent.Content, kNode, vNode)
}

func normalizeWorkspaceForCompare(p string) string {
	expanded := ExpandHome(strings.TrimSpace(p))
	if expanded == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(expanded); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(expanded)
}

func collapseHome(p string) string {
	cleaned := filepath.Clean(ExpandHome(strings.TrimSpace(p)))
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return cleaned
	}
	home = filepath.Clean(home)
	if strings.HasPrefix(cleaned, home+string(os.PathSeparator)) {
		return "~/" + strings.TrimPrefix(cleaned, home+string(os.PathSeparator))
	}
	return cleaned
}

// Watch reloads the policy file on write/create/rename events with debounce.
func (s *Store) Watch(done <-chan struct{}) error {
	if s.path == "" {
		return errors.New("cannot watch empty policy path")
	}
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := watcher.Add(dir); err != nil {
		_ = watcher.Close()
		return err
	}
	base := filepath.Base(s.path)

	go func() {
		defer watcher.Close()
		var debounce *time.Timer
		reload := func() {
			p, err := Load(s.path)
			if err != nil {
				s.setReloadStatus(err.Error())
				log.Printf("[config] hot-reload failed (keeping previous policy): %v", err)
				return
			}
			// Preserve runtime mode override (e.g. Kill Switch READ_ONLY lock) across disk reloads.
			if ov := s.overrideMode.Load(); ov != nil {
				if p.Mode != *ov {
					log.Printf("[config] hot-reload preserving runtime mode override %s (disk had %s)", *ov, p.Mode)
				}
				p.Mode = *ov
			}
			s.current.Store(p)
			s.generation.Add(1)
			s.setReloadStatus("")
			log.Printf("[config] hot-reloaded policy from %s (mode=%s, workspaces=%d)", s.path, p.Mode, len(p.Workspaces))
		}
		for {
			select {
			case <-done:
				if debounce != nil {
					debounce.Stop()
				}
				return
			case ev, ok := <-watcher.Events:
				if !ok {
					return
				}
				if filepath.Base(ev.Name) != base {
					continue
				}
				if ev.Has(fsnotify.Write) || ev.Has(fsnotify.Create) || ev.Has(fsnotify.Rename) {
					if debounce != nil {
						debounce.Stop()
					}
					debounce = time.AfterFunc(150*time.Millisecond, reload)
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Printf("[config] fsnotify error: %v", err)
			}
		}
	}()
	return nil
}
