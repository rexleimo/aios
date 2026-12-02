package provider

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type PublicCall func(context.Context, string, p.Value) (p.Value, error)

func fields(v p.Value, keys ...string) p.Value {
	out := p.Obj()
	for _, key := range keys {
		if p.Has(v, key) {
			out.Set(key, v.Get(key))
		}
	}
	return out
}
func requestFields(v p.Value) p.Value {
	return fields(v, "message", "explicitIntent", "observations", "completedCapabilities", "testabilityDecision", "requirementsDecision", "profile")
}

// Software adapts the existing AIOS executable bindings around unchanged Rex
// APIs. It does not persist workflows or implement semantic transitions.
func Software(ctx context.Context, operation string, input p.Value, call PublicCall) (p.Value, error) {
	if operation == "delivery.advance" {
		return call(ctx, "delivery.advance", p.Object("ledger", input.Get("ledger"), "evidence", input.Get("evidence")))
	}
	if operation == "activation.advance" {
		return p.Value{}, fmt.Errorf("advanceAiosCapabilityActivation was removed: evidence must pass validateCommandEvidence first; use the rex-activation-store submit path")
	}
	catalog, err := call(ctx, "catalog.get", p.Obj())
	if err != nil {
		return p.Value{}, err
	}
	bindings := catalog.Get("rexNativeProviderBindings")
	options := input.Get("options")
	switch operation {
	case "bindings":
		return bindings, nil
	case "bindDecision":
		return BindDecision(input.Get("result"), bindings)
	case "bindWorkflow":
		return BindWorkflow(input.Get("result"), bindings)
	case "bindAdvance":
		return BindAdvance(input.Get("result"), bindings)
	case "evaluate":
		request := requestFields(input.Get("request"))
		result, err := call(ctx, "request.evaluate", p.Object("request", request))
		if err != nil {
			return p.Value{}, err
		}
		return BindDecision(result, bindings)
	case "activation.start":
		decision := input.Get("decision")
		opts := fields(options, "activationId", "profile")
		activation, err := call(ctx, "activation.start", p.Object("decision", decision, "options", opts))
		if err != nil {
			return p.Value{}, err
		}
		list := p.Arr(append(p.List(bindings), p.Object("capabilityId", decision.Get("capabilityId"), "provider", decision.Get("provider")))...)
		commandOptions := fields(options, "profile")
		commandOptions.Set("providerBindings", list)
		command, err := call(ctx, "activation.command", p.Object("activation", activation, "options", commandOptions))
		return p.Object("activation", activation, "command", command), err
	case "workflow.start":
		request := p.Or(options.Get("request"), p.Obj())
		evaluation := p.Null()
		if options.Get("decision").Truthy() {
			evaluation, err = BindDecision(p.Object("facts", p.Arr(), "decision", options.Get("decision"), "promotion", nil, "requirementsDecision", p.First(options.Get("requirementsDecision"), request.Get("requirementsDecision"), p.Null())), bindings)
		} else {
			evaluation, err = call(ctx, "request.evaluate", p.Object("request", requestFields(request)))
			if err == nil {
				evaluation, err = BindDecision(evaluation, bindings)
			}
		}
		if err != nil {
			return p.Value{}, err
		}
		params := fields(options, "workflowActivationId", "workItemKey", "profile", "activationIds", "now")
		params.Set("request", request)
		params.Set("evaluation", evaluation)
		params.Set("providerBindings", bindings)
		workflow, err := call(ctx, "workflow.start", params)
		if err != nil {
			return p.Value{}, err
		}
		return BindWorkflow(workflow, bindings)
	case "workflow.advance":
		opts := fields(options, "testabilityDecision", "requirementsDecision", "activationIds", "now")
		opts.Set("providerBindings", bindings)
		advanced, err := call(ctx, "workflow.advance", p.Object("workflow", input.Get("workflow"), "evidence", p.Default(input.Get("evidence"), p.Arr()), "options", opts))
		if err != nil {
			return p.Value{}, err
		}
		return BindAdvance(advanced, bindings)
	}
	return p.Value{}, fmt.Errorf("unknown AIOS software adapter operation: %s", operation)
}
