package policy

import (
	"fmt"
	"strings"
	"unicode"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// 仅识别完整的斜杠命令。连字符、其他标点和紧挨的正文均属于命令名。
func splitCommand(message string) (string, string) {
	value := strings.TrimSpace(message)
	if !strings.HasPrefix(value, "/") {
		return "", value
	}
	end := strings.IndexFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == ':' })
	if end < 0 {
		end = len(value)
	}
	switch name := strings.ToLower(value[1:end]); name {
	case "plan", "team", "subagent", "harness", "single", "grill", "spec", "tickets", "review", "implement", "debug", "wayfinder":
		return name, strings.TrimSpace(strings.TrimPrefix(value[end:], ":"))
	default:
		return "", value
	}
}

func ParseCommand(message string) (string, p.Value) {
	name, rest := splitCommand(message)
	if name == "" || name == "single" {
		return rest, p.Null()
	}
	if rest == "" {
		rest = strings.TrimSpace(message)
	}
	return rest, p.Str(Alias(name))
}
func Alias(intent string) string {
	aliases := map[string]string{"subagent": "team", "planning": "tickets", "ticket": "tickets", "implementation": "implement", "clarification": "grill", "clarify": "grill", "specification": "spec", "root-cause": "debug", "readonly": "read-only"}
	if alias := aliases[intent]; alias != "" {
		return alias
	}
	return intent
}
func Flatten(v p.Value) p.Value {
	out := p.Arr()
	for _, x := range p.List(v) {
		if x.Kind == p.StringKind {
			out.Items = append(out.Items, x)
		} else if x.Get("anyOf").Kind == p.ArrayKind {
			out.Items = append(out.Items, x.Get("anyOf").Items...)
		}
	}
	return out
}
func Directive(d, plan, command p.Value, mode string) string {
	if plan.Nullish() && command.Nullish() {
		return ""
	}
	lines := []string{"## AIOS WORKFLOW"}
	if !plan.Nullish() {
		lines = append(lines, fmt.Sprintf("plan: `%s` status=%s route=%s decision=%s", p.S(plan.Get("relativePath")), p.S(plan.Get("status")), p.S(p.First(d.Get("routeHint"), plan.Get("route"), p.Str("implement"))), p.S(p.Or(d.Get("action"), "none"))))
	} else {
		lines = append(lines, fmt.Sprintf("plan: none route=%s decision=%s", p.S(p.Or(d.Get("routeHint"), "implement")), p.S(p.Or(d.Get("action"), "none"))))
	}
	if progress := p.Progress(plan); !progress.Nullish() {
		lines = append(lines, fmt.Sprintf("progress: %s/%s tasks evidence=%s", progress.Get("tasksDone").String(), progress.Get("tasksTotal").String(), progress.Get("evidenceCount").String()))
		if progress.Get("nextTask").Truthy() {
			lines = append(lines, "next: "+p.S(progress.Get("nextTask").Get("id")))
		}
	}
	skills := []string{}
	for _, x := range p.List(d.Get("requiredSkills")) {
		skills = append(skills, x.String())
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
		snapshot := ""
		for _, ref := range p.List(command.Get("triggerEvidenceRefs")) {
			if strings.HasPrefix(p.S(ref), "review-snapshot:") {
				snapshot = p.S(ref)
				break
			}
		}
		if snapshot != "" {
			lines = append(lines, "review-input: `aios rex review-input --ref "+snapshot+"`")
		}
		if p.S(provider.Get("kind")) != "agent" {
			items := p.Arr()
			for _, kind := range Flatten(command.Get("expectedEvidence")).Items {
				refs := p.Arr(p.Str("artifact-or-command-ref"))
				if snapshot != "" {
					refs = p.Arr(p.Str(snapshot), p.Or(command.Get("review").Get("verdictRef"), "artifact:.rex-harness/review-"+p.S(command.Get("activationId"))+".json"))
				}
				items.Items = append(items.Items, p.Object("kind", kind, "refs", refs))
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
func join(v p.Value, separator string) string {
	parts := []string{}
	for _, x := range p.List(v) {
		parts = append(parts, x.String())
	}
	return strings.Join(parts, separator)
}
