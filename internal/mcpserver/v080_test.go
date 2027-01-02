package mcpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/mcpserver"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/local/gemini-dev-gateway/internal/security"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func callHTTPMCPTool(t *testing.T, url, clientHeader, toolName string, args map[string]any, out any) {
	t.Helper()
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url+"/mcp", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "127.0.0.1:8770"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if clientHeader != "" {
		req.Header.Set(security.ClientHeaderName, clientHeader)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /mcp (%s): %v", toolName, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /mcp (%s) status=%d", toolName, resp.StatusCode)
	}
	var rpc struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rpc); err != nil {
		t.Fatalf("decode RPC response (%s): %v", toolName, err)
	}
	if rpc.Error != nil {
		t.Fatalf("RPC error (%s): %+v", toolName, rpc.Error)
	}
	if rpc.Result.IsError || len(rpc.Result.Content) == 0 {
		t.Fatalf("tool error or empty content (%s): %+v", toolName, rpc.Result)
	}
	if err := json.Unmarshal([]byte(rpc.Result.Content[0].Text), out); err != nil {
		t.Fatalf("unmarshal tool output (%s): %v (raw=%s)", toolName, err, rpc.Result.Content[0].Text)
	}
}

func TestV080AutoDetachWaitClampingAndGatewayStatusOverHTTP(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	yamlStr := fmt.Sprintf(`
version: 1
mode: TURBO
workspaces:
  - %s
env_passthrough: [PATH, HOME]
binaries:
  auto_allow:
    echo:
      allow_all_subcommands: true
    gdg_nonexistent_probe_bin_xyz:
      allow_all_subcommands: true
limits:
  sync_wait_sec: 0
  client_sync_wait_sec:
    gemini-mac: 1
  default_timeout_sec: 15
  max_timeout_sec: 30
  max_bg_jobs: 2
  max_detached_tasks: 4
`, ws)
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
	defer run.Close()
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
	guarded := security.HTTPGuardDynamicWithStats("127.0.0.1:8770", nil, 1<<20, nil, handler)
	ts := httptest.NewServer(guarded)
	defer ts.Close()

	// 1. gateway_status reports client-specific effective_sync_wait_sec & bare missing_bins.
	var gsGemini mcpserver.GatewayStatusOutput
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "gateway_status", map[string]any{}, &gsGemini)
	if gsGemini.EffectiveSyncWaitSec != 1 {
		t.Fatalf("expected gemini-mac effective_sync_wait_sec=1, got %d", gsGemini.EffectiveSyncWaitSec)
	}
	if !slices.Contains(gsGemini.MissingBins, "gdg_nonexistent_probe_bin_xyz") {
		t.Fatalf("expected missing_bins to include nonexistent probe bin, got %v", gsGemini.MissingBins)
	}
	for _, b := range gsGemini.MissingBins {
		if strings.ContainsRune(b, os.PathSeparator) {
			t.Fatalf("missing_bins must never expose host paths: %q", b)
		}
	}

	var gsCursor mcpserver.GatewayStatusOutput
	callHTTPMCPTool(t, ts.URL, "cursor", "gateway_status", map[string]any{}, &gsCursor)
	if gsCursor.EffectiveSyncWaitSec != 0 {
		t.Fatalf("expected cursor effective_sync_wait_sec=0, got %d", gsCursor.EffectiveSyncWaitSec)
	}

	// 2. elevated_exec (Lane B) exceeding 1s auto-detaches for gemini-mac and finishes cleanly via dev_bg(wait).
	var elevResp mcpserver.ToolResponse
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "elevated_exec", map[string]any{
		"command": "sleep 1.4 && echo lane-b-done",
		"cwd":     ws,
		"reason":  "v080 lane B detach test",
	}, &elevResp)
	if elevResp.Decision != policy.DecisionAllow || !elevResp.Detached || elevResp.BGJob == nil {
		t.Fatalf("expected elevated_exec detached=true, got %+v", elevResp)
	}
	if elevResp.BGJob.Lane != "B" || elevResp.BGJob.Kind != runner.BGJobKindTask {
		t.Fatalf("expected lane=B kind=task, got %+v", elevResp.BGJob)
	}
	// Legacy schema fallback instructions must be present.
	if !strings.Contains(elevResp.NextStepHint, `action="wait"`) || !strings.Contains(elevResp.NextStepHint, `action="status"`) {
		t.Fatalf("expected dual-path hint in NextStepHint, got %q", elevResp.NextStepHint)
	}

	// Wait with wait_sec=999 -> must be clamped to client cap (1s), returning promptly.
	startWait := time.Now()
	var waitResp mcpserver.ToolResponse
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "dev_bg", map[string]any{
		"action":   "wait",
		"job_id":   elevResp.BGJob.JobID,
		"wait_sec": 999,
	}, &waitResp)
	if time.Since(startWait) > 3*time.Second {
		t.Fatalf("expected wait_sec=999 clamped to 1s, took %v", time.Since(startWait))
	}
	if waitResp.BGJob == nil || waitResp.BGJob.Running || waitResp.Result == nil || !strings.Contains(waitResp.Result.Stdout, "lane-b-done") {
		t.Fatalf("expected completed lane-b result, got %+v", waitResp)
	}
	if waitResp.BGLogs != "" {
		t.Fatalf("expected completed task dev_bg(wait) to omit duplicate BGLogs, got %q", waitResp.BGLogs)
	}

	// Verify terminal audit event preserved Lane B and rule_id=elevated.approved.
	events := aud.RecentEvents(20)
	foundTerminal := false
	for _, ev := range events {
		if ev.Tool == "elevated_exec" && ev.Lane == "B" && ev.RuleID == "elevated.approved" && strings.Contains(ev.Reason, "detached_completed:") {
			foundTerminal = true
			break
		}
	}
	if !foundTerminal {
		t.Fatalf("expected terminal Lane B audit event recorded, events=%+v", events)
	}
}

