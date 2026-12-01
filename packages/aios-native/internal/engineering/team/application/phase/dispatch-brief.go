package phase

import (
	"errors"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func clean(values []string) []string {
	out := []string{}
	for _, value := range values {
		if value = text16.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func bullets(values []string, fallback string) string {
	values = clean(values)
	if len(values) == 0 {
		return fallback
	}
	return "- " + strings.Join(values, "\n- ")
}

// RenderDispatchBrief preserves the original foundation/agents/brief renderer.
// Only explicit task facts enter this packet; it never reads parent history.
func RenderDispatchBrief(in BriefRequest) (string, error) {
	in.Objective = text16.TrimSpace(in.Objective)
	if in.Objective == "" {
		return "", errors.New("invalid dispatch brief: objective is required")
	}
	lines := []string{"## Dispatch Brief", "", "Use this brief with the delivered task context and upstream handoffs. Do not rely on inheriting the parent conversation.", "Inspect the workspace and use available tools to discover relevant evidence within existing access permissions. Use general knowledge and reasoning; verify task-specific facts.", "", "- objective: " + in.Objective}
	if s := text16.TrimSpace(in.WorkItem); s != "" {
		lines = append(lines, "- workItemId: "+s)
	}
	if s := text16.TrimSpace(in.Role); s != "" {
		lines = append(lines, "- role: "+s)
	}
	lines = append(lines, "- outputSchema: scripts/lib/tooling/specs/registry/agent-handoff.schema.json", "", "### Ownership", bullets(in.Prefixes, "- (none declared: read-only)"), "Ownership limits edits; you may read related dependencies within existing access permissions.", "", "### Acceptance", bullets(in.Acceptance, "- (none declared: report how you verified the task)"), "", "### Upstream refs")
	refs := clean(in.Upstream)
	for i := range refs {
		refs[i] = "handoff: " + refs[i]
	}
	lines = append(lines, bullets(refs, "- (none declared)"), "", "### Forbidden", "- relying on implicit parent conversation history", "- reading the parent transcript", "- inventing unverified task facts", "", "If a required fact remains unavailable after checking authorized sources, return `blocked` naming the missing item and what you checked. Do not invent the answer or request the parent transcript.")
	return strings.Join(lines, "\n"), nil
}
