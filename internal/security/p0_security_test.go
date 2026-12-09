package security

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckHardDenyScriptGluedFlagsAssignAndDoubleDashRM(t *testing.T) {
	ws := t.TempDir()
	pg := NewPathGuard([]string{ws}, []string{"~/.ssh/**", "**/.env"})

	blocked := []string{
		"rm -rf -- /",
		"rm -rf -- ~",
		"tar -cf/tmp/out -T~/.ssh/id_rsa",
		"P=~/.ssh/id_rsa; cat \"$P\"",
	}
	for _, script := range blocked {
		if err := CheckHardDenyScript(script, ws, pg); err == nil {
			t.Fatalf("expected CheckHardDenyScript to block %q", script)
		}
	}
}

func TestHTTPGuardDynamicTokenAndBodyLimit(t *testing.T) {
	t.Setenv("GDG_TEST_TOKEN", "s3cr3t-tok")
	handler := HTTPGuardDynamic(
		"127.0.0.1:8770",
		func() string { return "GDG_TEST_TOKEN" },
		16,
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := io.ReadAll(r.Body); err != nil {
				http.Error(w, "too large", http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusOK)
		}),
	)

	// Missing token -> 401
	req1 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", strings.NewReader("hi"))
	req1.Host = "127.0.0.1:8770"
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec1.Code)
	}

	// Valid token + oversized body -> 413
	req2 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", strings.NewReader(strings.Repeat("a", 64)))
	req2.Host = "127.0.0.1:8770"
	req2.Header.Set("Authorization", "Bearer s3cr3t-tok")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 on oversized body, got %d", rec2.Code)
	}

	// Valid token + small body -> 200
	req3 := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", strings.NewReader("ok"))
	req3.Host = "127.0.0.1:8770"
	req3.Header.Set("Authorization", "Bearer s3cr3t-tok")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 on valid request, got %d", rec3.Code)
	}
}
