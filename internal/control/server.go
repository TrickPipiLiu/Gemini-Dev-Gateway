package control

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/local/gemini-dev-gateway/internal/security"
)

const (
	maxControlBodyBytes int64 = 64 << 10 // 64 KB
	missingBinsCacheTTL       = 60 * time.Second
)

type StatusResponse struct {
	Version             string             `json:"version,omitempty"`
	ExePath             string             `json:"exe_path,omitempty"`
	BinarySHA256        string             `json:"binary_sha256,omitempty"`
	Mode                config.Mode        `json:"mode"`
	PID                 int                `json:"pid"`
	UptimeSec           int64              `json:"uptime_sec"`
	PolicyPath          string             `json:"policy_path"`
	AuditLogPath        string             `json:"audit_log_path"`
	Workspaces          []string           `json:"workspaces"`
	HardDenyPaths       []string           `json:"hard_deny_paths,omitempty"`
	ExtraPaths          []string           `json:"extra_paths,omitempty"`
	ActiveBGJobs        int                `json:"active_bg_jobs"`
	BGJobs              []runner.BGJobInfo `json:"bg_jobs"`
	RecentEvents        []audit.Event      `json:"recent_events"`
	MCPTotalRequests    int64              `json:"mcp_total_requests"`
	MCPRejectedRequests int64              `json:"mcp_rejected_requests"`
	LastMCPRequestAt    string             `json:"last_mcp_request_at,omitempty"`
	LastMCPRejectReason string             `json:"last_mcp_reject_reason,omitempty"`
	LastReloadError     string             `json:"last_reload_error,omitempty"`
	LastReloadAt        string             `json:"last_reload_at,omitempty"`
	SyncWaitSec         int                `json:"sync_wait_sec"`
	GeminiSyncWaitSec   int                `json:"gemini_sync_wait_sec"`
	MaxDetachedTasks    int                `json:"max_detached_tasks"`
	MaxTimeoutSec       int                `json:"max_timeout_sec"`
	MissingBins         []string           `json:"missing_bins,omitempty"`
}

type LimitsMutationRequest struct {
	GeminiSyncWaitSec int `json:"gemini_sync_wait_sec"`
	MaxDetachedTasks  int `json:"max_detached_tasks"`
}

type LimitsResponse struct {
	SyncWaitSec       int `json:"sync_wait_sec"`
	GeminiSyncWaitSec int `json:"gemini_sync_wait_sec"`
	MaxDetachedTasks  int `json:"max_detached_tasks"`
	MaxTimeoutSec     int `json:"max_timeout_sec"`
}

type ModeRequest struct {
	Mode config.Mode `json:"mode"`
}

type ModeResponse struct {
	Mode         config.Mode `json:"mode"`
	Persisted    bool        `json:"persisted"`
	PersistError string      `json:"persist_error,omitempty"`
}

type StopJobRequest struct {
	JobID string `json:"job_id"`
}

type WorkspaceMutationRequest struct {
	Action string `json:"action"` // "add" | "remove"
	Path   string `json:"path"`
}

type WorkspaceMutationResponse struct {
	Workspaces []string `json:"workspaces"`
}

type BGLogsResponse struct {
	Job      runner.BGJobInfo `json:"job"`
	Logs     string           `json:"logs"`
	Overflow bool             `json:"overflow"`
}

type KillAllResponse struct {
	Mode         config.Mode `json:"mode"`
	StoppedJobs  int         `json:"stopped_jobs"`
	Persisted    bool        `json:"persisted"`
	PersistError string      `json:"persist_error,omitempty"`
}

type ProfilesResponse struct {
	Profiles []config.ProfileStatus `json:"profiles"`
}

type ProfileMutationRequest struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

type AuditQueryResponse struct {
	Events []audit.Event `json:"events"`
	Total  int           `json:"total"`
}

// Server exposes a local-only Unix Domain Socket (0600) control plane for the macOS MenuBar companion.
type Server struct {
	sockPath     string
	version      string
	exePath      string
	binarySHA256 string
	startedAt    time.Time
	store        *config.Store
	eval         *policy.Evaluator
	bg           *runner.BGManager
	aud          *audit.Logger
	mcpStats         *security.MCPStats
	httpSrv          *http.Server
	listener         net.Listener
	binsCacheMu      sync.RWMutex
	binsCacheGen     uint64
	binsCacheAt      time.Time
	binsCacheMissing []string
}

