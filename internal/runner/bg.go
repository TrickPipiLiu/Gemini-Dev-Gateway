package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/security"
)

// RingBuffer is a thread-safe fixed-capacity circular byte buffer (caps memory per background job
// with O(len(p)) writes and zero full-buffer memmove overhead).
type RingBuffer struct {
	mu       sync.Mutex
	buf      []byte
	maxBytes int
	writePos int
	full     bool
	overflow bool
}

func NewRingBuffer(maxBytes int) *RingBuffer {
	if maxBytes <= 0 {
		maxBytes = 1048576
	}
	return &RingBuffer{
		buf:      make([]byte, maxBytes),
		maxBytes: maxBytes,
	}
}

func (rb *RingBuffer) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if len(p) >= rb.maxBytes {
		if len(p) > rb.maxBytes || rb.full || rb.writePos > 0 {
			rb.overflow = true
		}
		copy(rb.buf, p[len(p)-rb.maxBytes:])
		rb.writePos = 0
		rb.full = true
		return len(p), nil
	}

	if rb.full {
		rb.overflow = true
	}
	first := rb.maxBytes - rb.writePos
	if len(p) <= first {
		copy(rb.buf[rb.writePos:], p)
		rb.writePos += len(p)
		if rb.writePos == rb.maxBytes {
			rb.writePos = 0
			rb.full = true
		}
	} else {
		copy(rb.buf[rb.writePos:], p[:first])
		rem := len(p) - first
		copy(rb.buf[0:], p[first:])
		rb.writePos = rem
		rb.full = true
		rb.overflow = true
	}
	return len(p), nil
}

func (rb *RingBuffer) TailLines(n int) (string, bool) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	var text string
	if !rb.full {
		text = string(rb.buf[:rb.writePos])
	} else if rb.writePos == 0 {
		text = string(rb.buf)
	} else {
		out := make([]byte, rb.maxBytes)
		tailLen := rb.maxBytes - rb.writePos
		copy(out, rb.buf[rb.writePos:])
		copy(out[tailLen:], rb.buf[:rb.writePos])
		text = string(out)
	}
	if n <= 0 {
		return text, rb.overflow
	}
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n"), rb.overflow
}

type BGJobKind string

const (
	BGJobKindService BGJobKind = "service"
	BGJobKindTask    BGJobKind = "task"
)

type BGJobInfo struct {
	JobID      string    `json:"job_id"`
	Kind       BGJobKind `json:"kind"`
	Lane       string    `json:"lane,omitempty"`
	TraceID    string    `json:"trace_id,omitempty"`
	Bin        string    `json:"bin"`
	Args       []string  `json:"args,omitempty"`
	DisplayCmd string    `json:"display_cmd,omitempty"`
	CWD        string    `json:"cwd"`
	PID        int       `json:"pid"`
	Running    bool      `json:"running"`
	ExitCode   int       `json:"exit_code"`
	TimedOut   bool      `json:"timed_out,omitempty"`
	StartedAt  string    `json:"started_at"`
	UptimeSec  int64     `json:"uptime_sec"`
}

type BGServiceOptions struct {
	Bin        string
	Args       []string
	RawScript  string
	CWD        string
	TimeoutSec int
}

type ManagedTaskOptions struct {
	TraceID    string
	Lane       string
	Bin        string
	Args       []string
	RawScript  string
	CWD        string
	TimeoutSec int
	OnDetach   func(info BGJobInfo, snap ExecResult)
	OnComplete func(info BGJobInfo, res ExecResult, wasDetached bool)
}

