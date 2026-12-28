package security

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/local/gemini-dev-gateway/internal/config"
	"mvdan.cc/sh/v3/syntax"
)

const DefaultMaxHTTPBodyBytes int64 = 8 << 20 // 8 MB

const ClientHeaderName = "X-GDG-Client"

type clientContextKey struct{}

// SanitizeClientName normalizes an incoming client identifier to [a-zA-Z0-9._-] (max 32 chars).
func SanitizeClientName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(s) && b.Len() < 32; i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// WithClientName attaches a sanitized client identifier to ctx.
func WithClientName(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, clientContextKey{}, SanitizeClientName(name))
}

// ClientNameFromContext returns the client identifier stored in ctx (empty if unset).
func ClientNameFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(clientContextKey{}).(string); ok {
		return v
	}
	return ""
}

// MCPStatsSnapshot is a point-in-time view of MCP HTTP ingress activity.
type MCPStatsSnapshot struct {
	TotalRequests    int64
	RejectedRequests int64
	LastRequestAt    time.Time
	LastRejectedAt   time.Time
	LastRejectReason string
}

// MCPStats tracks atomic ingress metrics for the /mcp endpoint without logging sensitive headers.
type MCPStats struct {
	totalRequests    atomic.Int64
	rejectedRequests atomic.Int64
	lastRequestUnix  atomic.Int64
	lastRejectedUnix atomic.Int64
	lastRejectReason atomic.Pointer[string]
}

// NewMCPStats creates an initialized MCPStats tracker.
func NewMCPStats() *MCPStats {
	return &MCPStats{}
}

// RecordAllowed records an accepted MCP HTTP request.
func (s *MCPStats) RecordAllowed() {
	if s == nil {
		return
	}
	s.totalRequests.Add(1)
	s.lastRequestUnix.Store(time.Now().Unix())
}

// RecordRejected records a rejected MCP HTTP request and stores the sanitized reason.
func (s *MCPStats) RecordRejected(reason string) {
	if s == nil {
		return
	}
	s.totalRequests.Add(1)
	s.rejectedRequests.Add(1)
	s.lastRejectedUnix.Store(time.Now().Unix())
	r := reason
	s.lastRejectReason.Store(&r)
}

// Snapshot returns a consistent copy of the current ingress counters.
func (s *MCPStats) Snapshot() MCPStatsSnapshot {
	if s == nil {
		return MCPStatsSnapshot{}
	}
	snap := MCPStatsSnapshot{
		TotalRequests:    s.totalRequests.Load(),
		RejectedRequests: s.rejectedRequests.Load(),
	}
	if ts := s.lastRequestUnix.Load(); ts > 0 {
		snap.LastRequestAt = time.Unix(ts, 0).UTC()
	}
	if ts := s.lastRejectedUnix.Load(); ts > 0 {
		snap.LastRejectedAt = time.Unix(ts, 0).UTC()
	}
	if ptr := s.lastRejectReason.Load(); ptr != nil {
		snap.LastRejectReason = *ptr
	}
	return snap
}

// HTTPGuard enforces loopback Host allowlist, strict Origin rejection (anti-CSRF/DNS-rebinding),
// and optional Bearer token authentication.
func HTTPGuard(listenAddr, authTokenEnv string, next http.Handler) http.Handler {
	return HTTPGuardDynamicWithStats(listenAddr, func() string { return authTokenEnv }, DefaultMaxHTTPBodyBytes, nil, next)
}

// HTTPGuardDynamic dynamically reads the configured authTokenEnv (so policy hot-reloads take effect),
// validates tokens in constant time, and caps incoming request bodies via http.MaxBytesReader.
func HTTPGuardDynamic(listenAddr string, authTokenEnvFn func() string, maxBodyBytes int64, next http.Handler) http.Handler {
	return HTTPGuardDynamicWithStats(listenAddr, authTokenEnvFn, maxBodyBytes, nil, next)
}

