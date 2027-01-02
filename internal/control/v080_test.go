package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/control"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestControlStatusRedactsDetachedTaskAndKillSwitchClearsBothPools(t *testing.T) {
	dir := t.TempDir()
	sockDir, err := os.MkdirTemp("/tmp", "gdg-v080-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "gdg.sock")

	p, err := config.Parse([]byte("version: 1\nmode: TURBO\nworkspaces:\n  - " + dir + "\nenv_passthrough: [PATH, HOME]\n"))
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

	srv := control.NewServer(sockPath, store, eval, bg, aud)
	if err := srv.Start(); err != nil {
		t.Fatalf("start control server: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	// Start 1 long-lived service + 1 detached task containing secret tokens in its script.
	if _, err := bg.Start("sleep", []string{"20"}, dir); err != nil {
		t.Fatalf("Start service: %v", err)
	}
	_, taskInfo, detached, err := bg.RunManagedTask(context.Background(), runner.ManagedTaskOptions{
		Lane:       "B",
		RawScript:  "echo Bearer sk-supersecret123 Password=p@ssword && sleep 20",
		CWD:        dir,
		TimeoutSec: 20,
	}, 1)
	if err != nil || !detached || taskInfo == nil {
		t.Fatalf("expected detached task, got detached=%v err=%v", detached, err)
	}

	client := unixHTTPClient(sockPath)
	resp, err := client.Get("http://unix/v1/status")
	if err != nil {
		t.Fatalf("GET /v1/status: %v", err)
	}
	var st control.StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if st.ActiveBGJobs != 2 || len(st.BGJobs) != 2 {
		t.Fatalf("expected 2 active jobs (1 service + 1 detached task), got active=%d list=%+v", st.ActiveBGJobs, st.BGJobs)
	}
	foundTask := false
	for _, j := range st.BGJobs {
		blob := j.DisplayCmd + " " + strings.Join(j.Args, " ")
		if strings.Contains(blob, "sk-supersecret123") || strings.Contains(blob, "p@ssword") {
			t.Fatalf("/v1/status leaked secret in BGJobInfo: %q", blob)
		}
		if j.JobID == taskInfo.JobID {
			foundTask = true
			if j.Kind != runner.BGJobKindTask || j.Lane != "B" {
				t.Fatalf("expected kind=task lane=B, got %+v", j)
			}
		}
	}
	if !foundTask {
		t.Fatalf("expected detached task %s in /v1/status", taskInfo.JobID)
	}

	// POST /v1/kill-all must clear BOTH pools.
	kResp, err := client.Post("http://unix/v1/kill-all", "application/json", nil)
	if err != nil {
		t.Fatalf("POST /v1/kill-all: %v", err)
	}
	var kr control.KillAllResponse
	if err := json.NewDecoder(kResp.Body).Decode(&kr); err != nil {
		t.Fatal(err)
	}
	kResp.Body.Close()
	if kr.Mode != config.ModeReadOnly || kr.StoppedJobs != 2 {
		t.Fatalf("expected READ_ONLY and 2 stopped jobs, got %+v", kr)
	}
	if bg.ActiveCount() != 0 {
		t.Fatalf("expected ActiveCount=0 after kill-all, got %d", bg.ActiveCount())
	}
}

func TestControlStatusLimitsAndMissingBinsAndUpdateLimits(t *testing.T) {
	dir := t.TempDir()
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	cargoDir := filepath.Join(fakeHome, ".cargo", "bin")
	if err := os.MkdirAll(cargoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cargoDir, "cargo"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	sockDir, err := os.MkdirTemp("/tmp", "gdg-limits-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "gdg.sock")

	yamlStr := `
version: 1
mode: AUTO_DEV
workspaces:
  - ` + dir + `
env_passthrough: [PATH, HOME]
binaries:
  auto_allow:
    gdg_missing_ctrl_probe_xyz:
      allow_all_subcommands: true
`
	policyPath := filepath.Join(dir, "policy.yaml")
	if err := os.WriteFile(policyPath, []byte(yamlStr), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := config.NewStore(policyPath)
	if err != nil {
		t.Fatal(err)
	}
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
	resp, err := client.Get("http://unix/v1/status")
	if err != nil {
		t.Fatalf("GET /v1/status: %v", err)
	}
	var st control.StatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	if st.GeminiSyncWaitSec != 15 || st.MaxDetachedTasks != 8 {
		t.Fatalf("expected default gemini_sync_wait_sec=15 max_detached_tasks=8, got %d / %d", st.GeminiSyncWaitSec, st.MaxDetachedTasks)
	}
	if !slices.Contains(st.MissingBins, "gdg_missing_ctrl_probe_xyz") {
		t.Fatalf("expected missing_bins to report nonexistent binary, got %v", st.MissingBins)
	}
	if slices.Contains(st.MissingBins, "cargo") {
		t.Fatalf("expected disabled rust profile cargo in ~/.cargo/bin NOT to be reported missing, got %v", st.MissingBins)
	}

	// Update limits via POST /v1/limits
	payload, _ := json.Marshal(control.LimitsMutationRequest{GeminiSyncWaitSec: 12, MaxDetachedTasks: 12})
	pResp, err := client.Post("http://unix/v1/limits", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("POST /v1/limits: %v", err)
	}
	if pResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /v1/limits status=%d", pResp.StatusCode)
	}
	var lr control.LimitsResponse
	if err := json.NewDecoder(pResp.Body).Decode(&lr); err != nil {
		t.Fatal(err)
	}
	pResp.Body.Close()
	if lr.GeminiSyncWaitSec != 12 || lr.MaxDetachedTasks != 12 {
		t.Fatalf("unexpected limits response: %+v", lr)
	}

	// Reject out-of-range limits with 400
	badPayload, _ := json.Marshal(control.LimitsMutationRequest{GeminiSyncWaitSec: -1, MaxDetachedTasks: 8})
	bResp, err := client.Post("http://unix/v1/limits", "application/json", bytes.NewReader(badPayload))
	if err != nil {
		t.Fatal(err)
	}
	bResp.Body.Close()
	if bResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for negative gemini_sync_wait_sec, got %d", bResp.StatusCode)
	}

	// Return 500 when policy directory is read-only and atomic temp file creation fails
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }()
	validPayload, _ := json.Marshal(control.LimitsMutationRequest{GeminiSyncWaitSec: 10, MaxDetachedTasks: 8})
	errResp, err := client.Post("http://unix/v1/limits", "application/json", bytes.NewReader(validPayload))
	if err != nil {
		t.Fatal(err)
	}
	errResp.Body.Close()
	if errResp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("expected 500 for read-only policy dir persistence error, got %d", errResp.StatusCode)
	}
	_ = os.Chmod(dir, 0o700)
}