type bgJob struct {
	id           string
	kind         BGJobKind
	lane         string
	traceID      string
	bin          string
	args         []string // always redacted & summarized at creation time
	displayCmd   string   // always redacted single-line summary <= 160 runes
	cwd          string
	cmd          *exec.Cmd
	pid          int
	startedAt    time.Time
	exitedAt     time.Time
	lastAccessed time.Time
	logs         *RingBuffer   // used for BGJobKindService
	stdoutBuf    *cappedBuffer // used for BGJobKindTask
	stderrBuf    *cappedBuffer // used for BGJobKindTask
	mu           sync.Mutex
	running      bool
	detached     bool // always true for service; flips true for task only on soft-wait detach
	exitCode     int
	timedOut     bool
	finalResult  *ExecResult
	detachLogged chan struct{}
	done         chan struct{}
}

const (
	exitedJobTTL        = 30 * time.Minute
	maxExitedRetain     = 20
	maxSummaryRunes     = 160
	defaultDetachedPool = 8
)

type BGManager struct {
	store        *config.Store
	mu           sync.Mutex
	logsDir      string
	jobs         map[string]*bgJob
	pending      int // service pool pending starts
	pendingTasks int // task pool pending starts
	stopCh       chan struct{}
}

func NewBGManager(store *config.Store) *BGManager {
	m := &BGManager{
		store:  store,
		jobs:   make(map[string]*bgJob),
		stopCh: make(chan struct{}),
	}
	go m.reapLoop()
	return m
}

// SetLogsDir configures the 0600 spillover log directory used by managed tasks.
func (m *BGManager) SetLogsDir(dir string) {
	if dir != "" {
		_ = os.MkdirAll(dir, 0o700)
	}
	m.mu.Lock()
	m.logsDir = dir
	m.mu.Unlock()
}

func (m *BGManager) getLogsDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.logsDir
}

