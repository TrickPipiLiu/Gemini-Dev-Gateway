package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/security"
)

const maxCaptureBytes = 4 * 1024 * 1024 // 4 MB per stream hard memory cap (prevents OOM)

// cappedBuffer caps in-memory capture per stream so runaway child output cannot OOM the daemon.
// It is safe for concurrent writes from child stdout/stderr pipes and snapshot reads during soft-wait/detach.
type cappedBuffer struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	maxBytes int
	dropped  int64
}

func newCappedBuffer(maxBytes int) *cappedBuffer {
	return &cappedBuffer{maxBytes: maxBytes}
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rem := c.maxBytes - c.buf.Len()
	if rem > 0 {
		if len(p) <= rem {
			_, _ = c.buf.Write(p)
		} else {
			_, _ = c.buf.Write(p[:rem])
			c.dropped += int64(len(p) - rem)
		}
	} else {
		c.dropped += int64(len(p))
	}
	return len(p), nil
}

func (c *cappedBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dropped > 0 {
		return c.buf.String() + fmt.Sprintf("\n... [capture capped at %d bytes; %d additional bytes dropped] ...\n", c.maxBytes, c.dropped)
	}
	return c.buf.String()
}

func (c *cappedBuffer) Dropped() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dropped
}

type ExecResult struct {
	TraceID    string `json:"trace_id"`
	ExitCode   int    `json:"exit_code"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	TimedOut   bool   `json:"timed_out,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	SpillLog   string `json:"spill_log,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

type Runner struct {
	store       *config.Store
	logsDir     string
	repoLocksMu sync.Mutex
	repoLocks   map[string]*sync.Mutex
	stopCh      chan struct{}
	stopOnce    sync.Once
}

func NewRunner(store *config.Store, stateDir string) (*Runner, error) {
	logsDir := filepath.Join(stateDir, "logs")
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create logs dir %s: %w", logsDir, err)
	}
	r := &Runner{
		store:     store,
		logsDir:   logsDir,
		repoLocks: make(map[string]*sync.Mutex),
		stopCh:    make(chan struct{}),
	}
	r.PruneSpillLogs()
	go r.pruneLoop()
	return r, nil
}

// Close stops the background spill-log pruning goroutine cleanly.
func (r *Runner) Close() {
	r.stopOnce.Do(func() {
		close(r.stopCh)
	})
}

// LogsDir returns the spill-log directory used by this runner.
func (r *Runner) LogsDir() string {
	return r.logsDir
}

// LockRepos acquires per-repository write mutexes for all unique repositories referenced by
// paths in strict lexicographical order (preventing AB-BA deadlocks across concurrent clients).
func (r *Runner) LockRepos(paths []string) func() {
	if len(paths) == 0 {
		return func() {}
	}
	seen := make(map[string]struct{}, len(paths))
	keys := make([]string, 0, len(paths))
	for _, p := range paths {
		k := resolveRepoLockKey(p)
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)

	locks := make([]*sync.Mutex, 0, len(keys))
	r.repoLocksMu.Lock()
	for _, k := range keys {
		mu, ok := r.repoLocks[k]
		if !ok {
			mu = &sync.Mutex{}
			r.repoLocks[k] = mu
		}
		locks = append(locks, mu)
	}
	r.repoLocksMu.Unlock()

	for _, mu := range locks {
		mu.Lock()
	}
	return func() {
		for i := len(locks) - 1; i >= 0; i-- {
			locks[i].Unlock()
		}
	}
}

// LockRepo acquires a per-repository write mutex resolved to the nearest .git root
// (or the directory itself if outside a git repo) so concurrent MCP clients cannot
// race on .git/index.lock or overlapping workspace file mutations.
func (r *Runner) LockRepo(path string) func() {
	key := resolveRepoLockKey(path)
	r.repoLocksMu.Lock()
	mu, ok := r.repoLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		r.repoLocks[key] = mu
	}
	r.repoLocksMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

func resolveRepoLockKey(path string) string {
	clean := filepath.Clean(path)
	dir := clean
	if info, err := os.Stat(clean); err == nil {
		if !info.IsDir() {
			dir = filepath.Dir(clean)
		}
	} else if filepath.Ext(clean) != "" {
		dir = filepath.Dir(clean)
	}
	cur := dir
	for {
		if _, err := os.Stat(filepath.Join(cur, ".git")); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return dir
		}
		cur = parent
	}
}

// PruneSpillLogs removes spillover logs older than SpillLogTTLHours.
func (r *Runner) PruneSpillLogs() {
	ttlHours := r.store.Get().Limits.SpillLogTTLHours
	if ttlHours <= 0 {
		ttlHours = 24
	}
	cutoff := time.Now().Add(-time.Duration(ttlHours) * time.Hour)
	entries, err := os.ReadDir(r.logsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(r.logsDir, entry.Name()))
		}
	}
}

