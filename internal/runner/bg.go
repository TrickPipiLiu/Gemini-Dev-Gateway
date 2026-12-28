package runner

import (
	"errors"
	"fmt"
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

type BGJobInfo struct {
	JobID     string   `json:"job_id"`
	Bin       string   `json:"bin"`
	Args      []string `json:"args,omitempty"`
	CWD       string   `json:"cwd"`
	PID       int      `json:"pid"`
	Running   bool     `json:"running"`
	ExitCode  int      `json:"exit_code"`
	StartedAt string   `json:"started_at"`
	UptimeSec int64    `json:"uptime_sec"`
}

type bgJob struct {
	id           string
	bin          string
	args         []string
	cwd          string
	cmd          *exec.Cmd
	pid          int
	startedAt    time.Time
	exitedAt     time.Time
	lastAccessed time.Time
	logs         *RingBuffer
	mu           sync.Mutex
	running      bool
	exitCode     int
	done         chan struct{}
}

const (
	exitedJobTTL    = 30 * time.Minute
	maxExitedRetain = 20
)

type BGManager struct {
	store   *config.Store
	mu      sync.Mutex
	jobs    map[string]*bgJob
	pending int
	stopCh  chan struct{}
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

func (m *BGManager) Start(bin string, args []string, cwd string) (BGJobInfo, error) {
	p := m.store.Get()

	m.mu.Lock()
	activeCount := 0
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.running {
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

	rb := NewRingBuffer(p.Limits.MaxBGLogBytes)
	env := buildEnv(p)
	cmd := exec.Command(resolveExecutable(bin, cwd, env), args...)
	cmd.Dir = cwd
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
	id := "bg-" + newTraceID()
	job := &bgJob{
		id:           id,
		bin:          bin,
		args:         args,
		cwd:          cwd,
		cmd:          cmd,
		pid:          cmd.Process.Pid,
		startedAt:    now,
		lastAccessed: now,
		logs:         rb,
		running:      true,
		done:         make(chan struct{}),
	}

	m.mu.Lock()
	m.pending--
	m.jobs[id] = job
	m.pruneExitedLocked(time.Now())
	m.mu.Unlock()

	go func() {
		err := cmd.Wait()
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
		job.exitedAt = time.Now()
		job.mu.Unlock()
		close(job.done)
	}()

	return job.info(), nil
}

func (m *BGManager) Logs(jobID string, tailLines int) (BGJobInfo, string, bool, error) {
	job, err := m.getJob(jobID)
	if err != nil {
		return BGJobInfo{}, "", false, err
	}
	job.mu.Lock()
	job.lastAccessed = time.Now()
	job.mu.Unlock()

	if tailLines <= 0 {
		tailLines = 200
	}
	raw, overflow := job.logs.TailLines(tailLines)
	return job.info(), security.RedactSecrets(raw), overflow, nil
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
		out = append(out, j.info())
	}
	return out
}

func (m *BGManager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, j := range m.jobs {
		j.mu.Lock()
		if j.running {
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
				if j.running && now.Sub(j.lastAccessed) > ttl {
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

func (j *bgJob) info() BGJobInfo {
	j.mu.Lock()
	defer j.mu.Unlock()
	return BGJobInfo{
		JobID:     j.id,
		Bin:       j.bin,
		Args:      j.args,
		CWD:       j.cwd,
		PID:       j.pid,
		Running:   j.running,
		ExitCode:  j.exitCode,
		StartedAt: j.startedAt.Format(time.RFC3339),
		UptimeSec: int64(time.Since(j.startedAt).Seconds()),
	}
}
