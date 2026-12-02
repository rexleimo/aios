package inward

import (
	"context"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/dream/records"
)

func (o *Owner) WriteDreamProposal(ctx context.Context, proposal map[string]any) (string, error) {
	return (records.Service{Canonical: o.store}).WriteProposal(ctx, proposal)
}
func (o *Owner) ListDreamProposals(ctx context.Context, options map[string]any) ([]map[string]any, error) {
	return (records.Service{Canonical: o.store}).List(ctx, text(options["status"]))
}
func (o *Owner) ReadDreamGovernanceReceipts(ctx context.Context, options map[string]any) ([]map[string]any, error) {
	return (records.Service{Canonical: o.store}).Receipts(ctx, text(options["proposalId"]))
}
func (o *Owner) InspectDreamProposal(_ context.Context, _ map[string]any) (any, error) {
	return nil, records.Inspect()
}
func (o *Owner) FoldDreamProposalStates(receipts []map[string]any) map[string]map[string]any {
	return records.Fold(receipts)
}
func (o *Owner) DecideDreamGovernance(ctx context.Context, action string, input map[string]any) (map[string]any, error) {
	identity, err := o.NormalizeRuntimeIdentity(input["runtimeIdentity"])
	if err != nil {
		return nil, err
	}
	return (records.Service{Canonical: o.store}).Decide(ctx, action, input, identity)
}