// HTTPGuardDynamicWithStats enforces loopback Host, Origin, optional Bearer token, and body limits,
// while recording sanitized rejection logs and atomic ingress statistics.
func HTTPGuardDynamicWithStats(listenAddr string, authTokenEnvFn func() string, maxBodyBytes int64, stats *MCPStats, next http.Handler) http.Handler {
	allowedHosts := map[string]struct{}{
		listenAddr: {},
	}
	if strings.HasPrefix(listenAddr, "127.0.0.1:") {
		port := strings.TrimPrefix(listenAddr, "127.0.0.1:")
		allowedHosts["localhost:"+port] = struct{}{}
	} else if strings.HasPrefix(listenAddr, "localhost:") {
		port := strings.TrimPrefix(listenAddr, "localhost:")
		allowedHosts["127.0.0.1:"+port] = struct{}{}
	}

	reject := func(w http.ResponseWriter, r *http.Request, code int, reason, body string) {
		stats.RecordRejected(reason)
		log.Printf("[httpguard] rejected %s %s: reason=%s host=%q has_origin=%v",
			r.Method, r.URL.Path, reason, r.Host, r.Header.Get("Origin") != "")
		http.Error(w, body, code)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := allowedHosts[r.Host]; !ok {
			reject(w, r, http.StatusForbidden, "forbidden_host", "forbidden host")
			return
		}
		if r.Header.Get("Origin") != "" {
			reject(w, r, http.StatusForbidden, "origin_rejected", "origin header rejected")
			return
		}
		if authTokenEnvFn != nil {
			if envName := strings.TrimSpace(authTokenEnvFn()); envName != "" {
				if expected := os.Getenv(envName); expected != "" {
					want := "Bearer " + expected
					got := r.Header.Get("Authorization")
					if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
						reject(w, r, http.StatusUnauthorized, "unauthorized", "unauthorized")
						return
					}
				}
			}
		}
		if maxBodyBytes > 0 && r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		clientName := SanitizeClientName(r.Header.Get(ClientHeaderName))
		if clientName == "" {
			clientName = "http"
		}
		stats.RecordAllowed()
		next.ServeHTTP(w, r.WithContext(WithClientName(r.Context(), clientName)))
	})
}

// PathGuard enforces symlink-canonicalized workspace boundaries and hard_deny_paths.
type PathGuard struct {
	workspaces    []string
	hardDenyGlobs []string
}

func NewPathGuard(workspaces, hardDenyPaths []string) *PathGuard {
	ws := make([]string, 0, len(workspaces))
	for _, w := range workspaces {
		expanded := config.ExpandHome(strings.TrimSpace(w))
		if expanded == "" {
			continue
		}
		if canon, err := CanonicalizePath(expanded, ""); err == nil {
			ws = append(ws, canon)
		} else {
			ws = append(ws, filepath.Clean(expanded))
		}
	}

	denies := make([]string, 0, len(hardDenyPaths))
	for _, d := range hardDenyPaths {
		d = strings.TrimSpace(d)
		if d == "" {
			continue
		}
		if strings.HasPrefix(d, "~") {
			d = config.ExpandHome(d)
		}
		denies = append(denies, filepath.ToSlash(d))
	}
	return &PathGuard{
		workspaces:    ws,
		hardDenyGlobs: denies,
	}
}

// CanonicalizePath resolves relative paths against cwd and evaluates symlinks on the
// deepest existing ancestor so symlink escapes are caught even for non-existent target files.
func CanonicalizePath(rawPath, cwd string) (string, error) {
	if strings.TrimSpace(rawPath) == "" {
		return "", fmt.Errorf("empty path")
	}
	p := config.ExpandHome(rawPath)
	if !filepath.IsAbs(p) {
		if cwd == "" {
			var err error
			p, err = filepath.Abs(p)
			if err != nil {
				return "", err
			}
		} else {
			p = filepath.Join(config.ExpandHome(cwd), p)
		}
	}
	p = filepath.Clean(p)

	// Walk up until an existing path is found, evaluate its symlinks, then re-join trailing segments.
	var trailing []string
	cur := p
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			for i := len(trailing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, trailing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		trailing = append(trailing, filepath.Base(cur))
		cur = parent
	}
}

