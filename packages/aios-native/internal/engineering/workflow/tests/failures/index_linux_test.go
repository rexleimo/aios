//go:build linux

package failures_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
)

func TestRealRexActivationCommitBeforeIndexFailure(t *testing.T) {
	h, peer := fixture.Observed(t)
	directory := filepath.Join(peer.Root, ".rex-harness", "workflows")
	peer.Before = func(operation string, _ json.RawMessage) error {
		if operation == "workflow.persist" {
			if err := os.MkdirAll(directory, 0700); err != nil {
				return err
			}
			return os.Chmod(directory, 0500)
		}
		return nil
	}
	_, err := h.EvaluateApply(context.Background(), workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Observe public index partial publication", Client: "opencode", WorkItem: workflow.Optional[workflow.Text]{Present: true, Value: "owned-index"}, ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(`"grill"`)}}})
	peer.Before = nil
	if chmodErr := os.Chmod(directory, 0700); chmodErr != nil {
		t.Fatal(chmodErr)
	}
	peer.Assert(t, "real-index-write-obstructed", err != nil, p.Object("failed", err != nil))
	records, err := os.ReadDir(filepath.Join(peer.Root, ".aios", "workflow-activations", "host-transactions"))
	if err != nil || len(records) != 1 {
		t.Fatalf("prepared start transaction unavailable: %v", err)
	}
	state, err := storage.New(peer.Root)
	if err != nil {
		t.Fatal(err)
	}
	record, err := state.Journal(strings.TrimSuffix(records[0].Name(), ".json"))
	if err != nil {
		t.Fatal(err)
	}
	byID := peer.Invoke(t, "workflow.read", p.Object("workflowActivationId", record.Get("workflowActivationId")))
	_, found, err := func() (workflow.RexLookup, bool, error) {
		value, err := peer.WorkItemStatus(context.Background(), workflow.WorkItemSelector{WorkItemKey: "owned-index"})
		return value, value.Found, err
	}()
	peer.Assert(t, "actual-candidate-with-missing-index", err == nil && !found && p.Equal(byID.Get("workflow"), record.Get("candidate")), byID)
	beforeAdvance := peer.Count("workflow.advance")
	_, err = h.RecoverProjection(context.Background(), workflow.TransactionID(p.S(record.Get("transactionId"))))
	if err != nil {
		t.Fatal(err)
	}
	byKey := peer.Invoke(t, "workflow.read", p.Object("workItemKey", "owned-index"))
	peer.Assert(t, "public-repersist-repairs-only-index", p.Equal(byKey.Get("workflow"), record.Get("candidate")) && peer.Count("workflow.persist") == 2 && peer.Count("workflow.advance") == beforeAdvance, byKey)
}