func NewServer(sockPath string, store *config.Store, eval *policy.Evaluator, bg *runner.BGManager, aud *audit.Logger) *Server {
	exePath, binHash := selfBinaryFingerprint()
	s := &Server{
		sockPath:     config.ExpandHome(sockPath),
		version:      "dev",
		exePath:      exePath,
		binarySHA256: binHash,
		startedAt:    time.Now(),
		store:        store,
		eval:         eval,
		bg:           bg,
		aud:          aud,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v1/status", s.handleStatus)
	mux.HandleFunc("/v1/mode", s.handleMode)
	mux.HandleFunc("/v1/workspaces", s.handleWorkspaces)
	mux.HandleFunc("/v1/profiles", s.handleProfiles)
	mux.HandleFunc("/v1/limits", s.handleLimits)
	mux.HandleFunc("/v1/audit", s.handleAudit)
	mux.HandleFunc("/v1/bg/stop", s.handleStopJob)
	mux.HandleFunc("/v1/bg/logs", s.handleBGLogs)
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

func (s *Server) SetVersion(v string) {
	if v != "" {
		s.version = v
	}
}

func (s *Server) SetMCPStats(stats *security.MCPStats) {
	s.mcpStats = stats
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
	snap := s.mcpStats.Snapshot()
	lastReq := ""
	if !snap.LastRequestAt.IsZero() {
		lastReq = snap.LastRequestAt.UTC().Format(time.RFC3339)
	}
	reloadErr, reloadAt := s.store.LastReloadStatus()
	lastReloadAt := ""
	if !reloadAt.IsZero() {
		lastReloadAt = reloadAt.UTC().Format(time.RFC3339)
	}
	resp := StatusResponse{
		Version:             s.version,
		ExePath:             s.exePath,
		BinarySHA256:        s.binarySHA256,
		Mode:                p.Mode,
		PID:                 os.Getpid(),
		UptimeSec:           int64(time.Since(s.startedAt).Seconds()),
		PolicyPath:          s.store.Path(),
		AuditLogPath:        s.aud.Path(),
		Workspaces:          s.eval.PathGuard().Workspaces(),
		HardDenyPaths:       p.HardDenyPaths,
		ExtraPaths:          p.ExtraPaths,
		ActiveBGJobs:        s.bg.ActiveCount(),
		BGJobs:              s.bg.List(),
		RecentEvents:        s.aud.RecentEvents(15),
		MCPTotalRequests:    snap.TotalRequests,
		MCPRejectedRequests: snap.RejectedRequests,
		LastMCPRequestAt:    lastReq,
		LastMCPRejectReason: snap.LastRejectReason,
		LastReloadError:     reloadErr,
		LastReloadAt:        lastReloadAt,
		SyncWaitSec:         p.Limits.SyncWaitSec,
		GeminiSyncWaitSec:   p.Limits.EffectiveSyncWaitSec("gemini-mac"),
		MaxDetachedTasks:    p.Limits.MaxDetachedTasks,
		MaxTimeoutSec:       p.Limits.MaxTimeoutSec,
		MissingBins:         s.getMissingBins(),
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) getMissingBins() []string {
	gen := s.store.Generation()
	now := time.Now()
	s.binsCacheMu.RLock()
	if s.binsCacheGen == gen && !s.binsCacheAt.IsZero() && now.Sub(s.binsCacheAt) < missingBinsCacheTTL {
		out := make([]string, len(s.binsCacheMissing))
		copy(out, s.binsCacheMissing)
		s.binsCacheMu.RUnlock()
		return out
	}
	s.binsCacheMu.RUnlock()

	s.binsCacheMu.Lock()
	defer s.binsCacheMu.Unlock()
	gen = s.store.Generation()
	now = time.Now()
	if s.binsCacheGen != gen || s.binsCacheAt.IsZero() || now.Sub(s.binsCacheAt) >= missingBinsCacheTTL {
		p := s.store.Get()
		missingSet := make(map[string]struct{})
		for _, b := range runner.FindMissingAllowlistedBins(p) {
			missingSet[b] = struct{}{}
		}
		for _, prof := range config.BuiltinProfiles() {
			var disabledBins []string
			for b := range prof.Binaries {
				if p == nil {
					disabledBins = append(disabledBins, b)
					continue
				}
				if _, enabled := p.Binaries.AutoAllow[b]; !enabled {
					disabledBins = append(disabledBins, b)
				}
			}
			for _, b := range runner.FindMissingBinsForCandidates(p, disabledBins, prof.ExtraPaths) {
				missingSet[b] = struct{}{}
			}
		}
		missing := make([]string, 0, len(missingSet))
		for b := range missingSet {
			missing = append(missing, b)
		}
		slices.Sort(missing)
		s.binsCacheMissing = missing
		s.binsCacheGen = gen
		s.binsCacheAt = now
	}
	out := make([]string, len(s.binsCacheMissing))
	copy(out, s.binsCacheMissing)
	return out
}

func (s *Server) handleLimits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBodyBytes)
	var req LimitsMutationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	updated, err := s.store.UpdateTaskLimits(req.GeminiSyncWaitSec, req.MaxDetachedTasks)
	if err != nil {
		if errors.Is(err, config.ErrInvalidLimits) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	s.aud.Log(audit.Event{
		Tool:     "control.limits",
		Lane:     "CONTROL",
		Command:  fmt.Sprintf("gemini-mac=%ds max_detached_tasks=%d", updated.EffectiveSyncWaitSec("gemini-mac"), updated.MaxDetachedTasks),
		Decision: "AUTO_ALLOW",
		RuleID:   "control.limits.update",
	})
	log.Printf("[control] limits updated: gemini-mac=%ds max_detached_tasks=%d", updated.EffectiveSyncWaitSec("gemini-mac"), updated.MaxDetachedTasks)
	writeJSON(w, http.StatusOK, LimitsResponse{
		SyncWaitSec:       updated.SyncWaitSec,
		GeminiSyncWaitSec: updated.EffectiveSyncWaitSec("gemini-mac"),
		MaxDetachedTasks:  updated.MaxDetachedTasks,
		MaxTimeoutSec:     updated.MaxTimeoutSec,
	})
}

func (s *Server) handleMode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBodyBytes)
	var req ModeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	switch req.Mode {
	case config.ModeTurbo, config.ModeAutoDev, config.ModeReviewAll, config.ModeReadOnly:
	default:
		http.Error(w, fmt.Sprintf("invalid mode %q (expected TURBO, AUTO_DEV, REVIEW_ALL, or READ_ONLY)", req.Mode), http.StatusBadRequest)
		return
	}
	persisted := s.store.Path() != ""
	persistErr := ""
	if err := s.store.UpdateMode(req.Mode); err != nil {
		persisted = false
		persistErr = err.Error()
		log.Printf("[control] mode switched to %s in memory but persist failed: %v", req.Mode, err)
	}
	s.aud.Log(audit.Event{
		Tool:     "control.mode",
		Lane:     "CONTROL",
		Command:  string(req.Mode),
		Decision: "AUTO_ALLOW",
		RuleID:   "control.set_mode",
		Error:    persistErr,
	})
	log.Printf("[control] mode switched to %s (persisted=%v)", req.Mode, persisted)
	writeJSON(w, http.StatusOK, ModeResponse{Mode: req.Mode, Persisted: persisted, PersistError: persistErr})
}

