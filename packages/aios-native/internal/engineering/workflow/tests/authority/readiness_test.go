package authority_test

import (
	"context"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestHostedReadinessComesFromIndependentRex(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := fixture.BeginSkill(t, h)
	decision := requirements(t)
	readiness := decision.Get("readiness")
	readiness.Set("status", j.Str("blocked"))
	decisions := readiness.Get("decisions")
	open := decisions.Items[0]
	open.Set("status", j.Str("open"))
	decisions.Items[0] = open
	readiness.Set("decisions", decisions)
	decision.Set("readiness", readiness)
	evidence := j.Arr(p.Object("kind", "assumptions-recorded", "refs", []string{"artifact:defaults"}), p.Object("kind", "first-slice-identified", "refs", []string{"artifact:first-slice"}), p.Object("kind", "requirements-decision-recorded", "refs", []string{"artifact:requirements-decision-test"}))
	envelope := p.Object("schemaVersion", 1, "activationId", command.Get("activationId"), "evidence", evidence, "requirementsDecision", decision)
	input := workflow.ProviderOutput{Command: p.Bytes(command, 0), Output: workflow.Text("AIOS_REX_EVIDENCE=" + string(p.Bytes(envelope, 0)))}
	blocked, err := h.IngestProviderOutput(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	blockedValue := mustParse(t, blocked.Result)
	peer.Assert(t, "typed-open-decision-blocks-readiness", blocked.Ingested && p.S(blockedValue.Get("outcome")) == "blocked" && p.S(blockedValue.Get("command").Get("executionToken")) == p.S(command.Get("executionToken")), blockedValue)
	envelope.Set("requirementsDecision", requirements(t))
	input.Output = workflow.Text("AIOS_REX_EVIDENCE=" + string(p.Bytes(envelope, 0)))
	ready, err := h.IngestProviderOutput(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	readyValue := mustParse(t, ready.Result)
	peer.Assert(t, "typed-ready-decision-advances-same-command", ready.Ingested && p.S(readyValue.Get("outcome")) == "completed" && p.S(readyValue.Get("nextCapability").Get("command").Get("capabilityId")) == "software.testing.design", readyValue)
}
