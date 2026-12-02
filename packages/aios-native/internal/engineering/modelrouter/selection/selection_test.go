package selection_test

import (
	"context"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/selection"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type stubClients struct {
	facts     map[string]selection.ClientFacts
	providers map[string]string
}

func (s *stubClients) Facts(_ context.Context, id string) (selection.ClientFacts, error) {
	return s.facts[id], nil
}
func (s *stubClients) ProviderClient(_ context.Context, provider string) (string, error) {
	return s.providers[provider], nil
}

func mustParse(t *testing.T, raw string) p.Value {
	t.Helper()
	v, err := p.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse json: %v", err)
	}
	return v
}

func newTestClients() *stubClients {
	return &stubClients{
		facts: map[string]selection.ClientFacts{
			"claude": {Relay: true, Protocols: []string{"claude"}, ModelFlag: "--model"},
			"codex":  {Relay: true, Protocols: []string{"openai-response"}, ModelFlag: "-m"},
			"own":    {Relay: false, Protocols: []string{"claude"}, ModelFlag: "--model"},
		},
		providers: map[string]string{
			"claude": "claude",
			"codex":  "codex",
		},
	}
}

func newTestRegistry(t *testing.T) p.Value {
	return mustParse(t, `{
		"activeModel": "claude-sonnet",
		"models": {
			"claude-opus": { "provider": "claude", "protocols": ["claude"], "cost": "highest", "label": "Opus" },
			"claude-sonnet": { "provider": "claude", "protocols": ["claude"], "cost": "medium", "label": "Sonnet" },
			"deepseek-v4": { "provider": "claude", "protocols": ["claude"], "cost": "lowest", "label": "DeepSeek" },
			"gpt-6": { "provider": "codex", "protocols": ["openai-response"], "cost": "high", "label": "GPT-6" }
		},
		"routingRules": [
			{ "taskType": "code-review", "primary": "claude-opus", "fallback": ["gpt-6", "claude-sonnet", "deepseek-v4"] },
			{ "taskType": "general", "primary": "gpt-6", "fallback": ["claude-sonnet"] }
		],
		"roleDefaults": {
			"reviewer": { "taskType": "code-review", "preferredModel": "claude-opus" },
			"worker": { "taskType": "general" }
		}
	}`)
}

func TestNewValidationAndDefaultTemplates(t *testing.T) {
	tmpl, err := selection.DefaultTemplates()
	if err != nil || tmpl.Kind != p.ObjectKind || !tmpl.Get("models").Get("claude-sonnet").Truthy() {
		t.Fatalf("DefaultTemplates failed: err=%v", err)
	}
	if _, err := selection.New(selection.Config{}); err == nil {
		t.Fatal("expected error for nil Clients")
	}
	if _, err := selection.New(selection.Config{Clients: newTestClients(), Templates: tmpl}); err == nil {
		t.Fatal("expected error for non-object Registry")
	}
}

