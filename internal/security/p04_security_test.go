package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckHardDenyScriptP04Bypasses(t *testing.T) {
	ws := t.TempDir()
	pg := NewPathGuard([]string{ws}, []string{"~/.ssh/**", "**/.env"})

	blocked := []string{
		// Non-recursive rm outside workspace
		"rm -f ~/.zshrc",
		"rm /etc/hosts",
		"rm -- /tmp/other-file",
		// Wrapper bypasses
		"env sudo id",
		"/usr/bin/env FOO=1 sudo id",
		"command sudo id",
		"nohup sudo id",
		"xargs rm -rf /",
		"xargs -I {} rm -f /etc/hosts",
		// Nested shell -c static malicious payloads
		`bash -c "rm -rf /"`,
		`sh -c "cat ~/.ssh/id_rsa"`,
		`zsh -ec "sudo ls"`,
		`env bash -c "rm -f ~/.zshrc"`,
		// Nested shell -c dynamic expansion (fail-closed)
		`bash -c "$DYNAMIC_CMD"`,
		`sh -c "$(echo rm -rf /)"`,
	}
	for _, script := range blocked {
		if err := CheckHardDenyScript(script, ws, pg); err == nil {
			t.Fatalf("expected CheckHardDenyScript to block %q", script)
		}
	}

	allowed := []string{
		"rm -f ./temp-artifact.txt",
		`bash -c "echo hello world"`,
		"env FOO=bar echo ok",
	}
	for _, script := range allowed {
		if err := CheckHardDenyScript(script, ws, pg); err != nil {
			t.Fatalf("expected CheckHardDenyScript to allow %q, got: %v", script, err)
		}
	}
}

func TestHTTPGuardStatsTracking(t *testing.T) {
	t.Setenv("GDG_STATS_TOKEN", "top-secret-token")
	stats := NewMCPStats()
	handler := HTTPGuardDynamicWithStats(
		"127.0.0.1:8770",
		func() string { return "GDG_STATS_TOKEN" },
		DefaultMaxHTTPBodyBytes,
		stats,
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	)

	// 1. Origin rejected
	reqOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", nil)
	reqOrigin.Host = "127.0.0.1:8770"
	reqOrigin.Header.Set("Origin", "https://evil.example")
	recOrigin := httptest.NewRecorder()
	handler.ServeHTTP(recOrigin, reqOrigin)
	if recOrigin.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on origin, got %d", recOrigin.Code)
	}

	// 2. Unauthorized
	reqAuth := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", nil)
	reqAuth.Host = "127.0.0.1:8770"
	recAuth := httptest.NewRecorder()
	handler.ServeHTTP(recAuth, reqAuth)
	if recAuth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on missing token, got %d", recAuth.Code)
	}

	// 3. Allowed
	reqOK := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", nil)
	reqOK.Host = "127.0.0.1:8770"
	reqOK.Header.Set("Authorization", "Bearer top-secret-token")
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid request, got %d", recOK.Code)
	}

	snap := stats.Snapshot()
	if snap.TotalRequests != 3 || snap.RejectedRequests != 2 {
		t.Fatalf("unexpected stats counts: %+v", snap)
	}
	if snap.LastRejectReason != "unauthorized" {
		t.Fatalf("expected last reject reason 'unauthorized', got %q", snap.LastRejectReason)
	}
	if snap.LastRequestAt.IsZero() || snap.LastRejectedAt.IsZero() {
		t.Fatalf("expected timestamps populated: %+v", snap)
	}
}