func summarizeRedacted(raw string, maxRunes int) string {
	redacted := security.RedactSecrets(raw)
	collapsed := strings.Join(strings.Fields(redacted), " ")
	if maxRunes <= 0 {
		return collapsed
	}
	runes := []rune(collapsed)
	if len(runes) <= maxRunes {
		return collapsed
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func redactAndSummarizeCommand(bin string, args []string, rawScript string) ([]string, string) {
	if rawScript != "" {
		preview := summarizeRedacted(rawScript, maxSummaryRunes)
		return []string{"-c", preview}, summarizeRedacted("shell: "+preview, maxSummaryRunes)
	}
	// Defensive check if caller passed /bin/bash -c <script> without RawScript set.
	if (bin == "/bin/bash" || bin == "bash" || bin == "/bin/sh" || bin == "sh") && len(args) >= 2 && args[0] == "-c" {
		preview := summarizeRedacted(args[1], maxSummaryRunes)
		return []string{"-c", preview}, summarizeRedacted("shell: "+preview, maxSummaryRunes)
	}
	safeArgs := make([]string, len(args))
	for i, a := range args {
		safeArgs[i] = summarizeRedacted(a, maxSummaryRunes)
	}
	parts := make([]string, 0, 1+len(safeArgs))
	parts = append(parts, bin)
	parts = append(parts, safeArgs...)
	return safeArgs, summarizeRedacted(strings.Join(parts, " "), maxSummaryRunes)
}

func (m *BGManager) Start(bin string, args []string, cwd string) (BGJobInfo, error) {
	return m.StartService(BGServiceOptions{
		Bin:  bin,
		Args: args,
		CWD:  cwd,
	})
}

func (m *BGManager) StartService(opts BGServiceOptions) (BGJobInfo, error) {
	if opts.TimeoutSec < 0 {
		return BGJobInfo{}, fmt.Errorf("timeout_sec must be >= 0 (got %d)", opts.TimeoutSec)
	}
	p := m.store.Get()

	m.mu.Lock()
	activeCount := 0
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.kind == BGJobKindService && j.running {
			activeCount++
		}
		j.mu.Unlock()
	}
	if activeCount+m.pending >= p.Limits.MaxBGJobs {
		m.mu.Unlock()
		return BGJobInfo{}, fmt.Errorf("max background jobs limit reached (%d); stop an existing job first", p.Limits.MaxBGJobs)
	}
	m.pending++
	m.mu.Unlock()

	execBin := opts.Bin
	execArgs := opts.Args
	if opts.RawScript != "" {
		execBin = "/bin/bash"
		execArgs = []string{"-c", opts.RawScript}
	}

	timeoutSec := opts.TimeoutSec
	if timeoutSec > p.Limits.MaxTimeoutSec {
		timeoutSec = p.Limits.MaxTimeoutSec
	}

	rb := NewRingBuffer(p.Limits.MaxBGLogBytes)
	env := buildEnv(p)
	cmd := exec.Command(resolveExecutable(execBin, opts.CWD, env), execArgs...)
	cmd.Dir = opts.CWD
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = rb
	cmd.Stderr = rb

	if err := cmd.Start(); err != nil {
		m.mu.Lock()
		m.pending--
		m.mu.Unlock()
		return BGJobInfo{}, fmt.Errorf("start background job: %w", err)
	}

	now := time.Now()
	traceID := newTraceID()
	id := "bg-" + traceID
	safeArgs, displayCmd := redactAndSummarizeCommand(execBin, execArgs, opts.RawScript)
	job := &bgJob{
		id:           id,
		kind:         BGJobKindService,
		lane:         "A",
		traceID:      traceID,
		bin:          execBin,
		args:         safeArgs,
		displayCmd:   displayCmd,
		cwd:          opts.CWD,
		cmd:          cmd,
		pid:          cmd.Process.Pid,
		startedAt:    now,
		lastAccessed: now,
		logs:         rb,
		running:      true,
		detached:     true,
		done:         make(chan struct{}),
	}

	m.mu.Lock()
	m.pending--
	m.jobs[id] = job
	m.pruneExitedLocked(now)
	m.mu.Unlock()

	go func() {
		waitDone := make(chan error, 1)
		go func() {
			waitDone <- cmd.Wait()
		}()

		var err error
		timedOut := false
		if timeoutSec > 0 {
			hardTimer := time.NewTimer(time.Duration(timeoutSec) * time.Second)
			select {
			case err = <-waitDone:
				hardTimer.Stop()
			case <-hardTimer.C:
				timedOut = true
				err = terminateProcessGroup(job.pid, waitDone)
			}
		} else {
			err = <-waitDone
		}

		code := 0
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else {
				code = -1
			}
		}
		job.mu.Lock()
		job.running = false
		job.exitCode = code
		job.timedOut = timedOut
		job.exitedAt = time.Now()
		job.mu.Unlock()
		close(job.done)
	}()

	return job.info(), nil
}

