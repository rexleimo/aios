// Package policy implements AIOS host policy over explicit declarations and Rex results.
package policy

import (
	"errors"
	"regexp"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

var ErrRexRequired = errors.New("public Rex evaluation is required")
var resume = regexp.MustCompile(`(?i)^(?:(?:please\s+)?(?:resume|continue|pick\s+up|carry\s+on|keep\s+going|go\s+on|next\s+step)|继续|接着|恢复|续上|往下做|接着做|接着改|下一步)[\s,;:!?。、，！？-]*`)
var ack = regexp.MustCompile(`(?i)^(?:ok(?:ay)?|yes|y|sure|approve[d]?|confirm(?:ed)?|go\s+ahead|sounds\s+good|可以的?|好的?|收到|同意|认可|确认|没问题)[\s,;:!?。、，！？-]*`)

func Text(v p.Value) string { return strings.Join(strings.Fields(p.S(v)), " ") }
func Intent(raw p.Value) string {
	if raw.Kind == p.ObjectKind {
		raw = p.First(raw.Get("intent"), raw.Get("kind"), raw.Get("route"), raw.Get("disposition"), raw.Get("action"))
	}
	return strings.ToLower(Text(raw))
}
func Mode(raw string) string {
	if strings.ToLower(strings.TrimSpace(raw)) == "strict" {
		return "strict"
	}
	return "adaptive"
}
func Usable(raw any) bool {
	plan := p.From(raw)
	return plan.Kind == p.ObjectKind && !p.Includes("done|blocked|cancelled|canceled|completed|failed|abandoned", strings.ToLower(Text(plan.Get("status"))))
}
func decision(disposition, reason string) p.Value {
	return p.Object("disposition", disposition, "continuation", "none", "persistence", "none", "requiredSkills", p.Arr(), "requiredAgent", nil, "requiresPreEditSafety", false, "verificationScope", "none", "routeHint", "none", "executionHost", "single", "reason", reason, "plan", nil, "capabilityDecision", nil, "action", "none")
}
func routeFromPlan(plan p.Value) string {
	route := strings.ToLower(Text(plan.Get("route")))
	if p.Includes("implement|debug|design|verify|ops|team|harness", route) {
		return route
	}
	return "implement"
}
func sameSession(plan, request p.Value) bool {
	pc, rc := strings.ToLower(Text(plan.Get("client"))), strings.ToLower(Text(request.Get("client")))
	if !Usable(plan) || pc == "" || rc == "" || pc == "unknown" || rc == "unknown" || pc != rc {
		return false
	}
	ps, rs := strings.ToLower(Text(plan.Get("sessionId"))), strings.ToLower(Text(request.Get("sessionId")))
	return ps == rs
}
func Evaluate(request, active, evaluation p.Value) (p.Value, error) {
	message := Text(request.Get("message"))
	intent := Intent(request.Get("explicitIntent"))
	if message == "" {
		return decision("noop", "empty-message"), nil
	}
	newObjective := intent == "review" || NewObjective(message)
	isResume := !newObjective && (p.Includes("continue|continuation|resume", intent) || resume.MatchString(message))
	isAck := !newObjective && (p.Includes("ack|acknowledgement|acknowledgment|confirm", intent) || Acknowledgement(message))
	if isResume || isAck {
		valid := Usable(active)
		why, continuation := "explicit-resume", "explicit-resume"
		missing := "resume-without-active-plan"
		if isAck {
			valid = sameSession(active, request)
			why = "same-session-acknowledgement"
			continuation = "same-session-ack"
			missing = "acknowledgement-without-same-session-plan"
		}
		if !valid {
			v := decision("direct", missing)
			v.Set("continuation", p.Str("missing"))
			v.Set("routeHint", p.Str("direct"))
			return v, nil
		}
		route := routeFromPlan(active)
		host := "single"
		if p.Includes("team|harness", route) {
			host = route
			route = "implement"
		}
		v := decision("direct", why)
		v.Set("continuation", p.Str(continuation))
		v.Set("persistence", p.Str("reuse"))
		v.Set("action", p.Str("reuse"))
		v.Set("routeHint", p.Str(route))
		v.Set("executionHost", p.Str(host))
		v.Set("plan", active)
		return v, nil
	}
	if intent == "noop" {
		return decision("noop", "explicit-noop-intent"), nil
	}
	if p.Includes("direct|read-only|readonly|analysis|status|explain", intent) {
		v := decision("direct", "explicit-direct-intent")
		v.Set("routeHint", p.Str("direct"))
		return v, nil
	}
	if evaluation.Nullish() {
		return p.Value{}, ErrRexRequired
	}
	capability := evaluation.Get("decision")
	if capability.Get("blocked").Truthy() {
		v := decision("blocked", p.S(p.Or(capability.Get("blockedReason"), "rex-capability-blocked")))
		v.Set("routeHint", p.Str("blocked"))
		v.Set("capabilityDecision", capability)
		return v, nil
	}
	id := p.S(capability.Get("capabilityId"))
	generic := "implement"
	switch intent {
	case "tickets":
		generic = "planning"
	case "spec", "grill":
		generic = "requirements"
	case "review", "verify":
		generic = "verify"
	case "debug", "team", "harness", "design", "ops":
		generic = intent
	}
	host := "single"
	if p.Includes("team|harness", p.S(evaluation.Get("promotion").Get("target"))) {
		host = p.S(evaluation.Get("promotion").Get("target"))
	} else if p.Includes("team|harness", generic) {
		host = generic
	}
	descriptor := Describe(capability)
	route := p.S(descriptor.Get("routeHint"))
	switch intent {
	case "grill", "spec":
		route = "requirements"
	case "tickets":
		route = "planning"
	case "review":
		route = "verify"
	case "debug":
		route = "debug"
	case "implement", "wayfinder":
		route = "implement"
	default:
		if generic == "ops" {
			route = "ops"
		}
	}
	plannedDefault := descriptor.Get("plannedByDefault").Bool
	mayEdit := descriptor.Get("mayEdit").Bool
	if capability.Nullish() {
		mayEdit = p.Includes("implement|debug|ops|team|harness", route)
	}
	planned := Mode(p.S(request.Get("policyMode"))) == "strict"
	if !planned {
		if !p.Includes("implement|direct|read-only|readonly|analysis|status|explain|debug|verify|ops|guarded|review", intent) {
			planned = p.Includes("planned|plan|tickets|spec|grill|team|harness|design|wayfinder", intent) || p.Includes("team|harness|design", route) || plannedDefault
		}
	}
	planned = planned || host != "single"
	disposition, persistence, verification := "guarded", "none", "focused"
	if planned {
		disposition = "planned"
		persistence = "create"
		verification = "full"
	}
	declared := p.Trim(request.Get("workItemId"))
	reuse := planned && !request.Get("newWorkItem").Truthy() && (declared == "" || declared == p.Trim(active.Get("workItemId"))) && Usable(active)
	if reuse {
		persistence = "reuse"
	}
	reason := "adaptive-guarded-change"
	if !capability.Nullish() {
		reason = "rex-capability-selected:" + id
	} else if planned {
		reason = "planned-substantive-change"
		if Mode(p.S(request.Get("policyMode"))) == "strict" {
			reason = "strict-substantive-change"
		}
	}
	v := decision(disposition, reason)
	v.Set("persistence", p.Str(persistence))
	action := persistence
	if persistence == "create" {
		action = "started"
	}
	v.Set("action", p.Str(action))
	v.Set("verificationScope", p.Str(verification))
	v.Set("routeHint", p.Str(route))
	v.Set("executionHost", p.Str(host))
	v.Set("capabilityDecision", capability)
	v.Set("requiresPreEditSafety", p.Bool(mayEdit))
	if reuse {
		v.Set("plan", active)
	}
	provider := capability.Get("provider")
	if p.S(provider.Get("kind")) == "skill" && provider.Get("id").Truthy() {
		v.Set("requiredSkills", p.Arr(provider.Get("id")))
	}
	if p.S(provider.Get("kind")) == "agent" {
		v.Set("requiredAgent", p.Or(provider.Get("id"), nil))
	}
	return v, nil
}
