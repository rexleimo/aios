package scenario

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (b Bindings) Execute(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b.Application == nil {
		return nil, errors.New("scenario requires actual collaboration application")
	}
	switch request.Op {
	case "work":
		return b.work(ctx, request)
	case "build-dispatch-plan":
		return b.dispatchPlan(ctx, request, setup)
	case "dispatch-jobs":
		return fixtures.DispatchJobs(request.Inputs)
	case "journal":
		return b.journal(ctx, request, setup)
	case "groupchat":
		return fixtures.Groupchat(request.Inputs)
	case "snapshot-rollback":
		return fixtures.Snapshot(request.Inputs, setup.Workspace)
	case "quota":
		return fixtures.Quota(request.Inputs)
	case "cadence-backoff":
		return b.cadence(ctx, request, setup)
	case "invoke-client":
		return b.invoke(ctx, request, fixture, setup)
	case "harness-command":
		return HarnessCommand(setup.Workspace, request.Inputs)
	case "pi-rpc":
		return runPi(ctx, request, fixture, setup)
	case "reconcile":
		if b.Reconciliation == nil {
			return nil, errors.New("missing canonical OwnerReconcilePort.ReconcileOwned(context.Context,string,json.RawMessage)(json.RawMessage,error); caller leaseVerdict cannot establish ownership")
		}
		return b.Reconciliation.ReconcileOwned(ctx, setup.Workspace, request.Inputs)
	case "retry-blocked":
		return b.replay(ctx, fixture)
	case "persist-dispatch":
		return b.persist(ctx, request, fixture, setup)
	case "team-operations":
		return b.teamOperations(ctx, fixture, setup)
	case "workflow-bind":
		return b.workflow(ctx, request, fixture, setup)
	case "feature-reachability":
		if b.NativeFeatures == nil {
			return nil, errors.New("missing canonical NativeFeaturePort.QualifyNative(context.Context,string,json.RawMessage)(json.RawMessage,error); feature availability requires actual selected binary and compiled source closure")
		}
		return b.NativeFeatures.QualifyNative(ctx, setup.Workspace, request.Inputs)
	default:
		if b.Direct == nil {
			return nil, errors.New("actual public SDK entry required")
		}
		raw, err := text16.Marshal(request)
		if err != nil {
			return nil, err
		}
		var output bytes.Buffer
		if err = b.Direct(ctx, bytes.NewReader(raw), &output); err != nil {
			return nil, err
		}
		if !json.Valid(output.Bytes()) {
			return nil, fmt.Errorf("actual SDK result is not a finite JSON value for %s", request.Op)
		}
		return json.RawMessage(output.Bytes()), nil
	}
}
