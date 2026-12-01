package failures_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestMain(m *testing.M) { fixture.Main(m) }
func completion(command j.Value) workflow.ProviderOutput {
	return workflow.ProviderOutput{Command: p.Bytes(command, 0), Output: workflow.Text("AIOS_REX_EVIDENCE=" + string(p.Bytes(p.Object("schemaVersion", 1, "activationId", command.Get("activationId"), "evidence", j.Arr(p.Object("kind", "acceptance-criteria-recorded", "refs", j.Arr(j.Str("artifact:owned-fixture-scope"))))), 0)))}
}
func journal(t *testing.T, root string) j.Value {
	t.Helper()
	directory := filepath.Join(root, ".aios", "workflow-activations", "host-transactions")
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	state, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		record, err := state.Journal(strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			t.Fatal(err)
		}
		if p.S(record.Get("operation")) == "hosted-evidence" {
			return record
		}
	}
	t.Fatal("prepared hosted-evidence journal missing")
	return j.Value{}
}
func TestLostPersistReplyRecoversWithoutAnotherAdvance(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := fixture.BeginSkill(t, h)
	peer.After = func(operation string, _ json.RawMessage) error {
		if operation == "workflow.persist" {
			return errors.New("injected local transport reply loss after real persistence")
		}
		return nil
	}
	_, err := h.IngestProviderOutput(context.Background(), completion(command))
	peer.Assert(t, "persist-response-loss", err != nil, p.Object("error", err.Error()))
	var failure *workflow.PublicationError
	peer.Assert(t, "SDK-recovery-transaction-is-observable", errors.As(err, &failure) && failure.TransactionID != "", p.Object("typedPublicationFailure", errors.As(err, &failure)))
	peer.After = nil
	record := journal(t, peer.Root)
	peer.Assert(t, "SDK-recovery-id-matches-retained-payload", failure.TransactionID == p.S(record.Get("transactionId")), p.Object("transactionId", failure.TransactionID))
	after := fixture.Authority(t, peer.Root, command)
	advance, persist := peer.Count("workflow.advance"), peer.Count("workflow.persist")
	for i := 0; i < 2; i++ {
		_, err = h.RecoverProjection(context.Background(), workflow.TransactionID(failure.TransactionID))
		if err != nil {
			t.Fatal(err)
		}
	}
	peer.Assert(t, "projection-retry-never-advances", advance == peer.Count("workflow.advance") && persist == peer.Count("workflow.persist") && bytes.Equal(after, fixture.Authority(t, peer.Root, command)), p.Object("advance", peer.Count("workflow.advance"), "persist", peer.Count("workflow.persist")))
}
func TestBeforePersistFailureReusesPreparedCandidate(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := fixture.BeginSkill(t, h)
	before := fixture.Authority(t, peer.Root, command)
	peer.Before = func(operation string, _ json.RawMessage) error {
		if operation == "workflow.persist" {
			return errors.New("injected local launch failure")
		}
		return nil
	}
	_, err := h.IngestProviderOutput(context.Background(), completion(command))
	peer.Assert(t, "launch-failure-keeps-authority", err != nil && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("failed", err != nil))
	peer.Before = nil
	record := journal(t, peer.Root)
	advance := peer.Count("workflow.advance")
	_, err = h.RecoverProjection(context.Background(), workflow.TransactionID(p.S(record.Get("transactionId"))))
	if err != nil {
		t.Fatal(err)
	}
	actual := peer.Invoke(t, "workflow.read", p.Object("workflowActivationId", record.Get("workflowActivationId")))
	peer.Assert(t, "retry-persists-exact-candidate", p.Equal(actual.Get("workflow"), record.Get("candidate")) && advance == peer.Count("workflow.advance"), actual.Get("workflow"))
}
func TestPublicRollbackCannotReuseConsumedHostCommand(t *testing.T) {
	h, peer := fixture.Observed(t)
	command := fixture.BeginSkill(t, h)
	before := peer.Invoke(t, "workflow.find", p.Object("activationId", command.Get("activationId")))
	input := completion(command)
	outcome, err := h.IngestProviderOutput(context.Background(), input)
	if err != nil || !outcome.Ingested {
		t.Fatalf("fixture acceptance failed: %v", err)
	}
	peer.Invoke(t, "workflow.persist", p.Object("workflow", before.Get("workflow")))
	snapshot := fixture.Authority(t, peer.Root, command)
	advance := peer.Count("workflow.advance")
	_, err = h.IngestProviderOutput(context.Background(), input)
	peer.Assert(t, "retained-host-record-refuses-rollback-replay", err != nil && strings.Contains(err.Error(), "consumed") && advance == peer.Count("workflow.advance") && bytes.Equal(snapshot, fixture.Authority(t, peer.Root, command)), p.Object("error", err.Error()))
}
func TestKeyedPlanPartialWriteRecoversExactlyOnce(t *testing.T) {
	h, peer := fixture.Observed(t)
	result, err := h.EvaluateApply(context.Background(), workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Observe partial keyed projection", Client: "opencode", WorkItem: workflow.Optional[workflow.Text]{Present: true, Value: "owned-keyed"}, ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(`"grill"`)}}})
	if err != nil {
		t.Fatal(err)
	}
	command, _ := j.Parse(result.Command)
	keyed := filepath.Join(peer.Root, ".aios", "planning", "plans", "owned-keyed.json")
	if err = os.Remove(keyed); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(keyed, 0700); err != nil {
		t.Fatal(err)
	}
	outcome, err := h.IngestProviderOutput(context.Background(), completion(command))
	if err != nil {
		t.Fatal(err)
	}
	value, _ := j.Parse(outcome.Result)
	peer.Assert(t, "accepted-authority-before-keyed-failure", outcome.Ingested && p.S(value.Get("planEvidence").Get("status")) == "failed", value)
	record := journal(t, peer.Root)
	after := fixture.Authority(t, peer.Root, command)
	if err = os.Remove(keyed); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		_, err = h.RecoverProjection(context.Background(), workflow.TransactionID(p.S(record.Get("transactionId"))))
		if err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(keyed)
	if err != nil {
		t.Fatal(err)
	}
	state, _ := j.Parse(raw)
	count := 0
	for _, item := range p.List(state.Get("evidence")) {
		if strings.Contains(p.S(item.Get("value")), "acceptance-criteria-recorded") {
			count++
		}
	}
	peer.Assert(t, "mirror-recovery-one-note", count == 1 && bytes.Equal(after, fixture.Authority(t, peer.Root, command)), p.Object("notes", count))
}
