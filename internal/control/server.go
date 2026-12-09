package control

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

type StatusResponse struct {
	Mode         config.Mode        `json:"mode"`
	PID          int                `json:"pid"`
	UptimeSec    int64              `json:"uptime_sec"`
	PolicyPath   string             `json:"policy_path"`
	AuditLogPath string             `json:"audit_log_path"`
	Workspaces   []string           `json:"workspaces"`
	ActiveBGJobs int                `json:"active_bg_jobs"`
	BGJobs       []runner.BGJobInfo `json:"bg_jobs"`
	RecentEvents []audit.Event      `json:"recent_events"`
}

type ModeRequest struct {
	Mode config.Mode `json:"mode"`
}

type ModeResponse struct {
	Mode config.Mode `json:"mode"`
}

type KillAllResponse struct {
	Mode        config.Mode `json:"mode"`
	StoppedJobs int         `json:"stopped_jobs"`
}

// Server exposes a local-only Unix Domain Socket (0600) control plane for the macOS MenuBar companion.
type Server struct {
	sockPath  string
	startedAt time.Time
	store     *config.Store
	eval      *policy.Evaluator
	bg        *runner.BGManager
	aud       *audit.Logger
	httpSrv   *http.Server
	listener  net.Listener
}

func NewServer(sockPath string, store *config.Store, eval *policy.Evaluator, bg *runner.BGManager, aud *audit.Logger) *Server {
	s := &Server{
		sockPath:  config.ExpandHome(sockPath),
		startedAt: time.Now(),
		store:     store,
		eval:      eval,
		bg:        bg,
		aud:       aud,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/status", s.handleStatus)
	mux.HandleFunc("/v1/mode", s.handleMode)
	mux.HandleFunc("/v1/kill-all", s.handleKillAll)

	s.httpSrv = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s
}

func (s *Server) Start() error {
	if s.sockPath == "" {
		return nil
	}
	dir := filepath.Dir(s.sockPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create control socket dir %s: %w", dir, err)
	}
	_ = os.Remove(s.sockPath)

	ln, err := net.Listen("unix", s.sockPath)
	if err != nil {
		return fmt.Errorf("listen unix socket %s: %w", s.sockPath, err)
	}
	if err := os.Chmod(s.sockPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(s.sockPath)
		return fmt.Errorf("chmod control socket %s: %w", s.sockPath, err)
	}
	s.listener = ln

	go func() {
		if err := s.httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("[control] unix server error: %v", err)
		}
	}()
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.listener == nil {
		return nil
	}
	err := s.httpSrv.Shutdown(ctx)
	_ = os.Remove(s.sockPath)
	return err
}

func (s *Server) SockPath() string {
	return s.sockPath
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	p := s.store.Get()
	resp := StatusResponse{
		Mode:         p.Mode,
		PID:          os.Getpid(),
		UptimeSec:    int64(time.Since(s.startedAt).Seconds()),
		PolicyPath:   s.store.Path(),
		AuditLogPath: s.aud.Path(),
		Workspaces:   s.eval.PathGuard().Workspaces(),
		ActiveBGJobs: s.bg.ActiveCount(),
		BGJobs:       s.bg.List(),
		RecentEvents: s.aud.RecentEvents(15),
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req ModeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	if err := s.store.SetMode(req.Mode); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.aud.Log(audit.Event{
		Tool:     "control.mode",
		Lane:     "CONTROL",
		Command:  string(req.Mode),
		Decision: "AUTO_ALLOW",
		RuleID:   "control.set_mode",
	})
	log.Printf("[control] mode switched to %s", req.Mode)
	writeJSON(w, http.StatusOK, ModeResponse{Mode: req.Mode})
}

func (s *Server) handleKillAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	_ = s.store.SetMode(config.ModeReadOnly)
	stopped := s.bg.StopAllActive()
	s.aud.Log(audit.Event{
		Tool:      "control.kill_all",
		Lane:      "CONTROL",
		Command:   fmt.Sprintf("stopped=%d mode=READ_ONLY", stopped),
		Decision:  "AUTO_ALLOW",
		RiskLevel: "HIGH",
		RuleID:    "control.kill_switch",
	})
	log.Printf("[control] KILL SWITCH activated: mode=READ_ONLY, stopped_bg_jobs=%d", stopped)
	writeJSON(w, http.StatusOK, KillAllResponse{
		Mode:        config.ModeReadOnly,
		StoppedJobs: stopped,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
