package agents

import (
	"fmt"
	"regexp"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

const Begin = "<!-- AIOS-GENERATED: orchestrator-agents v1 -->"
const End = "<!-- END AIOS-GENERATED -->"
const schema = "scripts/lib/tooling/specs/registry/agent-handoff.schema.json"

func stripContract(text string) string {
	pattern := regexp.MustCompile(`(?i)\n*##\s*Output contract[^\n]*\n`)
	loc := pattern.FindStringIndex(text)
	if loc != nil {
		tail := text[loc[1]:]
		end := regexp.MustCompile(`\n##\s`).FindStringIndex(tail)
		if end == nil {
			text = text[:loc[0]] + "\n"
		} else {
			text = text[:loc[0]] + "\n" + tail[end[0]:]
		}
	}
	return strings.TrimSpace(regexp.MustCompile(`\n{3,}`).ReplaceAllString(text, "\n\n"))
}
func contextContract() string {
	return strings.Join([]string{"Subagent Context", "Use the brief, delivered task context and upstream handoffs. Do not rely on inheriting the parent conversation.", "Inspect the workspace and use available tools within existing access permissions. If a required fact remains unavailable after checking authorized sources, return blocked naming the missing item; do not invent it.", "Do not ask the parent to paste its transcript."}, "\n")
}
func handoff(agent *v.Value) string {
	rows := []string{"Output Contract", "For your final reply, output a single JSON object (no surrounding text) that conforms to `" + schema + "`.", "Perform the task and use available tools before the final reply; the JSON-only rule applies to that reply.", "", "Required fields:"}
	for _, key := range []string{"schemaVersion", "status", "fromRole", "toRole", "taskTitle", "contextSummary", "findings", "filesTouched", "openQuestions", "recommendations"} {
		rows = append(rows, "- "+key)
	}
	rows = append(rows, "", "Field constraints (a handoff that breaks these is rejected at the gate):", "- `schemaVersion` is the integer 1 — not a string like \"1.0\".", "- `status` is exactly one of: ready, blocked, needs-input, completed.", "- `findings`, `filesTouched`, `openQuestions`, `recommendations` are arrays of strings.", "- Do not add fields beyond the ones listed above.", "", "Set `fromRole="+field(agent, "role")+"` and `toRole="+field(agent, "handoffTarget")+"`.")
	return strings.Join(rows, "\n")
}
func quoted(text string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(text, `\`, `\\`), `"`, `\"`) + `"`
}
func jsonString(text string) string {
	raw, _ := v.NewString(text).Encode("", false)
	return string(raw)
}
func Render(client string, agent *v.Value) (string, string, error) {
	name := strings.ToLower(field(agent, "name"))
	role := strings.ToLower(field(agent, "role"))
	prompt := stripContract(field(agent, "systemPrompt"))
	description := field(agent, "description")
	if client == "codex" {
		instructions := strings.Join([]string{"Role: " + role, "", prompt, "", contextContract(), "", handoff(agent)}, "\n")
		return ".codex/agents/" + name + ".toml", strings.Join([]string{"# " + Begin, "name = " + jsonString(name), "description = " + jsonString(description), "developer_instructions = " + jsonString(instructions), "# " + End, ""}, "\n"), nil
	}
	body := strings.Join([]string{Begin, "", "Role: " + role, "", prompt, "", contextContract(), "", handoff(agent), "", End, ""}, "\n")
	if client == "opencode" {
		return ".opencode/agents/" + name + ".md", strings.Join([]string{"---", "name: " + name, "description: " + quoted(description), "mode: subagent", "hidden: true", "---", "", body}, "\n"), nil
	}
	if client != "claude" && client != "grok" {
		return "", "", fmt.Errorf("missing emitter for agent target: %s", client)
	}
	tools := []string{}
	for _, tool := range agent.Get("tools").Items {
		tools = append(tools, quoted(strings.TrimSpace(tool.CoerceString())))
	}
	text := strings.Join([]string{"---", "name: " + name, "description: " + quoted(description), "tools: [" + strings.Join(tools, ", ") + "]", "model: " + field(agent, "model"), "---", "", body}, "\n")
	return "." + client + "/agents/" + name + ".md", text, nil
}
