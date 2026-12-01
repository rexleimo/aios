// Package catalogue reads canonical role cards and local promotion evidence.
package catalogue

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func unquote(s string) string {
	s = text16.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
func yamlValue(s string) j.Value {
	s = text16.TrimSpace(s)
	switch s {
	case "null", "~":
		return p.Of(nil)
	case "true":
		return j.Bool(true)
	case "false":
		return j.Bool(false)
	}
	if regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(s) {
		n, _ := strconv.ParseFloat(s, 64)
		return j.Num(n)
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		out := j.Arr()
		for _, part := range strings.Split(s[1:len(s)-1], ",") {
			value := unquote(part)
			if value != "" {
				out.Items = append(out.Items, j.Str(value))
			}
		}
		return out
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		out := j.Obj()
		parts := []string{}
		start, depth := 1, 0
		for i := 1; i < len(s)-1; i++ {
			switch s[i] {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			case ',':
				if depth == 0 {
					parts = append(parts, s[start:i])
					start = i + 1
				}
			}
		}
		parts = append(parts, s[start:len(s)-1])
		for _, part := range parts {
			key, value, ok := strings.Cut(part, ":")
			if ok {
				out.Set(text16.TrimSpace(key), yamlValue(value))
			}
		}
		return out
	}
	return j.Str(unquote(s))
}
func frontmatter(text string) j.Value {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	out := j.Obj()
	if len(lines) == 0 || lines[0] != "---" {
		return out
	}
	end := 1
	for end < len(lines) && lines[end] != "---" {
		end++
	}
	if end == len(lines) {
		return out
	}
	for i := 1; i < end; i++ {
		line := lines[i]
		if text16.TrimSpace(line) == "" || strings.HasPrefix(text16.TrimSpace(line), "#") {
			continue
		}
		key, raw, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, raw = text16.TrimSpace(key), text16.TrimSpace(raw)
		if raw != "" && raw != "|" && raw != ">" {
			out.Set(key, yamlValue(raw))
			continue
		}
		nested := j.Obj()
		for i+1 < end {
			next := lines[i+1]
			if strings.HasPrefix(next, "  ") || strings.HasPrefix(next, "\t") || text16.TrimSpace(next) == "" {
				i++
				k, v, ok := strings.Cut(text16.TrimSpace(next), ":")
				if ok {
					nested.Set(text16.TrimSpace(k), yamlValue(p.S(p.Or(j.Str(text16.TrimSpace(v)), "null"))))
				}
			} else {
				break
			}
		}
		out.Set(key, nested)
	}
	return out
}

var roles = "planner|implementer|reviewer|security-reviewer|architect|build-error-resolver|client-surface-reviewer|code-reviewer|doc-updater|e2e-runner|evidence-auditor|install-governance-reviewer|interception-reviewer|react-reviewer|refactor-cleaner|tdd-guide|token-steward|typescript-reviewer|smoke-runner"

func readCard(filename string) (j.Value, error) {
	raw, err := os.ReadFile(filename)
	if err != nil {
		return j.Value{}, err
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return j.Value{}, fmt.Errorf("agent markdown source must start with YAML frontmatter: %s", filename)
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return j.Value{}, fmt.Errorf("agent markdown source must close YAML frontmatter: %s", filename)
	}
	card := frontmatter(text)
	if p.Has(card, "systemPrompt") {
		return j.Value{}, fmt.Errorf("agent markdown frontmatter must not include systemPrompt; use the markdown body")
	}
	card.Set("systemPrompt", j.Str(text16.TrimSpace(text[4+end+5:])))
	return validate(card)
}
func validate(card j.Value) (j.Value, error) {
	allowed := "schemaVersion|id|role|name|description|tools|model|recommendedModel|fallbackModel|tokenProfile|activationHints|workflowSteps|promptDefense|outputContract|handoffTarget|systemPrompt"
	for _, key := range card.Keys() {
		if !p.Includes(allowed, key) {
			return card, fmt.Errorf("agent has unknown key: %s", key)
		}
	}
	if card.Get("schemaVersion").Kind != j.Number || card.Get("schemaVersion").Num != 1 {
		return card, fmt.Errorf("agent schemaVersion must be 1")
	}
	out := p.Object("schemaVersion", 1)
	for _, key := range []string{"id", "role", "name", "description", "model", "handoffTarget", "systemPrompt", "recommendedModel", "fallbackModel", "tokenProfile", "promptDefense", "outputContract"} {
		value := card.Get(key)
		if p.Includes("recommendedModel|fallbackModel|tokenProfile|promptDefense", key) && value.Nullish() {
			value = j.Str("")
		} else if key == "outputContract" && !value.Truthy() {
			value = j.Str("JSON handoff object")
		}
		s := text16.TrimSpace(value.JSString())
		if s == "" && !p.Includes("recommendedModel|fallbackModel|tokenProfile|promptDefense", key) {
			return card, fmt.Errorf("%s must be non-empty", key)
		}
		if strings.Contains(s, "AIOS-GENERATED") || strings.Contains(s, "END AIOS-GENERATED") {
			return card, fmt.Errorf("%s must not contain managed marker text", key)
		}
		if !p.Includes("systemPrompt|outputContract|handoffTarget", key) && strings.ContainsAny(s, "\n\r") {
			return card, fmt.Errorf("%s must be single-line", key)
		}
		out.Set(key, j.Str(s))
	}
	if !regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`).MatchString(p.S(out.Get("id"))) {
		return card, fmt.Errorf("id must be kebab-case")
	}
	if !p.Includes(roles, p.S(out.Get("role"))) {
		return card, fmt.Errorf("role must be one of %s", roles)
	}
	if !p.Includes("next-phase|merge-gate", p.S(out.Get("handoffTarget"))) {
		return card, fmt.Errorf("handoffTarget must be one of next-phase|merge-gate")
	}
	body := p.S(out.Get("systemPrompt"))
	if len(text16.Units(body)) < 900 {
		return card, fmt.Errorf("systemPrompt must be a rich ECC-style role card with at least 900 characters")
	}
	for _, marker := range []string{"When to use", "Mission", "Workflow", "Hard constraints", "Evidence", "Output contract"} {
		if !strings.Contains(text16.RootLower(body), strings.ToLower(marker)) {
			return card, fmt.Errorf("systemPrompt must include ECC-style section: %s", marker)
		}
	}
	for _, key := range []string{"tools", "activationHints", "workflowSteps"} {
		raw := card.Get(key)
		if raw.Nullish() && key != "tools" {
			raw = j.Arr()
		}
		if raw.Kind != j.Array {
			return card, fmt.Errorf("%s must be an array of strings", key)
		}
		values := j.Arr()
		for _, x := range raw.Items {
			if x.Kind != j.String || text16.TrimSpace(x.Text) == "" || strings.ContainsAny(x.Text, "\n\r") || strings.Contains(x.Text, "AIOS-GENERATED") {
				return card, fmt.Errorf("%s items must be non-empty single-line strings without managed markers", key)
			}
			values.Items = append(values.Items, j.Str(text16.TrimSpace(x.Text)))
		}
		out.Set(key, values)
	}
	if len(out.Get("workflowSteps").Items) < 4 {
		return card, fmt.Errorf("workflowSteps must include at least four concrete ECC-style steps")
	}
	if !strings.Contains(strings.ToLower(p.S(out.Get("outputContract"))), "json") {
		return card, fmt.Errorf("outputContract must require a structured JSON handoff")
	}
	return out, nil
}
func Load(root string) (j.Value, j.Value, error) {
	directory := filepath.Join(root, "agent-sources")
	entries, err := os.ReadDir(directory)
	if err != nil {
		return j.Value{}, j.Value{}, err
	}
	for _, entry := range entries {
		if entry.Name() != "roles" && entry.Name() != "manifest.json" {
			return j.Value{}, j.Value{}, fmt.Errorf("unexpected file in agent-sources: %s", entry.Name())
		}
	}
	raw, err := os.ReadFile(filepath.Join(directory, "manifest.json"))
	if err != nil {
		return j.Value{}, j.Value{}, err
	}
	manifest, err := j.Parse(raw)
	if err != nil {
		return j.Value{}, j.Value{}, err
	}
	if manifest.Get("schemaVersion").Num != 1 || !p.Equal(manifest.Get("generatedTargets"), p.Of([]string{"claude", "codex", "opencode", "grok"})) {
		return j.Value{}, j.Value{}, fmt.Errorf("invalid canonical agent manifest")
	}
	entries, err = os.ReadDir(filepath.Join(directory, "roles"))
	if err != nil {
		return j.Value{}, j.Value{}, err
	}
	agents := j.Obj()
	roleIDs := map[string]bool{}
	sort.Slice(entries, func(i, k int) bool { return entries[i].Name() < entries[k].Name() })
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".md" {
			return j.Value{}, j.Value{}, fmt.Errorf("unexpected file in agent-sources/roles: %s", entry.Name())
		}
		card, err := readCard(filepath.Join(directory, "roles", entry.Name()))
		if err != nil {
			return j.Value{}, j.Value{}, err
		}
		id, role := p.S(card.Get("id")), p.S(card.Get("role"))
		if entry.Name() != id+".md" {
			return j.Value{}, j.Value{}, fmt.Errorf("filename mismatch for agent %s", id)
		}
		if roleIDs[role] {
			return j.Value{}, j.Value{}, fmt.Errorf("duplicate role: %s", role)
		}
		roleIDs[role] = true
		agents.Set(id, card)
	}
	for _, role := range []string{"planner", "implementer", "reviewer", "security-reviewer"} {
		if !roleIDs[role] {
			return j.Value{}, j.Value{}, fmt.Errorf("missing required role: %s", role)
		}
	}
	return agents, manifest, nil
}