// IsHardDenied returns true and the matched pattern if the path hits any hard_deny_paths rule.
func (g *PathGuard) IsHardDenied(rawPath, cwd string) (bool, string) {
	canon, err := CanonicalizePath(rawPath, cwd)
	if err != nil {
		// Fail closed on unresolvable paths that look like sensitive references.
		canon = filepath.Clean(config.ExpandHome(rawPath))
	}
	slashPath := filepath.ToSlash(canon)

	for _, pattern := range g.hardDenyGlobs {
		matched, err := doublestar.PathMatch(pattern, slashPath)
		if err == nil && matched {
			return true, pattern
		}
		// Also check against raw expanded path in case symlink target differs from pattern.
		rawExpanded := filepath.ToSlash(filepath.Clean(config.ExpandHome(rawPath)))
		if rawExpanded != slashPath {
			if m2, err2 := doublestar.PathMatch(pattern, rawExpanded); err2 == nil && m2 {
				return true, pattern
			}
		}
	}
	return false, ""
}

// ValidateWorkspacePath verifies that rawPath resolves inside at least one configured workspace
// and does not hit hard_deny_paths. Fail-closed if workspaces is empty.
func (g *PathGuard) ValidateWorkspacePath(rawPath, cwd string) (string, error) {
	if len(g.workspaces) == 0 {
		return "", fmt.Errorf("no workspaces configured in policy.yaml; add allowed project directories under 'workspaces'")
	}
	canon, err := CanonicalizePath(rawPath, cwd)
	if err != nil {
		return "", fmt.Errorf("invalid path %q: %w", rawPath, err)
	}
	if denied, pat := g.IsHardDenied(canon, ""); denied {
		return "", fmt.Errorf("path %q matches hard_deny_paths (%s)", rawPath, pat)
	}
	for _, ws := range g.workspaces {
		if canon == ws || strings.HasPrefix(canon, ws+string(os.PathSeparator)) {
			return canon, nil
		}
	}
	return "", fmt.Errorf("path %q (resolved: %s) is outside configured workspaces", rawPath, canon)
}

// Workspaces returns the canonicalized workspace list.
func (g *PathGuard) Workspaces() []string {
	out := make([]string, len(g.workspaces))
	copy(out, g.workspaces)
	return out
}

const maxHardDenyScriptDepth = 4

// CheckHardDenyScript parses a shell command with mvdan.cc/sh and enforces kernel-level
// hard-deny invariants even on elevated_exec calls.
func CheckHardDenyScript(script, cwd string, pg *PathGuard) error {
	return checkHardDenyScriptDepth(script, cwd, pg, 0)
}

func checkHardDenyScriptDepth(script, cwd string, pg *PathGuard, depth int) error {
	if depth > maxHardDenyScriptDepth {
		return fmt.Errorf("nested shell command depth exceeds %d (fail-closed)", maxHardDenyScriptDepth)
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(script), "")
	if err != nil {
		return fmt.Errorf("failed to parse shell command AST (fail-closed): %w", err)
	}

	var violation error
	syntax.Walk(file, func(node syntax.Node) bool {
		if violation != nil || node == nil {
			return false
		}
		switch n := node.(type) {
		case *syntax.CallExpr:
			if len(n.Args) == 0 {
				return true
			}
			args := make([]string, 0, len(n.Args))
			for _, w := range n.Args {
				args = append(args, wordToApproxString(w))
			}

			// Always inspect every raw argument for hard_deny_paths before unwrapping wrappers.
			for _, a := range args[1:] {
				for _, candidate := range extractPathCandidates(a) {
					if denied, pat := pg.IsHardDenied(candidate, cwd); denied {
						violation = fmt.Errorf("argument %q references hard_deny_paths (%s)", a, pat)
						return false
					}
				}
			}

			// Unwrap transparent command wrappers (env, command, nohup, xargs) so inner commands cannot bypass checks.
			effWords, effArgs := unwrapCommandWrappers(n.Args, args)
			if len(effArgs) == 0 {
				return true
			}
			cmdBase := filepath.Base(effArgs[0])

			if err := checkHardDenyBaseAndArgs(cmdBase, effArgs, cwd, pg); err != nil {
				violation = err
				return false
			}

			// 4. Inspect nested shell invocations (sh/bash/zsh/dash/ksh -c <script>).
			switch cmdBase {
			case "sh", "bash", "zsh", "dash", "ksh":
				if err := checkNestedShellCall(effWords, effArgs, cwd, pg, depth); err != nil {
					violation = err
					return false
				}
			}
		case *syntax.Assign:
			if n.Value != nil {
				val := wordToApproxString(n.Value)
				for _, candidate := range extractPathCandidates(val) {
					if denied, pat := pg.IsHardDenied(candidate, cwd); denied {
						violation = fmt.Errorf("assignment value %q references hard_deny_paths (%s)", val, pat)
						return false
					}
				}
			}
		case *syntax.Redirect:
			if n.Word != nil {
				target := wordToApproxString(n.Word)
				if denied, pat := pg.IsHardDenied(target, cwd); denied {
					violation = fmt.Errorf("redirect target %q references hard_deny_paths (%s)", target, pat)
					return false
				}
			}
		}
		return true
	})
	return violation
}

