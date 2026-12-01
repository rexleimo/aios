package adapters

import (
	"context"
	"encoding/json"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/delivery"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration"
)

// ContextDelivery adapts Team's DTOs to the canonical delivery owner. Packet,
// receipt, mutation and reconciliation semantics remain entirely with Service.
type ContextDelivery struct{ Service delivery.Service }

var _ orchestration.ContextPort = ContextDelivery{}

func (p ContextDelivery) Prepare(ctx context.Context, request orchestration.ContextRequest) (orchestration.ContextObservation, error) {
	observation, err := p.Service.Prepare(ctx, delivery.ContextRequest(request))
	return orchestration.ContextObservation(observation), err
}

func (p ContextDelivery) Begin(ctx context.Context, request orchestration.ContextRequest, observation orchestration.ContextObservation) (json.RawMessage, error) {
	return p.Service.Begin(ctx, delivery.ContextRequest(request), delivery.ContextObservation(observation))
}

func (p ContextDelivery) Finalize(ctx context.Context, request orchestration.ContextRequest, observation orchestration.ContextObservation, outcome json.RawMessage) (json.RawMessage, error) {
	return p.Service.Finalize(ctx, delivery.ContextRequest(request), delivery.ContextObservation(observation), outcome)
}
