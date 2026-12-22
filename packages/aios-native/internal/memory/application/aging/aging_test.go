package aging

import (
	"strings"
	"testing"
	"time"
)

func TestAccessWeightedDecayAndProtectedTiers(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -400)
	unused := Score(Input{LastUpdated: now.AddDate(-1, 0, 0), Now: now, Config: ConfigFor("agent_private", "")})
	accessed := Score(Input{
		LastUpdated: now.AddDate(-1, 0, 0), AccessCount: 2,
		LastAccessed: now.AddDate(0, 0, -30), Now: now, Config: ConfigFor("agent_private", ""),
	})
	if accessed <= unused {
		t.Fatalf("accessed memory must score above unused: %f <= %f", accessed, unused)
	}
	if !IsCold(Score(Input{LastUpdated: old, Now: now, Config: ConfigFor("agent_ephemeral", "")})) {
		t.Fatal("very old unused ephemeral memory should be cold")
	}
	for _, tier := range []string{"pinned", "handoff"} {
		cfg := ConfigFor("agent_ephemeral", tier)
		if !cfg.Immortal {
			t.Fatalf("%s tier must be immortal", tier)
		}
		rep := EvaluateShadowReport([]ShadowEvent{{EventID: "x", Scope: "agent_ephemeral", Tier: tier, LastUpdated: now.AddDate(-10, 0, 0)}}, now)
		if rep.PinnedDemoted != 0 || rep.HandoffDemoted != 0 || rep.GatePassed != true {
			t.Fatalf("protected tier demoted: %+v", rep)
		}
	}
}

func TestShadowGateNoFrequentDemotion(t *testing.T) {
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	events := []ShadowEvent{
		{EventID: "frequent", Scope: "agent_private", LastUpdated: now.AddDate(0, 0, -200), AccessCount: 4, LastAccessed: now.AddDate(0, 0, -40)},
		{EventID: "twice", Scope: "project_shared", LastUpdated: now.AddDate(0, 0, -300), AccessCount: 2, LastAccessed: now.AddDate(0, 0, -60)},
		{EventID: "pinned-old", Scope: "agent_ephemeral", Tier: "pinned", LastUpdated: now.AddDate(-5, 0, 0)},
		{EventID: "handoff-old", Scope: "agent_ephemeral", Tier: "handoff", LastUpdated: now.AddDate(-5, 0, 0)},
		{EventID: "cold-unused", Scope: "agent_ephemeral", LastUpdated: now.AddDate(-2, 0, 0)},
	}
	rep := EvaluateShadowReport(events, now)
	if rep.AccessAtLeast2Demoted != 0 || rep.PinnedDemoted != 0 || rep.HandoffDemoted != 0 || !rep.GatePassed {
		t.Fatalf("shadow gate failed: %+v", rep)
	}
	if rep.Cold != 1 || rep.DemotedIDs[0] != "cold-unused" {
		t.Fatalf("expected only cold-unused demoted: %+v", rep)
	}
}

func TestCompactExtractsHighSignalTokensAndDigest(t *testing.T) {
	body := "Deployment fix for scripts/aios.mjs and src/app.ts\n\nRun `go test ./...` after checking HTTP://localhost:3000/api and ERROR_CODE E1234 with CLIENT_ORDER."
	out := Compact(body)
	if len(out.Tokens) == 0 || len(out.Tokens) > MaxCompactTokens {
		t.Fatalf("unexpected token count %d", len(out.Tokens))
	}
	for _, want := range []string{"scripts/aios.mjs", "E1234", "CLIENT_ORDER"} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("compact output missing %q: %s", want, out.Text)
		}
	}
	if out.Digest != Digest(strings.TrimSpace(body)) {
		t.Fatal("digest mismatch")
	}
}