// unwrapCommandWrappers strips transparent wrapper commands (env, command, nohup, xargs)
// and their own leading flags/assignments to expose the underlying command and its arguments.
func unwrapCommandWrappers(words []*syntax.Word, args []string) ([]*syntax.Word, []string) {
	for len(args) > 0 {
		base := filepath.Base(args[0])
		switch base {
		case "env":
			i := 1
			for i < len(args) {
				a := args[i]
				if a == "--" {
					i++
					break
				}
				if a == "-u" || a == "-C" || a == "-S" {
					i += 2
					continue
				}
				if strings.HasPrefix(a, "-") {
					i++
					continue
				}
				if strings.Contains(a, "=") && !strings.HasPrefix(a, "=") {
					i++
					continue
				}
				break
			}
			words, args = words[min(i, len(words)):], args[min(i, len(args)):]
		case "command":
			i := 1
			for i < len(args) {
				a := args[i]
				if a == "--" {
					i++
					break
				}
				if strings.HasPrefix(a, "-") {
					i++
					continue
				}
				break
			}
			words, args = words[min(i, len(words)):], args[min(i, len(args)):]
		case "nohup":
			i := 1
			if i < len(args) && args[i] == "--" {
				i++
			}
			words, args = words[min(i, len(words)):], args[min(i, len(args)):]
		case "xargs":
			i := 1
			for i < len(args) {
				a := args[i]
				if a == "--" {
					i++
					break
				}
				// Flags that consume a following argument.
				if a == "-I" || a == "-J" || a == "-L" || a == "-n" || a == "-P" || a == "-s" || a == "-E" || a == "-d" || a == "-a" {
					i += 2
					continue
				}
				if strings.HasPrefix(a, "-") {
					i++
					continue
				}
				break
			}
			words, args = words[min(i, len(words)):], args[min(i, len(args)):]
		default:
			return words, args
		}
	}
	return words, args
}

