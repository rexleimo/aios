package failures_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestDeliveryUsesRealReceiptAndPreservesCallbackFailure(t *testing.T) {
	h, peer := fixture.Observed(t)
	red, green := peer.ReceiptPair(t)
	ctx := context.Background()
	scenario := p.Object("publicEntry", "Owned source-bound inert program", "setup", "Create green marker", "command", green.Get("receipt").Get("command"), "expected", "exit zero", "observed", "exit zero", "receiptRef", green.Get("ref"))
	input := p.Object("workItemKey", "owned-delivery", "baseline", scenario, "features", j.Arr(p.Object("id", "feature-one", "acceptance", "Exit zero", "verificationScenario", scenario)))
	started, err := h.StartDelivery(ctx, "owned-delivery", p.Bytes(input, 0))
	if err != nil {
		t.Fatal(err)
	}
	before, err := h.ReadDelivery(ctx, "owned-delivery")
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.RunDeliveryIteration(ctx, "owned-delivery", func(context.Context, workflow.DeliveryIteration) (workflow.Object, error) {
		return nil, errors.New("owned iteration callback failed")
	})
	after, readErr := h.ReadDelivery(ctx, "owned-delivery")
	peer.Assert(t, "delivery-callback-failure-preserves-envelope", err != nil && readErr == nil && bytes.Equal(before, after) && peer.Count("delivery.advance") == 0, p.Object("started", string(started), "callbackFailed", err != nil))
	invalid := p.Object("kind", "feature-verification-observed", "featureId", "feature-one", "receiptRef", red.Get("ref"))
	blocked, err := h.RunDeliveryIteration(ctx, "owned-delivery", func(context.Context, workflow.DeliveryIteration) (workflow.Object, error) {
		return p.Bytes(invalid, 0), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	blockedValue, _ := j.Parse(blocked)
	peer.Assert(t, "failing-receipt-retries-without-completion", p.S(blockedValue.Get("decision").Get("kind")) == "retry" && p.S(blockedValue.Get("ledger").Get("status")) == "active", blockedValue)
	valid := p.Object("kind", "feature-verification-observed", "featureId", "feature-one", "receiptRef", green.Get("ref"))
	advanced, err := h.RunDeliveryIteration(ctx, "owned-delivery", func(_ context.Context, iteration workflow.DeliveryIteration) (workflow.Object, error) {
		if iteration.DeliveryID != "owned-delivery" {
			t.Fatal("iteration id changed")
		}
		return p.Bytes(valid, 0), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	external := peer.Invoke(t, "delivery.advance", p.Object("ledger", blockedValue.Get("ledger"), "evidence", valid))
	native, _ := j.Parse(advanced)
	peer.Assert(t, "delivery-decision-is-external-output", p.Equal(external, native), native)
	target := filepath.Join(peer.Root, ".aios", "workflow-activations", "long-running-deliveries", "owned-delivery.json")
	if err = os.WriteFile(target, []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = h.ReadDelivery(ctx, "owned-delivery")
	peer.Assert(t, "corrupt-delivery-fails-closed", err != nil, p.Object("failed", err != nil))
}
