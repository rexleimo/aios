package authority_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestFullIssuedCommandIdentityRefusesFieldTampering(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := fixture.BeginSkill(t, h)
	before := fixture.Authority(t, peer.Root, command)
	projections := fixture.ProjectionSnapshot(t, peer.Root)
	planPath := filepath.Join(peer.Root, ".aios", "planning", "active.json")
	planBefore, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ id, key string }{{"CMD01", "activationId"}, {"CMD02", "capabilityId"}, {"CMD03", "stageId"}, {"CMD04", "executionToken"}, {"CMD05", "provider.kind"}, {"CMD06", "provider.id"}, {"CMD07", "provider.role"}, {"CMD08", "objective"}, {"CMD09", "expectedEvidence"}, {"CMD11", "unissuedField"}} {
		t.Run(item.id, func(t *testing.T) {
			mutated := mustParse(t, p.Bytes(command, 0))
			if len(item.key) > 9 && item.key[:9] == "provider." {
				provider := mutated.Get("provider")
				provider.Set(item.key[9:], j.Str("unissued-value"))
				mutated.Set("provider", provider)
			} else if item.key == "expectedEvidence" {
				mutated.Set(item.key, p.Of([]string{"unissued-evidence"}))
			} else {
				mutated.Set(item.key, j.Str("unissued-value"))
			}
			_, err := h.IngestProviderOutput(context.Background(), workflow.ProviderOutput{Command: p.Bytes(mutated, 0), Output: "AIOS_REX_EVIDENCE={}"})
			planAfter, readErr := os.ReadFile(planPath)
			peer.Assert(t, item.id, err != nil && readErr == nil && bytes.Equal(before, fixture.Authority(t, peer.Root, command)) && bytes.Equal(planBefore, planAfter), p.Object("field", item.key, "rejected", err != nil))
			peer.Assert(t, item.id+"-accepted-projections", p.Equal(projections, fixture.ProjectionSnapshot(t, peer.Root)), p.Object("projectionImagesUnchanged", true))
		})
	}
	t.Run("CMD11-deleted-field", func(t *testing.T) {
		mutated := j.Obj()
		for _, key := range command.Keys() {
			if key != "objective" {
				mutated.Set(key, command.Get(key))
			}
		}
		_, err := h.Ingest(context.Background(), workflow.ProviderCompletion{ExpectedCommand: p.Bytes(mutated, 0), Output: "AIOS_REX_EVIDENCE={}", Origin: workflow.SkillOrigin})
		peer.Assert(t, "CMD11-deleted-field", err != nil && bytes.Equal(before, fixture.Authority(t, peer.Root, command)) && p.Equal(projections, fixture.ProjectionSnapshot(t, peer.Root)), p.Object("deleted", "objective", "refused", err != nil))
	})
}
func TestCMD10ReceiptBindsActualTypedScenarioThroughHost(t *testing.T) {
	h, peer := fixture.Observed(t)
	red, _ := peer.ReceiptPair(t)
	started := peer.Invoke(t, "workflow.standalone.start", p.Object("workItemKey", "owned-receipt-binding", "request", p.Object("explicitIntent", "implement", "requirementsDecision", requirements(t))))
	command := started.Get("command")
	scope := j.Arr()
	for _, kind := range []string{"test-scope-contract-recorded", "acceptance-test-mapping-recorded", "test-seam-recorded"} {
		scope.Items = append(scope.Items, p.Object("kind", kind, "refs", []string{"artifact:" + kind}))
	}
	design := peer.Invoke(t, "workflow.submit", p.Object("activationId", command.Get("activationId"), "commandToken", command.Get("executionToken"), "evidence", scope))
	decision := p.Object("kind", "behavior-delta", "decisionRef", "artifact:owned-testability", "redCandidate", p.Object("publicEntry", "Owned inert program", "setup", "marker absent", "command", red.Get("receipt").Get("command"), "expected", "exit zero", "observed", "exit one", "failureReason", "green marker absent", "receiptRef", red.Get("ref")))
	decided := peer.Invoke(t, "workflow.submit", p.Object("activationId", design.Get("command").Get("activationId"), "commandToken", design.Get("command").Get("executionToken"), "evidence", j.Arr(p.Object("kind", "testability-decision-recorded", "refs", j.Arr(j.Str("artifact:owned-testability"), red.Get("ref")))), "testabilityDecision", decision))
	command = decided.Get("command")
	before := fixture.Authority(t, peer.Root, command)
	wrongProgram := filepath.Join(peer.Root, "different-scenario.mjs")
	if err := os.WriteFile(wrongProgram, []byte("process.exit(1);\n"), 0600); err != nil {
		t.Fatal(err)
	}
	wrong := peer.Capture(t, wrongProgram)
	envelope := p.Object("schemaVersion", 1, "activationId", command.Get("activationId"), "evidence", j.Arr(p.Object("kind", "failing-test-observed", "refs", j.Arr(wrong.Get("ref")))))
	input := workflow.ProviderOutput{Command: p.Bytes(command, 0), Output: workflow.Text("AIOS_REX_EVIDENCE=" + string(p.Bytes(envelope, 0)))}
	_, err := h.IngestProviderOutput(context.Background(), input)
	peer.Assert(t, "CMD10", err != nil && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("wrongScenarioRejected", err != nil))
	envelope.Set("evidence", j.Arr(p.Object("kind", "failing-test-observed", "refs", j.Arr(red.Get("ref"))), p.Object("kind", "red-failure-reason-recorded", "refs", []string{"artifact:source-observed-red"})))
	input.Output = workflow.Text("AIOS_REX_EVIDENCE=" + string(p.Bytes(envelope, 0)))
	accepted, err := h.IngestProviderOutput(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	result := mustParse(t, accepted.Result)
	peer.Assert(t, "real-red-receipt-advances-hosted-command", accepted.Ingested && p.S(result.Get("command").Get("stageId")) == "green" && p.S(result.Get("command").Get("executionToken")) != p.S(command.Get("executionToken")), result)
}