// checkHardDenyBaseAndArgs enforces kernel hard-deny rules on a single unwrapped command.
func checkHardDenyBaseAndArgs(cmdBase string, effArgs []string, cwd string, pg *PathGuard) error {
	// 1. Block privilege escalation and system-destructive commands.
	switch cmdBase {
	case "sudo", "su", "doas", "pkexec":
		return fmt.Errorf("privilege escalation command %q is hard-denied", cmdBase)
	case "mkfs", "fdisk", "shutdown", "reboot", "halt", "poweroff":
		return fmt.Errorf("system destructive command %q is hard-denied", cmdBase)
	}
	if strings.HasPrefix(cmdBase, "mkfs.") {
		return fmt.Errorf("filesystem formatting command %q is hard-denied", cmdBase)
	}

	// 2. Block dd writing to /dev/.
	if cmdBase == "dd" {
		for _, a := range effArgs[1:] {
			if strings.HasPrefix(a, "of=/dev/") {
				return fmt.Errorf("raw device write %q is hard-denied", a)
			}
		}
	}

	// 3. Block rm targeting catastrophic paths or anything outside configured workspaces
	//    (applies to both recursive and non-recursive rm).
	if cmdBase == "rm" {
		endOfFlags := false
		for _, a := range effArgs[1:] {
			if !endOfFlags && a == "--" {
				endOfFlags = true
				continue
			}
			if !endOfFlags && strings.HasPrefix(a, "-") {
				continue
			}
			trimmed := strings.TrimSpace(a)
			if trimmed == "/" || trimmed == "/*" || trimmed == "~" || trimmed == "~/" || trimmed == "$HOME" || trimmed == "${HOME}" {
				return fmt.Errorf("catastrophic rm target %q is hard-denied", a)
			}
			if _, err := pg.ValidateWorkspacePath(a, cwd); err != nil {
				return fmt.Errorf("rm outside workspace (%q) is hard-denied: %v", a, err)
			}
		}
	}
	return nil
}

// UnwrapCommandArgs strips transparent wrapper commands (env, command, nohup, xargs)
// from a direct execve (bin, args) invocation to expose the effective command slice.
func UnwrapCommandArgs(bin string, args []string) []string {
	all := make([]string, 0, 1+len(args))
	all = append(all, bin)
	all = append(all, args...)
	_, eff := unwrapCommandWrappers(make([]*syntax.Word, len(all)), all)
	return eff
}

// CheckHardDenyCommand enforces kernel hard-deny invariants on a direct execve (bin, args)
// call (used by dev_exec in TURBO mode so it maintains full parity with CheckHardDenyScript).
func CheckHardDenyCommand(bin string, args []string, cwd string, pg *PathGuard) error {
	if denied, pat := pg.IsHardDenied(bin, cwd); denied {
		return fmt.Errorf("binary %q references hard_deny_paths (%s)", bin, pat)
	}
	for _, a := range args {
		if IsBareNonExistentToken(a, cwd) {
			continue
		}
		for _, candidate := range extractPathCandidates(a) {
			if denied, pat := pg.IsHardDenied(candidate, cwd); denied {
				return fmt.Errorf("argument %q references hard_deny_paths (%s)", a, pat)
			}
		}
	}

	eff := UnwrapCommandArgs(bin, args)
	if len(eff) == 0 {
		return nil
	}
	cmdBase := filepath.Base(eff[0])
	if err := checkHardDenyBaseAndArgs(cmdBase, eff, cwd, pg); err != nil {
		return err
	}

	switch cmdBase {
	case "sh", "bash", "zsh", "dash", "ksh":
		for i := 1; i < len(eff); i++ {
			a := eff[i]
			if a == "--" {
				break
			}
			if !strings.HasPrefix(a, "-") || a == "-" {
				break
			}
			isCFlag := a == "-c" || (!strings.HasPrefix(a, "--") && strings.Contains(a[1:], "c"))
			if !isCFlag {
				continue
			}
			if i+1 >= len(eff) {
				return fmt.Errorf("nested shell %q -c missing script argument (fail-closed)", cmdBase)
			}
			if err := checkHardDenyScriptDepth(eff[i+1], cwd, pg, 1); err != nil {
				return fmt.Errorf("nested shell %q -c violation: %w", cmdBase, err)
			}
			break
		}
	}
	return nil
}

// ExtractGitSubcommand returns the first non-flag git subcommand from git's argument slice,
// skipping global flags and their value arguments (e.g. --no-pager, --git-dir <path>).
func ExtractGitSubcommand(args []string) string {
	valueFlags := []string{
		"-c", "-C", "--git-dir", "--work-tree", "--namespace",
		"--super-prefix", "--exec-path", "--config-env", "--list-cmds",
	}
	skipNext := false
	for _, a := range args {
		if skipNext {
			skipNext = false
			continue
		}
		if a == "--" {
			return ""
		}
		if strings.HasPrefix(a, "-") {
			if slices.Contains(valueFlags, a) {
				skipNext = true
			}
			continue
		}
		return a
	}
	return ""
}

