package workflowsdk_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

var actualHost = fixture.New
var hostPlan = fixture.Plan
var authority = fixture.Authority
var beginHost = fixture.BeginSkill

func TestHostedSDKRealAuthorityProjectionRecovery(t *testing.T) {
	h, root := actualHost(t)
	command := beginHost(t, h)
	read := func() []byte { return authority(t, root, command) }
	AssertRejectedOrMissingEnvelope(t, h, workflow.ProviderCompletion{ExpectedCommand: p.Bytes(command, 0), Output: "ordinary prose", Origin: workflow.SkillOrigin}, false, read)
	wrong, _ := j.Parse(p.Bytes(command, 0))
	wrong.Set("executionToken", j.Str("stale-token"))
	AssertRejectedOrMissingEnvelope(t, h, workflow.ProviderCompletion{ExpectedCommand: p.Bytes(wrong, 0), Output: "AIOS_REX_EVIDENCE={}", Origin: workflow.SkillOrigin}, true, read)
	if err := os.WriteFile(filepath.Join(root, "acceptance.md"), []byte("Public status returns the source-compatible active plan view.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	fault := filepath.Join(root, ".rex-harness", "artifacts", p.S(command.Get("activationId"))+".json")
	if err := os.MkdirAll(fault, 0700); err != nil {
		t.Fatal(err)
	}
	envelope := p.Object("schemaVersion", 1, "activationId", command.Get("activationId"), "evidence", j.Arr(p.Object("kind", "acceptance-criteria-recorded", "refs", j.Arr(j.Str("file:acceptance.md")))))
	input := workflow.ProviderCompletion{ExpectedCommand: p.Bytes(command, 0), Output: workflow.Text("AIOS_REX_EVIDENCE=" + string(p.Bytes(envelope, 0))), Origin: workflow.SkillOrigin}
	before := read()
	if _, err := h.Ingest(context.Background(), input); err == nil {
		t.Fatal("real capability artifact obstruction did not fail publication")
	}
	if bytes.Equal(before, read()) {
		t.Fatal("fixture did not cross external authority commit")
	}
	directory := filepath.Join(root, ".aios", "workflow-activations", "host-transactions")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, entry := range entries {
		raw, err := os.ReadFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		v, err := j.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if p.S(v.Get("operation")) == "hosted-evidence" {
			id = p.S(v.Get("transactionId"))
		}
	}
	if id == "" {
		t.Fatal("actual durable transaction missing")
	}
	if err := os.Remove(fault); err != nil {
		t.Fatal(err)
	}
	AssertProjectionRecovery(t, h, workflow.TransactionID(id), func() json.RawMessage { return authority(t, root, command) }, func(t *testing.T) {
		if _, err := os.ReadFile(fault); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(root, ".aios", "planning", "active.json"))
		if err != nil {
			t.Fatal(err)
		}
		state, _ := j.Parse(raw)
		count := 0
		for _, e := range p.List(state.Get("evidence")) {
			if strings.Contains(p.S(e.Get("value")), "acceptance-criteria-recorded") {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("recovered note count=%d", count)
		}
	})
	AssertRejectedOrMissingEnvelope(t, h, input, true, read)
}
func TestContextProposalConfirmationRealSDK(t *testing.T) {
	h, root := actualHost(t)
	state := hostPlan(t, h, "start", p.Object("title", "Explicit context confirmation", "workItem", "context-scope"))
	taskID := p.S(state.Get("tasks").Items[0].Get("id"))
	if err := os.WriteFile(filepath.Join(root, "target.go"), []byte("package fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	proposal := hostPlan(t, h, "task", p.Object("taskId", taskID, "proposeContext", true, "targets", j.Arr(j.Str("target.go")))).Get("proposal")
	if p.S(proposal.Get("status")) != "proposed" || len(proposal.Get("candidates").Items) != 1 {
		t.Fatalf("real proposal=%s", p.Bytes(proposal, 0))
	}
	current := hostPlan(t, h, "status", j.Obj())
	if len(current.Get("tasks").Items[0].Get("contextRequirements").Items) != 0 {
		t.Fatal("proposal activated context")
	}
	confirmed := hostPlan(t, h, "task", p.Object("taskId", taskID, "confirmContextCandidates", true, "candidateRefs", j.Arr(j.Str("target.go"))))
	id := p.S(confirmed.Get("proposal").Get("confirmation").Get("confirmationId"))
	if id == "" || id != p.S(confirmed.Get("state").Get("tasks").Items[0].Get("contextCandidateConfirmationId")) {
		t.Fatal("confirmation identity was not published in task")
	}
	again := hostPlan(t, h, "task", p.Object("taskId", taskID, "confirmContextCandidates", true))
	if !p.Equal(again, confirmed) {
		t.Fatalf("idempotent confirmation changed state: %s", p.Bytes(again, 0))
	}
	hostPlan(t, h, "task", p.Object("taskId", taskID, "proposeContext", true))
	hostPlan(t, h, "task", p.Object("taskId", taskID, "taskTitle", "Changed task identity"))
	if _, err := h.Plan(context.Background(), workflow.PlanOperation{Kind: "task", Parameters: p.Bytes(p.Object("taskId", taskID, "confirmContextCandidates", true), 0)}); err == nil || !strings.Contains(err.Error(), "stale context candidate") {
		t.Fatalf("stale proposal accepted: %v", err)
	}
}
