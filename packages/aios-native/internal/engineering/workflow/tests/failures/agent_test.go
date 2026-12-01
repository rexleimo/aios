package failures_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	providers "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/providers"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func agentInput(command j.Value) workflow.ProviderOutput {
	handoff := p.Object("schemaVersion", 1, "agentId", command.Get("provider").Get("id"), "role", command.Get("provider").Get("role"), "status", "blocked", "findings", j.Arr(j.Str("Owned fixture demonstrates partial scope")), "blockers", j.Arr(j.Str("Verdict remains open")), "evidenceRefs", j.Arr(j.Str("artifact:owned-agent-scope")), "filesReviewed", j.Arr(j.Str("fixture.go")), "recommendedNextSteps", j.Arr(j.Str("Retain current specialist Command")))
	return workflow.ProviderOutput{Command: p.Bytes(command, 0), Output: workflow.Text(p.Bytes(handoff, 0))}
}
func TestAgentNonPassPersistsBeforeRealScopeAcceptance(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := providers.BeginAgent(t, h)
	before := fixture.Authority(t, peer.Root, command)
	outcome, err := h.IngestProviderOutput(context.Background(), agentInput(command))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(peer.Root, ".aios", "evidence", "agent-providers", p.S(command.Get("activationId"))+".json"))
	if err != nil {
		t.Fatal(err)
	}
	artifact, _ := j.Parse(raw)
	ingestion, _ := j.Parse(outcome.Ingestion)
	evidence := ingestion.Get("evidence")
	peer.Assert(t, "non-pass-scope-artifact-and-reason", outcome.Ingested && outcome.Reason == "agent-status-blocked" && p.S(artifact.Get("handoff").Get("status")) == "blocked" && len(evidence.Items) == 1 && p.S(evidence.Items[0].Get("kind")) == "specialist-scope-recorded" && !bytes.Equal(before, fixture.Authority(t, peer.Root, command)), ingestion)
}
func TestAgentArtifactSurvivesEvidenceValidationCallbackFailure(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := providers.BeginAgent(t, h)
	before := fixture.Authority(t, peer.Root, command)
	artifact := filepath.Join(peer.Root, ".aios", "evidence", "agent-providers", p.S(command.Get("activationId"))+".json")
	artifactBeforeValidation := false
	peer.After = func(operation string, _ json.RawMessage) error {
		if operation == "evidence.validate" {
			_, err := os.ReadFile(artifact)
			artifactBeforeValidation = err == nil
			return errors.New("injected host callback failure after real evidence validation")
		}
		return nil
	}
	_, err := h.IngestProviderOutput(context.Background(), agentInput(command))
	peer.After = nil
	_, artifactErr := os.ReadFile(artifact)
	peer.Assert(t, "agent-raw-artifact-precedes-rex-recording", err != nil && artifactBeforeValidation && artifactErr == nil && peer.Count("workflow.advance") == 0 && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("failed", err != nil, "artifactExistedAtValidation", artifactBeforeValidation))
}
func TestAgentArtifactSurvivesRealRexReceiptRejection(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := providers.BeginAgent(t, h)
	before := fixture.Authority(t, peer.Root, command)
	input := agentInput(command)
	handoff, _ := j.Parse([]byte(input.Output))
	handoff.Set("evidenceRefs", p.Of([]string{"receipt:missing-owned-fixture-receipt"}))
	input.Output = workflow.Text(p.Bytes(handoff, 0))
	_, err := h.IngestProviderOutput(context.Background(), input)
	target := filepath.Join(peer.Root, ".aios", "evidence", "agent-providers", p.S(command.Get("activationId"))+".json")
	_, artifactErr := os.ReadFile(target)
	peer.Assert(t, "real-receipt-rejection-retains-agent-artifact", err != nil && artifactErr == nil && peer.Count("workflow.advance") == 0 && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("rejected", err != nil, "rawArtifactRetained", artifactErr == nil))
}
