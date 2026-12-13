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

func TestControlServerProfilesAndAuditQuery(t *testing.T) {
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

	sockDir, err := os.MkdirTemp("/tmp", "gdg-ctrl-w2-")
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

	aud.Log(audit.Event{Client: "cursor", Tool: "dev_exec", Lane: "A", Command: "go test", Decision: "AUTO_ALLOW"})
	aud.Log(audit.Event{Client: "gemini-mac", Tool: "dev_exec", Lane: "A", Command: "rm -rf /", Decision: "HARD_DENY", Reason: "hard deny"})
	aud.Log(audit.Event{Client: "cursor", Tool: "dev_git", Lane: "A", Command: "git push", Decision: "ESCALATION_REQUIRED"})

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

	// 1. GET /v1/profiles
	resp, err := client.Get("http://unix/v1/profiles")
	if err != nil {
		t.Fatalf("GET /v1/profiles: %v", err)
	}
	var pr control.ProfilesResponse
	if err := json.NewDecoder(resp.Body).Decode(&pr); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(pr.Profiles) < 7 {
		t.Fatalf("expected >= 7 builtin profiles, got %d", len(pr.Profiles))
	}

	// 2. POST /v1/profiles enable go
	resp, err = client.Post("http://unix/v1/profiles", "application/json", bytes.NewBufferString(`{"id":"go","enabled":true}`))
	if err != nil {
		t.Fatalf("POST /v1/profiles: %v", err)
	}
	var prAfter control.ProfilesResponse
	if err := json.NewDecoder(resp.Body).Decode(&prAfter); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	goEnabled := false
	for _, p := range prAfter.Profiles {
		if p.ID == "go" && p.Enabled {
			goEnabled = true
		}
	}
	if !goEnabled {
		t.Fatalf("expected go profile enabled after POST /v1/profiles")
	}

	// 3. GET /v1/audit with decision=alerts & client=cursor
	resp, err = client.Get("http://unix/v1/audit?decision=alerts&client=cursor")
	if err != nil {
		t.Fatalf("GET /v1/audit: %v", err)
	}
	var aq control.AuditQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&aq); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if aq.Total != 1 || len(aq.Events) != 1 || aq.Events[0].Command != "git push" {
		t.Fatalf("unexpected filtered audit result: %+v", aq)
	}

	// 4. GET /v1/audit with q=rm
	resp, err = client.Get("http://unix/v1/audit?q=rm")
	if err != nil {
		t.Fatalf("GET /v1/audit?q=rm: %v", err)
	}
	var aqQ control.AuditQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&aqQ); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if aqQ.Total != 1 || aqQ.Events[0].Client != "gemini-mac" {
		t.Fatalf("unexpected q=rm audit result: %+v", aqQ)
	}
}
