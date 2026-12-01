package authority_test

import (
	"context"
	"path/filepath"
	"testing"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestMain(m *testing.M) { fixture.Main(m) }
func requirements(t *testing.T) j.Value {
	t.Helper()
	raw := []byte(`{"schemaVersion":1,"kind":"rex.requirements-decision.v1","decisionRef":"artifact:requirements-decision-test","acceptanceCriteria":["the public checkout entry returns an observable success response"],"nonGoals":["do not change the checkout page layout"],"firstSlice":{"outcome":"the public checkout entry handles the requested behavior","verification":"run the focused checkout behavior test"},"readiness":{"status":"ready","decisions":[{"id":"checkout-scope","dependsOn":[],"status":"resolved","impact":"critical","rationale":"The accepted request fixes the public entry and observable behavior","evidenceRefs":["artifact:requirements-decision-test"]}],"walkthroughs":{"happyPath":["artifact:checkout-happy-path"],"failurePath":["artifact:checkout-failure-path"]},"feasibility":{"status":"supported","evidenceRefs":["artifact:checkout-code-inspection"]},"alignment":{"status":"confirmed","evidenceRefs":["intent:accepted-checkout-scope"]}},"observations":[{"kind":"change.behavior-requested","evidenceRefs":["artifact:requirements-decision-test"]}]}`)
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
func TestPublicRexOperationMatrix(t *testing.T) {
	_, peer := fixture.Observed(t)
	invoke := func(operation string, params j.Value) j.Value { return peer.Invoke(t, operation, params) }
	check := func(id string, condition bool, value j.Value) { peer.Assert(t, id, condition, value) }
	var evaluated, workflow, advanced, activation, standalone, submitted, green, scenario, delivery j.Value
	t.Run("R01-request.evaluate", func(t *testing.T) {
		evaluated = invoke("request.evaluate", p.Object("request", p.Object("explicitIntent", "grill")))
		check("R01", p.S(evaluated.Get("decision").Get("capabilityId")) == "software.requirements.clarify", evaluated)
	})
	t.Run("R02-workflow.start", func(t *testing.T) {
		workflow = invoke("workflow.start", p.Object("workflowActivationId", "owned-matrix", "workItemKey", "owned-matrix", "request", p.Object("explicitIntent", "grill"), "activationIds", []string{"owned-clarification"}))
		check("R02", p.S(workflow.Get("currentActivation").Get("activationId")) == "owned-clarification", workflow)
	})
	t.Run("R03-workflow.expected-command", func(t *testing.T) {
		value := invoke("workflow.expected-command", p.Object("workflow", workflow))
		check("R03", value.Nullish(), value)
	})
	t.Run("R11-activation.start", func(t *testing.T) {
		activation = invoke("activation.start", p.Object("decision", evaluated.Get("decision"), "options", p.Object("activationId", "owned-activation")))
		check("R11", p.S(activation.Get("activationId")) == "owned-activation", activation)
	})
	t.Run("R12-activation.command", func(t *testing.T) {
		command := invoke("activation.command", p.Object("activation", activation))
		check("R12", p.S(command.Get("activationId")) == "owned-activation" && !command.Get("expectedEvidence").Nullish(), command)
	})
	t.Run("R14-artifact.normalize", func(t *testing.T) {
		value := invoke("artifact.normalize", p.Object("artifactType", "requirements", "artifact", requirements(t)))
		check("R14", p.S(value.Get("readiness").Get("status")) == "ready", value)
	})
	t.Run("R04-workflow.advance", func(t *testing.T) {
		evidence := j.Arr(p.Object("kind", "assumptions-recorded", "refs", []string{"artifact:defaults"}), p.Object("kind", "first-slice-identified", "refs", []string{"artifact:first-slice"}), p.Object("kind", "requirements-decision-recorded", "refs", []string{"artifact:requirements-decision-test"}))
		advanced = invoke("workflow.advance", p.Object("workflow", workflow, "evidence", evidence, "options", p.Object("requirementsDecision", requirements(t), "activationIds", []string{"owned-test-design"})))
		check("R04", p.S(advanced.Get("workflow").Get("requirementsDecision").Get("readiness").Get("status")) == "ready" && p.S(advanced.Get("workflow").Get("currentActivation").Get("activationId")) == "owned-test-design", advanced)
	})
	t.Run("R07-workflow.persist", func(t *testing.T) {
		value := invoke("workflow.persist", p.Object("workflow", advanced.Get("workflow")))
		check("R07", p.Equal(value, advanced.Get("workflow")), value)
	})
	t.Run("R05-workflow.read", func(t *testing.T) {
		value := invoke("workflow.read", p.Object("workItemKey", "owned-matrix"))
		check("R05", p.Equal(value.Get("workflow"), advanced.Get("workflow")), value)
	})
	t.Run("R06-workflow.find", func(t *testing.T) {
		value := invoke("workflow.find", p.Object("activationId", "owned-test-design"))
		check("R06", p.S(value.Get("workflow").Get("workItemKey")) == "owned-matrix", value)
	})
	t.Run("R08-workflow.standalone.start", func(t *testing.T) {
		standalone = invoke("workflow.standalone.start", p.Object("workflowActivationId", "owned-standalone", "workItemKey", "owned-standalone", "request", p.Object("explicitIntent", "grill"), "activationIds", []string{"owned-standalone-scope"}))
		check("R08", p.Trim(standalone.Get("command").Get("executionToken")) != "", standalone)
	})
	t.Run("R09-workflow.submit", func(t *testing.T) {
		submitted = invoke("workflow.submit", p.Object("activationId", standalone.Get("command").Get("activationId"), "commandToken", standalone.Get("command").Get("executionToken"), "evidence", j.Arr(p.Object("kind", "assumptions-recorded", "refs", []string{"artifact:defaults"}))))
		check("R09", p.S(submitted.Get("command").Get("executionToken")) != p.S(standalone.Get("command").Get("executionToken")), submitted)
		_, err := peer.Call(context.Background(), "workflow.submit", p.Bytes(p.Object("activationId", standalone.Get("command").Get("activationId"), "commandToken", standalone.Get("command").Get("executionToken"), "evidence", j.Arr(p.Object("kind", "assumptions-recorded", "refs", []string{"artifact:defaults"}))), 0))
		check("R09-stale-token", err != nil, p.Object("rejected", err != nil))
	})
	t.Run("R10-workflow.reconcile", func(t *testing.T) {
		value := invoke("workflow.reconcile", p.Object("workItemKey", "owned-standalone", "commandToken", submitted.Get("command").Get("executionToken")))
		check("R10", p.Equal(value.Get("workflow"), submitted.Get("workflow")), value)
	})
	t.Run("R13-evidence.validate", func(t *testing.T) {
		red, passing := peer.ReceiptPair(t)
		green = passing
		command := p.Object("expectedEvidence", []string{"passing-test-observed"})
		params := p.Object("command", command, "evidence", j.Arr(p.Object("kind", "passing-test-observed", "refs", j.Arr(green.Get("ref")))), "expectedScenarioCommand", green.Get("receipt").Get("command"))
		value := invoke("evidence.validate", params)
		check("R13", len(value.Items) == 1, value)
		params.Set("evidence", j.Arr(p.Object("kind", "passing-test-observed", "refs", j.Arr(red.Get("ref")))))
		_, err := peer.Call(context.Background(), "evidence.validate", p.Bytes(params, 0))
		check("R13-wrong-polarity", err != nil, p.Object("rejected", err != nil))
		params.Set("evidence", j.Arr(p.Object("kind", "passing-test-observed", "refs", []string{"receipt:does-not-exist"})))
		_, err = peer.Call(context.Background(), "evidence.validate", p.Bytes(params, 0))
		check("R13-fabricated-receipt", err != nil, p.Object("rejected", err != nil))
	})
	t.Run("R15-delivery.start", func(t *testing.T) {
		scenario = p.Object("publicEntry", "Owned inert scenario", "setup", "green marker", "command", green.Get("receipt").Get("command"), "expected", "exit zero", "observed", "exit zero", "receiptRef", green.Get("ref"))
		delivery = invoke("delivery.start", p.Object("input", p.Object("workItemKey", "owned-feature", "baseline", scenario, "features", j.Arr(p.Object("id", "feature", "acceptance", "exit zero", "verificationScenario", scenario)))))
		check("R15", p.S(delivery.Get("ledger").Get("kind")) == "rex.long-running-delivery.v1", delivery)
	})
	t.Run("R16-delivery.advance", func(t *testing.T) {
		value := invoke("delivery.advance", p.Object("ledger", delivery.Get("ledger"), "evidence", p.Object("kind", "feature-verification-observed", "featureId", "feature", "receiptRef", green.Get("ref"))))
		check("R16", p.S(value.Get("decision").Get("kind")) != "blocked", value)
	})
	t.Run("R17-manifest.get", func(t *testing.T) {
		value := invoke("manifest.get", j.Obj())
		check("R17", len(value.Get("capabilities").Items) > 0 && len(value.Get("providerBindings").Items) > 0, value)
	})
	t.Run("R18-catalog.get", func(t *testing.T) {
		value := invoke("catalog.get", j.Obj())
		check("R18", len(value.Get("workflowRecipes").Items) > 0 && len(value.Get("rexNativeProviderBindings").Items) > 0, value)
	})
	t.Run("R19-projection.install", func(t *testing.T) {
		target := filepath.Join(peer.Root, "owned-projection")
		first := invoke("projection.install", p.Object("client", "codex", "targetRoot", target))
		second := invoke("projection.install", p.Object("client", "codex", "targetRoot", target))
		check("R19", p.S(first.Get("skillRoot")) == target && p.Equal(first.Get("installed"), second.Get("skipped")), second)
	})
	t.Run("R20-standards.measure", func(t *testing.T) {
		value := invoke("standards.measure", p.Object("metric", "fileLines", "fileReads", j.Arr(p.Object("path", "owned.go", "content", "one\ntwo\n"))))
		check("R20", p.S(value.Get("kind")) == "rex.api-map.v1" && len(value.Get("entries").Items) == 1, value)
	})
	t.Run("R21-standards.config", func(t *testing.T) {
		value := invoke("standards.config", j.Obj())
		check("R21", value.Get("configFound").Kind == j.Boolean && !value.Get("configFound").Bool && value.Get("ok").Truthy(), value)
	})
}
