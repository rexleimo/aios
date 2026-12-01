package workflow

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/workflow/transport"
	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	host "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/projection"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// RunSDK transports only this closed operation set. It never accepts a Rex
// method, executable, source expression or authority acceptance marker.
func RunSDK(ctx context.Context, config Config) error {
	raw, err := io.ReadAll(config.Input)
	if err != nil {
		return err
	}
	input, err := j.Parse(raw)
	if err != nil {
		return err
	}
	result, err := sdk(ctx, p.S(input.Get("operation")), input.Get("input"), config)
	response := p.Object("ok", err == nil, "result", result)
	if err != nil {
		failure := p.Object("message", err.Error())
		var remote *rex.RemoteError
		if errors.As(err, &remote) {
			fields, parseErr := j.Parse(remote.Fields)
			if parseErr == nil && fields.Kind == j.Object {
				failure.Set("message", fields.Get("message"))
				failure.Set("name", fields.Get("name"))
				if p.Has(fields, "code") {
					failure.Set("code", fields.Get("code"))
				}
			} else {
				failure.Set("message", j.Str(remote.Message))
				failure.Set("name", j.Str(remote.Name))
				if len(remote.Code) > 0 {
					code, e := j.Parse(remote.Code)
					if e == nil {
						failure.Set("code", code)
					}
				}
			}
		}
		var classified interface{ JSClass() string }
		if errors.As(err, &classified) {
			failure.Set("name", j.Str(classified.JSClass()))
		}
		var publication *host.PublicationError
		if errors.As(err, &publication) {
			failure.Set("transactionId", j.Str(publication.TransactionID))
		}
		var code interface{ Code() string }
		if errors.As(err, &code) {
			failure.Set("code", j.Str(code.Code()))
		}
		response.Set("error", failure)
	}
	return write(config.Output, string(p.Bytes(response, 0))+"\n")
}
func surfaceConfig(v j.Value) surface.Config {
	out := surface.Config{Home: p.S(v.Get("homeDir")), DryRun: v.Get("dryRun").Truthy(), AdoptLegacySuperpowers: v.Get("adoptLegacySuperpowers").Truthy()}
	if v.Get("env").Kind == j.Object {
		out.Env = map[string]string{}
		for _, key := range v.Get("env").Keys() {
			out.Env[key] = p.S(v.Get("env").Get(key))
		}
	}
	return out
}
func sdk(ctx context.Context, operation string, input j.Value, config Config) (j.Value, error) {
	root := config.WorkspaceRoot
	if input.Get("rootDir").Truthy() {
		root = p.S(input.Get("rootDir"))
	}
	var err error
	root, err = filepath.Abs(root)
	if err != nil {
		return j.Value{}, err
	}
	switch operation {
	case "hook.client":
		env := input.Get("env")
		if env.Kind == j.Undefined {
			env = hookEnvironment()
		}
		return j.Str(hookClient(input.Get("payload"), env)), nil
	case "hook.claude", "hook.user":
		payload, e := j.Parse([]byte(p.S(p.Default(input.Get("stdinText"), ""))))
		if e != nil {
			payload = j.Obj()
		}
		options := p.Object("client", p.Default(input.Get("client"), "claude"))
		if operation == "hook.user" {
			client := input.Get("client")
			if client.Truthy() && p.S(client) != "all" {
				options.Set("client", j.Str(strings.ToLower(p.Trim(client))))
			} else {
				env := input.Get("env")
				if env.Kind == j.Undefined {
					env = hookEnvironment()
				}
				options.Set("client", j.Str(hookClient(payload, env)))
			}
		}
		view, e := hookView(ctx, root, installationRoot(config), options, payload, operation == "hook.user")
		if e != nil {
			return j.Value{}, e
		}
		out := p.Object("exitCode", view.Get("exitCode"), "output", view.Get("output"))
		if operation == "hook.user" {
			out.Set("client", view.Get("client"))
		} else {
			out.Set("directive", view.Get("directive"))
		}
		return out, nil
	case "surface.reconcile":
		return surface.Reconcile(ctx, surfaceConfig(input))
	case "surface.inspect":
		return surface.Inspect(root), nil
	case "surface.isRuntime":
		return j.Bool(surface.IsRuntime(root)), nil
	case "surface.prepare":
		return surface.Prepare(ctx, surface.Preparation{Root: root, Fix: input.Get("fix").Truthy(), Surface: surfaceConfig(input)})
	case "surface.ensure":
		return surface.Ensure(ctx, surface.Preparation{Root: root, Fix: input.Get("fix").Truthy()})
	case "workflow.command":
		return workflowCommand(ctx, input.Get("options"), Config{WorkspaceRoot: root, InstallationRoot: installationRoot(config)}, input.Get("workflowSurface"))
	}
	if value, handled, e := transport.Pure(ctx, operation, input, root, installationRoot(config)); handled {
		return value, e
	}
	state, err := storage.New(root)
	if err != nil {
		return j.Value{}, err
	}
	var value j.Value
	if p.Includes("runtime.ensure|runtime.mark|runtime.sync|runtime.verify", operation) {
		kind := operation[len("runtime."):]
		runtimeRoot := root
		if !input.Get("rootDir").Truthy() {
			runtimeRoot = ""
		}
		var logs []string
		run := func(ctx context.Context, session storage.PublicationIO) error {
			value, logs = projection.Runtime(ctx, runtimeRoot, kind, input, session)
			return nil
		}
		if kind == "ensure" || !policy.Usable(state.Read()) || runtimeRoot == "" {
			value, logs = projection.Runtime(ctx, runtimeRoot, kind, input, state)
		} else {
			err = storage.WithPlanning(ctx, state, run)
		}
		return p.Object("result", value, "logs", logs), err
	}
	switch operation {
	case "plan.read":
		return state.Read(), nil
	case "plan.start", "plan.open", "plan.status", "plan.task", "plan.evidence", "plan.replaceTasks", "plan.review":
		if operation == "plan.start" || operation == "plan.open" {
			if operation == "plan.start" && !input.Get("rootDir").Truthy() {
				return j.Value{}, fmt.Errorf("startPlan requires rootDir")
			}
			if operation == "plan.open" || input.Get("workItemId").Truthy() {
				if _, e := p.Canonical(p.S(input.Get("workItemId"))); e != nil {
					return j.Value{}, e
				}
			}
		}
		err = storage.WithPlanning(ctx, state, func(ctx context.Context, session storage.PublicationIO) error {
			var e error
			switch operation {
			case "plan.start":
				if !input.Get("rootDir").Truthy() {
					return fmt.Errorf("startPlan requires rootDir")
				}
				value, e = session.Start(input)
			case "plan.open":
				var created, recovered bool
				var plan j.Value
				plan, created, recovered, e = session.Open(input)
				value = p.Object("plan", plan, "created", created, "recovered", recovered)
			case "plan.status":
				value, e = session.Status(p.S(input.Get("status")), p.S(input.Get("note")), input.Get("force").Truthy())
			case "plan.task":
				value, e = session.Task(p.S(input.Get("taskId")), input.Get("options"))
			case "plan.evidence":
				value, e = session.Evidence(p.S(p.Default(input.Get("kind"), "note")), p.S(input.Get("value")))
			case "plan.replaceTasks":
				value = session.Read()
				if value.Nullish() {
					return fmt.Errorf("no active plan")
				}
				value.Set("tasks", input.Get("tasks"))
				value.Set("updatedAt", j.Str(p.Now()))
				value, e = session.Write(value)
			case "plan.review":
				value, e = session.WriteReview(p.HTML(input.Get("plan")))
			}
			return e
		})
		return value, err
	}
	newHost := host.Default
	if config.HostFactory != nil {
		newHost = config.HostFactory
	}
	h, err := newHost(root, installationRoot(config))
	if err != nil {
		return j.Value{}, err
	}
	var raw []byte
	switch operation {
	case "provider.skill":
		raw, err = h.ParseSkillOutput(ctx, host.Text(p.S(input.Get("output"))), host.Text(p.S(input.Get("activationId"))), host.Text(p.S(input.Get("capabilityId"))))
	case "software.bindings", "software.evaluate", "software.activation.start", "software.activation.advance", "software.workflow.start", "software.workflow.advance", "software.definitions", "software.registry", "software.delivery.advance", "software.bindDecision", "software.bindWorkflow", "software.bindAdvance":
		raw, err = h.Software(ctx, host.Text(strings.TrimPrefix(operation, "software.")), p.Bytes(input, 0))
	case "host.plan":
		raw, err = h.Plan(ctx, host.PlanOperation{Kind: host.PlanOperationKind(p.S(input.Get("kind"))), Parameters: p.Bytes(input.Get("options"), 0)})
	case "host.evaluate":
		if !p.Has(input, "policyMode") {
			input.Set("policyMode", j.Str(os.Getenv("AIOS_WORKFLOW_POLICY_MODE")))
		}
		raw, err = h.Evaluate(ctx, host.ParseDeclaredTurn(p.Bytes(input, 0)))
	case "gate.run", "gate.ensure":
		if operation == "gate.ensure" && input.Get("forceNew").Truthy() {
			input.Set("explicitIntent", j.Str("plan"))
		}
		raw, err = h.Plan(ctx, host.PlanOperation{Kind: "auto-gate", Parameters: p.Bytes(input, 0)})
		if err != nil {
			return j.Value{}, err
		}
		v, e := j.Parse(raw)
		if e != nil {
			return j.Value{}, e
		}
		v.Set("json", j.Bool(input.Get("json").Truthy()))
		if operation == "gate.ensure" {
			return p.Object("action", v.Get("action"), "state", v.Get("plan"), "created", v.Get("created"), "decision", v.Get("decision")), nil
		}
		return v, nil
	case "gate.apply":
		decision := input.Get("decision")
		if decision.Kind != j.Object && decision.Kind != j.Array {
			return p.Object("action", "none", "created", false, "plan", nil, "state", nil, "capabilityActivation", nil, "capabilityCommand", nil), nil
		}
		raw, err = h.Apply(ctx, host.ApplyInput{Turn: host.ParseDeclaredTurn(p.Bytes(input, 0)), Decision: p.Bytes(decision, 0), DryRun: input.Get("dryRun").Truthy(), Source: host.Text(p.S(p.Default(input.Get("source"), "auto-gate")))})
		if err != nil {
			return j.Value{}, err
		}
		value, e := j.Parse(raw)
		if e != nil {
			return j.Value{}, e
		}
		out := j.Obj()
		for _, key := range []string{"action", "created", "plan", "state", "capabilityActivation", "capabilityCommand"} {
			out.Set(key, value.Get(key))
		}
		return out, nil
	case "gate.directive":
		gate := input.Get("gateResult")
		decision := gate.Get("decision")
		if !decision.Truthy() {
			decisionRaw, e := h.Evaluate(ctx, host.ParseDeclaredTurn(p.Bytes(input, 0)))
			if e != nil {
				return j.Value{}, e
			}
			decision, e = j.Parse(decisionRaw)
			if e != nil {
				return j.Value{}, e
			}
		}
		plan := p.Or(gate.Get("plan"), nil)
		if plan.Nullish() && p.S(decision.Get("persistence")) == "reuse" {
			plan = decision.Get("plan")
		}
		command := p.Or(gate.Get("capabilityCommand"), nil)
		mode := "lean"
		if strings.ToLower(p.S(p.Or(input.Get("mode"), "lean"))) == "full" {
			mode = "full"
		}
		text := policy.Directive(decision, plan, command, mode)
		return p.Object("text", text, "plan", plan, "capabilityCommand", command, "decision", decision, "action", decision.Get("action"), "created", false, "mode", mode, "chars", len(text16.Units(text))), nil
	case "host.apply":
		raw, err = h.Apply(ctx, host.ApplyInput{Turn: host.ParseDeclaredTurn(p.Bytes(input, 0)), Decision: p.Bytes(input.Get("decision"), 0), DryRun: input.Get("dryRun").Truthy(), Source: host.Text(p.S(input.Get("source")))})
	case "host.ingest":
		raw, err = h.Ingest(ctx, host.ProviderCompletion{ExpectedCommand: p.Bytes(input.Get("command"), 0), Output: host.Text(p.S(input.Get("output"))), Origin: host.ProviderOrigin(p.S(input.Get("origin"))), RecordedAt: host.Text(p.S(input.Get("recordedAt")))})
	case "host.ingest-skill", "host.ingest-agent", "host.ingest-provider":
		origin := p.S(input.Get("command").Get("provider").Get("kind"))
		if operation == "host.ingest-agent" {
			origin = "agent"
		}
		raw, err = h.Ingest(ctx, host.ProviderCompletion{ExpectedCommand: p.Bytes(input.Get("command"), 0), Output: host.Text(p.S(input.Get("output"))), Origin: host.ProviderOrigin(origin), RecordedAt: host.Text(p.S(input.Get("recordedAt")))})
		if err != nil {
			return j.Value{}, err
		}
		v, e := j.Parse(raw)
		if e != nil {
			return j.Value{}, e
		}
		if operation == "host.ingest-skill" {
			out := j.Obj()
			for _, key := range []string{"ingested", "reason", "envelope", "result"} {
				out.Set(key, v.Get(key))
			}
			return out, nil
		}
		return v, nil
	case "stored.start", "stored.read", "stored.find", "stored.continue", "stored.advance", "stored.manual":
		kind := strings.TrimPrefix(operation, "stored.")
		if !input.Get("rootDir").Truthy() {
			if kind == "find" || kind == "continue" {
				return p.Of(nil), nil
			}
			return j.Value{}, fmt.Errorf("activation store requires rootDir")
		}
		raw, err = h.StoredCapability(ctx, host.Text(kind), p.Bytes(input, 0))
	case "delivery.read":
		raw, err = h.ReadDelivery(ctx, host.Text(p.S(input.Get("deliveryId"))))
	case "delivery.persist":
		if !input.Get("rootDir").Truthy() {
			return j.Value{}, fmt.Errorf("long-running delivery store requires rootDir")
		}
		raw, err = h.PersistDelivery(ctx, host.Text(p.S(input.Get("deliveryId"))), p.Bytes(input.Get("result"), 0))
	case "host.prepare":
		prepared, e := h.PrepareAgentCommand(ctx, host.AgentPreparationRequest{Command: p.Bytes(input.Get("command"), 0), SourceRoot: p.S(input.Get("sourceRoot")), EvidenceRoot: p.S(input.Get("evidenceRoot")), WorkflowDirective: host.Text(p.S(input.Get("workflowDirective"))), UserRequest: host.Text(p.S(input.Get("userRequest")))})
		if e != nil {
			return j.Value{}, e
		}
		a, _ := j.Parse(prepared.Command)
		b, _ := j.Parse(prepared.Agent)
		return p.Object("command", a, "agent", b, "roleCard", string(prepared.RoleCard), "prompt", string(prepared.Prompt)), nil
	case "recipes.list", "recipes.preview":
		request := host.RecipeRequest{SourceRoot: root, EvidenceRoot: p.S(input.Get("evidenceRoot")), GeneratedAt: p.S(input.Get("generatedAt")), WorkflowID: host.Text(p.S(p.Default(input.Get("workflowId"), "adaptive-software-delivery"))), Task: host.Text(p.S(p.Default(input.Get("task"), "")))}
		if p.Has(input, "agentCatalogue") {
			request.AgentCatalogue = p.Bytes(input.Get("agentCatalogue"), 0)
		}
		if operation == "recipes.list" {
			raw, err = h.ListWorkflowRecipes(ctx, request)
		} else {
			raw, err = h.PreviewWorkflow(ctx, request)
		}
	default:
		return j.Value{}, fmt.Errorf("unknown native Workflow SDK operation: %s", operation)
	}
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse(raw)
}