func (s *Server) handleStopJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBodyBytes)
	var req StopJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.JobID == "" {
		http.Error(w, "invalid job_id", http.StatusBadRequest)
		return
	}
	info, err := s.bg.Stop(req.JobID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	s.aud.Log(audit.Event{
		Tool:     "control.bg_stop",
		Lane:     "CONTROL",
		Command:  req.JobID,
		Decision: "AUTO_ALLOW",
		RuleID:   "control.bg_stop",
	})
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleBGLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	jobID := strings.TrimSpace(r.URL.Query().Get("job_id"))
	if jobID == "" {
		http.Error(w, "missing job_id", http.StatusBadRequest)
		return
	}
	tail := 20
	if rawTail := strings.TrimSpace(r.URL.Query().Get("tail")); rawTail != "" {
		if n, err := strconv.Atoi(rawTail); err == nil && n > 0 && n <= 200 {
			tail = n
		}
	}
	info, logs, overflow, err := s.bg.Logs(jobID, tail)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, BGLogsResponse{
		Job:      info,
		Logs:     logs,
		Overflow: overflow,
	})
}

func (s *Server) handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxControlBodyBytes)
	var req WorkspaceMutationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json body", http.StatusBadRequest)
		return
	}
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	req.Path = strings.TrimSpace(req.Path)
	if (req.Action != "add" && req.Action != "remove") || req.Path == "" {
		http.Error(w, "action (add|remove) and path are required", http.StatusBadRequest)
		return
	}

	target := req.Path
	if req.Action == "add" {
		canon, err := security.CanonicalizePath(req.Path, "")
		if err != nil {
			http.Error(w, fmt.Sprintf("invalid directory path: %v", err), http.StatusBadRequest)
			return
		}
		if err := validateSafeWorkspaceCandidate(canon, s.eval.PathGuard()); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		target = canon
	}

	updated, err := s.store.UpdateWorkspaces(req.Action, target)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.aud.Log(audit.Event{
		Tool:     "control.workspaces",
		Lane:     "CONTROL",
		Command:  req.Action + " " + target,
		Decision: "AUTO_ALLOW",
		RuleID:   "control.workspaces." + req.Action,
	})
	log.Printf("[control] workspace %s %s (total=%d)", req.Action, target, len(updated))
	writeJSON(w, http.StatusOK, WorkspaceMutationResponse{Workspaces: s.eval.PathGuard().Workspaces()})
}

