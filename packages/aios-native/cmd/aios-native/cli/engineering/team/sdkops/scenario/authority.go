package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (b Bindings) workflow(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	gate, err := operations.EvaluateLaunchGateWithError(ctx, setup.Workspace, fixture.Plan, fixture.Job, fixture.Phase, b.Application.Authority)
	if err != nil {
		return nil, err
	}
	if fixture.StaleEvidence {
		return b.staleEvidence(ctx, request.ScenarioID, gate, setup)
	}
	if !fixture.RescaffoldReadonly {
		return gate, nil
	}
	if b.Application.Workflow == nil || b.Application.Workflow.Host == nil {
		return nil, errors.New("canonical public Workflow plan owner unavailable")
	}
	options, err := text16.Marshal(map[string]any{"title": fixture.Plan.Title, "objective": fixture.Plan.Title, "source": "original readonly null-plan fixture"})
	if err != nil {
		return nil, err
	}
	plan, err := b.Application.Workflow.Host.Plan(ctx, workflow.PlanOperation{Kind: "start", Parameters: options})
	if err != nil {
		return nil, err
	}
	return map[string]any{"gate": gate, "plan": json.RawMessage(plan)}, nil
}

func (b Bindings) staleEvidence(ctx context.Context, scenarioID string, gate operations.LaunchGate, setup Setup) (any, error) {
	if gate.Binding == nil || gate.Binding.Activation == "" {
		return nil, errors.New("issued canonical Workflow command is required before stale-token injection")
	}
	parameters, err := text16.Marshal(map[string]any{"activationId": gate.Binding.Activation})
	if err != nil {
		return nil, err
	}
	stored, err := b.Application.Workflow.Host.StoredCapability(ctx, "read", parameters)
	if err != nil {
		return nil, err
	}
	value, err := j.Parse(stored)
	if err != nil {
		return nil, err
	}
	command := value.Get("command")
	if !command.Get("executionToken").Truthy() {
		return nil, errors.New("actual stored command has no execution token")
	}
	notify := func(kind string) error {
		return observerCall(ctx, setup, "/authority", map[string]any{"scenarioId": scenarioID, "op": "workflow-bind", "kind": kind, "activationId": gate.Binding.Activation})
	}
	if err = notify("before"); err != nil {
		return nil, err
	}
	command.Set("executionToken", j.Str(command.Get("executionToken").Text+"-unissued"))
	raw, err := command.MarshalJSON()
	if err != nil {
		return nil, err
	}
	outcome, workErr := b.Application.Workflow.Host.IngestProviderOutput(ctx, workflow.ProviderOutput{Command: raw, Output: "AIOS_REX_EVIDENCE={}", ExitCode: 0})
	if err = notify("after"); err != nil {
		return nil, errors.Join(workErr, err)
	}
	result := map[string]any{"outcome": outcome, "issuedActivation": gate.Binding.Activation}
	if workErr != nil {
		result["error"] = workErr.Error()
	}
	return result, nil
}
