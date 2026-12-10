// Package routes renders canonical route commands; application owns all writes.
package routes

import (
	"fmt"
	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"strings"
)

const Begin = "<!-- AIOS ROUTE COMMAND BEGIN -->"
const End = "<!-- AIOS ROUTE COMMAND END -->"
const FileKind = "canonical-route-file"

type Layout struct{ CommandDir, Extension, Trigger, Placeholder, HarnessProvider string }
type Definition struct{ Route, Description, Purpose string }
type Catalog struct {
	Layouts  map[string]Layout
	Commands []Definition
}

func ShellArg(value string) string {
	if value == "$PWD" || value == "${PWD##*/}" {
		return `"` + value + `"`
	}
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_./:@=-", r)
	}) < 0 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func Load(root string) (*Catalog, error) {
	file := root + "/scripts/lib/clients/native/routing/route-commands/constants.mjs"
	raw, err := catalog.Declaration(file, "CLIENT_LAYOUTS")
	if err != nil {
		return nil, err
	}
	if raw.Kind != v.Object {
		return nil, fmt.Errorf("route CLIENT_LAYOUTS must be an object")
	}
	out := &Catalog{Layouts: map[string]Layout{}}
	for _, id := range raw.Keys() {
		item := raw.Get(id)
		layout := Layout{catalog.String(item, "commandDir"), catalog.String(item, "extension"), catalog.String(item, "trigger"), catalog.String(item, "placeholder"), catalog.String(item, "harnessProvider")}
		if layout.CommandDir == "" || (layout.Extension != "md" && layout.Extension != "toml") || layout.Placeholder == "" || layout.HarnessProvider == "" {
			return nil, fmt.Errorf("invalid route layout: %s", id)
		}
		out.Layouts[id] = layout
	}
	commands, err := catalog.Declaration(file, "ROUTE_COMMANDS")
	if err != nil {
		return nil, err
	}
	if commands.Kind != v.Array {
		return nil, fmt.Errorf("ROUTE_COMMANDS must be an array")
	}
	seen := map[string]bool{}
	for _, item := range commands.Items {
		definition := Definition{catalog.String(item, "route"), catalog.String(item, "description"), catalog.String(item, "purpose")}
		if definition.Route == "" || definition.Description == "" || definition.Purpose == "" || seen[definition.Route] {
			return nil, fmt.Errorf("invalid or duplicate route command")
		}
		switch definition.Route {
		case "single", "plan", "subagent", "team", "harness":
		default:
			return nil, fmt.Errorf("unsupported route: %s", definition.Route)
		}
		seen[definition.Route] = true
		out.Commands = append(out.Commands, definition)
	}
	return out, nil
}
func Arguments(client catalog.Client, layout Layout, route string) []string {
	args := []string{"--agent", client.RuntimeID, "--workspace", "$PWD", "--project", "${PWD##*/}", "--route", route, "--route-execute", "live", "--team-provider", "auto", "--team-workers", "3"}
	if route == "subagent" {
		args = append(args, "--blueprint", "feature")
	}
	if route == "harness" {
		args = append(args, "--harness-provider", layout.HarnessProvider, "--harness-max-iterations", "8")
	}
	return append(args, "--prompt", "<task>", "--no-bootstrap")
}
func Render(client string, layout Layout, definition Definition, command string) string {
	display := "/" + definition.Route
	if layout.Trigger != "" {
		display = layout.Trigger + ":" + definition.Route
	}
	lines := []string{Begin, "AIOS " + display + ": " + definition.Purpose, "", "**Task arguments**", "", layout.Placeholder, ""}
	switch definition.Route {
	case "single":
		lines = append(lines,
			"Use the task arguments as the user request. If they are empty, ask for the task.",
			"Route decision: `single`. Do not invoke AIOS `subagent`, `team`, or `harness` commands for this request.",
			"Run the AIOS workflow policy adapter first: `aios plan auto-gate --task \"<task arguments>\" --client "+client+"`. It selects `direct`, `guarded`, or `planned` before a plan or skill is selected.",
			"`direct` has no persistent plan or skill chain. `guarded` uses `pre-edit-safety-gate` and focused verification. Only `planned` creates or reuses an AIOS plan and invokes the minimum relevant playbook.",
			"Continue in the current client and follow the active project instructions, memory, and verification rules.")
	case "plan":
		lines = append(lines,
			"This is an **AIOS intelligent planning** request. Do **not** stop at host-only Plan UI (Claude Plan mode, Hermes built-in planning, etc.).", "",
			"This slash command creates or reuses one explicit **planned work item**. Let Rex select the current Provider; do not preload a fixed skill chain.", "",
			"Required steps:",
			"1. Evaluate the workflow policy and read the current Rex Capability Command before choosing any provider.",
			"2. Create or update the AIOS plan artifact under `docs/plans/YYYY-MM-DD-<topic>.md`.",
			"3. Register active plan via shell (or MCP `aios_plan_start`):", "", "```bash",
			"aios plan start --title \"<short-title>\" --task \"<task arguments>\" --client "+client, "```", "",
			"4. If host Plan mode was used, **mirror the outcome into that file** before implementation.",
			"5. Invoke only the Provider returned by Rex and submit its required evidence before requesting the next stage.",
			"6. Do not implement code until the plan artifact and current Rex command exist, unless the user explicitly asked to skip planning.",
			"7. When finishing later, run the selected verification process and `aios plan set-status --status done`.")
	default:
		lines = append(lines,
			"If the task arguments are empty, ask for the task before running anything.",
			"Otherwise, execute the AIOS route directly from the current workspace; do not ask the user to run it manually unless they requested preview/dry-run.",
			"This route is work-item-scoped: use it only for one explicit `planned` work item. Do not create a replacement plan or re-run a global bootstrap in the routed worker.",
			"Replace `<task>` with the exact task arguments, quoted safely for the shell.", "", "```bash", command, "```", "",
			"After the routed command returns, summarize the command, status, artifacts, and next action.")
	}
	lines = append(lines, End)
	body := strings.Join(lines, "\n")
	if layout.Extension == "toml" {
		description := strings.ReplaceAll(strings.ReplaceAll(definition.Description, `\`, `\\`), `"`, `\"`)
		return strings.Join([]string{"# AIOS ROUTE COMMAND BEGIN", `description = "` + description + `"`, "", `prompt = """`, body, `"""`, "# AIOS ROUTE COMMAND END", ""}, "\n")
	}
	return strings.Join([]string{"---", "description: " + definition.Description, "argument-hint: task", "---", "", body, ""}, "\n")
}
