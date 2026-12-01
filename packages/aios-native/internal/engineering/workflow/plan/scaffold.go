package plan

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

func Slug(raw string) string {
	var b strings.Builder
	dash := false
	for _, r := range text16.RootLower(text16.TrimSpace(raw)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r >= 0x4e00 && r <= 0x9fff || r == 'ſ' {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	s := text16.FromUnits(slice(text16.Units(b.String()), 64))
	if s == "" {
		s = "plan"
	}
	return s
}
func slice[T any](values []T, n int) []T {
	if len(values) > n {
		return values[:n]
	}
	return values
}
func Canonical(raw string) (string, error) {
	s := text16.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("work item id must not be empty")
	}
	if strings.Contains(s, "..") || strings.ContainsAny(s, "/\\:*?\"<>|") {
		return "", fmt.Errorf("unsafe work item id: %s", s)
	}
	for _, r := range s {
		if r < 32 {
			return "", fmt.Errorf("unsafe work item id: %s", s)
		}
	}
	return Slug(s), nil
}
func Seed(objective, route string) []Value {
	title := strings.Split(strings.ReplaceAll(objective, "\r\n", "\n"), "\n")[0]
	title = strings.Join(strings.FieldsFunc(title, text16.IsSpace), " ")
	if title == "" {
		title = "user request"
	}
	title = text16.FromUnits(slice(text16.Units(title), 72))
	tasks := []Value{Object("id", "t1-understand", "title", "Clarify objective: "+title, "status", "pending", "acceptance", "Objective restated; constraints listed", "dependsOn", j.Arr())}
	type row struct{ id, title, acceptance string }
	var rows []row
	switch route {
	case "design":
		rows = []row{{"t2-options", "Explore approaches and pick one", "Chosen approach + rejected alternatives written in plan"}, {"t3-plan", "Write executable task plan", "Tasks have acceptance criteria"}, {"t4-verify-gate", "Define verification evidence", "Tests/commands listed before implementation"}}
	case "debug":
		rows = []row{{"t2-repro", "Reproduce and isolate failure", "Failing command/log captured as evidence"}, {"t3-fix", "Implement fix", "Root cause addressed in code"}, {"t4-verify", "Verify fix", "Previously failing check now passes (evidence attached)"}}
	case "verify":
		rows = []row{{"t2-run-checks", "Run verification suite", "Commands executed with recorded output paths/summaries"}, {"t3-report", "Report gaps and next actions", "Failures listed with owners/next steps"}}
	default:
		rows = []row{{"t2-plan", "Break work into executable tasks", "Plan tasks updated beyond scaffold if needed"}, {"t3-implement", "Implement changes", "Code changes match objective"}, {"t4-verify", "Verify with tests/checks", "Evidence recorded (command or artifact path)"}}
	}
	previous := "t1-understand"
	for _, r := range rows {
		tasks = append(tasks, Object("id", r.id, "title", r.title, "status", "pending", "acceptance", r.acceptance, "dependsOn", j.Arr(j.Str(previous))))
		previous = r.id
	}
	return tasks
}
func Markdown(v Value) string {
	lines := []string{"# " + Default(v.Get("title"), "Untitled plan").JSString(), "", fmt.Sprintf("> AIOS Planning Contract (schema v%s)", Default(v.Get("schemaVersion"), 3).JSString()), "> created: " + Default(v.Get("createdAt"), Now()).JSString(), "> client: " + Default(v.Get("client"), "unknown").JSString()}
	if v.Get("sessionId").Truthy() {
		lines = append(lines, "> session: "+S(v.Get("sessionId")))
	}
	lines = append(lines, "> source: "+Default(v.Get("source"), "aios-plan").JSString(), "> route: "+Default(v.Get("route"), "unknown").JSString())
	if v.Get("workItemId").Truthy() {
		lines = append(lines, "> work-item: "+S(v.Get("workItemId")))
	}
	lines = append(lines, "", "## Objective", "", S(Or(v.Get("objective"), "(fill in objective)")), "", "## Route skills", "")
	skills := List(v.Get("skills"))
	if len(skills) == 0 {
		skills = []Value{j.Str("Rex selects the current provider")}
	}
	for i, s := range skills {
		lines = append(lines, fmt.Sprintf("%d. `%s`", i+1, s.JSString()))
	}
	lines = append(lines, "", "## Tasks", "")
	tasks := List(v.Get("tasks"))
	if len(tasks) == 0 {
		tasks = []Value{Object("id", "t1", "title", "Task 1", "status", "pending", "acceptance", "")}
	}
	for _, t := range tasks {
		box := "[ ]"
		if Includes("done|skipped", S(t.Get("status"))) {
			box = "[x]"
		}
		acc := ""
		if t.Get("acceptance").Truthy() {
			acc = " — _" + S(t.Get("acceptance")) + "_"
		}
		lines = append(lines, fmt.Sprintf("- %s **%s**: %s%s", box, S(t.Get("id")), S(t.Get("title")), acc))
		for _, k := range []string{"targets", "allowedWrites"} {
			if len(List(t.Get(k))) > 0 {
				label := k
				if k == "allowedWrites" {
					label = "allowed writes"
				}
				lines = append(lines, "  - "+label+": "+join(t.Get(k), ", "))
			}
		}
		for _, r := range List(t.Get("contextRequirements")) {
			mode := "required"
			if r.Get("required").Kind == j.Boolean && !r.Get("required").Bool {
				mode = "optional"
			}
			lines = append(lines, fmt.Sprintf("  - context (%s): %s — %s", mode, S(r.Get("ref")), S(r.Get("reason"))))
		}
		if len(List(t.Get("verification"))) > 0 {
			lines = append(lines, "  - verification: "+join(t.Get("verification"), " | "))
		}
	}
	lines = append(lines, "", "## Progress", "", "- status: active", "", "## Decision Log", "", "- (none yet)", "", "## Acceptance", "", "- Complete planned tasks and record verification evidence.", "", "## Next Actions", "", "- Start with the first pending task.", "", "## Verification evidence", "", "- Attach via `aios plan add-evidence --kind command|path|test --value \"...\"`", "- Plan cannot be `done` without evidence and completed tasks", "", "## Status", "", "- status: active", "")
	return strings.Join(lines, "\n")
}
func join(v Value, separator string) string {
	parts := []string{}
	for _, x := range List(v) {
		parts = append(parts, x.JSString())
	}
	return strings.Join(parts, separator)
}