// RunManagedTask executes a foreground command under Managed-From-Birth lifecycle tracking.
// All running tasks are registered in BGManager so Kill Switch terminates them immediately.
// When syncWaitSec > 0 and the command is still running after syncWaitSec, it detaches cleanly
// without cancelling the child process group (preserving its original timeoutSec hard deadline).
func (m *BGManager) RunManagedTask(reqCtx context.Context, opts ManagedTaskOptions, syncWaitSec int) (ExecResult, *BGJobInfo, bool, error) {
	p := m.store.Get()
	traceID := opts.TraceID
	if traceID == "" {
		traceID = newTraceID()
	}

	timeoutSec := opts.TimeoutSec
	if timeoutSec <= 0 {
		timeoutSec = p.Limits.DefaultTimeoutSec
	}
	if timeoutSec > p.Limits.MaxTimeoutSec {
		timeoutSec = p.Limits.MaxTimeoutSec
	}

	maxTasks := p.Limits.MaxDetachedTasks
	if maxTasks <= 0 {
		maxTasks = defaultDetachedPool
	}

	m.mu.Lock()
	activeTasks := 0
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.kind == BGJobKindTask && j.running {
			activeTasks++
		}
		j.mu.Unlock()
	}
	if activeTasks+m.pendingTasks >= maxTasks {
		m.mu.Unlock()
		return ExecResult{}, nil, false, fmt.Errorf("max concurrent tasks limit reached (%d); wait for or stop existing tasks first", maxTasks)
	}
	m.pendingTasks++
	m.mu.Unlock()

	execBin := opts.Bin
	execArgs := opts.Args
	if opts.RawScript != "" {
		execBin = "/bin/bash"
		execArgs = []string{"-c", opts.RawScript}
	}

	start := time.Now()
	env := buildEnv(p)
	cmd := exec.Command(resolveExecutable(execBin, opts.CWD, env), execArgs...)
	cmd.Dir = opts.CWD
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdoutBuf := newCappedBuffer(maxCaptureBytes)
	stderrBuf := newCappedBuffer(maxCaptureBytes)
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		m.mu.Lock()
		m.pendingTasks--
		m.mu.Unlock()
		return ExecResult{
			TraceID:    traceID,
			ExitCode:   -1,
			Stderr:     security.RedactSecrets(err.Error()),
			DurationMS: time.Since(start).Milliseconds(),
		}, nil, false, nil
	}

	id := "task-" + traceID
	lane := opts.Lane
	if lane == "" {
		lane = "A"
	}
	safeArgs, displayCmd := redactAndSummarizeCommand(execBin, execArgs, opts.RawScript)
	job := &bgJob{
		id:           id,
		kind:         BGJobKindTask,
		lane:         lane,
		traceID:      traceID,
		bin:          execBin,
		args:         safeArgs,
		displayCmd:   displayCmd,
		cwd:          opts.CWD,
		cmd:          cmd,
		pid:          cmd.Process.Pid,
		startedAt:    start,
		lastAccessed: start,
		stdoutBuf:    stdoutBuf,
		stderrBuf:    stderrBuf,
		running:      true,
		detached:     false,
		detachLogged: make(chan struct{}),
		done:         make(chan struct{}),
	}

	m.mu.Lock()
	m.pendingTasks--
	m.jobs[id] = job
	m.pruneExitedLocked(start)
	m.mu.Unlock()

	go func() {
		waitDone := make(chan error, 1)
		go func() {
			waitDone <- cmd.Wait()
		}()

		hardTimer := time.NewTimer(time.Duration(timeoutSec) * time.Second)
		var waitErr error
		timedOut := false
		select {
		case waitErr = <-waitDone:
			hardTimer.Stop()
		case <-hardTimer.C:
			timedOut = true
			waitErr = terminateProcessGroup(job.pid, waitDone)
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

		limits := m.store.Get().Limits
		rawOut := security.RedactSecrets(stdoutBuf.String())
		rawErr := security.RedactSecrets(stderrBuf.String())
		outText, outTrunc := truncateHeadTail(rawOut, limits.MaxInlineOutputBytes, limits.HeadBytes, limits.TailBytes)
		errText, errTrunc := truncateHeadTail(rawErr, limits.MaxInlineOutputBytes, limits.HeadBytes, limits.TailBytes)
		truncated := outTrunc || errTrunc || stdoutBuf.Dropped() > 0 || stderrBuf.Dropped() > 0

		var spillPath string
		if truncated {
			spillPath = writeSpillLogToDir(m.getLogsDir(), traceID, rawOut, rawErr)
		}

		finalRes := ExecResult{
			TraceID:    traceID,
			ExitCode:   exitCode,
			Stdout:     outText,
			Stderr:     errText,
			TimedOut:   timedOut,
			Truncated:  truncated,
			SpillLog:   spillPath,
			DurationMS: time.Since(start).Milliseconds(),
		}

		job.mu.Lock()
		job.running = false
		job.exitCode = exitCode
		job.timedOut = timedOut
		job.exitedAt = time.Now()
		job.finalResult = &finalRes
		wasDetached := job.detached
		infoSnap := job.infoLocked()
		job.mu.Unlock()

		if wasDetached && opts.OnComplete != nil {
			<-job.detachLogged
			opts.OnComplete(infoSnap, finalRes, true)
		}
		close(job.done)
	}()

	if syncWaitSec <= 0 {
		select {
		case <-job.done:
			res := job.finalExecResult()
			m.removeJob(id)
			return res, nil, false, nil
		case <-reqCtx.Done():
			job.terminate()
			res := job.finalExecResult()
			m.removeJob(id)
			return res, nil, false, nil
		}
	}

	syncTimer := time.NewTimer(time.Duration(syncWaitSec) * time.Second)
	defer syncTimer.Stop()
	select {
	case <-job.done:
		res := job.finalExecResult()
		m.removeJob(id)
		return res, nil, false, nil
	case <-reqCtx.Done():
		job.terminate()
		res := job.finalExecResult()
		m.removeJob(id)
		return res, nil, false, nil
	case <-syncTimer.C:
		if !job.tryMarkDetached() {
			<-job.done
			res := job.finalExecResult()
			m.removeJob(id)
			return res, nil, false, nil
		}
		info := job.info()
		snap := job.snapshotExecResult(m.store.Get().Limits)
		func() {
			defer close(job.detachLogged)
			if opts.OnDetach != nil {
				opts.OnDetach(info, snap)
			}
		}()
		return snap, &info, true, nil
	}
}