func TestV080BatchFSEditAndDevBGScriptMutualExclusion(t *testing.T) {
	ws := t.TempDir()
	session, cleanup := setupMCPClient(t, ws)
	defer cleanup()

	f1 := filepath.Join(ws, "one.txt")
	f2 := filepath.Join(ws, "two.txt")
	envFile := filepath.Join(ws, ".env")
	if err := os.WriteFile(f1, []byte("hello one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("hello two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, []byte("SECRET=123\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Single-file op with empty path -> fail-closed fs.invalid_args.
	var resp mcpserver.ToolResponse
	callJSONTool(t, session, "dev_fs_edit", map[string]any{"op": "read"}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "fs.invalid_args" {
		t.Fatalf("expected empty path denied, got %+v", resp)
	}

	// 2. batch_read mixing path field -> fail-closed fs.invalid_args.
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":    "batch_read",
		"path":  f1,
		"reads": []map[string]any{{"path": f1}},
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "fs.invalid_args" {
		t.Fatalf("expected mixed args denied, got %+v", resp)
	}

	// 3. batch_read with .env -> whole-batch HARD_DENY with zero content.
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op": "batch_read",
		"reads": []map[string]any{
			{"path": f1},
			{"path": envFile},
		},
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.BatchRead != nil {
		t.Fatalf("expected whole-batch HARD_DENY with nil BatchRead, got %+v", resp)
	}

	// 4. batch_read with valid file + benign ENOENT -> returns valid file + per-item error.
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op": "batch_read",
		"reads": []map[string]any{
			{"path": f1, "start_line": 1, "end_line": 1, "line_numbers": true},
			{"path": filepath.Join(ws, "missing.txt")},
		},
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.BatchRead == nil || len(resp.BatchRead.Items) != 2 {
		t.Fatalf("expected batch_read allow with 2 items, got %+v", resp)
	}
	if !strings.Contains(resp.BatchRead.Items[0].Content, "1: hello one") || resp.BatchRead.Items[1].Error == "" {
		t.Fatalf("unexpected batch_read items: %+v", resp.BatchRead.Items)
	}

	// 5. batch_patch rejects duplicate canonical paths.
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op": "batch_patch",
		"file_edits": []map[string]any{
			{"path": f1, "edits": []map[string]any{{"old_text": "one", "new_text": "ONE"}}},
			{"path": filepath.Join(ws, ".", "one.txt"), "edits": []map[string]any{{"old_text": "hello", "new_text": "HI"}}},
		},
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "fs.duplicate_path" {
		t.Fatalf("expected duplicate canonical path denied, got %+v", resp)
	}

	// 6. batch_patch across 2 files succeeds atomically.
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op": "batch_patch",
		"file_edits": []map[string]any{
			{"path": f1, "edits": []map[string]any{{"old_text": "one", "new_text": "ONE"}}},
			{"path": f2, "edits": []map[string]any{{"old_text": "two", "new_text": "TWO"}}},
		},
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.BatchPatch == nil || resp.BatchPatch.TotalApplied != 2 {
		t.Fatalf("expected batch_patch allow total_applied=2, got %+v", resp)
	}
	b1, _ := os.ReadFile(f1)
	b2, _ := os.ReadFile(f2)
	if string(b1) != "hello ONE\n" || string(b2) != "hello TWO\n" {
		t.Fatalf("unexpected patched contents: f1=%q f2=%q", b1, b2)
	}

	// 7. dev_bg(start) bin + script mutual exclusion & AUTO_DEV AST gate.
	callJSONTool(t, session, "dev_bg", map[string]any{
		"action": "start",
		"bin":    "echo",
		"script": "echo hi",
		"cwd":    ws,
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "bg.invalid_args" {
		t.Fatalf("expected bin+script mutually exclusive denied, got %+v", resp)
	}

	callJSONTool(t, session, "dev_bg", map[string]any{
		"action": "start",
		"script": "echo $(id)",
		"cwd":    ws,
	}, &resp)
	if resp.Decision != policy.DecisionEscalate {
		t.Fatalf("expected AUTO_DEV dev_bg(script) CmdSubst escalated, got %+v", resp)
	}

	// Valid AST script in AUTO_DEV succeeds & exits cleanly via wait.
	callJSONTool(t, session, "dev_bg", map[string]any{
		"action": "start",
		"script": "echo bg-script-ok | head -n 1",
		"cwd":    ws,
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.BGJob == nil || resp.BGJob.Kind != runner.BGJobKindService {
		t.Fatalf("expected dev_bg(start script) allow, got %+v", resp)
	}
	var bgWait mcpserver.ToolResponse
	callJSONTool(t, session, "dev_bg", map[string]any{
		"action": "wait",
		"job_id": resp.BGJob.JobID,
	}, &bgWait)
	if bgWait.BGJob == nil || bgWait.BGJob.Running || !strings.Contains(bgWait.BGLogs, "bg-script-ok") {
		t.Fatalf("expected dev_bg(wait) to collect script output, got %+v", bgWait)
	}
}

func setupMCPClientWithMode(t *testing.T, ws string, mode config.Mode) (*mcp.ClientSession, *audit.Logger, func()) {
	t.Helper()
	stateDir := t.TempDir()
	yamlStr := fmt.Sprintf(`
version: 1
mode: %s
workspaces:
  - %s
env_passthrough:
  - PATH
  - HOME
binaries:
  auto_allow:
    echo:
      allow_all_subcommands: true
    head:
      allow_all_subcommands: true
    sleep:
      allow_all_subcommands: true
git:
  auto_allow: ["status", "diff", "log"]
  escalate: ["push", "reset"]
  deny_flags: ["-c", "-C"]
`, mode, ws)
	p, err := config.Parse([]byte(yamlStr))
	if err != nil {
		t.Fatalf("parse policy: %v", err)
	}
	store := config.NewStaticStore(p)
	eval := policy.NewEvaluator(store)
	run, err := runner.NewRunner(store, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	bg := runner.NewBGManager(store)
	aud, err := audit.NewLogger(stateDir, 5, 2)
	if err != nil {
		t.Fatal(err)
	}

	srv := mcpserver.New(store, eval, run, bg, aud)
	t1, t2 := mcp.NewInMemoryTransports()
	ctx := context.Background()
	srvSession, err := srv.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cliSession, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	cleanup := func() {
		_ = cliSession.Close()
		_ = srvSession.Close()
		bg.ShutdownAll()
		run.Close()
	}
	return cliSession, aud, cleanup
}

func TestV080DevBGScriptModesAndNegativeTimeout(t *testing.T) {
	ws := t.TempDir()

	// 1. TURBO mode: heredoc script auto-allows, sudo hard-denies, negative timeout_sec denied.
	turboSess, _, turboCleanup := setupMCPClientWithMode(t, ws, config.ModeTurbo)
	defer turboCleanup()

	var resp mcpserver.ToolResponse
	callJSONTool(t, turboSess, "dev_bg", map[string]any{
		"action": "start",
		"script": "python3 - << 'EOF'\nprint('turbo-heredoc-ok')\nEOF",
		"cwd":    ws,
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.BGJob == nil {
		t.Fatalf("expected TURBO heredoc dev_bg(script) allowed, got %+v", resp)
	}
	var waitResp mcpserver.ToolResponse
	callJSONTool(t, turboSess, "dev_bg", map[string]any{
		"action": "wait",
		"job_id": resp.BGJob.JobID,
	}, &waitResp)
	if waitResp.BGJob == nil || waitResp.BGJob.Running || !strings.Contains(waitResp.BGLogs, "turbo-heredoc-ok") {
		t.Fatalf("expected turbo heredoc output collected, got %+v", waitResp)
	}

	callJSONTool(t, turboSess, "dev_bg", map[string]any{
		"action": "start",
		"script": "sudo ls",
		"cwd":    ws,
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "security.hard_deny_ast" {
		t.Fatalf("expected TURBO dev_bg(script) sudo hard-denied, got %+v", resp)
	}

	callJSONTool(t, turboSess, "dev_bg", map[string]any{
		"action":      "start",
		"bin":         "echo",
		"args":        []string{"hi"},
		"cwd":         ws,
		"timeout_sec": -5,
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "bg.invalid_args" {
		t.Fatalf("expected negative timeout_sec denied with bg.invalid_args, got %+v", resp)
	}

	// 2. READ_ONLY mode: dev_bg(start, script) hard-denied.
	roSess, _, roCleanup := setupMCPClientWithMode(t, ws, config.ModeReadOnly)
	defer roCleanup()

	callJSONTool(t, roSess, "dev_bg", map[string]any{
		"action": "start",
		"script": "echo hi",
		"cwd":    ws,
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "mode.read_only" {
		t.Fatalf("expected READ_ONLY dev_bg(script) denied, got %+v", resp)
	}
}

func TestV080BatchPatchModeGatesAndAuditPaths(t *testing.T) {
	ws := t.TempDir()
	f1 := filepath.Join(ws, "a.txt")
	f2 := filepath.Join(ws, "b.txt")
	if err := os.WriteFile(f1, []byte("orig-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("orig-b\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. READ_ONLY blocks batch_patch with 0 disk writes.
	roSess, _, roCleanup := setupMCPClientWithMode(t, ws, config.ModeReadOnly)
	defer roCleanup()
	var resp mcpserver.ToolResponse
	callJSONTool(t, roSess, "dev_fs_edit", map[string]any{
		"op": "batch_patch",
		"file_edits": []map[string]any{
			{"path": f1, "edits": []map[string]any{{"old_text": "orig-a", "new_text": "new-a"}}},
		},
	}, &resp)
	if resp.Decision != policy.DecisionDeny || resp.RuleID != "mode.read_only" {
		t.Fatalf("expected READ_ONLY batch_patch HARD_DENY, got %+v", resp)
	}
	if got, _ := os.ReadFile(f1); string(got) != "orig-a\n" {
		t.Fatalf("READ_ONLY batch_patch modified file: %q", got)
	}

	// 2. REVIEW_ALL escalates batch_patch with 0 disk writes.
	revSess, _, revCleanup := setupMCPClientWithMode(t, ws, config.ModeReviewAll)
	defer revCleanup()
	callJSONTool(t, revSess, "dev_fs_edit", map[string]any{
		"op": "batch_patch",
		"file_edits": []map[string]any{
			{"path": f1, "edits": []map[string]any{{"old_text": "orig-a", "new_text": "new-a"}}},
		},
	}, &resp)
	if resp.Decision != policy.DecisionEscalate || resp.RuleID != "mode.review_all" {
		t.Fatalf("expected REVIEW_ALL batch_patch ESCALATION_REQUIRED, got %+v", resp)
	}
	if got, _ := os.ReadFile(f1); string(got) != "orig-a\n" {
		t.Fatalf("REVIEW_ALL batch_patch modified file: %q", got)
	}

	// 3. batch_read audit logs all canonical paths in Args (P2-3).
	autoSess, aud, autoCleanup := setupMCPClientWithMode(t, ws, config.ModeAutoDev)
	defer autoCleanup()
	callJSONTool(t, autoSess, "dev_fs_edit", map[string]any{
		"op": "batch_read",
		"reads": []map[string]any{
			{"path": f1},
			{"path": f2},
		},
	}, &resp)
	if resp.Decision != policy.DecisionAllow || resp.BatchRead == nil {
		t.Fatalf("expected batch_read allow, got %+v", resp)
	}
	canon1, _ := filepath.EvalSymlinks(f1)
	canon2, _ := filepath.EvalSymlinks(f2)
	foundAudit := false
	for _, ev := range aud.RecentEvents(20) {
		if ev.RuleID == "fs.allow.batch_read" {
			if slices.Contains(ev.Args, canon1) && slices.Contains(ev.Args, canon2) {
				foundAudit = true
				break
			}
		}
	}
	if !foundAudit {
		t.Fatalf("expected batch_read audit Args to record both canonical paths (%s, %s), events=%+v", canon1, canon2, aud.RecentEvents(20))
	}
}

func TestV080LaneADetachWaitNoDuplicateLogsLegacyFallbackAndAuditOrderOverHTTP(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	yamlStr := fmt.Sprintf(`
version: 1
mode: TURBO
workspaces:
  - %s
env_passthrough: [PATH, HOME]
binaries:
  auto_allow:
    sleep:
      allow_all_subcommands: true
limits:
  sync_wait_sec: 0
  client_sync_wait_sec:
    gemini-mac: 1
  default_timeout_sec: 15
  max_timeout_sec: 30
  max_bg_jobs: 2
  max_detached_tasks: 4
`, ws)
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
	defer run.Close()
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
	guarded := security.HTTPGuardDynamicWithStats("127.0.0.1:8770", nil, 1<<20, nil, handler)
	ts := httptest.NewServer(guarded)
	defer ts.Close()

	// 1. Lane A dev_exec auto-detaches, dev_bg(wait) omits duplicate BGLogs, and audit order is strict.
	var execResp mcpserver.ToolResponse
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "dev_exec", map[string]any{
		"bin":  "sleep",
		"args": []string{"1.4"},
		"cwd":  ws,
	}, &execResp)
	if execResp.Decision != policy.DecisionAllow || !execResp.Detached || execResp.BGJob == nil {
		t.Fatalf("expected dev_exec detached=true, got %+v", execResp)
	}
	if execResp.BGJob.Lane != "A" || execResp.BGJob.Kind != runner.BGJobKindTask {
		t.Fatalf("expected lane=A kind=task, got %+v", execResp.BGJob)
	}

	var waitResp mcpserver.ToolResponse
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "dev_bg", map[string]any{
		"action":   "wait",
		"job_id":   execResp.BGJob.JobID,
		"wait_sec": 999,
	}, &waitResp)
	if waitResp.BGJob == nil || waitResp.BGJob.Running || waitResp.Result == nil || waitResp.Result.ExitCode != 0 {
		t.Fatalf("expected completed dev_exec result, got %+v", waitResp)
	}
	if waitResp.BGLogs != "" {
		t.Fatalf("expected completed task dev_bg(wait) to omit duplicate BGLogs, got %q", waitResp.BGLogs)
	}

	var detachSeq, completeSeq uint64
	for _, ev := range aud.RecentEvents(30) {
		if ev.TraceID == execResp.BGJob.TraceID && ev.Tool == "dev_exec" {
			if ev.Reason == "detached:"+execResp.BGJob.JobID {
				detachSeq = ev.Seq
			}
			if ev.Reason == "detached_completed:"+execResp.BGJob.JobID {
				completeSeq = ev.Seq
			}
		}
	}
	if detachSeq == 0 || completeSeq == 0 || completeSeq <= detachSeq {
		t.Fatalf("expected strict audit ordering detached(seq=%d) < detached_completed(seq=%d)", detachSeq, completeSeq)
	}

	// 2. Lane A dev_shell_safe auto-detaches and supports legacy status+logs fallback without action="wait".
	var shellResp mcpserver.ToolResponse
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "dev_shell_safe", map[string]any{
		"script": "sleep 1.4 && echo lane-a-shell-ok",
		"cwd":    ws,
	}, &shellResp)
	if shellResp.Decision != policy.DecisionAllow || !shellResp.Detached || shellResp.BGJob == nil {
		t.Fatalf("expected dev_shell_safe detached=true, got %+v", shellResp)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var stResp mcpserver.ToolResponse
		callHTTPMCPTool(t, ts.URL, "gemini-mac", "dev_bg", map[string]any{
			"action": "status",
			"job_id": shellResp.BGJob.JobID,
		}, &stResp)
		if stResp.BGJob != nil && !stResp.BGJob.Running {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}

	var logsResp mcpserver.ToolResponse
	callHTTPMCPTool(t, ts.URL, "gemini-mac", "dev_bg", map[string]any{
		"action": "logs",
		"job_id": shellResp.BGJob.JobID,
	}, &logsResp)
	if logsResp.BGJob == nil || logsResp.BGJob.Running || logsResp.Result == nil {
		t.Fatalf("expected completed task via legacy dev_bg(logs), got %+v", logsResp)
	}
	if !strings.Contains(logsResp.Result.Stdout, "lane-a-shell-ok") || !strings.Contains(logsResp.BGLogs, "lane-a-shell-ok") {
		t.Fatalf("expected legacy dev_bg(logs) to expose stdout in both Result and capped BGLogs, got res=%+v logs=%q", logsResp.Result, logsResp.BGLogs)
	}
}
