package mcpserver_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/local/gemini-dev-gateway/internal/audit"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/mcpserver"
	"github.com/local/gemini-dev-gateway/internal/policy"
	"github.com/local/gemini-dev-gateway/internal/runner"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func setupMCPClient(t *testing.T, ws string) (*mcp.ClientSession, func()) {
	t.Helper()
	stateDir := t.TempDir()
	yamlStr := `
version: 1
mode: AUTO_DEV
workspaces:
  - ` + ws + `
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
`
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
	}
	return cliSession, cleanup
}

func callJSONTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, out any) {
	t.Helper()
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("CallTool(%s) error: %v", name, err)
	}
	if res.IsError {
		t.Fatalf("CallTool(%s) returned IsError=true: %+v", name, res.Content)
	}
	if len(res.Content) == 0 {
		t.Fatalf("CallTool(%s) returned empty content", name)
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(%s) expected TextContent, got %T", name, res.Content[0])
	}
	if err := json.Unmarshal([]byte(tc.Text), out); err != nil {
		t.Fatalf("unmarshal %s output (%s): %v", name, tc.Text, err)
	}
}

// TestMCPToolCatalogAndAnnotations locks two things that the Gemini for Mac client
// relies on for its native approval UX:
//
//  1. the exact tool catalog, so an accidental addition or rename is caught; and
//  2. the destructiveHint invariant: destructiveHint MUST be true exactly for the
//     elevated_* (Lane B) tools. Client-side approval is driven by destructiveHint
//     alone — openWorldHint was measured to have no effect on prompting — so a Lane B
//     tool that forgets the hint would execute high-risk commands with no human gate.
//     Per the MCP spec an omitted destructiveHint defaults to true, which would
//     instead turn every Lane A call into an approval prompt, so the hint must be
//     set explicitly on every tool.
func TestMCPToolCatalogAndAnnotations(t *testing.T) {
	ws := t.TempDir()
	session, cleanup := setupMCPClient(t, ws)
	defer cleanup()

	listRes, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}

	expectedTools := []string{
		"gateway_status",
		"dev_exec",
		"dev_shell_safe",
		"dev_git",
		"dev_fs_edit",
		"dev_bg",
		"elevated_exec",
		"elevated_git_remote",
	}
	readOnlyTools := []string{"gateway_status"}

	if len(listRes.Tools) != len(expectedTools) {
		t.Fatalf("expected %d tools, got %d", len(expectedTools), len(listRes.Tools))
	}

	known := make(map[string]struct{}, len(expectedTools))
	for _, name := range expectedTools {
		known[name] = struct{}{}
	}
	wantReadOnly := make(map[string]struct{}, len(readOnlyTools))
	for _, name := range readOnlyTools {
		wantReadOnly[name] = struct{}{}
	}

	for _, tool := range listRes.Tools {
		if _, ok := known[tool.Name]; !ok {
			t.Errorf("unexpected tool registered: %s", tool.Name)
			continue
		}
		if tool.Annotations == nil {
			t.Errorf("tool %s has no annotations; destructiveHint would default to true", tool.Name)
			continue
		}
		if tool.Annotations.DestructiveHint == nil {
			t.Errorf("tool %s must set destructiveHint explicitly (spec default is true)", tool.Name)
			continue
		}
		if tool.Annotations.OpenWorldHint == nil {
			t.Errorf("tool %s must set openWorldHint explicitly", tool.Name)
		}

		wantDestructive := strings.HasPrefix(tool.Name, "elevated_")
		if got := *tool.Annotations.DestructiveHint; got != wantDestructive {
			t.Errorf("tool %s destructiveHint=%v, want %v (only elevated_* may be destructive)", tool.Name, got, wantDestructive)
		}

		if tool.Annotations.ReadOnlyHint && *tool.Annotations.DestructiveHint {
			t.Errorf("tool %s cannot be both read-only and destructive", tool.Name)
		}

		wantRO := false
		if _, ok := wantReadOnly[tool.Name]; ok {
			wantRO = true
		}
		if tool.Annotations.ReadOnlyHint != wantRO {
			t.Errorf("tool %s readOnlyHint=%v, want %v", tool.Name, tool.Annotations.ReadOnlyHint, wantRO)
		}
	}
}