func (m *BGManager) removeJob(jobID string) {
	m.mu.Lock()
	delete(m.jobs, jobID)
	m.mu.Unlock()
}

// Wait blocks until the specified job exits, waitSec elapses, or ctx is cancelled.
// For exited task jobs, it returns the finalized ExecResult (stdout/stderr separated + spill_log).
func (m *BGManager) Wait(ctx context.Context, jobID string, waitSec int, tailLines int) (BGJobInfo, *ExecResult, string, bool, error) {
	job, err := m.getJob(jobID)
	if err != nil {
		return BGJobInfo{}, nil, "", false, err
	}
	job.mu.Lock()
	job.lastAccessed = time.Now()
	job.mu.Unlock()

	if waitSec <= 0 {
		waitSec = 15
	}
	timer := time.NewTimer(time.Duration(waitSec) * time.Second)
	defer timer.Stop()

	select {
	case <-job.done:
	case <-timer.C:
	case <-ctx.Done():
	}

	return m.LogsWithResult(jobID, tailLines)
}

func (m *BGManager) Logs(jobID string, tailLines int) (BGJobInfo, string, bool, error) {
	info, _, logs, overflow, err := m.LogsWithResult(jobID, tailLines)
	return info, logs, overflow, err
}

// LogsWithResult returns job info, optional finalized ExecResult (for completed task jobs),
// and redacted trailing logs (for service jobs or running/exited task jobs).
func (m *BGManager) LogsWithResult(jobID string, tailLines int) (BGJobInfo, *ExecResult, string, bool, error) {
	job, err := m.getJob(jobID)
	if err != nil {
		return BGJobInfo{}, nil, "", false, err
	}
	job.mu.Lock()
	job.lastAccessed = time.Now()
	kind := job.kind
	running := job.running
	var finalRes *ExecResult
	if job.finalResult != nil {
		cp := *job.finalResult
		finalRes = &cp
	}
	info := job.infoLocked()
	job.mu.Unlock()

	if tailLines <= 0 {
		tailLines = 200
	}

	limits := m.store.Get().Limits
	capLogBytes := func(text string, alreadyOverflow bool) (string, bool) {
		maxBytes := limits.MaxInlineOutputBytes
		if maxBytes <= 0 {
			maxBytes = 16384
		}
		head := limits.HeadBytes
		if head <= 0 {
			head = 4096
		}
		tail := limits.TailBytes
		if tail <= 0 {
			tail = 12288
		}
		if head+tail > maxBytes {
			head = maxBytes / 4
			tail = maxBytes - head
		}
		out, trunc := truncateHeadTail(text, maxBytes, head, tail)
		return out, alreadyOverflow || trunc
	}

	if kind == BGJobKindService && job.logs != nil {
		raw, overflow := job.logs.TailLines(tailLines)
		capped, ov := capLogBytes(security.RedactSecrets(raw), overflow)
		return info, nil, capped, ov, nil
	}

	if !running && finalRes != nil {
		combined := formatCombinedOutput(finalRes.Stdout, finalRes.Stderr)
		capped, ov := capLogBytes(tailTextLines(combined, tailLines), finalRes.Truncated)
		return info, finalRes, capped, ov, nil
	}

	rawOut := security.RedactSecrets(job.stdoutBuf.String())
	rawErr := security.RedactSecrets(job.stderrBuf.String())
	combined := formatCombinedOutput(rawOut, rawErr)
	overflow := job.stdoutBuf.Dropped() > 0 || job.stderrBuf.Dropped() > 0
	capped, ov := capLogBytes(tailTextLines(combined, tailLines), overflow)
	return info, nil, capped, ov, nil
}

