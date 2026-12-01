// Package emit ports canonical source emitters; it never writes projected files.
package emit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func read(root, relative string, optional bool) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, relative))
	if optional && errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return text16.TrimSpace(text16.DecodeUTF8(raw)), nil
}
func Compose(root string, client catalog.Client) (string, error) {
	shared, err := read(root, "client-sources/native-base/shared/partials/core/core-instructions.md", true)
	if err != nil {
		return "", err
	}
	if client.Instruction == "AGENTS.md" {
		return shared, nil
	}
	project, err := read(root, filepath.Join("client-sources/native-base", client.ID, "project", client.ProjectSource), false)
	if err != nil {
		return "", err
	}
	parts := []string{}
	for _, part := range []string{shared, project} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}
func ReadJSON(root, client, name string, optional bool) (*v.Value, error) {
	file := filepath.Join(root, "client-sources/native-base", client, "project", name)
	raw, err := os.ReadFile(file)
	if optional && errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	value, err := v.Parse(raw)
	if err != nil {
		return nil, err
	}
	return bake(value, root), nil
}
func bake(value *v.Value, root string) *v.Value {
	value = value.Clone()
	switch value.Kind {
	case v.String:
		return v.NewString(strings.ReplaceAll(value.CoerceString(), "node scripts/aios.mjs", "node "+root+"/scripts/aios.mjs"))
	case v.Array:
		for i, item := range value.Items {
			value.Items[i] = bake(item, root)
		}
	case v.Object:
		for _, key := range value.Keys() {
			value.Set(key, bake(value.Get(key), root))
		}
	}
	return value
}
func priority(clients []catalog.Client) []string {
	out := []string{}
	for _, id := range []string{"codex", "opencode", "grok"} {
		for _, client := range clients {
			if client.ID == id && client.Instruction == "AGENTS.md" {
				out = append(out, id)
			}
		}
	}
	for _, client := range clients {
		if client.Instruction == "AGENTS.md" && client.ID != "codex" && client.ID != "opencode" && client.ID != "grok" {
			out = append(out, client.ID)
		}
	}
	return out
}
func Render(root string, client catalog.Client, selected []catalog.Client, env map[string]string) ([]p.Operation, []string, error) {
	ids := []string{}
	for _, item := range selected {
		ids = append(ids, item.ID)
	}
	winner := p.SharedInstructionWinner(ids, priority(selected))
	claimed := client.Instruction == "AGENTS.md" && winner != "" && winner != client.ID
	operations := []p.Operation{}
	targets := []string{}
	if !claimed {
		body, err := Compose(root, client)
		if err != nil {
			return nil, nil, err
		}
		operations = append(operations, p.Operation{Kind: "markdown-block", TargetPath: client.Instruction, Content: v.NewString(body)})
		targets = append(targets, client.Instruction)
	}
	switch client.ID {
	case "codex":
		targets = []string{"AGENTS.md", ".codex/agents", ".codex/skills"}
		hooks, err := ReadJSON(root, client.ID, "hooks.json", true)
		if err != nil {
			return nil, nil, err
		}
		if hooks != nil && hooks.Truthy() {
			operations = append(operations, p.Operation{Kind: "json-top-level-merge", TargetPath: ".codex/hooks.json", Content: hooks})
			targets = append(targets, ".codex/hooks.json")
		}
	case "claude":
		settings, err := ReadJSON(root, client.ID, "settings.local.json", false)
		if err != nil {
			return nil, nil, err
		}
		operations = append(operations, p.Operation{Kind: "json-merge", TargetPath: ".claude/settings.local.json", Content: settings})
		if line := settings.Get("statusLine"); line != nil && line.Truthy() {
			operations = append(operations, p.Operation{Kind: "json-default-merge", TargetPath: ".claude/settings.local.json", Content: v.NewObject(v.Field("statusLine", line.Clone()))})
		}
		targets = []string{"CLAUDE.md", ".claude/settings.local.json", ".claude/agents", ".claude/skills"}
	case "grok":
		targets = append(targets, ".grok/skills", ".grok/agents")
		hooks, err := ReadJSON(root, client.ID, "hooks/aios-workflow.json", true)
		if err != nil {
			return nil, nil, err
		}
		if hooks != nil && hooks.Truthy() {
			operations = append(operations, p.Operation{Kind: "json-top-level-merge", TargetPath: ".grok/hooks/aios-workflow.json", Content: hooks})
			targets = append(targets, ".grok/hooks/aios-workflow.json")
		}
	case "opencode":
		operations = append(operations, p.Operation{Kind: "managed-exact-file", TargetPath: ".opencode/agent/aios-build.md", Content: v.NewString(StrictAgent())}, p.Operation{Kind: "json-top-level-merge", TargetPath: "opencode.json", Content: OpenCodeConfig(env)})
		targets = append(targets, ".opencode/skills", ".opencode/agent/aios-build.md", "opencode.json")
	default:
		targets = append(targets, client.SkillRoot)
	}
	return operations, targets, nil
}
