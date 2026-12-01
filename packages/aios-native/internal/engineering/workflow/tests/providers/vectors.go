// Package providers holds actual-Host protocol fixtures, shared by disjoint Skill and Agent suites.
package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type vector struct {
	id       string
	protocol string
	output   string
	wantErr  bool
}

func BeginAgent(t *testing.T, h *workflow.Host) j.Value {
	t.Helper()
	turn := workflow.DeclaredTurn{
		Message:               "Review the explicitly recorded security scope",
		Client:                "opencode",
		SessionID:             "agent-vectors",
		Observations:          workflow.Optional[workflow.Array]{Present: true, Value: json.RawMessage(`[{"kind":"review.specialist-required","evidenceRefs":["risk-domain:security","artifact:recorded-scope"]}]`)},
		CompletedCapabilities: workflow.Optional[workflow.Array]{Present: true, Value: json.RawMessage(`["software.testing.design","software.implementation.execute","software.review.standards-spec"]`)},
	}
	decision, err := h.Evaluate(context.Background(), turn)
	if err != nil {
		t.Fatal(err)
	}
	result, err := h.Apply(context.Background(), workflow.ApplyInput{Turn: turn, Decision: decision, Source: "sdk-provider-vector"})
	if err != nil {
		t.Fatal(err)
	}
	value, err := j.Parse(result)
	if err != nil {
		t.Fatal(err)
	}
	command := value.Get("capabilityCommand")
	if p.S(command.Get("capabilityId")) != "software.review.specialist" || p.S(command.Get("provider").Get("id")) != "rex-security-reviewer" {
		t.Fatalf("fixture did not receive a real bound specialist Command: %s", result)
	}
	return command
}

func sizedSkillEnvelope(activationJSON string, targetUnits int) string {
	prefix := `{"schemaVersion":1,"activationId":` + activationJSON + `,"evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:`
	suffix := `"]}]}`
	fill := targetUnits - len(text16.Units(prefix)) - len(text16.Units(suffix))
	if fill < 1 {
		fill = 1
	}
	return "AIOS_REX_EVIDENCE=" + prefix + strings.Repeat("x", fill) + suffix
}

