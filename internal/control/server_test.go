package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/control"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/local/gemini-dev-gateway/internal/security"
)

func unixHTTPClient(sockPath string) *http.Client {
	return &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", sockPath)
			},
		},
	}
}

func TestControlServerModeAndKillSwitch(t *testing.T) {
	dir := t.TempDir()
	// macOS sockaddr_un.sun_path is limited to 104 bytes; use a short /tmp path for the unix socket.
	sockDir, err := os.MkdirTemp("/tmp", "gdg-ctrl-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "gdg.sock")

	p, err := config.Parse([]byte("version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + dir + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	store := config.NewStaticStore(p)
	eval := policy.NewEvaluator(store)
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()
	aud, err := audit.NewLogger(dir, 5, 2)
	if err != nil {
		t.Fatal(err)
	}

	stats := security.NewMCPStats()
	stats.RecordRejected("origin_rejected")
	stats.RecordAllowed()
	srv := control.NewServer(sockPath, store, eval, bg, aud)
	srv.SetMCPStats(stats)
	if err := srv.Start(); err != nil {
		t.Fatalf("start control server: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	// Verify 0600 permissions on unix socket.
	info, err := os.Stat(sockPath)
	if err != nil {
		t.Fatalf("stat socket: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected socket perm 0600, got %o", perm)
	}

	client := unixHTTPClient(sockPath)

	// 1. GET /v1/status
	resp, err := client.Get("http://unix/v1/status")
	if err != nil {
		t.Fatalf("GET /v1/status: %v", err)
	}
	var st control.StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if st.Mode != config.ModeAutoDev {
		t.Fatalf("expected AUTO_DEV, got %s", st.Mode)
	}
	if st.MCPTotalRequests != 2 || st.MCPRejectedRequests != 1 || st.LastMCPRejectReason != "origin_rejected" || st.LastMCPRequestAt == "" {
		t.Fatalf("unexpected MCP ingress stats in /v1/status: %+v", st)
	}

	// 2. POST /v1/mode -> REVIEW_ALL
	resp, err = client.Post("http://unix/v1/mode", "application/json", bytes.NewBufferString(`{"mode":"REVIEW_ALL"}`))
	if err != nil {
		t.Fatalf("POST /v1/mode: %v", err)
	}
	resp.Body.Close()
	if store.Get().Mode != config.ModeReviewAll {
		t.Fatalf("expected REVIEW_ALL after switch, got %s", store.Get().Mode)
	}

	// 3. Start a background job and hit POST /v1/kill-all
	if _, err := bg.Start("sleep", []string{"30"}, dir); err != nil {
		t.Fatalf("bg.Start: %v", err)
	}
	resp, err = client.Post("http://unix/v1/kill-all", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /v1/kill-all: %v", err)
	}
	var kr control.KillAllResponse
	if err := json.NewDecoder(resp.Body).Decode(&kr); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if kr.Mode != config.ModeReadOnly || kr.StoppedJobs != 1 {
		t.Fatalf("unexpected kill-all response: %+v", kr)
	}
	if store.Get().Mode != config.ModeReadOnly || bg.ActiveCount() != 0 {
		t.Fatalf("expected READ_ONLY and 0 active jobs after kill-all")
	}
}
