// Package projection coordinates externally authoritative workflows and recoverable AIOS views.
package projection

import (
	"context"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	"strings"
)

var ErrPlanChanged = fmt.Errorf("workflow plan snapshot changed")

type Engine struct {
	Root       string
	RecordedAt string
	State      storage.PublicationIO
	Call       func(context.Context, string, p.Value) (p.Value, error)
	Lookup     func(context.Context, string) (p.Value, bool, error)
}

func (e Engine) locked(ctx context.Context, operation func() (p.Value, error)) (result p.Value, err error) {
	release, err := lease.LegacyRex(ctx, e.Root)
	if err != nil {
		return result, err
	}
	defer func() {
		if releaseErr := release(); err == nil {
			err = releaseErr
		}
	}()
	return operation()
}
func seal(workflow p.Value) p.Value {
	command := workflow.Get("currentCommand")
	if !command.Nullish() {
		command.Set("executionToken", p.Str(lease.Token()))
		workflow.Set("currentCommand", command)
	}
	workflow.Set("aiosProviderMode", p.Str("rex-native"))
	return workflow
}
func (e Engine) start(ctx context.Context, decision, request p.Value, key string, options p.Value) (p.Value, error) {
	return e.locked(ctx, func() (p.Value, error) {
		if err := e.State.CheckPending(); err != nil {
			return p.Value{}, err
		}
		presented, found, err := e.Lookup(ctx, key)
		if err != nil {
			return p.Value{}, err
		}
		if found && p.S(presented.Get("workflow").Get("status")) == "active" {
			want := reviewSnapshotRef(decision.Get("evidenceRefs"))
			have := reviewSnapshotRef(presented.Get("command").Get("triggerEvidenceRefs"))
			if want != have {
				return p.Value{}, fmt.Errorf("active review work item has a different snapshot; declare a new work item")
			}
			return e.project(presented, request)
		}
		catalog, err := e.Call(ctx, "catalog.get", p.Obj())
		if err != nil {
			return p.Value{}, err
		}
		params := p.Object("workflowActivationId", p.Default(options.Get("workflowActivationId"), "aios-"+lease.Token()), "workItemKey", key, "request", p.Or(request, p.Obj()), "decision", decision, "providerBindings", catalog.Get("rexNativeProviderBindings"), "activationIds", p.Arr(p.Default(options.Get("activationId"), lease.Token())))
		if e.RecordedAt != "" {
			params.Set("now", e.date())
		}
		workflow, err := e.Call(ctx, "workflow.start", params)
		if err != nil {
			return p.Value{}, err
		}
		workflow, err = provider.BindWorkflow(workflow, catalog.Get("rexNativeProviderBindings"))
		if err != nil {
			return p.Value{}, err
		}
		workflow = seal(workflow)
		if _, err = e.persist(ctx, "hosted-start", p.Null(), workflow, p.Obj()); err != nil {
			return p.Value{}, err
		}
		return e.project(p.Object("outcome", "started", "workflow", workflow, "command", workflow.Get("currentCommand"), "missingEvidence", p.Arr(), "stateRoot", e.State.Path(".rex-harness")), request)
	})
}
func (e Engine) project(presented, request p.Value) (p.Value, error) {
	workflow := presented.Get("workflow")
	activation := workflow.Get("currentActivation")
	id := p.S(activation.Get("activationId"))
	if id == "" {
		history := p.List(workflow.Get("activationHistory"))
		if len(history) > 0 {
			id = p.S(history[len(history)-1].Get("activationId"))
		}
	}
	artifacts, err := e.State.ReadArtifact(id)
	if id == "" {
		artifacts = p.Null()
		err = nil
	}
	if err != nil {
		return p.Value{}, err
	}
	return p.Object("schemaVersion", 1, "kind", "aios.rex-activation.v1", "outcome", presented.Get("outcome"), "activation", activation, "command", presented.Get("command"), "workflowActivationId", workflow.Get("workflowActivationId"), "missingEvidence", p.Or(presented.Get("missingEvidence"), p.Arr()), "artifacts", artifacts, "workItemKey", workflow.Get("workItemKey"), "request", request, "updatedAt", workflow.Get("updatedAt"), "workflow", workflow, "stateRoot", presented.Get("stateRoot")), nil
}
func (e Engine) Apply(ctx context.Context, request, decision p.Value, source string, dry bool) (p.Value, error) {
	active, capability := p.Null(), p.Null()
	created := false
	persistence := p.S(decision.Get("persistence"))
	message := p.S(request.Get("message"))
	declared := p.Trim(request.Get("workItemId"))
	if request.Get("newWorkItem").Truthy() && declared != "" {
		return p.Value{}, fmt.Errorf("plan auto-gate cannot combine --new-work-item with --work-item: the id names one ledger, --new-work-item declares another")
	}
	if declared != "" {
		id, err := p.Canonical(declared)
		if err != nil {
			return p.Value{}, err
		}
		declared = id
	}
	if !dry && persistence == "reuse" {
		active = decision.Get("plan")
	}
	if !dry && persistence == "create" {
		title, _ := policy.ParseCommand(message)
		title = policy.Text(p.Str(title))
		runes := []rune(title)
		if len(runes) > 72 {
			title = string(runes[:71]) + "..."
		}
		if title == "" {
			title = "user-request"
		}
		objective, _ := policy.ParseCommand(message)
		route := p.S(decision.Get("routeHint"))
		if p.Includes("team|harness", p.S(decision.Get("executionHost"))) {
			route = p.S(decision.Get("executionHost"))
		}
		if !p.Includes("design|implement|debug|verify|ops|team|harness", route) {
			route = "implement"
		}
		var err error
		active, err = e.State.Start(p.Object("title", title, "objective", objective, "workItemId", declared, "client", p.Or(request.Get("client"), "unknown"), "sessionId", p.Or(request.Get("sessionId"), ""), "source", source, "route", route, "skills", decision.Get("requiredSkills")))
		if err != nil {
			return p.Value{}, err
		}
		created = true
	}
	if !dry && (persistence == "reuse" || !decision.Get("capabilityDecision").Nullish()) {
		key := p.Trim(active.Get("workItemId"))
		if key == "" {
			key = p.Trim(active.Get("relativePath"))
		}
		if key == "" {
			intent := request.Get("explicitIntent")
			normalized := "null"
			if intent.Kind == p.StringKind {
				normalized = strings.ToLower(strings.TrimSpace(intent.Text))
			} else if !intent.Nullish() {
				normalized = string(p.Bytes(intent, 0))
			}
			identity := p.Object("message", policy.Text(p.Str(message)), "explicitIntent", normalized)
			if snapshot := reviewSnapshotRef(decision.Get("capabilityDecision").Get("evidenceRefs")); snapshot != "" {
				identity.Set("reviewSnapshot", p.Str(snapshot))
			}
			encoded := p.Bytes(identity, 0)
			key = "turn:" + p.S(p.Or(request.Get("client"), "unknown")) + ":" + p.S(p.Or(request.Get("sessionId"), "anonymous")) + ":" + p.Hash(encoded)[:16]
		}
		if persistence == "reuse" && reviewSnapshotRef(decision.Get("capabilityDecision").Get("evidenceRefs")) == "" {
			for _, candidate := range []string{p.Trim(active.Get("workItemId")), p.Trim(active.Get("relativePath"))} {
				if candidate == "" {
					continue
				}
				presented, found, err := e.Lookup(ctx, candidate)
				if err != nil {
					return p.Value{}, err
				}
				if found && p.S(presented.Get("workflow").Get("status")) == "active" && !presented.Get("command").Nullish() {
					capability, err = e.project(presented, p.Null())
					if err != nil {
						return p.Value{}, err
					}
					break
				}
			}
		}
		if capability.Nullish() && !decision.Get("capabilityDecision").Nullish() {
			input := p.Object("message", message, "explicitIntent", request.Get("explicitIntent"))
			if len(p.List(request.Get("observations"))) > 0 {
				input.Set("observations", request.Get("observations"))
			}
			var err error
			capability, err = e.start(ctx, decision.Get("capabilityDecision"), input, key, p.Obj())
			if err != nil {
				return p.Value{}, err
			}
		}
	}
	command := p.Or(capability.Get("command"), nil)
	return p.Object("ok", true, "policy", p.Object("schemaVersion", 2, "mode", policy.Mode(p.S(request.Get("policyMode"))), "description", "Risk-based workflow policy: persist plans only for planned work."), "action", decision.Get("action"), "created", created, "plan", active, "state", active, "capabilityActivation", p.Or(capability.Get("activation"), nil), "capabilityCommand", command, "injection", policy.Directive(decision, active, command, "lean"), "decision", decision, "dryRun", dry, "json", false), nil
}

func reviewSnapshotRef(refs p.Value) string {
	for _, ref := range p.List(refs) {
		if value := p.S(ref); strings.HasPrefix(value, "review-snapshot:") {
			return value
		}
	}
	return ""
}