func (r *Runner) pruneLoop() {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			r.PruneSpillLogs()
		}
	}
}

// RunBinary executes a binary directly via execve (no shell) with PGID isolation.
func (r *Runner) RunBinary(ctx context.Context, bin string, args []string, cwd string, timeoutSec int) ExecResult {
	return r.run(ctx, bin, args, cwd, timeoutSec)
}

// RunShell executes a shell command via /bin/bash -c (used only for Lane B elevated_exec or AST-verified dev_shell_safe).
func (r *Runner) RunShell(ctx context.Context, command, cwd string, timeoutSec int) ExecResult {
	return r.run(ctx, "/bin/bash", []string{"-c", command}, cwd, timeoutSec)
}

func (r *Runner) run(ctx context.Context, bin string, args []string, cwd string, timeoutSec int) ExecResult {
	p := r.store.Get()
	traceID := newTraceID()
	start := time.Now()

	if timeoutSec <= 0 {
		timeoutSec = p.Limits.DefaultTimeoutSec
	}
	if timeoutSec > p.Limits.MaxTimeoutSec {
		timeoutSec = p.Limits.MaxTimeoutSec
	}

	execCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	env := buildEnv(p)
	cmd := exec.Command(resolveExecutable(bin, cwd, env), args...)
	cmd.Dir = cwd
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdoutBuf := newCappedBuffer(maxCaptureBytes)
	stderrBuf := newCappedBuffer(maxCaptureBytes)
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		return ExecResult{
			TraceID:    traceID,
			ExitCode:   -1,
			Stderr:     err.Error(),
			DurationMS: time.Since(start).Milliseconds(),
		}
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-done:
	case <-execCtx.Done():
		timedOut = errors.Is(execCtx.Err(), context.DeadlineExceeded)
		waitErr = terminateProcessGroup(cmd.Process.Pid, done)
	}

	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	rawOut := security.RedactSecrets(stdoutBuf.String())
	rawErr := security.RedactSecrets(stderrBuf.String())

	outText, outTrunc := truncateHeadTail(rawOut, p.Limits.MaxInlineOutputBytes, p.Limits.HeadBytes, p.Limits.TailBytes)
	errText, errTrunc := truncateHeadTail(rawErr, p.Limits.MaxInlineOutputBytes, p.Limits.HeadBytes, p.Limits.TailBytes)

	truncated := outTrunc || errTrunc || stdoutBuf.Dropped() > 0 || stderrBuf.Dropped() > 0
	var spillPath string
	if truncated {
		spillPath = r.writeSpillLog(traceID, rawOut, rawErr)
	}

	return ExecResult{
		TraceID:    traceID,
		ExitCode:   exitCode,
		Stdout:     outText,
		Stderr:     errText,
		TimedOut:   timedOut,
		Truncated:  truncated,
		SpillLog:   spillPath,
		DurationMS: time.Since(start).Milliseconds(),
	}
}

// terminateProcessGroup sends SIGTERM to the process group and returns immediately if it exits,
// escalating to SIGKILL only after a 3-second grace window.
func terminateProcessGroup(pid int, done <-chan error) error {
	if pid <= 0 {
		return <-done
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		return <-done
	}
}

func buildEnv(p *config.Policy) []string {
	envMap := make(map[string]string)
	for _, key := range p.EnvPassthrough {
		if val, ok := os.LookupEnv(key); ok {
			envMap[key] = val
		}
	}
	for k, v := range p.EnvStatic {
		envMap[k] = v
	}

	// Synthesize PATH with extra_paths prepended so launchd daemons find Homebrew/dotnet/pnpm tools.
	var pathParts []string
	seen := make(map[string]struct{})
	for _, ep := range p.ExtraPaths {
		expanded := config.ExpandHome(strings.TrimSpace(ep))
		if expanded == "" {
			continue
		}
		if _, ok := seen[expanded]; !ok {
			seen[expanded] = struct{}{}
			pathParts = append(pathParts, expanded)
		}
	}
	if existing := envMap["PATH"]; existing != "" {
		for _, part := range strings.Split(existing, string(os.PathListSeparator)) {
			if part == "" {
				continue
			}
			if _, ok := seen[part]; !ok {
				seen[part] = struct{}{}
				pathParts = append(pathParts, part)
			}
		}
	}
	if len(pathParts) > 0 {
		envMap["PATH"] = strings.Join(pathParts, string(os.PathListSeparator))
	}

	env := make([]string, 0, len(envMap))
	for k, v := range envMap {
		env = append(env, k+"="+v)
	}
	return env
}

