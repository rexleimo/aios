package policy

import (
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"regexp"
	"strings"
)

var workflowCommand = regexp.MustCompile(`(?i)^/(plan|team|subagent|harness|single|grill|spec|tickets|review|implement|debug|wayfinder)\b[:\s-]*`)

func ParseCommand(message string) (string, j.Value) {
	value := text16.TrimSpace(message)
	match := workflowCommand.FindStringSubmatch(value)
	if match == nil {
		return value, p.Of(nil)
	}
	intent := strings.ToLower(match[1])
	if intent == "single" {
		return strings.TrimSpace(value[len(match[0]):]), p.Of(nil)
	}
	if intent == "subagent" {
		intent = "team"
	}
	rest := text16.TrimSpace(value[len(match[0]):])
	if rest == "" {
		rest = value
	}
	return rest, j.Str(intent)
}
func Alias(intent string) string {
	aliases := map[string]string{"subagent": "team", "planning": "tickets", "ticket": "tickets", "implementation": "implement", "clarification": "grill", "clarify": "grill", "specification": "spec", "root-cause": "debug", "readonly": "read-only"}
	if alias := aliases[intent]; alias != "" {
		return alias
	}
	return intent
}
func Flatten(v j.Value) j.Value {
	out := j.Arr()
	for _, x := range p.List(v) {
		if x.Kind == j.String {
			out.Items = append(out.Items, x)
		} else if x.Get("anyOf").Kind == j.Array {
			out.Items = append(out.Items, x.Get("anyOf").Items...)
		}
	}
	return out
}
func Directive(d, plan, command j.Value, mode string) string {
	if plan.Nullish() && command.Nullish() {
		return ""
	}
	lines := []string{"## AIOS WORKFLOW"}
	if !plan.Nullish() {
		lines = append(lines, fmt.Sprintf("plan: `%s` status=%s route=%s decision=%s", p.S(plan.Get("relativePath")), p.S(plan.Get("status")), p.S(j.First(d.Get("routeHint"), plan.Get("route"), j.Str("implement"))), p.S(p.Or(d.Get("action"), "none"))))
	} else {
		lines = append(lines, fmt.Sprintf("plan: none route=%s decision=%s", p.S(p.Or(d.Get("routeHint"), "implement")), p.S(p.Or(d.Get("action"), "none"))))
	}
	if progress := p.Progress(plan); !progress.Nullish() {
		lines = append(lines, fmt.Sprintf("progress: %s/%s tasks evidence=%s", progress.Get("tasksDone").JSString(), progress.Get("tasksTotal").JSString(), progress.Get("evidenceCount").JSString()))
		if progress.Get("nextTask").Truthy() {
			lines = append(lines, "next: "+p.S(progress.Get("nextTask").Get("id")))
		}
	}
	skills := []string{}
	for _, x := range p.List(d.Get("requiredSkills")) {
		skills = append(skills, x.JSString())
	}
	if len(skills) > 0 {
		lines = append(lines, "skills: "+strings.Join(skills, " -> "))
	}
	provider := command.Get("provider")
	agent := p.S(d.Get("requiredAgent"))
	if p.S(provider.Get("kind")) == "agent" {
		agent = p.S(provider.Get("id"))
	}
	if agent != "" {
		line := "agent: " + agent
		if provider.Get("role").Truthy() {
			line += " role=" + p.S(provider.Get("role"))
		}
		lines = append(lines, line)
	}
	if !command.Nullish() {
		lines = append(lines, fmt.Sprintf("capability: %s recipe=%s stage=%s", p.S(command.Get("capabilityId")), p.S(command.Get("recipeId")), p.S(command.Get("stageId"))))
		if command.Get("reasonCode").Truthy() {
			lines = append(lines, "trigger: "+p.S(command.Get("reasonCode"))+" refs="+join(command.Get("triggerEvidenceRefs"), ", "))
		}
		lines = append(lines, "provider: "+p.S(provider.Get("kind"))+":"+p.S(provider.Get("id")), "objective: "+p.S(command.Get("objective")), "expected-evidence: "+join(Flatten(command.Get("expectedEvidence")), ", "))
		if p.S(provider.Get("kind")) != "agent" {
			items := j.Arr()
			for _, kind := range Flatten(command.Get("expectedEvidence")).Items {
				items.Items = append(items.Items, p.Object("kind", kind, "refs", j.Arr(j.Str("artifact-or-command-ref"))))
			}
			lines = append(lines, "evidence-output: End the Provider response with exactly one line: AIOS_REX_EVIDENCE="+string(p.Bytes(p.Object("schemaVersion", 1, "activationId", command.Get("activationId"), "evidence", items), 0)), "evidence-rule: Report only refs that actually exist; do not invoke the next Provider.")
		} else {
			lines = append(lines, "handoff-output: Return exactly one JSON handoff object; do not output AIOS_REX_EVIDENCE.", "handoff-rule: agentId and role must match the current Provider; do not invoke the next Provider.")
		}
	}
	if strings.ToLower(mode) == "full" {
		lines = append(lines, "workflow: "+p.S(p.Or(d.Get("disposition"), "planned"))+" persistence="+p.S(p.Or(d.Get("persistence"), "none")), "Record plan evidence before marking the active plan done.")
	}
	return strings.Join(lines, "\n") + "\n"
}
func join(v j.Value, separator string) string {
	parts := []string{}
	for _, x := range p.List(v) {
		parts = append(parts, x.JSString())
	}
	return strings.Join(parts, separator)
}
