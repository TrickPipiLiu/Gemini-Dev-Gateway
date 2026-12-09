package security

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/local/gemini-dev-gateway/internal/config"
	"mvdan.cc/sh/v3/syntax"
)

const DefaultMaxHTTPBodyBytes int64 = 8 << 20 // 8 MB

// HTTPGuard enforces loopback Host allowlist, strict Origin rejection (anti-CSRF/DNS-rebinding),
// and optional Bearer token authentication.
func HTTPGuard(listenAddr, authTokenEnv string, next http.Handler) http.Handler {
	return HTTPGuardDynamic(listenAddr, func() string { return authTokenEnv }, DefaultMaxHTTPBodyBytes, next)
}

// HTTPGuardDynamic dynamically reads the configured authTokenEnv (so policy hot-reloads take effect),
// validates tokens in constant time, and caps incoming request bodies via http.MaxBytesReader.
func HTTPGuardDynamic(listenAddr string, authTokenEnvFn func() string, maxBodyBytes int64, next http.Handler) http.Handler {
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

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := allowedHosts[r.Host]; !ok {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Header.Get("Origin") != "" {
			http.Error(w, "origin header rejected", http.StatusForbidden)
			return
		}
		if authTokenEnvFn != nil {
			if envName := strings.TrimSpace(authTokenEnvFn()); envName != "" {
				if expected := os.Getenv(envName); expected != "" {
					want := "Bearer " + expected
					got := r.Header.Get("Authorization")
					if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
						http.Error(w, "unauthorized", http.StatusUnauthorized)
						return
					}
				}
			}
		}
		if maxBodyBytes > 0 && r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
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

// CheckHardDenyScript parses a shell command with mvdan.cc/sh and enforces kernel-level
// hard-deny invariants even on elevated_exec calls.
func CheckHardDenyScript(script, cwd string, pg *PathGuard) error {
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
			cmdBase := filepath.Base(args[0])
			// 1. Block privilege escalation.
			switch cmdBase {
			case "sudo", "su", "doas", "pkexec":
				violation = fmt.Errorf("privilege escalation command %q is hard-denied", cmdBase)
				return false
			case "mkfs", "fdisk", "shutdown", "reboot", "halt", "poweroff":
				violation = fmt.Errorf("system destructive command %q is hard-denied", cmdBase)
				return false
			}
			if strings.HasPrefix(cmdBase, "mkfs.") {
				violation = fmt.Errorf("filesystem formatting command %q is hard-denied", cmdBase)
				return false
			}
			// 2. Block dd writing to /dev/.
			if cmdBase == "dd" {
				for _, a := range args[1:] {
					if strings.HasPrefix(a, "of=/dev/") {
						violation = fmt.Errorf("raw device write %q is hard-denied", a)
						return false
					}
				}
			}
			// 3. Block catastrophic rm targets (/, ~, $HOME, or outside workspace with -r).
			if cmdBase == "rm" {
				hasRecursive := false
				endOfFlags := false
				for _, a := range args[1:] {
					if a == "--" {
						endOfFlags = true
						continue
					}
					if !endOfFlags && strings.HasPrefix(a, "-") && (strings.Contains(a, "r") || strings.Contains(a, "R") || a == "--recursive") {
						hasRecursive = true
					}
				}
				if hasRecursive {
					endOfFlags = false
					for _, a := range args[1:] {
						if !endOfFlags && a == "--" {
							endOfFlags = true
							continue
						}
						if !endOfFlags && strings.HasPrefix(a, "-") {
							continue
						}
						trimmed := strings.TrimSpace(a)
						if trimmed == "/" || trimmed == "/*" || trimmed == "~" || trimmed == "~/" || trimmed == "$HOME" || trimmed == "${HOME}" {
							violation = fmt.Errorf("catastrophic recursive rm target %q is hard-denied", a)
							return false
						}
						if _, err := pg.ValidateWorkspacePath(a, cwd); err != nil {
							violation = fmt.Errorf("recursive rm outside workspace (%q) is hard-denied: %v", a, err)
							return false
						}
					}
				}
			}
			// 4. Block accessing hard_deny_paths in any argument or --flag=value.
			for _, a := range args[1:] {
				for _, candidate := range extractPathCandidates(a) {
					if denied, pat := pg.IsHardDenied(candidate, cwd); denied {
						violation = fmt.Errorf("argument %q references hard_deny_paths (%s)", a, pat)
						return false
					}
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
