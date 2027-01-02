package control_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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
