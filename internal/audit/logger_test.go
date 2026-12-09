package audit

import (
	"os"
	"strings"
	"testing"
)

func TestLoggerRedactsSecretsAndAssignsMonotonicSeq(t *testing.T) {
	dir := t.TempDir()
	logger, err := NewLogger(dir, 1, 2)
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}

	logger.Log(Event{
		Tool:     "dev_exec",
		Lane:     "A",
		Command:  "curl -H \"Authorization: Bearer sk_live_secret123456\" http://127.0.0.1:8080",
		Args:     []string{"Password=SuperSecretValue123", "AKIAIOSFODNN7EXAMPLE"},
		Decision: "AUTO_ALLOW",
		RuleID:   "exec.allow.curl",
	})
	logger.Log(Event{
		Tool:     "elevated_exec",
		Lane:     "B",
		Command:  "echo ghp_1234567890abcdefghij1234567890",
		Decision: "HARD_DENY",
		Reason:   "blocked token Bearer topsecret999",
	})

	events := logger.RecentEvents(10)
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0].Seq != 1 || events[1].Seq != 2 {
		t.Fatalf("expected monotonic seq 1,2 got %d,%d", events[0].Seq, events[1].Seq)
	}
	if strings.Contains(events[0].Command, "sk_live_secret123456") {
		t.Fatalf("bearer token leaked in memory Command: %s", events[0].Command)
	}
	for _, a := range events[0].Args {
		if strings.Contains(a, "SuperSecretValue123") || strings.Contains(a, "AKIAIOSFODNN7EXAMPLE") {
			t.Fatalf("secret leaked in memory Args: %v", events[0].Args)
		}
	}
	if strings.Contains(events[1].Command, "ghp_1234567890") || strings.Contains(events[1].Reason, "topsecret999") {
		t.Fatalf("secret leaked in blocked event: %+v", events[1])
	}

	raw, err := os.ReadFile(logger.Path())
	if err != nil {
		t.Fatalf("read audit.jsonl: %v", err)
	}
	content := string(raw)
	for _, leaked := range []string{"sk_live_secret123456", "SuperSecretValue123", "AKIAIOSFODNN7EXAMPLE", "ghp_1234567890", "topsecret999"} {
		if strings.Contains(content, leaked) {
			t.Fatalf("secret %q leaked to audit.jsonl", leaked)
		}
	}
	if !strings.Contains(content, "[REDACTED_SECRET]") {
		t.Fatalf("expected [REDACTED_SECRET] marker in audit.jsonl")
	}
}
