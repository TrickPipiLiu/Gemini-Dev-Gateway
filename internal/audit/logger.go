package audit

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/local/gemini-dev-gateway/internal/security"
)

type Event struct {
	Seq        uint64   `json:"seq"`
	Timestamp  string   `json:"timestamp"`
	TraceID    string   `json:"trace_id"`
	Client     string   `json:"client,omitempty"`
	Tool       string   `json:"tool"`
	Lane       string   `json:"lane"`
	Command    string   `json:"command,omitempty"`
	Args       []string `json:"args,omitempty"`
	CWD        string   `json:"cwd,omitempty"`
	Decision   string   `json:"decision"`
	RuleID     string   `json:"rule_id,omitempty"`
	RiskLevel  string   `json:"risk_level,omitempty"`
	Reason     string   `json:"reason,omitempty"`
	ExitCode   int      `json:"exit_code"`
	DurationMS int64    `json:"duration_ms"`
	Error      string   `json:"error,omitempty"`
	Truncated  bool     `json:"truncated,omitempty"`
	SpillLog   string   `json:"spill_log,omitempty"`
}

type Logger struct {
	mu            sync.Mutex
	seq           uint64
	path          string
	maxBytes      int64
	maxBackups    int
	recentBlocked []Event
	recentAll     []Event
}

func NewLogger(stateDir string, maxSizeMB, maxBackups int) (*Logger, error) {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir %s: %w", stateDir, err)
	}
	if maxSizeMB <= 0 {
		maxSizeMB = 20
	}
	if maxBackups <= 0 {
		maxBackups = 5
	}
	return &Logger{
		path:       filepath.Join(stateDir, "audit.jsonl"),
		maxBytes:   int64(maxSizeMB) * 1024 * 1024,
		maxBackups: maxBackups,
	}, nil
}

func (l *Logger) Log(ev Event) {
	if ev.Timestamp == "" {
		ev.Timestamp = time.Now().Format(time.RFC3339)
	}
	// Redact secrets before storing in memory or persisting to audit.jsonl.
	ev.Command = security.RedactSecrets(ev.Command)
	ev.Reason = security.RedactSecrets(ev.Reason)
	ev.Error = security.RedactSecrets(ev.Error)
	if len(ev.Args) > 0 {
		redactedArgs := make([]string, len(ev.Args))
		for i, a := range ev.Args {
			redactedArgs[i] = security.RedactSecrets(a)
		}
		ev.Args = redactedArgs
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.seq++
	ev.Seq = l.seq

	l.recentAll = append(l.recentAll, ev)
	if len(l.recentAll) > 200 {
		l.recentAll = l.recentAll[len(l.recentAll)-200:]
	}

	if ev.Decision != "AUTO_ALLOW" {
		l.recentBlocked = append(l.recentBlocked, ev)
		if len(l.recentBlocked) > 10 {
			l.recentBlocked = l.recentBlocked[len(l.recentBlocked)-10:]
		}
	}

	if l.path == "" {
		return
	}
	l.rotateIfNeeded()

	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("[audit] open %s failed: %v", l.path, err)
		return
	}
	defer f.Close()

	data, err := json.Marshal(ev)
	if err != nil {
		log.Printf("[audit] marshal event failed: %v", err)
		return
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		log.Printf("[audit] write %s failed: %v", l.path, err)
	}
}

func (l *Logger) RecentBlocked(limit int) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()

	if limit <= 0 || limit > len(l.recentBlocked) {
		limit = len(l.recentBlocked)
	}
	start := len(l.recentBlocked) - limit
	out := make([]Event, limit)
	copy(out, l.recentBlocked[start:])
	return out
}

func (l *Logger) RecentEvents(limit int) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()

	if limit <= 0 || limit > len(l.recentAll) {
		limit = len(l.recentAll)
	}
	start := len(l.recentAll) - limit
	out := make([]Event, limit)
	copy(out, l.recentAll[start:])
	return out
}

// QueryEvents filters the in-memory audit buffer (up to 200 recent events) and returns matching
// events ordered newest-first.
func (l *Logger) QueryEvents(limit int, decision, client, query string) []Event {
	l.mu.Lock()
	defer l.mu.Unlock()

	if limit <= 0 || limit > 200 {
		limit = 200
	}
	dec := strings.ToLower(strings.TrimSpace(decision))
	cli := strings.ToLower(strings.TrimSpace(client))
	q := strings.ToLower(strings.TrimSpace(query))

	out := make([]Event, 0, min(limit, len(l.recentAll)))
	for i := len(l.recentAll) - 1; i >= 0 && len(out) < limit; i-- {
		ev := l.recentAll[i]
		if dec != "" && dec != "all" {
			if dec == "alerts" {
				if ev.Decision == "AUTO_ALLOW" {
					continue
				}
			} else if strings.ToLower(ev.Decision) != dec {
				continue
			}
		}
		if cli != "" && strings.ToLower(ev.Client) != cli {
			continue
		}
		if q != "" && !eventMatchesQuery(ev, q) {
			continue
		}
		out = append(out, ev)
	}
	return out
}

func eventMatchesQuery(ev Event, q string) bool {
	if strings.Contains(strings.ToLower(ev.Tool), q) ||
		strings.Contains(strings.ToLower(ev.Command), q) ||
		strings.Contains(strings.ToLower(ev.CWD), q) ||
		strings.Contains(strings.ToLower(ev.RuleID), q) ||
		strings.Contains(strings.ToLower(ev.Reason), q) ||
		strings.Contains(strings.ToLower(ev.Error), q) ||
		strings.Contains(strings.ToLower(ev.Client), q) {
		return true
	}
	for _, a := range ev.Args {
		if strings.Contains(strings.ToLower(a), q) {
			return true
		}
	}
	return false
}

func (l *Logger) Path() string {
	return l.path
}

func (l *Logger) rotateIfNeeded() {
	info, err := os.Stat(l.path)
	if err != nil || info.Size() < l.maxBytes {
		return
	}
	for i := l.maxBackups - 1; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", l.path, i)
		dst := fmt.Sprintf("%s.%d", l.path, i+1)
		_ = os.Rename(src, dst)
	}
	_ = os.Rename(l.path, l.path+".1")
}
