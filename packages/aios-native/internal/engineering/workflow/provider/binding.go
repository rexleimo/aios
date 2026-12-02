package provider

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
)

// Bind selects only the host executable identity for a Rex-issued Agent Command.
func Bind(provider, refs p.Value) (p.Value, error) {
	if p.S(provider.Get("kind")) != "agent" {
		return provider, nil
	}
	id := p.S(provider.Get("id"))
	if !p.Includes("rex-specialist-review|ecc-specialist", id) || p.S(provider.Get("selector")) != "risk-domain" {
		if p.Trim(provider.Get("id")) == "" || p.Trim(provider.Get("role")) == "" {
			return p.Value{}, fmt.Errorf("concrete Agent Provider requires id and role")
		}
		return provider, nil
	}
	domains := []string{}
	for _, risk := range []string{"security", "react", "typescript"} {
		ref := "risk-domain:" + risk
		for _, x := range p.List(refs) {
			if p.Trim(x) == ref {
				return p.Object("kind", "agent", "id", "rex-"+risk+"-reviewer", "role", risk+"-reviewer", "abstractId", id, "selector", "risk-domain", "selectedBy", ref), nil
			}
		}
	}
	for _, x := range p.List(p.StringList(refs)) {
		if strings.HasPrefix(p.S(x), "risk-domain:") {
			domains = append(domains, p.S(x))
		}
	}
	label := strings.Join(domains, ", ")
	if label == "" {
		label = "(missing)"
	}
	return p.Value{}, fmt.Errorf("unsupported specialist risk domain: %s", label)
}
func BindDecision(evaluation p.Value, bindings ...p.Value) (p.Value, error) {
	decision := evaluation.Get("decision")
	if decision.Nullish() {
		return evaluation, nil
	}
	if decision.Get("blocked").Truthy() {
		decision.Set("provider", p.Null())
	} else {
		if len(bindings) > 0 {
			for _, binding := range p.List(bindings[0]) {
				if p.S(binding.Get("capabilityId")) == p.S(decision.Get("capabilityId")) {
					decision.Set("provider", binding.Get("provider"))
					break
				}
			}
		}
		binding, err := Bind(decision.Get("provider"), decision.Get("evidenceRefs"))
		if err != nil {
			return p.Value{}, err
		}
		decision.Set("provider", binding)
	}
	evaluation.Set("decision", decision)
	evaluation.Set("providerMode", p.Str("rex-native"))
	return evaluation, nil
}
func BindWorkflow(workflow p.Value, bindings ...p.Value) (p.Value, error) {
	command := workflow.Get("currentCommand")
	if !command.Nullish() {
		if len(bindings) > 0 {
			for _, binding := range p.List(bindings[0]) {
				if p.S(binding.Get("capabilityId")) == p.S(command.Get("capabilityId")) {
					command.Set("provider", binding.Get("provider"))
					break
				}
			}
		}
		refs := workflow.Get("currentActivation").Get("triggerEvidenceRefs")
		if !refs.Truthy() {
			refs = command.Get("triggerEvidenceRefs")
		}
		binding, err := Bind(command.Get("provider"), refs)
		if err != nil {
			return p.Value{}, err
		}
		command.Set("provider", binding)
		workflow.Set("currentCommand", command)
	}
	workflow.Set("aiosProviderMode", p.Str("rex-native"))
	return workflow, nil
}
func BindAdvance(advanced, bindings p.Value) (p.Value, error) {
	workflow, err := BindWorkflow(advanced.Get("workflow"), bindings)
	if err != nil {
		return p.Value{}, err
	}
	advanced.Set("workflow", workflow)
	next := advanced.Get("nextCapability")
	if next.Truthy() {
		next.Set("command", workflow.Get("currentCommand"))
		advanced.Set("nextCapability", next)
	} else {
		advanced.Set("nextCapability", p.Null())
	}
	return advanced, nil
}
