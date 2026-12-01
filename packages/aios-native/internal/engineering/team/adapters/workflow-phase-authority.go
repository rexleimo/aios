// Package adapters supplies the outer Team mapping to canonical Workflow ports.
// This file is a peer integration proposal, not a new Workflow authority.
package adapters

import (
	"context"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type PhaseAuthority struct {
	ResolveHost func(context.Context, string) (*workflow.Host, error)
}

var _ operations.PhaseAuthorityPort = PhaseAuthority{}

// BindPhase retains the source Team gate in operations.EvaluateLaunchGate.
// Only the launchSpec edit declaration selects the explicit evaluation input.
// Rex still evaluates and selects the actual capability and Provider.
func (a PhaseAuthority) BindPhase(ctx context.Context, root string, plan dag.Plan, job dag.Job, phase dag.Phase) (operations.Binding, error) {
	key := operations.WorkItemKey(job)
	if root == "" || key == "" {
		return operations.Binding{Reason: "rex-bind-missing-identity"}, nil
	}
	responsibility := phase.Responsibility
	if responsibility == "" {
		responsibility = job.Label
	}
	parts := []string{}
	for _, part := range []string{plan.Title, responsibility} {
		if part = text16.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	message := strings.Join(parts, " — ")
	if a.ResolveHost == nil {
		return operations.Binding{}, fmt.Errorf("phase binding requires a canonical Workflow host factory")
	}
	host, err := a.ResolveHost(ctx, root)
	if err != nil {
		return operations.Binding{}, err
	}
	intent := p.Of(nil)
	if job.Launch.Editable {
		intent = j.Str("implement")
	}
	raw, err := host.Software(ctx, "evaluate", p.Bytes(p.Object("request", p.Object("message", message, "explicitIntent", intent)), 0))
	if err != nil {
		return operations.Binding{}, err
	}
	evaluation, err := j.Parse(raw)
	if err != nil {
		return operations.Binding{}, err
	}
	decision := evaluation.Get("decision")
	if decision.Get("blocked").Truthy() {
		return operations.Binding{Reason: "rex-bind-blocked"}, nil
	}
	prefixes := job.Launch.Prefixes
	if prefixes == nil {
		prefixes = []string{}
	}
	binding := operations.Binding{OK: true, WorkItem: "work:" + key, Prefixes: prefixes}
	if !decision.Truthy() {
		binding.Skipped = true
		return binding, nil
	}
	request := p.Object("message", message, "ownedPathPrefixes", prefixes, "jobId", job.ID)
	raw, err = host.StoredCapability(ctx, "start", p.Bytes(p.Object("decision", decision, "workItemKey", binding.WorkItem, "request", request), 0))
	if err != nil {
		// Keep the original typed error, including PublicationError.TransactionID.
		return operations.Binding{}, err
	}
	stored, err := j.Parse(raw)
	if err != nil {
		return operations.Binding{}, err
	}
	binding.Activation = p.S(stored.Get("activation").Get("activationId"))
	binding.Capability = p.S(stored.Get("command").Get("capabilityId"))
	if binding.Capability == "" {
		binding.Capability = p.S(decision.Get("capabilityId"))
	}
	binding.Provider = p.S(stored.Get("command").Get("provider").Get("id"))
	binding.Stage = p.S(stored.Get("command").Get("stageId"))
	return binding, nil
}
