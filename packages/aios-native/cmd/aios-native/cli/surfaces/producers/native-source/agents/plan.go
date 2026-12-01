package agents

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	catalog "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/native-source/catalog"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
)

const FileKind = "canonical-agent-file"
const RemoveKind = "canonical-agent-remove"
const CompatibilityKind = "canonical-agent-compatibility"

func Managed(text, id, file string) bool {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	nonempty := []string{}
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonempty = append(nonempty, line)
		}
	}
	if strings.HasSuffix(strings.ToLower(file), ".toml") {
		if len(nonempty) == 0 || nonempty[0] != "# "+Begin || nonempty[len(nonempty)-1] != "# "+End {
			return false
		}
		for _, line := range lines {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "name = ") {
				match := regexp.MustCompile(`^name\s*=\s*"([^"]+)"\s*$`).FindStringSubmatch(trim)
				return len(match) > 1 && match[1] == id
			}
		}
		return false
	}
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	close := strings.Index(text[4:], "\n---\n")
	if close < 0 {
		return false
	}
	name := false
	for _, line := range strings.Split(text[4:4+close], "\n") {
		if strings.HasPrefix(line, "name: ") {
			name = line == "name: "+id
			break
		}
	}
	body := strings.Split(text[4+close+5:], "\n")
	nonempty = nil
	for _, line := range body {
		if strings.TrimSpace(line) != "" {
			nonempty = append(nonempty, line)
		}
	}
	return name && len(nonempty) > 0 && nonempty[0] == Begin && nonempty[len(nonempty)-1] == End
}

func Compatibility(source *Source) string {
	roles := []string{}
	for role := range source.RoleMap {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	roleMap := v.NewObject()
	for _, role := range roles {
		roleMap.Set(role, v.NewString(source.RoleMap[role]))
	}
	agents := v.NewObject()
	for _, id := range source.IDs {
		raw := source.ByID[id]
		entry := v.NewObject()
		for _, key := range []string{"name", "description", "tools", "model", "recommendedModel", "fallbackModel", "tokenProfile", "activationHints", "workflowSteps", "promptDefense", "outputContract", "role", "handoffTarget", "systemPrompt"} {
			entry.Set(key, raw.Get(key).Clone())
		}
		agents.Set(id, entry)
	}
	value := v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("roleMap", roleMap), v.Field("agents", agents))
	raw, _ := value.Encode("  ", false)
	return string(raw) + "\n"
}

func Plan(root, target string, client catalog.Client, clients []catalog.Client, mode string) ([]p.Operation, error) {
	if !client.Has("agents") {
		return nil, fmt.Errorf("client %s lacks agents capability", client.ID)
	}
	expected := map[string]string{}
	var source *Source
	if mode != "uninstall" || filepath.Clean(root) == filepath.Clean(target) {
		var err error
		source, err = Load(root, clients)
		if err != nil {
			return nil, err
		}
	}
	if mode != "uninstall" {
		for _, id := range source.IDs {
			file, text, err := Render(client.ID, source.ByID[id])
			if err != nil {
				return nil, err
			}
			if _, exists := expected[file]; exists {
				return nil, fmt.Errorf("agent target collision: %s", file)
			}
			expected[file] = text
		}
	}
	operations := []p.Operation{}
	entries, err := os.ReadDir(filepath.Join(target, client.AgentRoot))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !entry.Type().IsRegular() || (ext != ".md" && ext != ".toml") {
			continue
		}
		relative := filepath.ToSlash(filepath.Join(client.AgentRoot, entry.Name()))
		raw, err := os.ReadFile(filepath.Join(target, relative))
		if err != nil {
			return nil, err
		}
		text := string(raw)
		id := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		owned := Managed(text, id, relative)
		if (strings.Contains(text, Begin) || strings.Contains(text, End)) && !owned {
			return nil, fmt.Errorf("malformed managed file: %s", relative)
		}
		if next, found := expected[relative]; found {
			if !owned {
				return nil, fmt.Errorf("unmanaged conflict: %s", relative)
			}
			if text != next {
				operations = append(operations, p.Operation{Kind: FileKind, TargetPath: relative, Content: v.NewString(next)})
			}
			delete(expected, relative)
		} else if owned {
			operations = append(operations, p.Operation{Kind: RemoveKind, TargetPath: relative, Content: v.NewString(text)})
		}
	}
	paths := []string{}
	for file := range expected {
		paths = append(paths, file)
	}
	sort.Strings(paths)
	for _, file := range paths {
		operations = append(operations, p.Operation{Kind: FileKind, TargetPath: file, Content: v.NewString(expected[file])})
	}
	if filepath.Clean(root) == filepath.Clean(target) {
		operations = append(operations, p.Operation{Kind: CompatibilityKind, TargetPath: "scripts/lib/tooling/specs/orchestrator/orchestrator-agents.json", Content: v.NewString(Compatibility(source))})
	}
	return operations, nil
}