func TestMCPDualLaneRoundTrip(t *testing.T) {
	ws := t.TempDir()
	session, cleanup := setupMCPClient(t, ws)
	defer cleanup()

	// 1. dev_exec allowlisted command
	var execResp mcpserver.ToolResponse
	callJSONTool(t, session, "dev_exec", map[string]any{
		"bin":  "echo",
		"args": []string{"hello-gdg"},
		"cwd":  ws,
	}, &execResp)
	if execResp.Decision != policy.DecisionAllow || execResp.Result == nil || execResp.Result.ExitCode != 0 {
		t.Fatalf("expected AUTO_ALLOW exit 0, got %+v", execResp)
	}

	// 2. dev_exec non-allowlisted command -> ESCALATION_REQUIRED
	var escResp mcpserver.ToolResponse
	callJSONTool(t, session, "dev_exec", map[string]any{
		"bin":  "rm",
		"args": []string{"-rf", "tmp"},
		"cwd":  ws,
	}, &escResp)
	if escResp.Decision != policy.DecisionEscalate || escResp.RecommendedTool != "elevated_exec" {
		t.Fatalf("expected ESCALATION_REQUIRED -> elevated_exec, got %+v", escResp)
	}

	// 3. dev_shell_safe pipeline vs command substitution
	var shAllow mcpserver.ToolResponse
	callJSONTool(t, session, "dev_shell_safe", map[string]any{
		"script": "echo pipe-ok | head -n 1",
		"cwd":    ws,
	}, &shAllow)
	if shAllow.Decision != policy.DecisionAllow || shAllow.Result == nil || shAllow.Result.ExitCode != 0 {
		t.Fatalf("expected dev_shell_safe AUTO_ALLOW, got %+v", shAllow)
	}

	var shBlock mcpserver.ToolResponse
	callJSONTool(t, session, "dev_shell_safe", map[string]any{
		"script": "echo $(id)",
		"cwd":    ws,
	}, &shBlock)
	if shBlock.Decision != policy.DecisionEscalate {
		t.Fatalf("expected dev_shell_safe CmdSubst escalated, got %+v", shBlock)
	}

	// 4. dev_fs_edit write -> patch -> read & .env HARD_DENY
	filePath := filepath.Join(ws, "demo.txt")
	var fsResp mcpserver.ToolResponse
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":      "write",
		"path":    filePath,
		"content": "hello world",
	}, &fsResp)
	if fsResp.Decision != policy.DecisionAllow {
		t.Fatalf("expected write AUTO_ALLOW, got %+v", fsResp)
	}

	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":       "patch",
		"path":     filePath,
		"old_text": "world",
		"new_text": "gdg",
	}, &fsResp)
	if fsResp.Decision != policy.DecisionAllow {
		t.Fatalf("expected patch AUTO_ALLOW, got %+v", fsResp)
	}

	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":   "read",
		"path": filePath,
	}, &fsResp)
	if fsResp.FS == nil || fsResp.FS.Content != "hello gdg" {
		t.Fatalf("expected 'hello gdg', got %+v", fsResp)
	}

	var envDeny mcpserver.ToolResponse
	callJSONTool(t, session, "dev_fs_edit", map[string]any{
		"op":   "read",
		"path": filepath.Join(ws, ".env"),
	}, &envDeny)
	if envDeny.Decision != policy.DecisionDeny {
		t.Fatalf("expected .env HARD_DENY, got %+v", envDeny)
	}

	// 5. dev_bg start -> list -> stop
	var bgStart mcpserver.ToolResponse
	callJSONTool(t, session, "dev_bg", map[string]any{
		"action": "start",
		"bin":    "sleep",
		"args":   []string{"30"},
		"cwd":    ws,
	}, &bgStart)
	if bgStart.Decision != policy.DecisionAllow || bgStart.BGJob == nil || !bgStart.BGJob.Running {
		t.Fatalf("expected dev_bg start running, got %+v", bgStart)
	}

	var bgStop mcpserver.ToolResponse
	callJSONTool(t, session, "dev_bg", map[string]any{
		"action": "stop",
		"job_id": bgStart.BGJob.JobID,
	}, &bgStop)
	if bgStop.BGJob == nil || bgStop.BGJob.Running {
		t.Fatalf("expected dev_bg stopped, got %+v", bgStop)
	}

	// 6. elevated_exec allows workspace command and hard-denies sudo
	var elevOK mcpserver.ToolResponse
	callJSONTool(t, session, "elevated_exec", map[string]any{
		"command": "echo elevated-ok",
		"cwd":     ws,
		"reason":  "unit test",
	}, &elevOK)
	if elevOK.Decision != policy.DecisionAllow || elevOK.Result == nil || elevOK.Result.ExitCode != 0 {
		t.Fatalf("expected elevated_exec allow, got %+v", elevOK)
	}

	var elevDeny mcpserver.ToolResponse
	callJSONTool(t, session, "elevated_exec", map[string]any{
		"command": "sudo ls",
		"cwd":     ws,
		"reason":  "unit test",
	}, &elevDeny)
	if elevDeny.Decision != policy.DecisionDeny {
		t.Fatalf("expected sudo HARD_DENY in elevated_exec, got %+v", elevDeny)
	}

	// 7. gateway_status reflects recent blocked/escalated events
	var status mcpserver.GatewayStatusOutput
	callJSONTool(t, session, "gateway_status", map[string]any{}, &status)
	if status.Mode != config.ModeAutoDev || len(status.RecentBlocked) == 0 {
		t.Fatalf("expected AUTO_DEV with recorded blocked events, got %+v", status)
	}
}

