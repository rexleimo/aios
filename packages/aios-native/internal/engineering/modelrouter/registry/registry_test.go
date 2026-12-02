package registry_test

import (
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestNormalizeProtocolAndProtocols(t *testing.T) {
	cases := []struct {
		in   string
		want registry.Protocol
	}{
		{"claude", registry.Claude},
		{"Anthropic-Messages", registry.Claude},
		{"messages", registry.Claude},
		{"openai-chat", registry.Chat},
		{"openai", registry.Chat},
		{"chat.completions", registry.Chat},
		{"compatible", registry.Chat},
		{"openai-response", registry.Responses},
		{"responses-api", registry.Responses},
		{"gemini", registry.Gemini},
		{"google", registry.Gemini},
		{"unknown-proto", ""},
	}
	for _, tc := range cases {
		if got := registry.NormalizeProtocol(p.Str(tc.in)); got != tc.want {
			t.Errorf("NormalizeProtocol(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	model := p.Obj(p.Field("protocols", p.Arr(p.Str("anthropic"), p.Str("claude"), p.Str("openai-chat"))))
	protos := registry.Protocols(model)
	if len(protos) != 2 || protos[0] != registry.Claude || protos[1] != registry.Chat {
		t.Fatalf("unexpected deduplicated Protocols: %v", protos)
	}
	if !registry.HasProtocol(protos, registry.Chat) || registry.HasProtocol(protos, registry.Gemini) {
		t.Fatalf("HasProtocol mismatch for %v", protos)
	}

	single := p.Obj(p.Field("protocol", p.Str("responses-api")))
	if got := registry.Protocols(single); len(got) != 1 || got[0] != registry.Responses {
		t.Fatalf("singular protocol fallback failed: %v", got)
	}

	if got := registry.EnvKey("code-review"); got != "CODE_REVIEW" {
		t.Fatalf("EnvKey = %q, want CODE_REVIEW", got)
	}
}

func TestTargetsWireAndPersisted(t *testing.T) {
	// Wire parsing
	auto := registry.Wire(p.Str("aios-auto"))
	if auto == nil || auto.Kind != "auto" || auto.Wire() != "aios-auto" {
		t.Fatalf("unexpected auto wire target: %+v", auto)
	}
	m := registry.Wire(p.Str("aios/model/gpt-5.5"))
	if m == nil || m.Kind != "model" || m.ID != "gpt-5.5" || m.Ref != "model:gpt-5.5" || m.Wire() != "aios/model/gpt-5.5" {
		t.Fatalf("unexpected model wire target: %+v", m)
	}
	g := registry.Wire(p.Str("aios/group/prod%2Fpool"))
	if g == nil || g.Kind != "group" || g.ID != "prod/pool" || g.Wire() != "aios/group/prod%2Fpool" {
		t.Fatalf("unexpected group wire target: %+v", g)
	}
	if nonAios := registry.Wire(p.Str("claude-sonnet")); nonAios != nil {
		t.Fatalf("expected nil for non-aios model string, got %+v", nonAios)
	}

	// Reserved aios target should panic with *registry.Error
	func() {
		defer func() {
			rec := recover()
			re, ok := rec.(*registry.Error)
			if !ok || re.Code != "INVALID_TARGET" || re.Status != 400 {
				t.Fatalf("expected *registry.Error INVALID_TARGET, got %#v", rec)
			}
		}()
		registry.Wire(p.Str("aios/unknown/foo"))
	}()

	// Persisted parsing: legacy vs version 1
	legacyDoc := p.Obj()
	leg := registry.Persisted(p.Str("group:literal-name"), legacyDoc)
	if leg == nil || leg.Kind != "model" || leg.ID != "group:literal-name" {
		t.Fatalf("legacy persisted should treat literal as model, got %+v", leg)
	}
	v1Doc := p.Obj(p.Field("targetRefVersion", p.Num(1)))
	v1Group := registry.Persisted(p.Str("group:fast%20pool"), v1Doc)
	if v1Group == nil || v1Group.Kind != "group" || v1Group.ID != "fast pool" {
		t.Fatalf("v1 persisted group mismatch: %+v", v1Group)
	}
	v1Auto := registry.Persisted(p.Str("auto"), v1Doc)
	if v1Auto == nil || v1Auto.Kind != "auto" {
		t.Fatalf("v1 persisted auto mismatch: %+v", v1Auto)
	}
}

func TestMigrateUpgradesAssignmentsAndPreservesCatalogIDs(t *testing.T) {
	raw := []byte(`{
		"activeModel": "claude-sonnet",
		"models": { "auto": { "provider": "claude" }, "claude-sonnet": { "provider": "claude" } },
		"clientDefaults": { "claude": "claude-sonnet" },
		"clientRoleMatrix": {
			"default": { "reviewer": "claude-sonnet" },
			"clients": { "codex": { "implementer": "auto" } }
		},
		"roleDefaults": { "reviewer": { "preferredModel": "claude-sonnet", "fallback": ["auto"] } },
		"routingRules": [{ "taskType": "general", "primary": "claude-sonnet", "fallback": ["auto"] }],
		"intentRouting": { "intents": [{ "id": "code", "modelId": "claude-sonnet" }] }
	}`)
	doc, err := p.Parse(raw)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	migrated, err := registry.Migrate(doc)
	if err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if migrated.Get("targetRefVersion").Num != 1 {
		t.Fatalf("expected targetRefVersion=1, got %v", migrated.Get("targetRefVersion"))
	}
	if got := migrated.Get("activeModel").Text; got != "model:claude-sonnet" {
		t.Fatalf("activeModel = %q, want model:claude-sonnet", got)
	}
	if got := migrated.Get("clientRoleMatrix").Get("clients").Get("codex").Get("implementer").Text; got != "model:auto" {
		t.Fatalf("legacy model named 'auto' should migrate to model:auto, got %q", got)
	}
	if !migrated.Get("models").Get("auto").Truthy() {
		t.Fatalf("catalog model key 'auto' must remain untouched")
	}
	if got := migrated.Get("routingRules").Items[0].Get("primary").Text; got != "model:claude-sonnet" {
		t.Fatalf("routingRules[0].primary = %q", got)
	}
	if got := migrated.Get("intentRouting").Get("intents").Items[0].Get("modelId").Text; got != "model:claude-sonnet" {
		t.Fatalf("intentRouting.intents[0].modelId = %q", got)
	}
}