func formatCombinedOutput(stdout, stderr string) string {
	switch {
	case stdout != "" && stderr != "":
		return stdout + "\n--- STDERR ---\n" + stderr
	case stderr != "":
		return stderr
	default:
		return stdout
	}
}

func tailTextLines(text string, n int) string {
	if n <= 0 || text == "" {
		return text
	}
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func (m *BGManager) Status(jobID string) (BGJobInfo, error) {
	job, err := m.getJob(jobID)
	if err != nil {
		return BGJobInfo{}, err
	}
	job.mu.Lock()
	job.lastAccessed = time.Now()
	job.mu.Unlock()
	return job.info(), nil
}

func (m *BGManager) Stop(jobID string) (BGJobInfo, error) {
	job, err := m.getJob(jobID)
	if err != nil {
		return BGJobInfo{}, err
	}
	job.terminate()
	return job.info(), nil
}

func (m *BGManager) List() []BGJobInfo {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]BGJobInfo, 0, len(m.jobs))
	for _, j := range m.jobs {
		j.mu.Lock()
		visible := j.kind == BGJobKindService || j.detached
		var info BGJobInfo
		if visible {
			info = j.infoLocked()
		}
		j.mu.Unlock()
		if visible {
			out = append(out, info)
		}
	}
	return out
}

func (m *BGManager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.running && (j.kind == BGJobKindService || j.detached) {
			n++
		}
		j.mu.Unlock()
	}
	return n
}

// StopAllActive terminates all currently running background jobs while keeping BGManager alive.
func (m *BGManager) StopAllActive() int {
	m.mu.Lock()
	var active []*bgJob
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.running {
			active = append(active, j)
		}
		j.mu.Unlock()
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, j := range active {
		wg.Add(1)
		go func(job *bgJob) {
			defer wg.Done()
			job.terminate()
		}(j)
	}
	wg.Wait()
	return len(active)
}

// ShutdownAll cleanly terminates all managed background process groups.
func (m *BGManager) ShutdownAll() {
	select {
	case <-m.stopCh:
	default:
		close(m.stopCh)
	}

	m.mu.Lock()
	jobs := make([]*bgJob, 0, len(m.jobs))
	for _, j := range m.jobs {
		jobs = append(jobs, j)
	}
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		go func(job *bgJob) {
			defer wg.Done()
			job.terminate()
		}(j)
	}
	wg.Wait()
}

func (m *BGManager) getJob(jobID string) (*bgJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[jobID]
	if !ok {
		return nil, fmt.Errorf("background job %q not found", jobID)
	}
	return j, nil
}

