package inward

import (
	"context"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/dream/records"
)

func (o *Owner) WriteDreamProposal(ctx context.Context, proposal j.Value) (string, error) {
	return (records.Service{Canonical: o.store}).WriteProposal(ctx, proposal)
}
func (o *Owner) ListDreamProposals(ctx context.Context, options j.Value) (j.Value, error) {
	return (records.Service{Canonical: o.store}).List(ctx, options.Get("status"))
}
func (o *Owner) ReadDreamGovernanceReceipts(ctx context.Context, options j.Value) (j.Value, error) {
	return (records.Service{Canonical: o.store}).Receipts(ctx, options.Get("proposalId"))
}
func (o *Owner) InspectDreamProposal(ctx context.Context, options j.Value) (j.Value, error) {
	return j.Value{}, records.Inspect()
}
func (o *Owner) FoldDreamProposalStates(receipts j.Value) (j.Value, error) {
	return records.Fold(receipts)
}
func (o *Owner) DecideDreamGovernance(ctx context.Context, action, input j.Value) (j.Value, error) {
	identity, err := o.NormalizeRuntimeIdentity(input.Get("runtimeIdentity"))
	if err != nil {
		return j.Value{}, err
	}
	return (records.Service{Canonical: o.store}).Decide(ctx, action.JSString(), input, identity)
}
