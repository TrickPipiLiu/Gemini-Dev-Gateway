package mcpserver_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/mcpserver"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/local/gemini-dev-gateway/internal/security"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDevFSEditV2AndAllowedHintRoundTrip(t *testing.T) {
	ws := t.TempDir()
	session, cleanup := setupMCPClient(t, ws)
	defer cleanup()

	filePath := filepath.Join(ws, "multi.txt")
	var resp mcpserver.ToolResponse
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":      "write",
		"path":    filePath,
		"content": "alpha\nbeta\ngamma\ndelta\n",
	}, &resp)
	if resp.Decision != policy.DecisionAllow {
		t.Fatalf("expected write AUTO_ALLOW, got %+v", resp)
	}

	// multi_patch via MCP
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":   "multi_patch",
		"path": filePath,
		"edits": []map[string]any{
			{"old_text": "beta", "new_text": "BETA"},
			{"old_text": "delta", "new_text": "DELTA"},
		},
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.FS == nil || resp.FS.Applied != 2 {
		t.Fatalf("expected multi_patch applied=2, got %+v", resp)
	}

	// ranged read with line_numbers via MCP
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":           "read",
		"path":         filePath,
		"start_line":   2,
		"end_line":     4,
		"line_numbers": true,
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.FS == nil || resp.FS.TotalLines != 4 {
		t.Fatalf("expected ranged read total_lines=4, got %+v", resp)
	}
	if !strings.Contains(resp.FS.Content, "2: BETA") || !strings.Contains(resp.FS.Content, "4: DELTA") {
		t.Fatalf("unexpected ranged read content:\n%s", resp.FS.Content)
	}

	// dev_git escalation surfaces allowed_hint
	var gitResp mcpserver.ToolResponse
	callJSONTool(t, session, "dev_git", map[string]any{
		"action": "push",
		"cwd":    ws,
	}, &gitResp)
	if gitResp.Decision != policy.DecisionEscalate || !slices.Contains(gitResp.AllowedHint, "status") {
		t.Fatalf("expected dev_git escalation with allowed_hint, got %+v", gitResp)
	}
}

func TestClientHeaderAttributionAndSanitization(t *testing.T) {
	if got := security.SanitizeClientName("  Cursor/1.0 (macOS)! "); got != "Cursor1.0macOS" {
		t.Fatalf("unexpected sanitized client name: %q", got)
	}
	if got := security.SanitizeClientName(""); got != "" {
		t.Fatalf("expected empty sanitized name, got %q", got)
	}

	ws := t.TempDir()
	stateDir := t.TempDir()
	yamlStr := "version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + ws + "\nbinaries:\n  auto_allow:\n    echo:\n      allow_all_subcommands: true\n"
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatal(err)
	}
	store := config.NewStaticStore(p)
	eval := policy.NewEvaluator(store)
	run, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()
	aud, err := audit.NewLogger(stateDir, 5, 2)
	if err != nil {
		t.Fatal(err)
	}

	srv := mcpserver.New(store, eval, run, bg, aud)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	guarded := security.HTTPGuardDynamicWithStats("127.0.0.1:8770", func() string { return "test-token" }, 1<<20, nil, handler)
	ts := httptest.NewServer(guarded)
	defer ts.Close()

	// Send MCP tools/call with X-GDG-Client: cursor-cli
	reqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"dev_exec","arguments":{"bin":"echo","args":["hi"],"cwd":"` + ws + `"}}}`
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, ts.URL+"/mcp", strings.NewReader(reqBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "127.0.0.1:8770"
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set(security.ClientHeaderName, "cursor-cli")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("HTTP POST /mcp: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	events := aud.RecentEvents(5)
	if len(events) == 0 {
		t.Fatalf("expected audit event recorded")
	}
	if events[0].Client != "cursor-cli" {
		t.Fatalf("expected audit event client='cursor-cli', got %+v", events[0])
	}
}