func TestMCPTurboModeHeredocAutoAllowAndGuardrails(t *testing.T) {
	ws := t.TempDir()
	stateDir := t.TempDir()
	yamlStr := `
version: 1
mode: TURBO
workspaces:
  - ` + ws + `
env_passthrough:
  - PATH
  - HOME
git:
  auto_allow: ["status", "diff", "log"]
  escalate: ["push", "reset", "rebase", "clean"]
  deny_flags: ["-c", "-C"]
`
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
	defer run.Close()
	bg := runner.NewBGManager(store)
	defer bg.ShutdownAll()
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
	defer srvSession.Close()

	client := mcp.NewClient(&mcp.Implementation{Name: "turbo-test-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer session.Close()

	// 1. gateway_status reports TURBO mode.
	var status mcpserver.GatewayStatusOutput
	callJSONTool(t, session, "gateway_status", map[string]any{}, &status)
	if status.Mode != config.ModeTurbo {
		t.Fatalf("expected TURBO mode in gateway_status, got %s", status.Mode)
	}

	// 2. dev_shell_safe auto-allows heredoc Python script without approval prompt.
	var shOK mcpserver.ToolResponse
	callJSONTool(t, session, "dev_shell_safe", map[string]any{
		"script": "python3 - << 'EOF'\nprint('turbo-ok')\nEOF",
		"cwd":    ws,
	}, &shOK)
	if shOK.Decision != policy.DecisionAllow || shOK.Result == nil || shOK.Result.ExitCode != 0 || !strings.Contains(shOK.Result.Stdout, "turbo-ok") {
		t.Fatalf("expected TURBO dev_shell_safe heredoc AUTO_ALLOW with turbo-ok, got %+v", shOK)
	}

	// 3. dev_shell_safe still hard-denies sudo.
	var shDeny mcpserver.ToolResponse
	callJSONTool(t, session, "dev_shell_safe", map[string]any{
		"script": "sudo id",
		"cwd":    ws,
	}, &shDeny)
	if shDeny.Decision != policy.DecisionDeny {
		t.Fatalf("expected TURBO sudo HARD_DENY, got %+v", shDeny)
	}

	// 4. dev_shell_safe still escalates git push to elevated_git_remote.
	var shPush mcpserver.ToolResponse
	callJSONTool(t, session, "dev_shell_safe", map[string]any{
		"script": "git push origin main",
		"cwd":    ws,
	}, &shPush)
	if shPush.Decision != policy.DecisionEscalate || shPush.RecommendedTool != "elevated_git_remote" {
		t.Fatalf("expected TURBO git push ESCALATION_REQUIRED -> elevated_git_remote, got %+v", shPush)
	}
}