func protocolVectors() []vector {
	return []vector{
		// Skill protocol vectors
		{id: "SK-missing-envelope", protocol: "skill", output: "No structured envelope in prose output.", wantErr: false},
		{id: "SK-valid-single", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:skill-scope"]}]}`, wantErr: false},
		{id: "SK-valid-multiline", protocol: "skill", output: "Summary line\n  AIOS_REX_EVIDENCE={\"schemaVersion\":1,\"activationId\":\"parser-fixture\",\"evidence\":[{\"kind\":\"acceptance-criteria-recorded\",\"refs\":[\"artifact:multiline-scope\"]}]}\nTrailing note", wantErr: false},
		{id: "SK-multiple-envelopes", protocol: "skill", output: "AIOS_REX_EVIDENCE={\"schemaVersion\":1,\"activationId\":\"parser-fixture\",\"evidence\":[{\"kind\":\"acceptance-criteria-recorded\",\"refs\":[\"artifact:a\"]}]}\nAIOS_REX_EVIDENCE={\"schemaVersion\":1,\"activationId\":\"parser-fixture\",\"evidence\":[{\"kind\":\"acceptance-criteria-recorded\",\"refs\":[\"artifact:b\"]}]}", wantErr: true},
		{id: "SK-empty-payload", protocol: "skill", output: "AIOS_REX_EVIDENCE=   ", wantErr: true},
		{id: "SK-malformed-json", protocol: "skill", output: "AIOS_REX_EVIDENCE={broken", wantErr: true},
		{id: "SK-non-object", protocol: "skill", output: "AIOS_REX_EVIDENCE=[]", wantErr: true},
		{id: "SK-unknown-field", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","extra":true,"evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:a"]}]}`, wantErr: true},
		{id: "SK-wrong-schema-version", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":2,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:a"]}]}`, wantErr: true},
		{id: "SK-missing-activation-id", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:a"]}]}`, wantErr: true},
		{id: "SK-wrong-activation-id", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"wrong-activation","evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:a"]}]}`, wantErr: true},
		{id: "SK-empty-evidence", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[]}`, wantErr: true},
		{id: "SK-unknown-evidence-field", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:a"],"extra":1}]}`, wantErr: true},
		{id: "SK-missing-evidence-kind", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"","refs":["artifact:a"]}]}`, wantErr: true},
		{id: "SK-empty-refs", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":[]}]}`, wantErr: true},
		{id: "SK-placeholder-ref", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:placeholder"]}]}`, wantErr: true},
		{id: "SK-invalid-ref-scheme", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":["no-scheme-ref"]}]}`, wantErr: true},
		{id: "SK-mismatched-capability-artifact", protocol: "skill", output: `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"parser-fixture","evidence":[{"kind":"acceptance-criteria-recorded","refs":["artifact:a"]}],"wayfinderArtifact":{"schemaVersion":1}}`, wantErr: true},
		{id: "SK-payload-65536", protocol: "skill", output: "", wantErr: false},
		{id: "SK-payload-65537", protocol: "skill", output: "", wantErr: true},

		// Agent protocol vectors
		{id: "AG-pass", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["No security findings"],"blockers":[],"evidenceRefs":["artifact:security-review"],"filesReviewed":["auth.go"],"recommendedNextSteps":["Proceed"]}`, wantErr: false},
		{id: "AG-blocked", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"blocked","findings":["Scope checked"],"blockers":["Missing threat model"],"evidenceRefs":["artifact:security-scope"],"filesReviewed":["auth.go"],"recommendedNextSteps":["Provide threat model"]}`, wantErr: false},
		{id: "AG-needs-input", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"needs-input","findings":["Scope checked"],"blockers":["Need clarification"],"evidenceRefs":["artifact:security-scope"],"filesReviewed":["auth.go"],"recommendedNextSteps":["Clarify boundary"]}`, wantErr: false},
		{id: "AG-fail", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"fail","findings":["Token leak detected"],"blockers":["Fix secret logging"],"evidenceRefs":["artifact:security-finding"],"filesReviewed":["auth.go"],"recommendedNextSteps":["Redact logs"]}`, wantErr: false},
		{id: "AG-skill-kind", protocol: "agent", output: `{"schemaVersion":1,"agentId":"rex-requirements","role":"planner","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-malformed-json", protocol: "agent", output: `{not-json`, wantErr: true},
		{id: "AG-non-object", protocol: "agent", output: `[]`, wantErr: true},
		{id: "AG-unknown-field", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[],"extra":1}`, wantErr: true},
		{id: "AG-missing-field", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-wrong-schema-version", protocol: "agent", output: `{"schemaVersion":2,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-wrong-agent-id", protocol: "agent", output: `{"schemaVersion":1,"agentId":"wrong-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-wrong-role", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"wrong-role","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-invalid-status", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"unknown","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-pass-with-blockers", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":["unexpected"],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-blocked-without-blockers", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"blocked","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-empty-evidence-refs", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":[],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-placeholder-evidence-ref", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":["ok"],"blockers":[],"evidenceRefs":["artifact:placeholder"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
		{id: "AG-non-string-item", protocol: "agent", output: `{"schemaVersion":1,"agentId":"parser-agent","role":"reviewer","status":"pass","findings":[123],"blockers":[],"evidenceRefs":["artifact:a"],"filesReviewed":["a.go"],"recommendedNextSteps":[]}`, wantErr: true},
	}
}

func Run(t *testing.T, protocolFilter string) {
	for _, row := range protocolVectors() {
		if row.protocol != protocolFilter {
			continue
		}
		t.Run(row.id, func(t *testing.T) {
			h, peer := fixture.Observed(t)
			root := peer.Root
			command := j.Value{}
			if row.protocol == "agent" && row.id != "AG-skill-kind" {
				command = BeginAgent(t, h)
			} else {
				command = fixture.BeginSkill(t, h)
			}
			output := row.output
			if row.protocol == "skill" {
				actJSON := string(p.Bytes(command.Get("activationId"), 0))
				if row.id == "SK-payload-65536" {
					output = sizedSkillEnvelope(actJSON, 65536)
				} else if row.id == "SK-payload-65537" {
					output = sizedSkillEnvelope(actJSON, 65537)
				} else {
					output = strings.ReplaceAll(output, `"parser-fixture"`, actJSON)
				}
			} else if row.id != "AG-skill-kind" {
				output = strings.ReplaceAll(output, `"parser-agent"`, string(p.Bytes(command.Get("provider").Get("id"), 0)))
				output = strings.ReplaceAll(output, `"reviewer"`, string(p.Bytes(command.Get("provider").Get("role"), 0)))
			}
			before := fixture.Authority(t, root, command)
			projections := fixture.ProjectionSnapshot(t, root)
			completion := workflow.ProviderCompletion{ExpectedCommand: p.Bytes(command, 0), Output: workflow.Text(output), Origin: workflow.ProviderOrigin(row.protocol)}
			if row.wantErr {
				fixture.AssertUnaccepted(t, h, completion, true, func() []byte { return fixture.Authority(t, root, command) })
				peer.Assert(t, row.id, p.Equal(projections, fixture.ProjectionSnapshot(t, root)), p.Object("refused", true, "acceptedProjectionsUnchanged", true))
				return
			}
			result, err := h.Ingest(context.Background(), completion)
			if err != nil {
				t.Fatal(err)
			}
			view, err := j.Parse(result)
			if err != nil {
				t.Fatal(err)
			}
			after := fixture.Authority(t, root, command)
			if row.id == "SK-missing-envelope" {
				if view.Get("ingested").Truthy() || !bytes.Equal(before, after) {
					t.Fatal("missing envelope mutated authority")
				}
				peer.Assert(t, row.id, p.Equal(projections, fixture.ProjectionSnapshot(t, root)), view)
				return
			}
			if !view.Get("ingested").Truthy() || bytes.Equal(before, after) {
				t.Fatalf("valid provider report did not cross real external acceptance: %s", result)
			}
			if row.protocol == "agent" && row.id != "AG-pass" {
				if p.S(view.Get("result").Get("outcome")) != "blocked" || p.S(view.Get("result").Get("command").Get("executionToken")) == p.S(command.Get("executionToken")) {
					t.Fatalf("non-pass Agent handoff did not retain partial-evidence semantics: %s", result)
				}
			}
			peer.Assert(t, row.id, view.Get("ingested").Truthy(), view)
		})
	}
}

func PreparationRequiresCanonicalPromotionProof(t *testing.T) {
	h, _ := fixture.New(t)
	command := BeginAgent(t, h)
	if _, err := h.PrepareProvider(context.Background(), p.Bytes(command, 0)); err == nil || !strings.Contains(err.Error(), "not workflow-enabled") {
		t.Fatalf("missing canonical promotion proof was accepted: %v", err)
	}
}
