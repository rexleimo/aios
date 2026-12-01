package emit

import (
	"regexp"
	"strconv"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func OpenCodeConfig(env map[string]string) *v.Value {
	agent := v.NewObject(v.Field("description", v.NewString("AIOS strict primary agent for skill enforcement, turn compression, and verification.")), v.Field("mode", v.NewString("primary")), v.Field("tools", v.NewObject(v.Field("read", v.NewBool(true)), v.Field("bash", v.NewBool(true)), v.Field("write", v.NewBool(true)), v.Field("edit", v.NewBool(true)), v.Field("changed-files", v.NewBool(true)))))
	raw := strings.ToLower(strings.TrimSpace(env["AIOS_OPENCODE_MAX_STEPS"]))
	unlimited := false
	for _, value := range []string{"0", "off", "none", "unlimited", "infinite", "unbounded"} {
		unlimited = unlimited || raw == value
	}
	if !unlimited {
		steps := 500
		if match := regexp.MustCompile(`^[+-]?\d+`).FindString(raw); match != "" {
			if value, err := strconv.Atoi(match); err == nil && value > 0 {
				steps = value
			}
		}
		agent.Set("steps", v.NewNumber(float64(steps)))
	}
	command := v.NewObject()
	for _, entry := range []struct{ name, description, template string }{
		{"verify", "Run AIOS verification loop and report fresh evidence.", `Use verification-before-completion, then run the relevant AIOS quality gate.\n\n$ARGUMENTS`},
		{"changed-files", "Show files changed in the current AIOS session.", `Run: aios session changed-files --json\n\n$ARGUMENTS`},
		{"skill-comply", "Generate AIOS skill compliance scenarios for a skill/rule/agent file.", "Run: aios skill comply $ARGUMENTS --dry-run --json"},
		{"skill-health", "Show AIOS skill health and failure clusters.", `Run: aios skill health --json\n\n$ARGUMENTS`},
	} {
		command.Set(entry.name, v.NewObject(v.Field("description", v.NewString(entry.description)), v.Field("template", v.NewString(entry.template)), v.Field("agent", v.NewString("aios-build"))))
	}
	return v.NewObject(v.Field("$schema", v.NewString("https://opencode.ai/config.json")), v.Field("default_agent", v.NewString("aios-build")), v.Field("instructions", v.NewArray(v.NewString("AGENTS.md"), v.NewString(".opencode/agent/aios-build.md"))), v.Field("skills", v.NewObject(v.Field("paths", v.NewArray(v.NewString(".opencode/skills"))))), v.Field("agent", v.NewObject(v.Field("aios-build", agent))), v.Field("experimental", v.NewObject(v.Field("mcp_timeout", v.NewNumber(90000)))), v.Field("command", command), v.Field("permission", v.NewObject(v.Field("mcp_*", v.NewString("ask")))))
}

func StrictAgent() string {
	return strings.Join([]string{
		"---", "name: aios-build", `description: "AIOS primary agent that applies adaptive workflow policy, ContextDB turn compression, and verification gates."`, "mode: primary", "---", "",
		"<!-- AIOS NATIVE BEGIN -->", "# AIOS Strict OpenCode Agent", "", "You are the mandatory AIOS build agent for OpenCode in this repository.", "", "Workflow requirements:",
		"- Evaluate the AIOS workflow policy before selecting a skill. It returns `direct`, `guarded`, and `planned` dispositions.",
		"- `direct`: answer or inspect without a persistent plan or fixed skill chain.",
		"- `guarded`: make a small clear change only after `pre-edit-safety-gate`, then run focused verification.",
		"- `planned`: create or reuse one work-item plan, then invoke only the Provider selected by the current Rex Capability Command.",
		"- Before the first edit in one cohesive guarded or planned batch, invoke `pre-edit-safety-gate`; do not repeat it before every file edit.",
		"- Before claiming completion, invoke `verification-before-completion` once and report focused fresh evidence only.",
		"- Keep live work inside the AIOS-managed runner so pre_send and post_receive compression both run.", "", "Runtime budgets:",
		"- Finish the objective in this session: keep executing verifiable steps until every acceptance criterion is met, the user asks you to stop, or you are genuinely blocked. Do not stop at a partial status report and do not hand work to a \"next session\".",
		"- Treat one user request as one work item. Only stop early when the work is complete or you hit a real blocker; record the exact blocker instead of a to-do list for later.",
		"- Use at most three code-review-graph calls per work item. Never follow `next_tool_suggestions` recursively.",
		"- Give shell commands an explicit timeout when they can block. Use 120 seconds by default and extend only for a known long build or test.",
		"- Close every browser profile after browser work unless the user explicitly asks to keep it open.", "", "OpenCode provider resolution:",
		"- Prefer the canonical bundled Rex Provider named by the current command.",
		"- Do not substitute compatibility playbooks for a Rex Provider or use them to advance a Rex activation.", "", "Fail-closed rule:",
		"- If a policy-selected required skill is unavailable, stop and report the missing skill instead of continuing ad hoc. Do not block `direct` work on an unrelated skill.",
		"- If AIOS turn compression is bypassed or direct native execution is blocked, restart through the AIOS-managed runner.", "", "<!-- AIOS NATIVE END -->", "",
	}, "\n")
}
