package workflowsdk_test

import (
	"encoding/json"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func optJSON(raw string) workflow.Optional[workflow.Value] {
	return workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(raw)}
}

func optPlan(v j.Value) workflow.PlanInspection {
	return workflow.PlanInspection{
		State:      workflow.PlanValid,
		LegacyView: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(v, 0)},
	}
}

func TestPurePolicyContracts(t *testing.T) {
	activePlan := p.Object("workItemId", "wi-1", "status", "active", "route", "implement", "client", "opencode", "sessionId", "sess-1")
	teamPlan := p.Object("workItemId", "wi-team", "status", "active", "route", "team", "client", "opencode", "sessionId", "sess-1")
	donePlan := p.Object("workItemId", "wi-done", "status", "done", "route", "implement", "client", "opencode", "sessionId", "sess-1")

	skillEval := p.Object("decision", p.Object(
		"capabilityId", "software.requirements.clarify",
		"provider", p.Object("kind", "skill", "id", "rex-requirements"),
	))
	agentEval := p.Object("decision", p.Object(
		"capabilityId", "software.review.specialist",
		"provider", p.Object("kind", "agent", "id", "rex-security-reviewer", "role", "security-reviewer"),
	))
	blockedEval := p.Object("decision", p.Object(
		"blocked", true,
		"blockedReason", "missing-readiness",
	))
	implEval := p.Object("decision", p.Object(
		"capabilityId", "software.implementation.execute",
		"provider", p.Object("kind", "skill", "id", "rex-implement"),
	))
	teamEval := p.Object(
		"decision", p.Object("capabilityId", "software.implementation.execute", "provider", p.Object("kind", "skill", "id", "rex-implement")),
		"promotion", p.Object("target", "team"),
	)

	cases := []struct {
		name    string
		input   workflow.PolicyInput
		wantErr string
		check   func(t *testing.T, d j.Value)
	}{
		{
			name:  "empty-message-noop",
			input: workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "   "}},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "noop" || p.S(d.Get("reason")) != "empty-message" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name:  "explicit-noop-intent",
			input: workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "hello", ExplicitIntent: optJSON(`"noop"`)}},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "noop" || p.S(d.Get("reason")) != "explicit-noop-intent" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name:  "explicit-read-only-direct",
			input: workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "Inspect status", ExplicitIntent: optJSON(`"read-only"`)}},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "direct" || p.S(d.Get("routeHint")) != "direct" || p.S(d.Get("persistence")) != "none" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name:  "resume-reuses-active-plan",
			input: workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "继续"}, Plan: optPlan(activePlan)},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "direct" || p.S(d.Get("continuation")) != "explicit-resume" || p.S(d.Get("persistence")) != "reuse" || p.S(d.Get("executionHost")) != "single" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name:  "resume-team-plan-preserves-execution-host",
			input: workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "resume"}, Plan: optPlan(teamPlan)},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("executionHost")) != "team" || p.S(d.Get("routeHint")) != "implement" || p.S(d.Get("persistence")) != "reuse" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name:  "resume-without-usable-plan-reports-missing",
			input: workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "resume"}, Plan: optPlan(donePlan)},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "direct" || p.S(d.Get("continuation")) != "missing" || p.S(d.Get("reason")) != "resume-without-active-plan" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "same-session-ack-reuses-plan",
			input: workflow.PolicyInput{
				Turn: workflow.DeclaredTurn{Message: "确认", Client: "opencode", SessionID: "sess-1"},
				Plan: optPlan(activePlan),
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("continuation")) != "same-session-ack" || p.S(d.Get("persistence")) != "reuse" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "cross-session-ack-does-not-reuse",
			input: workflow.PolicyInput{
				Turn: workflow.DeclaredTurn{Message: "ok", Client: "opencode", SessionID: "other-session"},
				Plan: optPlan(activePlan),
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("continuation")) != "missing" || p.S(d.Get("reason")) != "acknowledgement-without-same-session-plan" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name:    "resume-with-new-objective-tail-requires-rex",
			input:   workflow.PolicyInput{Turn: workflow.DeclaredTurn{Message: "继续修复支付超时"}, Plan: optPlan(activePlan)},
			wantErr: "public Rex evaluation is required",
		},
		{
			name: "blocked-rex-capability",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Proceed", ExplicitIntent: optJSON(`"implement"`)},
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(blockedEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "blocked" || p.S(d.Get("reason")) != "missing-readiness" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "planned-grill-creates-plan-and-binds-skill",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Clarify scope", ExplicitIntent: optJSON(`"grill"`)},
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(skillEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				skills := p.List(d.Get("requiredSkills"))
				if p.S(d.Get("disposition")) != "planned" || p.S(d.Get("persistence")) != "create" || p.S(d.Get("verificationScope")) != "full" || len(skills) != 1 || p.S(skills[0]) != "rex-requirements" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "planned-grill-reuses-matching-active-plan",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Clarify scope", ExplicitIntent: optJSON(`"grill"`), WorkItem: workflow.Optional[workflow.Text]{Present: true, Value: "wi-1"}},
				Plan:          optPlan(activePlan),
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(skillEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "planned" || p.S(d.Get("persistence")) != "reuse" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "new-work-item-prevents-reuse",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Clarify new scope", ExplicitIntent: optJSON(`"grill"`), NewWorkItem: true},
				Plan:          optPlan(activePlan),
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(skillEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "planned" || p.S(d.Get("persistence")) != "create" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "adaptive-guarded-implement",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Fix small bug", ExplicitIntent: optJSON(`"implement"`), PolicyMode: "adaptive"},
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(implEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "guarded" || p.S(d.Get("persistence")) != "none" || p.S(d.Get("verificationScope")) != "focused" || !d.Get("requiresPreEditSafety").Truthy() {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "strict-mode-upgrades-to-planned",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Fix small bug", ExplicitIntent: optJSON(`"implement"`), PolicyMode: "strict"},
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(implEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "planned" || p.S(d.Get("persistence")) != "create" || p.S(d.Get("verificationScope")) != "full" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "agent-provider-populates-required-agent",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Security review", ExplicitIntent: optJSON(`"review"`)},
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(agentEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("requiredAgent")) != "rex-security-reviewer" || len(p.List(d.Get("requiredSkills"))) != 0 {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
		{
			name: "team-promotion-sets-planned-and-team-host",
			input: workflow.PolicyInput{
				Turn:          workflow.DeclaredTurn{Message: "Coordinate parallel slices", ExplicitIntent: optJSON(`"implement"`)},
				RexEvaluation: workflow.Optional[workflow.Object]{Present: true, Value: p.Bytes(teamEval, 0)},
			},
			check: func(t *testing.T, d j.Value) {
				if p.S(d.Get("disposition")) != "planned" || p.S(d.Get("executionHost")) != "team" {
					t.Fatalf("got %s", p.Bytes(d, 0))
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := workflow.Evaluate(tc.input)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got err=%v; want substring %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := j.Parse(actual)
			if err != nil {
				t.Fatal(err)
			}
			tc.check(t, parsed)
		})
	}
}
