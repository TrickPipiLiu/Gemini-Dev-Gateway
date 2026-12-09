package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// okHandler records that the request reached the wrapped handler.
func okHandler(reached *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*reached = true
		w.WriteHeader(http.StatusOK)
	})
}

// TestHTTPGuardHostAllowlist covers the anti-DNS-rebinding contract: only requests whose
// Host header is the configured loopback address (or its localhost alias) may reach the
// MCP handler, because Gemini for Mac loads this server over plain HTTP on loopback and any
// browser page could otherwise address it by name.
func TestHTTPGuardHostAllowlist(t *testing.T) {
	cases := []struct {
		name       string
		listenAddr string
		host       string
		wantStatus int
	}{
		{"listen addr exact", "127.0.0.1:8770", "127.0.0.1:8770", http.StatusOK},
		{"localhost alias", "127.0.0.1:8770", "localhost:8770", http.StatusOK},
		{"localhost listen, loopback host", "localhost:8770", "127.0.0.1:8770", http.StatusOK},
		{"wrong port", "127.0.0.1:8770", "127.0.0.1:9999", http.StatusForbidden},
		{"external hostname", "127.0.0.1:8770", "gdg.example.com:8770", http.StatusForbidden},
		{"rebinding suffix", "127.0.0.1:8770", "127.0.0.1:8770.evil.com", http.StatusForbidden},
		{"rebinding prefix", "127.0.0.1:8770", "evil.com#127.0.0.1:8770", http.StatusForbidden},
		{"ipv6 loopback not allowed implicitly", "127.0.0.1:8770", "[::1]:8770", http.StatusForbidden},
		{"empty host", "127.0.0.1:8770", "", http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reached bool
			h := HTTPGuard(tc.listenAddr, "", okHandler(&reached))

			req := httptest.NewRequest(http.MethodPost, "http://"+tc.listenAddr+"/mcp", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("Host=%q: status=%d, want %d", tc.host, rec.Code, tc.wantStatus)
			}
			if wantReached := tc.wantStatus == http.StatusOK; reached != wantReached {
				t.Fatalf("Host=%q: handler reached=%v, want %v", tc.host, reached, wantReached)
			}
		})
	}
}

// TestHTTPGuardRejectsAnyOrigin locks in the strict Origin policy: the gateway is a local
// tool, not a web API, so any browser-originated request must be refused outright rather
// than compared against a list of trusted origins.
func TestHTTPGuardRejectsAnyOrigin(t *testing.T) {
	for _, origin := range []string{
		"https://evil.example.com",
		"http://localhost:8770",
		"null",
	} {
		t.Run(origin, func(t *testing.T) {
			var reached bool
			h := HTTPGuard("127.0.0.1:8770", "", okHandler(&reached))

			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", nil)
			req.Host = "127.0.0.1:8770"
			req.Header.Set("Origin", origin)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("Origin=%q: status=%d, want 403", origin, rec.Code)
			}
			if reached {
				t.Fatalf("Origin=%q: request reached handler, want rejection", origin)
			}
		})
	}
}

// TestHTTPGuardBearerToken verifies optional bearer auth stays opt-in via env var name and
// fails closed when configured.
func TestHTTPGuardBearerToken(t *testing.T) {
	const envName = "GDG_TEST_AUTH_TOKEN"
	t.Setenv(envName, "s3cret-token")

	cases := []struct {
		name       string
		authHeader string
		wantStatus int
	}{
		{"missing header", "", http.StatusUnauthorized},
		{"wrong token", "Bearer nope", http.StatusUnauthorized},
		{"wrong scheme", "s3cret-token", http.StatusUnauthorized},
		{"correct token", "Bearer s3cret-token", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reached bool
			h := HTTPGuard("127.0.0.1:8770", envName, okHandler(&reached))

			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", nil)
			req.Host = "127.0.0.1:8770"
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("auth=%q: status=%d, want %d", tc.authHeader, rec.Code, tc.wantStatus)
			}
			if wantReached := tc.wantStatus == http.StatusOK; reached != wantReached {
				t.Fatalf("auth=%q: handler reached=%v, want %v", tc.authHeader, reached, wantReached)
			}
		})
	}
}

// TestHTTPGuardNoTokenConfigured documents the intended opt-in semantics: naming an env var
// that resolves to an empty string disables bearer auth rather than enabling a check that
// any empty token would satisfy. If that ever changes, this test must change with it.
func TestHTTPGuardNoTokenConfigured(t *testing.T) {
	t.Setenv("GDG_TEST_UNSET_TOKEN", "")

	var reached bool
	h := HTTPGuard("127.0.0.1:8770", "GDG_TEST_UNSET_TOKEN", okHandler(&reached))

	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8770/mcp", nil)
	req.Host = "127.0.0.1:8770"
	req.Header.Set("Authorization", "Bearer ")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	// Empty configured token disables auth entirely, so the request passes.
	if rec.Code != http.StatusOK || !reached {
		t.Fatalf("status=%d reached=%v, want 200 and handler reached (auth disabled when token empty)", rec.Code, reached)
	}
}
