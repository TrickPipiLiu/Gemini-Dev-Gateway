package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/control"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestControlServerPersistsModeAndKillSwitchAndExposesReloadError(t *testing.T) {
	dir := t.TempDir()
	policyFile := filepath.Join(dir, "policy.yaml")
	initial := "version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + dir + "\n"
	if err := os.WriteFile(policyFile, []byte(initial), 0o600); err != nil {
		t.Fatalf("write policy: %v", err)
	}

	store, err := config.NewStore(policyFile)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	done := make(chan struct{})
	defer close(done)
	if err := store.Watch(done); err != nil {
		t.Fatalf("Watch: %v", err)
	}

	sockDir, err := os.MkdirTemp("/tmp", "gdg-ctrl-w1-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "gdg.sock")

	eval := policy.NewEvaluator(store)
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()
	aud, err := audit.NewLogger(dir, 5, 2)
	if err != nil {
		t.Fatal(err)
	}

	srv := control.NewServer(sockPath, store, eval, bg, aud)
	if err := srv.Start(); err != nil {
		t.Fatalf("start control server: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	client := unixHTTPClient(sockPath)

	// 1. POST /v1/mode -> REVIEW_ALL should persist to policy.yaml.
	resp, err := client.Post("http://unix/v1/mode", "application/json", bytes.NewBufferString(`{"mode":"REVIEW_ALL"}`))
	if err != nil {
		t.Fatalf("POST /v1/mode: %v", err)
	}
	var mr control.ModeResponse
	if err := json.NewDecoder(resp.Body).Decode(&mr); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if mr.Mode != config.ModeReviewAll || !mr.Persisted || mr.PersistError != "" {
		t.Fatalf("expected persisted REVIEW_ALL response, got %+v", mr)
	}

	reloaded, err := config.NewStore(policyFile)
	if err != nil {
		t.Fatalf("reload policy after /v1/mode: %v", err)
	}
	if reloaded.Get().Mode != config.ModeReviewAll {
		t.Fatalf("expected REVIEW_ALL persisted on disk, got %s", reloaded.Get().Mode)
	}

	// 1b. POST /v1/mode -> TURBO should persist to policy.yaml and be overridden by Kill Switch.
	resp, err = client.Post("http://unix/v1/mode", "application/json", bytes.NewBufferString(`{"mode":"TURBO"}`))
	if err != nil {
		t.Fatalf("POST /v1/mode (TURBO): %v", err)
	}
	var tr control.ModeResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if tr.Mode != config.ModeTurbo || !tr.Persisted || tr.PersistError != "" {
		t.Fatalf("expected persisted TURBO response, got %+v", tr)
	}
	reloadedTurbo, err := config.NewStore(policyFile)
	if err != nil {
		t.Fatalf("reload policy after TURBO: %v", err)
	}
	if reloadedTurbo.Get().Mode != config.ModeTurbo {
		t.Fatalf("expected TURBO persisted on disk, got %s", reloadedTurbo.Get().Mode)
	}

	// 2. POST /v1/kill-all should persist READ_ONLY to policy.yaml.
	resp, err = client.Post("http://unix/v1/kill-all", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /v1/kill-all: %v", err)
	}
	var kr control.KillAllResponse
	if err := json.NewDecoder(resp.Body).Decode(&kr); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if kr.Mode != config.ModeReadOnly || !kr.Persisted || kr.PersistError != "" {
		t.Fatalf("expected persisted READ_ONLY kill-all response, got %+v", kr)
	}
	reloaded2, err := config.NewStore(policyFile)
	if err != nil {
		t.Fatalf("reload policy after /v1/kill-all: %v", err)
	}
	if reloaded2.Get().Mode != config.ModeReadOnly {
		t.Fatalf("expected READ_ONLY persisted on disk, got %s", reloaded2.Get().Mode)
	}

	// 3. Corrupt policy.yaml and verify GET /v1/status surfaces last_reload_error & last_reload_at.
	if err := os.WriteFile(policyFile, []byte("mode: BROKEN\n"), 0o600); err != nil {
		t.Fatalf("write invalid policy: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var st control.StatusResponse
	for time.Now().Before(deadline) {
		r, err := client.Get("http://unix/v1/status")
		if err != nil {
			t.Fatalf("GET /v1/status: %v", err)
		}
		_ = json.NewDecoder(r.Body).Decode(&st)
		r.Body.Close()
		if st.LastReloadError != "" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if st.LastReloadError == "" || st.LastReloadAt == "" {
		t.Fatalf("expected /v1/status to expose last_reload_error and last_reload_at, got %+v", st)
	}
}