// InspectShellGitCalls walks a bash script (recursing into static nested shell -c calls) and
// checks every unwrapped git invocation against git.deny_flags (HARD_DENY) and git.escalate
// (ESCALATION_REQUIRED). Returns ("", "", "") if no git call requires denial or escalation.
func InspectShellGitCalls(script string, escalateActions, denyFlags []string) (string, string, string) {
	return inspectShellGitCallsDepth(script, escalateActions, denyFlags, 0)
}

func inspectShellGitCallsDepth(script string, escalateActions, denyFlags []string, depth int) (string, string, string) {
	if depth > maxHardDenyScriptDepth {
		return "HARD_DENY", "security.hard_deny_ast", fmt.Sprintf("nested shell command depth exceeds %d (fail-closed)", maxHardDenyScriptDepth)
	}
	parser := syntax.NewParser(syntax.Variant(syntax.LangBash))
	file, err := parser.Parse(strings.NewReader(script), "")
	if err != nil {
		return "HARD_DENY", "security.hard_deny_ast", fmt.Sprintf("failed to parse shell command AST (fail-closed): %v", err)
	}

	var dec, ruleID, reason string
	syntax.Walk(file, func(node syntax.Node) bool {
		if dec != "" || node == nil {
			return false
		}
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		args := make([]string, 0, len(call.Args))
		for _, w := range call.Args {
			args = append(args, wordToApproxString(w))
		}
		effWords, effArgs := unwrapCommandWrappers(call.Args, args)
		if len(effArgs) == 0 {
			return true
		}
		cmdBase := filepath.Base(effArgs[0])
		if cmdBase == "git" {
			if flagged := matchGitDenyFlag(effArgs[1:], denyFlags); flagged != "" {
				dec = "HARD_DENY"
				ruleID = "git.denied_flag"
				reason = fmt.Sprintf("git flag %q is hard-denied to prevent config/command injection", flagged)
				return false
			}
			sub := ExtractGitSubcommand(effArgs[1:])
			if sub != "" && slices.Contains(escalateActions, sub) {
				dec = "ESCALATION_REQUIRED"
				ruleID = "git.remote_or_rewrite"
				reason = fmt.Sprintf("git %s requires human approval via elevated_git_remote", sub)
				return false
			}
			return true
		}
		switch cmdBase {
		case "sh", "bash", "zsh", "dash", "ksh":
			for i := 1; i < len(effArgs); i++ {
				a := effArgs[i]
				if a == "--" || !strings.HasPrefix(a, "-") || a == "-" {
					break
				}
				isCFlag := a == "-c" || (!strings.HasPrefix(a, "--") && strings.Contains(a[1:], "c"))
				if !isCFlag {
					continue
				}
				if i+1 < len(effWords) {
					if inner, ok := wordToStaticString(effWords[i+1]); ok {
						d, r, msg := inspectShellGitCallsDepth(inner, escalateActions, denyFlags, depth+1)
						if d != "" {
							dec, ruleID, reason = d, r, msg
							return false
						}
					}
				}
				break
			}
		}
		return true
	})
	return dec, ruleID, reason
}

func matchGitDenyFlag(args, denyFlags []string) string {
	for _, arg := range args {
		for _, df := range denyFlags {
			if arg == df || strings.HasPrefix(arg, df+"=") {
				return df
			}
			if len(df) == 2 && df[0] == '-' && strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && len(arg) > 2 {
				if strings.ContainsRune(arg[1:], rune(df[1])) {
					return df
				}
			}
		}
	}
	return ""
}