// resolveExecutable resolves bare command names against the synthesized child PATH
// (which prepends policy extra_paths such as ~/.local/bin, ~/.dotnet, ~/.cargo/bin)
// rather than relying on os/exec.LookPath against the launchd daemon's minimal PATH.
// Relative paths containing a path separator (e.g. .venv/bin/python or ./scripts/run.sh)
// are resolved against cwd so exec.Command does not look them up in the daemon's own CWD.
func resolveExecutable(bin, cwd string, env []string) string {
	if bin == "" {
		return bin
	}
	if strings.ContainsRune(bin, os.PathSeparator) {
		if !filepath.IsAbs(bin) && cwd != "" {
			return filepath.Join(cwd, bin)
		}
		return bin
	}
	var pathVal string
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			pathVal = kv[len("PATH="):]
			break
		}
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, bin)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return cand
		}
	}
	return bin
}

func isExecutableInPATH(bin string, env []string) bool {
	if bin == "" {
		return false
	}
	if strings.ContainsRune(bin, os.PathSeparator) {
		info, err := os.Stat(bin)
		return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
	}
	var pathVal string
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			pathVal = kv[len("PATH="):]
			break
		}
	}
	for _, dir := range filepath.SplitList(pathVal) {
		if dir == "" {
			continue
		}
		cand := filepath.Join(dir, bin)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// FindMissingAllowlistedBins returns sorted bare binary names from policy.Binaries.AutoAllow
// that cannot be located as executables in the synthesized child PATH (extra_paths + PATH).
// It never exposes host directory paths or environment variables.
func FindMissingAllowlistedBins(p *config.Policy) []string {
	return FindMissingBins(p, nil)
}

// FindMissingBins returns sorted bare binary names across policy.Binaries.AutoAllow and extraBins
// that cannot be located as executables in the synthesized child PATH (extra_paths + PATH).
// It never exposes host directory paths or environment variables.
func FindMissingBins(p *config.Policy, extraBins []string) []string {
	if p == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(p.Binaries.AutoAllow)+len(extraBins))
	for bin := range p.Binaries.AutoAllow {
		if strings.ContainsRune(bin, os.PathSeparator) || strings.TrimSpace(bin) == "" {
			continue
		}
		seen[bin] = struct{}{}
	}
	for _, bin := range extraBins {
		bin = strings.TrimSpace(bin)
		if strings.ContainsRune(bin, os.PathSeparator) || bin == "" {
			continue
		}
		seen[bin] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	env := buildEnv(p)
	var missing []string
	for bin := range seen {
		if !isExecutableInPATH(bin, env) {
			missing = append(missing, bin)
		}
	}
	slices.Sort(missing)
	return missing
}

// FindMissingBinsForCandidates returns sorted bare binary names from candidates that cannot be
// located in the synthesized PATH built from policy.ExtraPaths + additionalExtraPaths + PATH.
// Used by the GUI control plane to preview disabled Stack Profiles without relaxing active policy checks.
func FindMissingBinsForCandidates(p *config.Policy, candidates []string, additionalExtraPaths []string) []string {
	if p == nil || len(candidates) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(candidates))
	for _, bin := range candidates {
		bin = strings.TrimSpace(bin)
		if strings.ContainsRune(bin, os.PathSeparator) || bin == "" {
			continue
		}
		seen[bin] = struct{}{}
	}
	if len(seen) == 0 {
		return nil
	}
	probe := *p
	if len(additionalExtraPaths) > 0 {
		probe.ExtraPaths = append(slices.Clone(p.ExtraPaths), additionalExtraPaths...)
	}
	env := buildEnv(&probe)
	var missing []string
	for bin := range seen {
		if !isExecutableInPATH(bin, env) {
			missing = append(missing, bin)
		}
	}
	slices.Sort(missing)
	return missing
}

func truncateHeadTail(s string, maxBytes, headBytes, tailBytes int) (string, bool) {
	if len(s) <= maxBytes {
		return s, false
	}
	head := trimUTF8Prefix(s, headBytes)
	tail := trimUTF8Suffix(s, tailBytes)
	if len(head)+len(tail) >= len(s) {
		return s, false
	}
	omitted := len(s) - len(head) - len(tail)
	return head + fmt.Sprintf("\n... [truncated %d bytes; full output saved to spill_log] ...\n", omitted) + tail, true
}

func trimUTF8Prefix(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if maxBytes >= len(s) {
		return s
	}
	i := maxBytes
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}

func trimUTF8Suffix(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if maxBytes >= len(s) {
		return s
	}
	i := len(s) - maxBytes
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

func (r *Runner) writeSpillLog(traceID, stdout, stderr string) string {
	return writeSpillLogToDir(r.logsDir, traceID, stdout, stderr)
}

func writeSpillLogToDir(logsDir, traceID, stdout, stderr string) string {
	if logsDir == "" || traceID == "" {
		return ""
	}
	path := filepath.Join(logsDir, traceID+".log")
	content := "=== STDOUT ===\n" + stdout + "\n=== STDERR ===\n" + stderr + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return ""
	}
	return path
}

func newTraceID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s", time.Now().Format("20060102-150405"), hex.EncodeToString(b[:]))
}