func validateSafeWorkspaceCandidate(canon string, pg *security.PathGuard) error {
	info, err := os.Stat(canon)
	if err != nil {
		return fmt.Errorf("workspace directory does not exist: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("workspace path %q must be a directory", canon)
	}
	if canon == "/" {
		return fmt.Errorf("refusing to add filesystem root '/' as workspace")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		homeCanon, _ := security.CanonicalizePath(home, "")
		if canon == filepath.Clean(home) || (homeCanon != "" && canon == homeCanon) {
			return fmt.Errorf("refusing to add home directory (~) as workspace; choose a specific project folder")
		}
	}
	forbiddenRoots := []string{
		"/System", "/Library", "/etc", "/private/etc", "/var", "/private/var", "/usr", "/bin", "/sbin",
	}
	for _, root := range forbiddenRoots {
		if canon == root || strings.HasPrefix(canon, root+"/") {
			return fmt.Errorf("refusing to add system directory %q as workspace", canon)
		}
	}
	if denied, pat := pg.IsHardDenied(canon, ""); denied {
		return fmt.Errorf("refusing to add hard-denied directory %q (%s) as workspace", canon, pat)
	}
	return nil
}

func (s *Server) handleKillAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Always lock memory and stop active jobs first so Kill Switch never fails due to disk I/O.
	_ = s.store.SetMode(config.ModeReadOnly)
	stopped := s.bg.StopAllActive()
	persisted := s.store.Path() != ""
	persistErr := ""
	if err := s.store.UpdateMode(config.ModeReadOnly); err != nil {
		persisted = false
		persistErr = err.Error()
		log.Printf("[control] KILL SWITCH persist failed (memory remains READ_ONLY): %v", err)
	}
	s.aud.Log(audit.Event{
		Tool:      "control.kill_all",
		Lane:      "CONTROL",
		Command:   fmt.Sprintf("stopped=%d mode=READ_ONLY", stopped),
		Decision:  "AUTO_ALLOW",
		RiskLevel: "HIGH",
		RuleID:    "control.kill_switch",
		Error:     persistErr,
	})
	log.Printf("[control] KILL SWITCH activated: mode=READ_ONLY, stopped_bg_jobs=%d, persisted=%v", stopped, persisted)
	writeJSON(w, http.StatusOK, KillAllResponse{
		Mode:         config.ModeReadOnly,
		StoppedJobs:  stopped,
		Persisted:    persisted,
		PersistError: persistErr,
	})
}

func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, ProfilesResponse{Profiles: s.store.ListProfiles()})
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, maxControlBodyBytes)
		var req ProfileMutationRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json body", http.StatusBadRequest)
			return
		}
		req.ID = strings.TrimSpace(req.ID)
		if req.ID == "" {
			http.Error(w, "profile id is required", http.StatusBadRequest)
			return
		}
		updated, err := s.store.SetProfileEnabled(req.ID, req.Enabled)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		state := "disable"
		if req.Enabled {
			state = "enable"
		}
		s.aud.Log(audit.Event{
			Tool:     "control.profiles",
			Lane:     "CONTROL",
			Command:  state + " " + req.ID,
			Decision: "AUTO_ALLOW",
			RuleID:   "control.profiles." + state,
		})
		log.Printf("[control] stack profile %s %s", req.ID, state)
		writeJSON(w, http.StatusOK, ProfilesResponse{Profiles: updated})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	limit := 200
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	decision := r.URL.Query().Get("decision")
	client := r.URL.Query().Get("client")
	q := r.URL.Query().Get("q")
	events := s.aud.QueryEvents(limit, decision, client, q)
	writeJSON(w, http.StatusOK, AuditQueryResponse{Events: events, Total: len(events)})
}

// writeJSON marshals upfront and sets explicit Content-Length so HTTP/1.1 clients never hit chunked framing.
func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "marshal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func selfBinaryFingerprint() (string, string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	f, err := os.Open(exe)
	if err != nil {
		return exe, ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return exe, ""
	}
	return exe, hex.EncodeToString(h.Sum(nil))
}
