package policy_test

import (
	"testing"

	"github.com/local/gemini-dev-gateway/configs"
	"github.com/local/gemini-dev-gateway/internal/config"
	"github.com/local/gemini-dev-gateway/internal/policy"
)

func TestExamplePolicyCargoAllowAndEscalate(t *testing.T) {
	ws := t.TempDir()
	p, err := config.Parse(configs.ExamplePolicyYAML)
	if err != nil {
		t.Fatalf("parse embedded policy.example.yaml: %v", err)
	}
	p.Workspaces = []string{ws}
	eval := policy.NewEvaluator(config.NewStaticStore(p))

	allowed := [][]string{
		{"clippy", "--workspace", "--all-targets", "--", "-D", "warnings"},
		{"check", "--workspace"},
		{"test"},
		{"build", "--release"},
		{"fmt", "--check"},
		{"metadata", "--no-deps"},
		{"tree"},
	}
	for _, args := range allowed {
		res := eval.EvaluateExec("cargo", args, ws)
		if res.Decision != policy.DecisionAllow {
			t.Fatalf("expected cargo %v to be AUTO_ALLOW, got %s (%s: %s)", args, res.Decision, res.RuleID, res.Reason)
		}
	}

	escalated := [][]string{
		{"run"},
		{"install", "ripgrep"},
	}
	for _, args := range escalated {
		res := eval.EvaluateExec("cargo", args, ws)
		if res.Decision != policy.DecisionEscalate {
			t.Fatalf("expected cargo %v to be ESCALATION_REQUIRED, got %s (%s: %s)", args, res.Decision, res.RuleID, res.Reason)
		}
	}
}
