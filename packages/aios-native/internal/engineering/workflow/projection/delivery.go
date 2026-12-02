package projection

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
)

func (e Engine) StartDelivery(ctx context.Context, id string, input p.Value) (p.Value, error) {
	if _, err := storage.DeliveryID(id); err != nil {
		return p.Value{}, err
	}
	result, err := e.Call(ctx, "delivery.start", p.Object("input", input))
	if err != nil {
		return result, err
	}
	return e.State.SaveDelivery(id, result)
}
func (e Engine) DeliveryIteration(ctx context.Context, id string, run func(context.Context, p.Value) (p.Value, error)) (p.Value, error) {
	if run == nil {
		return p.Value{}, fmt.Errorf("long-running delivery iteration requires runIteration")
	}
	current, err := e.State.ReadDelivery(id)
	if err != nil {
		return current, err
	}
	if current.Nullish() {
		return p.Value{}, fmt.Errorf("long-running delivery not found: %s", id)
	}
	evidence, err := run(ctx, p.Object("deliveryId", id, "decision", current.Get("decision")))
	if err != nil {
		return p.Value{}, err
	}
	advanced, err := e.Call(ctx, "delivery.advance", p.Object("ledger", current.Get("ledger"), "evidence", evidence))
	if err != nil {
		return advanced, err
	}
	if _, err = e.State.SaveDelivery(id, advanced); err != nil {
		return p.Value{}, err
	}
	return advanced, nil
}
