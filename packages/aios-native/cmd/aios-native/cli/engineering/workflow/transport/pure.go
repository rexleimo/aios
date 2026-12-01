package transport

import (
	"context"
	"fmt"
	host "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/catalogue"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	candidates "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/context"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"math"
	"os"
	"strings"
)

func known(value j.Value, err error) (j.Value, bool, error) { return value, true, err }

// Pure owns only SDK projection. Canonical policy, normalization and independent
// Rex calls remain in the existing Workflow packages.
func Pure(ctx context.Context, operation string, input j.Value, root, installation string) (j.Value, bool, error) {
	if strings.HasPrefix(operation, "recall.") {
		return known(recall.Frontend(ctx, strings.TrimPrefix(operation, "recall."), input))
	}
	if strings.HasPrefix(operation, "quality.") {
		evidenceRoot := p.S(p.Default(input.Get("evidenceRoot"), root))
		return known(catalogue.EvidenceProjection(strings.TrimPrefix(operation, "quality."), input, root, evidenceRoot))
	}
	if strings.HasPrefix(operation, "context.") {
		return known(contextProjection(ctx, operation, input, root))
	}
	switch operation {
	case "statusline.badge":
		return known(j.Str(policy.CavemanBadge(input)), nil)
	case "statusline.mode":
		return known(j.Str(policy.CavemanMode(p.S(input))), nil)
	case "statusline.compose":
		return known(j.Str(policy.ComposeStatusline(input.Get("cavemanMode"), input.Get("planState"), input.Get("progress"))), nil)
	case "statusline.path", "statusline.read":
		home, _ := os.UserHomeDir()
		if p.Has(input, "homeDir") {
			home = p.S(input.Get("homeDir"))
		}
		if operation == "statusline.path" {
			return known(j.Str(policy.CavemanFlag(input.Get("env"), home)), nil)
		}
		return known(j.Str(policy.ReadCaveman(input.Get("env"), home)), nil)
	case "recipes.summary":
		return known(catalogue.Summary(input), nil)
	case "plan.build":
		if err := p.ValidateBuild(input); err != nil {
			return known(j.Value{}, err)
		}
		return known(p.Build(input), nil)
	case "plan.route":
		return known(j.Str("unknown"), nil)
	case "plan.skills":
		return known(j.Arr(), nil)
	case "plan.markdown":
		return known(j.Str(p.Markdown(input)), nil)
	case "plan.gate":
		return known(p.Gate(input), nil)
	case "plan.progress":
		return known(p.Progress(input), nil)
	case "plan.task.normalize":
		return known(p.NormalizeTask(input.Get("raw"), int(p.Default(input.Get("index"), 0).JSNumber())), nil)
	case "plan.context.normalize":
		return known(p.ContextRequirement(input.Get("raw"), int(p.Default(input.Get("index"), 0).JSNumber())), nil)
	case "plan.evidence.normalize":
		return known(p.NormalizeEvidence(input), nil)
	case "plan.seed":
		return known(j.Arr(p.Seed(p.S(input.Get("objective")), p.S(input.Get("route")))...), nil)
	case "plan.canonical":
		id, err := p.Canonical(p.S(input))
		return known(j.Str(id), err)
	case "plan.canonicalize":
		raw := p.Trim(input)
		if raw == "" {
			return known(j.Str(""), nil)
		}
		return known(j.Str(p.Slug(raw)), nil)
	case "plan.show.text":
		return known(j.Str(p.ShowText(input)), nil)
	case "plan.show.html":
		return known(j.Str(p.HTML(input)), nil)
	case "plan.injection":
		return known(p.Injection(input), nil)
	case "policy.evaluate":
		return known(evaluate(ctx, input, root, installation))
	case "policy.mode":
		return known(j.Str(policy.Mode(p.S(input))), nil)
	case "policy.terminal":
		return known(j.Bool(policy.Terminal(input)), nil)
	case "policy.usable":
		return known(j.Bool(policy.Usable(input)), nil)
	case "policy.sameSession":
		return known(j.Bool(policy.SameSession(input.Get("plan"), input.Get("request"))), nil)
	case "policy.ack":
		return known(j.Bool(policy.Acknowledgement(p.S(input))), nil)
	case "policy.resume":
		return known(j.Bool(policy.Resume(p.S(input))), nil)
	case "policy.newObjective":
		return known(j.Bool(policy.NewObjective(p.S(input))), nil)
	case "policy.readonly":
		return known(j.Bool(false), nil)
	case "policy.flatten":
		return known(policy.Flatten(input), nil)
	case "policy.directive":
		return known(j.Str(policy.Directive(input.Get("decision"), input.Get("plan"), input.Get("command"), p.S(input.Get("mode")))), nil)
	case "software.describe":
		return known(policy.Describe(input), nil)
	case "provider.agent":
		return known(provider.Agent(p.S(input.Get("output")), input.Get("command")))
	case "provider.evidence":
		return known(provider.Evidence(input))
	case "provider.bind":
		return known(provider.Bind(input.Get("provider"), input.Get("refs")))
	case "catalogue.build":
		v, err := catalogue.Build(root, p.S(input.Get("evidenceRoot")))
		if err == nil && p.Has(input, "generatedAt") {
			v.Set("generatedAt", input.Get("generatedAt"))
		}
		return known(v, err)
	case "catalogue.prepare":
		return known(catalogue.Prepare(input.Get("command"), root, p.S(input.Get("evidenceRoot")), p.S(input.Get("workflowDirective")), p.S(input.Get("userRequest"))))
	}
	return j.Value{}, false, nil
}
func contextProjection(ctx context.Context, operation string, input j.Value, root string) (j.Value, error) {
	state, err := storage.New(root)
	if err != nil {
		return j.Value{}, err
	}
	id := p.S(p.Or(input.Get("taskId"), ""))
	c := candidates.Candidates{Store: state}
	switch operation {
	case "context.path":
		return j.Str(state.ContextPath(id)), nil
	case "context.read":
		return c.Read(id)
	}
	if !input.Get("rootDir").Truthy() {
		if operation == "context.propose" {
			return j.Value{}, fmt.Errorf("proposeTaskContextCandidates requires rootDir")
		}
		return j.Value{}, fmt.Errorf("confirmTaskContextCandidates requires rootDir")
	}
	var value j.Value
	err = storage.WithPlanning(ctx, state, func(ctx context.Context, session storage.PublicationIO) error {
		c := candidates.Candidates{Store: session}
		var e error
		switch operation {
		case "context.propose":
			maximum := p.Default(input.Get("maxCandidates"), 12).JSNumber()
			if math.IsNaN(maximum) || math.IsInf(maximum, 0) {
				maximum = 12
			}
			value, e = c.ProposeLimited(ctx, id, input.Get("targets"), p.S(p.Default(input.Get("proposedBy"), "unknown")), int(math.Floor(maximum)))
		case "context.confirm":
			value, e = c.Confirm(ctx, id, input.Get("refs"), p.S(p.Default(input.Get("confirmedBy"), "human-cli")))
		default:
			return fmt.Errorf("unknown context operation: %s", operation)
		}
		return e
	})
	return value, err
}
func evaluate(ctx context.Context, input j.Value, root, installation string) (j.Value, error) {
	value, err := policy.Evaluate(input.Get("request"), input.Get("plan"), input.Get("evaluation"))
	if err != policy.ErrRexRequired {
		return value, err
	}
	h, err := host.Default(root, installation)
	if err != nil {
		return j.Value{}, err
	}
	request := input.Get("request")
	turn := host.DeclaredTurn{Message: host.Text(p.S(request.Get("message"))), Client: host.Text(p.S(request.Get("client"))), SessionID: host.Text(p.S(request.Get("sessionId"))), PolicyMode: host.Text(p.S(request.Get("policyMode"))), NewWorkItem: request.Get("newWorkItem").Truthy(), ExplicitIntent: host.Optional[host.Value]{Present: true, Value: p.Bytes(p.Default(request.Get("explicitIntent"), nil), 0)}, WorkItem: host.Optional[host.Text]{Present: true, Value: host.Text(p.S(request.Get("workItemId")))}}
	for _, key := range []string{"observations", "completedCapabilities"} {
		if p.Has(request, key) {
			field := host.Optional[host.Array]{Present: true, Value: p.Bytes(request.Get(key), 0)}
			if key == "observations" {
				turn.Observations = field
			} else {
				turn.CompletedCapabilities = field
			}
		}
	}
	raw, err := h.EvaluatePolicy(ctx, host.PolicyInput{Turn: turn, Plan: host.PlanInspection{LegacyView: host.Optional[host.Object]{Present: true, Value: p.Bytes(p.Default(input.Get("plan"), nil), 0)}}})
	if err != nil {
		return j.Value{}, err
	}
	return j.Parse(raw)
}
