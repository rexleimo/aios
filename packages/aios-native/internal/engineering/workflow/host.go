// Package workflow coordinates native AIOS policy, canonical state and external Rex.
package workflow

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/projection"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/catalogue"
	candidates "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/context"
	"os"
)

func Evaluate(input PolicyInput) (Decision, error) {
	v, err := policy.Evaluate(request(input.Turn), decode(input.Plan.LegacyView.Value), decode(input.RexEvaluation.Value))
	if err != nil {
		return nil, err
	}
	return p.Bytes(v, 0), nil
}
func (h *Host) ListWorkflowRecipes(ctx context.Context, input RecipeRequest) (Object, error) {
	raw, err := h.config.Rex.Call(ctx, "catalog.get", p.Bytes(p.Obj(), 0))
	if err != nil {
		return nil, err
	}
	external, err := p.Parse(raw)
	if err != nil {
		return nil, err
	}
	value, err := catalogue.Recipes(input.SourceRoot, input.EvidenceRoot, input.GeneratedAt, external, decode(input.AgentCatalogue))
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) PreviewWorkflow(ctx context.Context, input RecipeRequest) (Object, error) {
	raw, err := h.ListWorkflowRecipes(ctx, input)
	if err != nil {
		return nil, err
	}
	value, err := catalogue.Preview(decode(raw), string(input.WorkflowID), string(input.Task))
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) Inspect(ctx context.Context) (PlanInspection, error) {
	return h.config.State.InspectPlan(ctx)
}
func (h *Host) ParseSkillOutput(ctx context.Context, output Text, activationID, capabilityID Text) (Object, error) {
	v, err := h.engine(h.state).ParseSkill(ctx, string(output), string(activationID), string(capabilityID))
	if err != nil {
		return nil, err
	}
	return p.Bytes(v, 0), nil
}
func (h *Host) Software(ctx context.Context, operation Text, input Object) (Object, error) {
	var v p.Value
	var err error
	options := decode(input)
	if operation == "definitions" || operation == "registry" {
		params := p.Obj()
		if p.Has(options.Get("options"), "profile") {
			params.Set("profile", options.Get("options").Get("profile"))
		}
		raw, e := h.config.Rex.Call(ctx, "catalog.get", p.Bytes(params, 0))
		if e != nil {
			return nil, e
		}
		v = catalogue.Definitions(decode(raw))
		if operation == "registry" {
			v = catalogue.Registry(decode(raw))
		}
	} else {
		v, err = provider.Software(ctx, string(operation), options, h.engine(h.state).Call)
	}
	if err != nil {
		return nil, err
	}
	return p.Bytes(v, 0), nil
}
func (h *Host) PrepareProvider(ctx context.Context, current Object) (Object, error) {
	return h.prepare(ctx, current, "", "")
}
func (h *Host) prepare(ctx context.Context, current Object, directive, user Text) (Object, error) {
	if h.config.Providers == nil {
		return nil, fmt.Errorf("native Provider catalogue adapter is required")
	}
	command, err := p.Parse(current)
	if err != nil {
		return nil, err
	}
	raw, err := h.config.Rex.Call(ctx, "workflow.find", p.Bytes(p.Object("activationId", command.Get("activationId")), 0))
	if err != nil {
		return nil, err
	}
	if !p.Equal(decode(raw).Get("command"), command) {
		return nil, fmt.Errorf("Provider command does not match stored activation command")
	}
	if preparer, ok := h.config.Providers.(AgentPreparationPort); ok {
		return preparer.Prepare(ctx, current, directive, user)
	}
	if directive != "" || user != "" {
		return nil, fmt.Errorf("native Provider catalogue adapter does not support prompt preparation")
	}
	return h.config.Providers.Resolve(ctx, current)
}
func (h *Host) PrepareAgent(ctx context.Context, current Object, directive, user Text) (PreparedAgent, error) {
	raw, err := h.prepare(ctx, current, directive, user)
	if err != nil {
		return PreparedAgent{}, err
	}
	value, err := p.Parse(raw)
	if err != nil {
		return PreparedAgent{}, err
	}
	return PreparedAgent{Command: p.Bytes(value.Get("command"), 0), Agent: p.Bytes(value.Get("agent"), 0), RoleCard: Text(p.S(value.Get("roleCard"))), Prompt: Text(p.S(value.Get("prompt")))}, nil
}
func (h *Host) PrepareAgentCommand(ctx context.Context, input AgentPreparationRequest) (PreparedAgent, error) {
	preparedHost := *h
	if input.SourceRoot != "" {
		preparedHost.config.Providers = providerResolver{installation: input.SourceRoot, evidenceRoot: input.EvidenceRoot}
	}
	return preparedHost.PrepareAgent(ctx, input.Command, input.WorkflowDirective, input.UserRequest)
}
func (h *Host) IngestProviderOutput(ctx context.Context, input ProviderOutput) (ProviderOutcome, error) {
	return h.CompleteProvider(ctx, input.Command, input.Output, input.ExitCode)
}
func (h *Host) EvaluateApply(ctx context.Context, input AutoGateRequest) (AutoGateView, error) {
	options := request(input.Turn)
	if input.Turn.WorkItem.Present {
		options.Set("workItem", p.Str(string(input.Turn.WorkItem.Value)))
	}
	options.Set("dryRun", p.Bool(input.DryRun))
	options.Set("source", p.Str(string(input.Source)))
	raw, err := h.Plan(ctx, PlanOperation{Kind: "auto-gate", Parameters: p.Bytes(options, 0)})
	if err != nil {
		return AutoGateView{}, err
	}
	value, err := p.Parse(raw)
	if err != nil {
		return AutoGateView{}, err
	}
	return AutoGateView{Disposition: Text(p.S(value.Get("decision").Get("disposition"))), ExecutionHost: Text(p.S(value.Get("decision").Get("executionHost"))), Directive: Text(p.S(value.Get("injection"))), Command: p.Bytes(p.Or(value.Get("capabilityCommand"), nil), 0), Result: raw}, nil
}
func (h *Host) CompleteProvider(ctx context.Context, current Object, output Text, exit int) (ProviderOutcome, error) {
	command, err := p.Parse(current)
	if err != nil {
		return ProviderOutcome{}, err
	}
	if command.Nullish() {
		return ProviderOutcome{Reason: "no-command"}, nil
	}
	outcome := ProviderOutcome{Required: true}
	if exit != 0 {
		outcome.Reason = "provider-exit-nonzero"
		return outcome, nil
	}
	raw, err := h.Ingest(ctx, ProviderCompletion{ExpectedCommand: current, Output: output, Origin: ProviderOrigin(p.S(command.Get("provider").Get("kind")))})
	if err != nil {
		return outcome, err
	}
	value, err := p.Parse(raw)
	if err != nil {
		return outcome, err
	}
	outcome.Ingested = value.Get("ingested").Truthy()
	outcome.Ingestion = raw
	outcome.Reason = Text(p.S(value.Get("reason")))
	outcome.Result = p.Bytes(p.Or(value.Get("result"), nil), 0)
	return outcome, nil
}
func (h *Host) Evaluate(ctx context.Context, turn DeclaredTurn) (Decision, error) {
	raw := request(turn)
	inspection, inspectErr := h.Inspect(ctx)
	if inspectErr != nil {
		return nil, inspectErr
	}
	active := decode(inspection.LegacyView.Value)
	return h.evaluatePolicy(ctx, raw, active)
}
func (h *Host) EvaluatePolicy(ctx context.Context, input PolicyInput) (Decision, error) {
	return h.evaluatePolicy(ctx, request(input.Turn), decode(input.Plan.LegacyView.Value))
}
func (h *Host) evaluatePolicy(ctx context.Context, raw, active p.Value) (Decision, error) {
	value, err := policy.Evaluate(raw, active, p.Null())
	if err == policy.ErrRexRequired {
		source := p.Object("message", raw.Get("message"), "explicitIntent", raw.Get("explicitIntent"))
		for _, key := range []string{"observations", "completedCapabilities"} {
			if p.Has(raw, key) {
				source.Set(key, raw.Get(key))
			}
		}
		result, e := h.config.Rex.Call(ctx, "request.evaluate", p.Bytes(p.Object("request", source), 0))
		if e != nil {
			return nil, e
		}
		evaluated, e := provider.BindDecision(decode(result))
		if e != nil {
			return nil, e
		}
		value, err = policy.Evaluate(raw, active, evaluated)
	}
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) engine(state WriteSession) projection.Engine {
	return projection.Engine{Root: h.config.Workspace.Root, State: state, Call: func(ctx context.Context, operation string, params p.Value) (p.Value, error) {
		raw, err := h.config.Rex.Call(ctx, operation, p.Bytes(params, 0))
		if err != nil {
			return p.Value{}, fmt.Errorf("%s: %w", operation, err)
		}
		return p.Parse(raw)
	}, Lookup: func(ctx context.Context, key string) (p.Value, bool, error) {
		result, err := h.config.Rex.WorkItemStatus(ctx, WorkItemSelector{key})
		if err != nil || !result.Found {
			return p.Value{}, result.Found, err
		}
		v, e := p.Parse(result.Presented)
		return v, true, e
	}}
}
func (h *Host) Plan(ctx context.Context, operation PlanOperation) (PlanResult, error) {
	options := decode(operation.Parameters)
	kind := string(operation.Kind)
	if kind == "start" {
		if err := p.ValidateStartCommand(options); err != nil {
			return nil, err
		}
	}
	switch kind {
	case "auto-gate", "always-on":
		if options.Get("workItem").Kind == p.StringKind {
			if options.Get("newWorkItem").Truthy() {
				return nil, fmt.Errorf("plan auto-gate cannot combine --new-work-item with --work-item: the id names one ledger, --new-work-item declares another")
			}
			if _, err := p.Canonical(p.S(options.Get("workItem"))); err != nil {
				return nil, err
			}
		}
		turn, review, err := policy.ParseGateTurn(options)
		if err != nil {
			return nil, err
		}
		if !review.Nullish() {
			observations, err := provider.PrepareReview(ctx, review, options.Get("observations"), options.Get("dryRun").Truthy(), h.engine(h.state).Call)
			if err != nil {
				return nil, err
			}
			turn.Observations = Optional[Object]{Present: true, Value: p.Bytes(observations, 0)}
		}
		inspection, err := h.Inspect(ctx)
		if err != nil {
			return nil, err
		}
		fingerprint := inspection.RawSHA256
		if !inspection.Raw.Present {
			fingerprint = "missing"
		}
		if inspection.State == PlanInaccessible {
			fingerprint = "unreadable"
		}
		decision, err := h.Evaluate(ctx, turn)
		if err != nil {
			return nil, err
		}
		return h.Apply(ctx, ApplyInput{Turn: turn, Decision: decision, ExpectedPlanFingerprint: fingerprint, DryRun: options.Get("dryRun").Truthy(), Source: Text(p.S(p.Or(options.Get("source"), "aios plan auto-gate")))})
	case "capability-evidence":
		return h.manual(ctx, options)
	case "inject":
		decision, err := h.Evaluate(ctx, turnFrom(options))
		if err != nil {
			return nil, err
		}
		d := decode(decision)
		active := p.Null()
		if p.S(d.Get("persistence")) == "reuse" {
			active = d.Get("plan")
		}
		return p.Bytes(p.Object("text", policy.Directive(d, active, p.Null(), p.S(options.Get("mode")))), 0), nil
	case "statusline":
		return p.Bytes(p.Object("text", Statusline(h.state.Read())), 0), nil
	case "task":
		if options.Get("proposeContext").Truthy() || options.Get("confirmContextCandidates").Truthy() {
			var result p.Value
			err := withPlanWriter(ctx, h.config.State, func(ctx context.Context, session WriteSession) error {
				var err error
				result, err = (candidates.Candidates{Store: session}).Run(ctx, options)
				return err
			})
			if err != nil {
				return nil, err
			}
			return p.Bytes(result, 0), nil
		}
	}
	var value p.Value
	var err error
	if p.Includes("start|set-status|task|add-evidence", kind) || p.Includes("show|review", kind) && (options.Get("html").Truthy() || p.Includes("html|both", p.S(options.Get("format")))) {
		err = withPlanWriter(ctx, h.config.State, func(ctx context.Context, session WriteSession) error {
			var e error
			value, e = p.Command(ctx, session, kind, options)
			return e
		})
	} else {
		value, err = p.Command(ctx, h.state, kind, options)
	}
	if err != nil {
		return nil, err
	}
	return p.Bytes(value, 0), nil
}
func (h *Host) Apply(ctx context.Context, input ApplyInput) (ApplyResult, error) {
	var result p.Value
	run := func(ctx context.Context, session WriteSession) error {
		var err error
		if input.ExpectedPlanFingerprint != "" {
			raw, e := session.Raw()
			if os.IsNotExist(e) && input.ExpectedPlanFingerprint == "missing" || e != nil && !os.IsNotExist(e) && input.ExpectedPlanFingerprint == "unreadable" {
				e = nil
			} else if Digest(p.Hash(raw)) != input.ExpectedPlanFingerprint {
				return projection.ErrPlanChanged
			}
			if e != nil {
				return e
			}
		}
		result, err = h.engine(session).Apply(ctx, request(input.Turn), decode(input.Decision), string(input.Source), input.DryRun)
		return err
	}
	var err error
	decision := decode(input.Decision)
	needsWriter := !decision.Get("capabilityDecision").Nullish() || p.Includes("create|reuse", p.S(decision.Get("persistence")))
	if input.DryRun || !needsWriter {
		result, err = h.engine(h.state).Apply(ctx, request(input.Turn), decode(input.Decision), string(input.Source), input.DryRun)
	} else {
		err = h.config.State.WithWriter(ctx, run)
	}
	if err != nil {
		return nil, err
	}
	return p.Bytes(result, 0), nil
}
func (h *Host) Ingest(ctx context.Context, input ProviderCompletion) (CapabilityResult, error) {
	var result p.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		var e error
		engine := h.engine(session)
		engine.RecordedAt = string(input.RecordedAt)
		result, e = engine.Ingest(ctx, decode(input.ExpectedCommand), string(input.Output), string(input.Origin))
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(result, 0), nil
}
func (h *Host) RecoverProjection(ctx context.Context, id TransactionID) (ProjectionResult, error) {
	var result p.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		var e error
		result, e = h.engine(session).Recover(ctx, string(id))
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(result, 0), nil
}
func (h *Host) manual(ctx context.Context, options p.Value) (CapabilityResult, error) {
	var result p.Value
	err := h.config.State.WithWriter(ctx, func(ctx context.Context, session WriteSession) error {
		var e error
		result, e = h.engine(session).Manual(ctx, options)
		return e
	})
	if err != nil {
		return nil, err
	}
	return p.Bytes(result, 0), nil
}
func ParseWorkflowCommand(message string) (string, p.Value) { return policy.ParseCommand(message) }
func ParseDeclaredTurn(options Object) DeclaredTurn         { return turnFrom(decode(options)) }
func Directive(decision, active, command p.Value, mode string) string {
	return policy.Directive(decision, active, command, mode)
}
func turnFrom(options p.Value) DeclaredTurn {
	return policy.ParseDeclaredTurn(options)
}
func Statusline(active p.Value) string {
	return policy.Statusline(active)
}
