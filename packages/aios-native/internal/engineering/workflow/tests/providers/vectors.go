// Package providers holds actual-Host protocol fixtures, shared by disjoint Skill and Agent suites.
package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func BeginAgent(t *testing.T, h *workflow.Host) j.Value {
	t.Helper()
	turn := workflow.DeclaredTurn{Message: "Review the explicitly recorded security scope", Client: "opencode", SessionID: "agent-vectors", Observations: workflow.Optional[workflow.Array]{Present: true, Value: json.RawMessage(`[{"kind":"review.specialist-required","evidenceRefs":["risk-domain:security","artifact:recorded-scope"]}]`)}, CompletedCapabilities: workflow.Optional[workflow.Array]{Present: true, Value: json.RawMessage(`["software.testing.design","software.implementation.execute","software.review.standards-spec"]`)}}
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

func Run(t *testing.T, protocolFilter string) {
	raw, err := os.ReadFile(os.Getenv("AIOS_WORKFLOW_POLICY_VECTORS"))
	if err != nil {
		t.Fatal(err)
	}
	vectors, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	rows := vectors.Get("providerVectors").Items
	if len(rows) != 45 {
		t.Fatalf("frozen Provider vector count=%d", len(rows))
	}
	for _, row := range rows {
		if p.S(row.Get("protocol")) != protocolFilter {
			continue
		}
		t.Run(p.S(row.Get("id")), func(t *testing.T) {
			h, peer := fixture.Observed(t)
			root := peer.Root
			protocol, id := p.S(row.Get("protocol")), p.S(row.Get("id"))
			command := j.Value{}
			if protocol == "agent" && id != "AG-skill-kind" {
				command = BeginAgent(t, h)
			} else {
				command = fixture.BeginSkill(t, h)
			}
			output := p.S(row.Get("output"))
			wantError := row.Get("error").Truthy()
			if protocol == "skill" {
				output = strings.ReplaceAll(output, `"parser-fixture"`, string(p.Bytes(command.Get("activationId"), 0)))
				output = strings.ReplaceAll(output, "test-scope-contract-recorded", "acceptance-criteria-recorded")
				output = strings.ReplaceAll(output, `"kind":"x"`, `"kind":"acceptance-criteria-recorded"`)
				if strings.HasPrefix(id, "SK-payload-") {
					target := 65536
					if strings.HasSuffix(id, "65537") {
						target++
					}
					payload := strings.TrimPrefix(output, "AIOS_REX_EVIDENCE=")
					extra := len(text16.Units(payload)) - target
					if extra > 0 {
						at := strings.Index(output, strings.Repeat("x", extra))
						if at < 0 {
							t.Fatal("boundary fixture has no removable filler")
						}
						output = output[:at] + output[at+extra:]
					}
					if len(text16.Units(strings.TrimPrefix(output, "AIOS_REX_EVIDENCE="))) != target {
						t.Fatal("UTF16 parser boundary changed during identity binding")
					}
				}
			} else if id != "AG-skill-kind" {
				output = strings.ReplaceAll(output, `"parser-agent"`, string(p.Bytes(command.Get("provider").Get("id"), 0)))
				output = strings.ReplaceAll(output, `"reviewer"`, string(p.Bytes(command.Get("provider").Get("role"), 0)))
			}
			before := fixture.Authority(t, root, command)
			projections := fixture.ProjectionSnapshot(t, root)
			completion := workflow.ProviderCompletion{ExpectedCommand: p.Bytes(command, 0), Output: workflow.Text(output), Origin: workflow.ProviderOrigin(protocol)}
			if wantError {
				fixture.AssertUnaccepted(t, h, completion, true, func() []byte { return fixture.Authority(t, root, command) })
				peer.Assert(t, id, p.Equal(projections, fixture.ProjectionSnapshot(t, root)), p.Object("refused", true, "acceptedProjectionsUnchanged", true))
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
			if id == "SK-missing-envelope" {
				if view.Get("ingested").Truthy() || !bytes.Equal(before, after) {
					t.Fatal("missing envelope mutated authority")
				}
				peer.Assert(t, id, p.Equal(projections, fixture.ProjectionSnapshot(t, root)), view)
				return
			}
			if !view.Get("ingested").Truthy() || bytes.Equal(before, after) {
				t.Fatalf("valid source report did not cross real external acceptance: %s", result)
			}
			if protocol == "agent" && id != "AG-pass" {
				if p.S(view.Get("result").Get("outcome")) != "blocked" || p.S(view.Get("result").Get("command").Get("executionToken")) == p.S(command.Get("executionToken")) {
					t.Fatalf("non-pass Agent handoff did not retain source partial-evidence semantics: %s", result)
				}
			}
			peer.Assert(t, id, view.Get("ingested").Truthy(), view)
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