// checkNestedShellCall recursively validates static `-c <script>` payloads passed to sh/bash/zsh/dash/ksh
// and fails closed if `-c` receives a dynamic/non-literal argument.
func checkNestedShellCall(words []*syntax.Word, args []string, cwd string, pg *PathGuard, depth int) error {
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			break
		}
		isCFlag := a == "-c" || (!strings.HasPrefix(a, "--") && strings.Contains(a[1:], "c"))
		if !isCFlag {
			continue
		}
		if i+1 >= len(words) {
			return fmt.Errorf("nested shell %q -c missing script argument (fail-closed)", filepath.Base(args[0]))
		}
		inner, ok := wordToStaticString(words[i+1])
		if !ok {
			return fmt.Errorf("nested shell %q -c with dynamic argument is hard-denied (fail-closed)", filepath.Base(args[0]))
		}
		if err := checkHardDenyScriptDepth(inner, cwd, pg, depth+1); err != nil {
			return fmt.Errorf("nested shell %q -c violation: %w", filepath.Base(args[0]), err)
		}
		return nil
	}
	return nil
}

// wordToStaticString returns the exact literal string of a shell word only if it contains
// zero dynamic expansions (no $var, $(...), backticks, or globbing).
func wordToStaticString(w *syntax.Word) (string, bool) {
	if w == nil {
		return "", false
	}
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, dp := range p.Parts {
				lit, ok := dp.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(lit.Value)
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}

// ExtractPathCandidates returns path-like strings from an argument (including --flag=value).
func ExtractPathCandidates(arg string) []string {
	return extractPathCandidates(arg)
}

// IsBareNonExistentToken reports whether arg is a bare relative token that does not
// resolve to any existing filesystem entry under cwd. Such tokens are treated as
// literal search patterns or plain names (e.g. `grep -rn id_rsa .`) rather than as
// filesystem references, so callers may skip hard_deny_paths matching for them.
//
// Tokens that carry path structure (~, /, \\) or shell glob metacharacters always
// return false so that fail-closed matching is preserved for anything that could
// resolve to a real path, including after shell glob expansion.
func IsBareNonExistentToken(arg, cwd string) bool {
	a := strings.TrimSpace(arg)
	if a == "" || a == "." || a == ".." {
		return false
	}
	if strings.ContainsAny(a, `/\\`) || strings.HasPrefix(a, "~") {
		return false
	}
	if strings.ContainsAny(a, `*?[]{}!`) {
		return false
	}
	canon, err := CanonicalizePath(a, cwd)
	if err != nil {
		return false
	}
	_, statErr := os.Lstat(canon)
	return os.IsNotExist(statErr)
}

func extractPathCandidates(arg string) []string {
	if arg == "" {
		return nil
	}
	var out []string
	if strings.HasPrefix(arg, "-") {
		if idx := strings.IndexByte(arg, '='); idx > 0 && idx < len(arg)-1 {
			val := arg[idx+1:]
			out = append(out, val)
			return out
		}
		// Catch glued short-flag paths like -f~/.ssh/id_rsa or -T/etc/passwd
		if !strings.HasPrefix(arg, "--") && len(arg) > 2 {
			rest := arg[2:]
			if strings.ContainsAny(rest, `/\~.`) {
				out = append(out, rest)
			}
		}
		return out
	}
	out = append(out, arg)
	return out
}

func wordToApproxString(w *syntax.Word) string {
	var b strings.Builder
	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, dp := range p.Parts {
				if lit, ok := dp.(*syntax.Lit); ok {
					b.WriteString(lit.Value)
				} else if pe, ok := dp.(*syntax.ParamExp); ok && pe.Param != nil {
					b.WriteString("$" + pe.Param.Value)
				}
			}
		case *syntax.ParamExp:
			if p.Param != nil {
				b.WriteString("$" + p.Param.Value)
			}
		}
	}
	return b.String()
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)\b(Bearer\s+)[A-Za-z0-9\-._~+/]+=*`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9_]{20,}\b`),
	regexp.MustCompile(`(?i)\b(Password|Pwd|Secret|ApiKey|Api_Key|Access_Token)\s*=\s*[^;\s"']+`),
}

// RedactSecrets scrubs private keys, bearer/JWT tokens, cloud keys, and connection-string passwords.
func RedactSecrets(input string) string {
	out := input
	for _, re := range secretPatterns {
		out = re.ReplaceAllString(out, "[REDACTED_SECRET]")
	}
	return out
}
