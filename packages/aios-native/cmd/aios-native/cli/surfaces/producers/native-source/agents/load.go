// Package agents reads and renders canonical role sources without writing client files.
package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	skills "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
)

func trimSpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' })
}

var requiredRoles = []string{"planner", "implementer", "reviewer", "security-reviewer"}
var optionalRoles = []string{"architect", "build-error-resolver", "client-surface-reviewer", "code-reviewer", "doc-updater", "e2e-runner", "evidence-auditor", "install-governance-reviewer", "interception-reviewer", "react-reviewer", "refactor-cleaner", "tdd-guide", "token-steward", "typescript-reviewer", "smoke-runner"}
var allowedKeys = strings.Fields("schemaVersion id role name description tools model recommendedModel fallbackModel tokenProfile activationHints workflowSteps promptDefense outputContract handoffTarget systemPrompt")

type Source struct {
	ByID    map[string]*v.Value
	IDs     []string
	RoleMap map[string]string
}

func has(values []string, item string) bool {
	for _, value := range values {
		if value == item {
			return true
		}
	}
	return false
}
func field(raw *v.Value, key string) string {
	value := raw.Get(key)
	if value == nil || value.Kind == v.Null || value.Kind == v.Undefined {
		return ""
	}
	return trimSpace(value.CoerceString())
}
func marker(text string) bool {
	return strings.Contains(text, "AIOS-GENERATED") || strings.Contains(text, "END AIOS-GENERATED")
}
func list(raw *v.Value, key string) (*v.Value, error) {
	value := raw.Get(key)
	if value == nil || value.Kind == v.Null || value.Kind == v.Undefined {
		return v.NewArray(), nil
	}
	if value.Kind != v.Array {
		return nil, fmt.Errorf("%s must be an array of strings", key)
	}
	out := v.NewArray()
	for _, item := range value.Items {
		if item.Kind != v.String {
			return nil, fmt.Errorf("%s must be an array of strings", key)
		}
		text := trimSpace(item.CoerceString())
		if text == "" || strings.ContainsAny(text, "\r\n") || marker(text) {
			return nil, fmt.Errorf("%s items must be non-empty single lines without managed markers", key)
		}
		out.Items = append(out.Items, v.NewString(text))
	}
	return out, nil
}
func Validate(raw *v.Value) (*v.Value, error) {
	if raw == nil || raw.Kind != v.Object || !catalog.VersionOne(raw) {
		return nil, fmt.Errorf("agent source must be an object with schemaVersion1")
	}
	for _, key := range raw.Keys() {
		if !has(allowedKeys, key) {
			return nil, fmt.Errorf("agent has unknown key: %s", key)
		}
	}
	out := v.NewObject(v.Field("schemaVersion", v.NewNumber(1)))
	for _, key := range []string{"id", "role", "name", "description", "model", "handoffTarget", "systemPrompt"} {
		text := field(raw, key)
		if text == "" || marker(text) {
			return nil, fmt.Errorf("%s must be non-empty without managed marker text", key)
		}
		if key != "systemPrompt" && key != "handoffTarget" && strings.ContainsAny(text, "\r\n") {
			return nil, fmt.Errorf("%s must be single-line", key)
		}
		out.Set(key, v.NewString(text))
	}
	if !regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`).MatchString(field(out, "id")) {
		return nil, fmt.Errorf("id must be kebab-case")
	}
	if !has(append(append([]string{}, requiredRoles...), optionalRoles...), field(out, "role")) {
		return nil, fmt.Errorf("unsupported canonical role: %s", field(out, "role"))
	}
	if !has([]string{"next-phase", "merge-gate"}, field(out, "handoffTarget")) {
		return nil, fmt.Errorf("invalid agent handoffTarget")
	}
	prompt := field(out, "systemPrompt")
	if len(utf16.Encode([]rune(prompt))) < 900 {
		return nil, fmt.Errorf("systemPrompt must contain at least900 UTF16 units")
	}
	for _, section := range []string{"When to use", "Mission", "Workflow", "Hard constraints", "Evidence", "Output contract"} {
		if !strings.Contains(strings.ToLower(prompt), strings.ToLower(section)) {
			return nil, fmt.Errorf("systemPrompt missing section: %s", section)
		}
	}
	if raw.Get("tools") == nil || raw.Get("tools").Kind != v.Array {
		return nil, fmt.Errorf("tools must be an array of strings")
	}
	for _, key := range []string{"tools", "activationHints", "workflowSteps"} {
		values, err := list(raw, key)
		if err != nil {
			return nil, err
		}
		out.Set(key, values)
	}
	if len(out.Get("workflowSteps").Items) < 4 {
		return nil, fmt.Errorf("workflowSteps must include at least four steps")
	}
	for _, key := range []string{"recommendedModel", "fallbackModel", "tokenProfile", "promptDefense"} {
		text := field(raw, key)
		if strings.ContainsAny(text, "\r\n") || marker(text) {
			return nil, fmt.Errorf("%s must be single-line without managed marker", key)
		}
		out.Set(key, v.NewString(text))
	}
	contract := "JSON handoff object"
	if value := raw.Get("outputContract"); value != nil && value.Truthy() {
		contract = field(raw, "outputContract")
	}
	if contract == "" || !strings.Contains(strings.ToUpper(contract), "JSON") || marker(contract) {
		return nil, fmt.Errorf("outputContract must require structured JSON handoff")
	}
	out.Set("outputContract", v.NewString(contract))
	return out, nil
}
func Load(root string, clients []catalog.Client) (*Source, error) {
	canonical := filepath.Join(root, "agent-sources")
	entries, err := os.ReadDir(canonical)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() != "manifest.json" && entry.Name() != "roles" {
			return nil, fmt.Errorf("unexpected file in agent-sources: %s", entry.Name())
		}
		if entry.Name() == "roles" && !entry.IsDir() {
			return nil, fmt.Errorf("agent-sources/roles must be a directory")
		}
		if entry.Name() == "manifest.json" && !entry.Type().IsRegular() {
			return nil, fmt.Errorf("agent manifest must be a file")
		}
	}
	manifest, err := catalog.JSON(filepath.Join(canonical, "manifest.json"))
	if err != nil {
		return nil, err
	}
	if manifest.Kind != v.Object || !catalog.VersionOne(manifest) {
		return nil, fmt.Errorf("agent manifest schemaVersion must be1")
	}
	for _, key := range manifest.Keys() {
		if key != "schemaVersion" && key != "generatedTargets" {
			return nil, fmt.Errorf("manifest has unknown key: %s", key)
		}
	}
	targets, err := catalog.Strings(manifest.Get("generatedTargets"))
	if err != nil {
		return nil, err
	}
	expected := []string{}
	for _, client := range clients {
		if client.ID == "claude" && client.Has("agents") {
			expected = append(expected, client.ID)
		}
	}
	for _, client := range clients {
		if client.ID != "claude" && client.Has("agents") {
			expected = append(expected, client.ID)
		}
	}
	if strings.Join(targets, "\x00") != strings.Join(expected, "\x00") {
		return nil, fmt.Errorf("agent generatedTargets differ from actual client agent capabilities")
	}
	roles := filepath.Join(canonical, "roles")
	files, err := os.ReadDir(roles)
	if err != nil {
		return nil, err
	}
	source := &Source{ByID: map[string]*v.Value{}, RoleMap: map[string]string{}}
	for _, file := range files {
		if !file.Type().IsRegular() {
			return nil, fmt.Errorf("unexpected agent source: %s", file.Name())
		}
		ext := filepath.Ext(file.Name())
		if ext != ".md" {
			return nil, fmt.Errorf("legacy JSON role sources require allowLegacyJsonRoles: %s", file.Name())
		}
		raw, err := os.ReadFile(filepath.Join(roles, file.Name()))
		if err != nil {
			return nil, err
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if !strings.HasPrefix(text, "---\n") {
			return nil, fmt.Errorf("agent markdown must start with YAML frontmatter")
		}
		end := strings.Index(text[4:], "\n---\n")
		if end < 0 {
			return nil, fmt.Errorf("agent markdown must close YAML frontmatter")
		}
		value := skills.ParseFrontmatter(text)
		if value.Get("systemPrompt") != nil {
			return nil, fmt.Errorf("frontmatter must not include systemPrompt")
		}
		value.Set("systemPrompt", v.NewString(trimSpace(text[4+end+5:])))
		agent, err := Validate(value)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file.Name(), err)
		}
		id, role := field(agent, "id"), field(agent, "role")
		if source.ByID[id] != nil {
			return nil, fmt.Errorf("duplicate id: %s", id)
		}
		if file.Name() != id+ext {
			return nil, fmt.Errorf("filename mismatch for agent %s", id)
		}
		if source.RoleMap[role] != "" {
			return nil, fmt.Errorf("duplicate role: %s", role)
		}
		source.ByID[id] = agent
		source.IDs = append(source.IDs, id)
		source.RoleMap[role] = id
	}
	for _, role := range requiredRoles {
		if source.RoleMap[role] == "" {
			return nil, fmt.Errorf("missing required role: %s", role)
		}
	}
	sort.Strings(source.IDs)
	return source, nil
}
