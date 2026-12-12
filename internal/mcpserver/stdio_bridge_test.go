package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

func TestRunStdioProxyEndToEndWithHTTPGuard(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	p, err := config.Parse([]byte("version: 1\nmode: AUTO_DEV\nworkspaces:\n  - " + ws + "\n"))
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	store := config.NewStaticStore(p)
	aud, err := audit.NewLogger(stateDir, 5, 1)
	if err != nil {
		t.Fatal(err)
	}
	run, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()
	eval := policy.NewEvaluator(store)
	srv := mcpserver.New(store, eval, run, bg, aud)

	mcpHandler := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{
			Stateless:    true,
			JSONResponse: true,
		},
	)

	stats := security.NewMCPStats()
	t.Setenv("GDG_BRIDGE_TEST_TOKEN", "bridge-test-value")
	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr := strings.TrimPrefix(ts.URL, "http://")
		guard := security.HTTPGuardDynamicWithStats(
			addr,
			func() string { return "GDG_BRIDGE_TEST_TOKEN" },
			security.DefaultMaxHTTPBodyBytes,
			stats,
			mcpHandler,
		)
		guard.ServeHTTP(w, r)
	}))
	defer ts.Close()

	inputLines := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test-client","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"gateway_status","arguments":{}}}`,
	}, "\n") + "\n"

	var stdout, stderr bytes.Buffer
	err = mcpserver.RunStdioProxy(context.Background(), strings.NewReader(inputLines), &stdout, &stderr, mcpserver.StdioProxyOptions{
		Endpoint:     ts.URL + "/mcp",
		AuthTokenEnv: "GDG_BRIDGE_TEST_TOKEN",
		HTTPClient:   ts.Client(),
	})
	if err != nil {
		t.Fatalf("RunStdioProxy returned error: %v (stderr=%s)", err, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 JSON-RPC responses (initialize, tools/list, tools/call), got %d:\n%s", len(lines), stdout.String())
	}

	var initResp map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatalf("unmarshal initialize response: %v", err)
	}
	if initResp["error"] != nil {
		t.Fatalf("unexpected initialize error: %v", initResp["error"])
	}

	if !strings.Contains(lines[1], `"gateway_status"`) || !strings.Contains(lines[1], `"dev_exec"`) {
		t.Fatalf("tools/list response missing expected tools: %s", lines[1])
	}

	if !strings.Contains(lines[2], `"AUTO_DEV"`) {
		t.Fatalf("gateway_status response missing mode AUTO_DEV: %s", lines[2])
	}

	snap := stats.Snapshot()
	if snap.TotalRequests != 4 || snap.RejectedRequests != 0 {
		t.Fatalf("unexpected MCPStats snapshot: %+v", snap)
	}
	if snap.LastRequestAt.IsZero() {
		t.Fatalf("expected LastRequestAt to be populated")
	}
}

func TestRunStdioProxyUnreachableDaemonReturnsJSONRPCError(t *testing.T) {
	closedSrv := httptest.NewServer(http.NewServeMux())
	closedURL := closedSrv.URL + "/mcp"
	closedSrv.Close()

	input := `{"jsonrpc":"2.0","id":99,"method":"tools/list"}` + "\n"
	var stdout, stderr bytes.Buffer

	err := mcpserver.RunStdioProxy(context.Background(), strings.NewReader(input), &stdout, &stderr, mcpserver.StdioProxyOptions{
		Endpoint: closedURL,
	})
	if err != nil {
		t.Fatalf("expected graceful JSON-RPC error instead of fatal return, got: %v", err)
	}
	if !strings.Contains(stderr.String(), "GDG daemon unreachable") {
		t.Fatalf("expected unreachable guidance on stderr, got: %s", stderr.String())
	}

	var resp struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Error   struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &resp); err != nil {
		t.Fatalf("unmarshal error response: %v (raw=%q)", err, stdout.String())
	}
	if resp.ID != 99 || resp.Error.Code != -32000 || !strings.Contains(resp.Error.Message, "unreachable") {
		t.Fatalf("unexpected JSON-RPC error response: %+v", resp)
	}
}