func TestResolveTaskRoleAndFallbackCostOrder(t *testing.T) {
	tmpl, err := selection.DefaultTemplates()
	if err != nil {
		t.Fatalf("DefaultTemplates: %v", err)
	}
	svc, err := selection.New(selection.Config{
		Registry:  newTestRegistry(t),
		Templates: tmpl,
		Env:       map[string]string{"AIOS_MODEL_TESTING": "deepseek-v4"},
		Clients:   newTestClients(),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	// Primary match
	d, err := svc.ResolveTask(ctx, "code-review", "")
	if err != nil || d.Get("modelId").Text != "claude-opus" {
		t.Fatalf("ResolveTask code-review = %v (err=%v)", d.Get("modelId").Text, err)
	}

	// Unknown task falls back to activeModel
	d, err = svc.ResolveTask(ctx, "nonexistent", "")
	if err != nil || d.Get("modelId").Text != "claude-sonnet" {
		t.Fatalf("ResolveTask nonexistent = %v (err=%v)", d.Get("modelId").Text, err)
	}

	// Fallback sorted ascending by cost: lowest (deepseek-v4) < medium (claude-sonnet) < high (gpt-6)
	fb, err := svc.Fallback("code-review")
	if err != nil {
		t.Fatalf("Fallback: %v", err)
	}
	want := []string{"deepseek-v4", "claude-sonnet", "gpt-6"}
	if strings.Join(fb, ",") != strings.Join(want, ",") {
		t.Fatalf("Fallback order = %v, want %v", fb, want)
	}

	// Role resolution uses preferredModel, then env override
	rd, err := svc.ResolveRole(ctx, "reviewer", "")
	if err != nil || rd.Get("modelId").Text != "claude-opus" || rd.Get("taskType").Text != "code-review" {
		t.Fatalf("ResolveRole reviewer = model=%q task=%q err=%v", rd.Get("modelId").Text, rd.Get("taskType").Text, err)
	}
	svcEnv, _ := selection.New(selection.Config{
		Registry:  newTestRegistry(t),
		Templates: tmpl,
		Env:       map[string]string{"AIOS_MODEL_REVIEWER": "deepseek-v4"},
		Clients:   newTestClients(),
	})
	rd, err = svcEnv.ResolveRole(ctx, "reviewer", "codex")
	if err != nil || rd.Get("modelId").Text != "deepseek-v4" || !rd.Get("explicit").Bool {
		t.Fatalf("ResolveRole env override failed: model=%q explicit=%v err=%v", rd.Get("modelId").Text, rd.Get("explicit").Bool, err)
	}
}

func TestApplyClientContractProtocolAndAvailability(t *testing.T) {
	tmpl, _ := selection.DefaultTemplates()
	availability := mustParse(t, `{
		"models": {
			"claude-opus@claude": { "state": "down", "reason": "429-quota", "updatedAt": 100000 },
			"claude-sonnet@claude": { "state": "degraded", "reason": "high-latency", "updatedAt": 100000 }
		}
	}`)
	svc, err := selection.New(selection.Config{
		Registry:     newTestRegistry(t),
		Templates:    tmpl,
		Clients:      newTestClients(),
		Availability: availability,
		NowMS:        105000,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	// 1. claude-opus is down -> retargets across incompatible gpt-6 to degraded claude-sonnet
	d, err := svc.ResolveTask(ctx, "code-review", "claude")
	if err != nil {
		t.Fatalf("ResolveTask with availability: %v", err)
	}
	if d.Get("modelId").Text != "claude-sonnet" || !d.Get("degradedChannel").Bool {
		t.Fatalf("expected retarget to degraded claude-sonnet, got model=%q degraded=%v reason=%q", d.Get("modelId").Text, d.Get("degradedChannel").Bool, d.Get("reason").Text)
	}

	// 2. Non-relay client keeps ownDefaultModel
	dOwn, err := svc.ResolveTask(ctx, "code-review", "own")
	if err != nil || !dOwn.Get("ownDefaultModel").Bool {
		t.Fatalf("expected ownDefaultModel=true for non-relay client, got %v (err=%v)", dOwn.Get("ownDefaultModel").Bool, err)
	}

	// 3. Protocol mismatch retargets gpt-6 (openai-response) -> claude-sonnet for claude client
	dProto, err := svc.ResolveTask(ctx, "general", "claude")
	if err != nil || dProto.Get("modelId").Text != "claude-sonnet" {
		t.Fatalf("expected protocol retarget to claude-sonnet, got %q (err=%v)", dProto.Get("modelId").Text, err)
	}
}

func TestRouteTaskExecutionClientAndArguments(t *testing.T) {
	tmpl, _ := selection.DefaultTemplates()
	svc, err := selection.New(selection.Config{
		Registry:  newTestRegistry(t),
		Templates: tmpl,
		Clients:   newTestClients(),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx := context.Background()

	routed, err := svc.RouteTask(ctx, selection.Task{Type: "code-review", Worker: "claude"}, func(m p.Value, role, task string) string {
		return "cmd:" + m.Get("id").Text + ":" + role
	})
	if err != nil {
		t.Fatalf("RouteTask: %v", err)
	}
	if routed.Get("taskType").Text != "code-review" || routed.Get("confidence").Num != 1 || routed.Get("cliCommand").Text != "cmd:claude-opus:code-review" {
		t.Fatalf("unexpected RouteTask output: task=%q conf=%v cmd=%q", routed.Get("taskType").Text, routed.Get("confidence").Num, routed.Get("cliCommand").Text)
	}

	execClient, err := svc.ExecutionClient(ctx, "claude", routed)
	if err != nil || execClient != "claude" {
		t.Fatalf("ExecutionClient = %q (err=%v), want claude", execClient, err)
	}

	argv, err := svc.Arguments(ctx, "claude", routed)
	if err != nil || len(argv) != 2 || argv[0] != "--model" || argv[1] != "claude-opus-4-7" {
		t.Fatalf("Arguments = %v (err=%v), want [--model claude-opus-4-7]", argv, err)
	}

	// Disabled router returns empty argv
	svcOff, _ := selection.New(selection.Config{
		Registry:  newTestRegistry(t),
		Templates: tmpl,
		Env:       map[string]string{"AIOS_DISABLE_MODEL_ROUTER": "true"},
		Clients:   newTestClients(),
	})
	argvOff, err := svcOff.Arguments(ctx, "claude", routed)
	if err != nil || len(argvOff) != 0 {
		t.Fatalf("expected empty argv when router disabled, got %v (err=%v)", argvOff, err)
	}
}
