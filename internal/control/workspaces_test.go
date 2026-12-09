package control

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
)

func TestControlWorkspacesAddRemovePreservesCommentsAndBlocksDangerousRoots(t *testing.T) {
	tmpDir, err := os.MkdirTemp("/tmp", "gdg-ws-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	policyPath := filepath.Join(tmpDir, "policy.yaml")
	initialYAML := "# Important user comment\nversion: 1\nmode: AUTO_DEV\nworkspaces: []\n"
	if err := os.WriteFile(policyPath, []byte(initialYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := config.NewStore(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	aud, err := audit.NewLogger(filepath.Join(tmpDir, "state"), 5, 2)
	if err != nil {
		t.Fatal(err)
	}
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()

	eval := policy.NewEvaluator(store)
	sockPath := filepath.Join(tmpDir, "gdg.sock")
	srv := NewServer(sockPath, store, eval, bg, aud)
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown(context.Background())

	client := &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return net.Dial("unix", sockPath)
			},
		},
	}

	postWS := func(action, path string) *http.Response {
		body, _ := json.Marshal(WorkspaceMutationRequest{Action: action, Path: path})
		resp, err := client.Post("http://unix/v1/workspaces", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("POST /v1/workspaces failed: %v", err)
		}
		return resp
	}

	// Dangerous roots must be rejected (400)
	for _, bad := range []string{"/", "~", "/etc", "~/.ssh", filepath.Join(tmpDir, "does-not-exist")} {
		resp := postWS("add", bad)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 rejecting workspace %q, got %d", bad, resp.StatusCode)
		}
	}

	// Valid project folder should succeed
	projDir := filepath.Join(tmpDir, "my-app")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	resp := postWS("add", projDir)
	var mut WorkspaceMutationResponse
	_ = json.NewDecoder(resp.Body).Decode(&mut)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(mut.Workspaces) != 1 {
		t.Fatalf("expected 200 with 1 workspace, got status=%d ws=%v", resp.StatusCode, mut.Workspaces)
	}

	// Comments in policy.yaml must be preserved
	saved, err := os.ReadFile(policyPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(saved), "# Important user comment") {
		t.Fatalf("expected policy.yaml comment preserved, got:\n%s", string(saved))
	}

	// Removing it should return empty workspaces
	resp2 := postWS("remove", projDir)
	var mut2 WorkspaceMutationResponse
	_ = json.NewDecoder(resp2.Body).Decode(&mut2)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK || len(mut2.Workspaces) != 0 {
		t.Fatalf("expected 200 with 0 workspaces after remove, got status=%d ws=%v", resp2.StatusCode, mut2.Workspaces)
	}
}