func (m *BGManager) reapLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-ticker.C:
			ttlMin := m.store.Get().Limits.BGIdleTTLMin
			if ttlMin <= 0 {
				ttlMin = 120
			}
			ttl := time.Duration(ttlMin) * time.Minute
			now := time.Now()

			m.mu.Lock()
			var stale []*bgJob
			for _, j := range m.jobs {
				j.mu.Lock()
				if j.kind == BGJobKindService && j.running && now.Sub(j.lastAccessed) > ttl {
					stale = append(stale, j)
				}
				j.mu.Unlock()
			}
			m.pruneExitedLocked(now)
			m.mu.Unlock()

			for _, j := range stale {
				j.terminate()
			}
		}
	}
}

// pruneExitedLocked removes exited jobs older than exitedJobTTL and caps retained exited history.
// Caller must hold m.mu.
func (m *BGManager) pruneExitedLocked(now time.Time) {
	type exitedEntry struct {
		id       string
		exitedAt time.Time
	}
	var exited []exitedEntry
	for id, j := range m.jobs {
		j.mu.Lock()
		running := j.running
		ea := j.exitedAt
		j.mu.Unlock()
		if running {
			continue
		}
		if !ea.IsZero() && now.Sub(ea) > exitedJobTTL {
			delete(m.jobs, id)
			continue
		}
		exited = append(exited, exitedEntry{id: id, exitedAt: ea})
	}
	for len(exited) > maxExitedRetain {
		oldestIdx := 0
		for i := 1; i < len(exited); i++ {
			if exited[i].exitedAt.Before(exited[oldestIdx].exitedAt) {
				oldestIdx = i
			}
		}
		delete(m.jobs, exited[oldestIdx].id)
		exited = append(exited[:oldestIdx], exited[oldestIdx+1:]...)
	}
}

func (j *bgJob) terminate() {
	j.mu.Lock()
	running := j.running
	pid := j.pid
	j.mu.Unlock()

	if !running || pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	select {
	case <-j.done:
		return
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		<-j.done
	}
}

func (j *bgJob) tryMarkDetached() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.running {
		return false
	}
	j.detached = true
	return true
}

func (j *bgJob) finalExecResult() ExecResult {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.finalResult != nil {
		return *j.finalResult
	}
	return ExecResult{TraceID: j.traceID, ExitCode: j.exitCode, TimedOut: j.timedOut}
}

func (j *bgJob) snapshotExecResult(limits config.LimitsConfig) ExecResult {
	rawOut := security.RedactSecrets(j.stdoutBuf.String())
	rawErr := security.RedactSecrets(j.stderrBuf.String())
	outText, outTrunc := truncateHeadTail(rawOut, limits.MaxInlineOutputBytes, limits.HeadBytes, limits.TailBytes)
	errText, errTrunc := truncateHeadTail(rawErr, limits.MaxInlineOutputBytes, limits.HeadBytes, limits.TailBytes)
	return ExecResult{
		TraceID:    j.traceID,
		ExitCode:   0,
		Stdout:     outText,
		Stderr:     errText,
		Truncated:  outTrunc || errTrunc || j.stdoutBuf.Dropped() > 0 || j.stderrBuf.Dropped() > 0,
		DurationMS: time.Since(j.startedAt).Milliseconds(),
	}
}

func (j *bgJob) info() BGJobInfo {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.infoLocked()
}

func (j *bgJob) infoLocked() BGJobInfo {
	argsCopy := make([]string, len(j.args))
	copy(argsCopy, j.args)
	return BGJobInfo{
		JobID:      j.id,
		Kind:       j.kind,
		Lane:       j.lane,
		TraceID:    j.traceID,
		Bin:        j.bin,
		Args:       argsCopy,
		DisplayCmd: j.displayCmd,
		CWD:        j.cwd,
		PID:        j.pid,
		Running:    j.running,
		ExitCode:   j.exitCode,
		TimedOut:   j.timedOut,
		StartedAt:  j.startedAt.Format(time.RFC3339),
		UptimeSec:  int64(time.Since(j.startedAt).Seconds()),
	}
}
