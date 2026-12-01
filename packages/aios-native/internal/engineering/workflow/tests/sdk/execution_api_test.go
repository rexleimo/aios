package workflowsdk_test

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
	providers "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/providers"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestExecutionFacingWorkflowAPIsUseRealHost(t *testing.T) {
	h, root := fixture.New(t)
	ctx := context.Background()
	view, err := h.EvaluateApply(ctx, workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Record actual public acceptance", Client: "opencode-cli", SessionID: "execution-api", ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(`"grill"`)}, WorkItem: workflow.Optional[workflow.Text]{Present: true, Value: "execution-api"}}, Source: "ctx-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Disposition != "planned" || view.ExecutionHost != "single" || view.Directive == "" {
		t.Fatalf("real policy projection incomplete: %+v", view)
	}
	command, err := j.Parse(view.Command)
	if err != nil {
		t.Fatal(err)
	}
	before := fixture.Authority(t, root, command)
	outcome, err := h.CompleteProvider(ctx, view.Command, "process failed", 7)
	if err != nil || !outcome.Required || outcome.Ingested || outcome.Reason != "provider-exit-nonzero" || !bytes.Equal(before, fixture.Authority(t, root, command)) {
		t.Fatalf("nonzero process outcome changed authority: %+v %v", outcome, err)
	}
	envelope := p.Object("schemaVersion", 1, "activationId", command.Get("activationId"), "evidence", j.Arr(p.Object("kind", "acceptance-criteria-recorded", "refs", j.Arr(j.Str("artifact:execution-api-scope")))))
	outcome, err = h.CompleteProvider(ctx, view.Command, workflow.Text("AIOS_REX_EVIDENCE="+string(p.Bytes(envelope, 0))), 0)
	if err != nil || !outcome.Ingested {
		t.Fatalf("typed completion did not delegate to real host: %+v %v", outcome, err)
	}
	result, err := j.Parse(outcome.Result)
	if err != nil || p.S(result.Get("kind")) != "aios.rex-capability-result.v1" || p.S(result.Get("outcome")) != "blocked" {
		t.Fatalf("wrong hosted projection: %s %v", outcome.Result, err)
	}
	if bytes.Equal(before, fixture.Authority(t, root, command)) {
		t.Fatal("typed API did not commit through independent Rex")
	}
}
func TestExecutionFacingDirectAPIStartsNoRuntime(t *testing.T) {
	h, root := fixture.New(t)
	t.Setenv("PATH", "")
	view, err := h.EvaluateApply(context.Background(), workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Inspect explicit state", ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(`"read-only"`)}}, Source: "ctx-agent"})
	if err != nil || view.Disposition != "direct" || string(view.Command) != "null" {
		t.Fatalf("direct typed view=%+v err=%v", view, err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("direct typed API wrote state: %v %v", entries, err)
	}
}
func TestExecutionFacingAgentPreparationUsesCatalogue(t *testing.T) {
	h, _ := fixture.New(t)
	command := providers.BeginAgent(t, h)
	_, err := h.PrepareAgent(context.Background(), p.Bytes(command, 0), "Actual workflow directive", "Actual user request")
	if err == nil || !strings.Contains(err.Error(), "not workflow-enabled") {
		t.Fatalf("typed preparation did not enforce canonical promotion: %v", err)
	}
}
