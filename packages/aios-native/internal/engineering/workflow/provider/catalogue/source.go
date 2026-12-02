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
	"unicode/utf8"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' && s[len(s)-1] == '"' || s[0] == '\'' && s[len(s)-1] == '\'') {
		return s[1 : len(s)-1]
	}
	return s
}
func yamlValue(s string) p.Value {
	s = strings.TrimSpace(s)
	switch s {
	case "null", "~":
		return p.Null()
	case "true":
		return p.Bool(true)
	case "false":
		return p.Bool(false)
	}
	if regexp.MustCompile(`^-?\d+(\.\d+)?$`).MatchString(s) {
		n, _ := strconv.ParseFloat(s, 64)
		return p.Num(n)
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		out := p.Arr()
		for _, part := range strings.Split(s[1:len(s)-1], ",") {
			value := unquote(part)
			if value != "" {
				out.Items = append(out.Items, p.Str(value))
			}
		}
		return out
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		out := p.Obj()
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
				out.Set(strings.TrimSpace(key), yamlValue(value))
			}
		}
		return out
	}
	return p.Str(unquote(s))
}
func frontmatter(text string) p.Value {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	out := p.Obj()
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
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		key, raw, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, raw = strings.TrimSpace(key), strings.TrimSpace(raw)
		if raw != "" && raw != "|" && raw != ">" {
			out.Set(key, yamlValue(raw))
			continue
		}
		nested := p.Obj()
		for i+1 < end {
			next := lines[i+1]
			if strings.HasPrefix(next, "  ") || strings.HasPrefix(next, "\t") || strings.TrimSpace(next) == "" {
				i++
				k, v, ok := strings.Cut(strings.TrimSpace(next), ":")
				if ok {
					nested.Set(strings.TrimSpace(k), yamlValue(p.S(p.Or(p.Str(strings.TrimSpace(v)), "null"))))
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

func readCard(filename string) (p.Value, error) {
	raw, err := os.ReadFile(filename)
	if err != nil {
		return p.Value{}, err
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return p.Value{}, fmt.Errorf("agent markdown source must start with YAML frontmatter: %s", filename)
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return p.Value{}, fmt.Errorf("agent markdown source must close YAML frontmatter: %s", filename)
	}
	card := frontmatter(text)
	if p.Has(card, "systemPrompt") {
		return p.Value{}, fmt.Errorf("agent markdown frontmatter must not include systemPrompt; use the markdown body")
	}
	card.Set("systemPrompt", p.Str(strings.TrimSpace(text[4+end+5:])))
	return validate(card)
}
func validate(card p.Value) (p.Value, error) {
	allowed := "schemaVersion|id|role|name|description|tools|model|recommendedModel|fallbackModel|tokenProfile|activationHints|workflowSteps|promptDefense|outputContract|handoffTarget|systemPrompt"
	for _, key := range card.Keys() {
		if !p.Includes(allowed, key) {
			return card, fmt.Errorf("agent has unknown key: %s", key)
		}
	}
	if card.Get("schemaVersion").Kind != p.NumberKind || card.Get("schemaVersion").Num != 1 {
		return card, fmt.Errorf("agent schemaVersion must be 1")
	}
	out := p.Object("schemaVersion", 1)
	for _, key := range []string{"id", "role", "name", "description", "model", "handoffTarget", "systemPrompt", "recommendedModel", "fallbackModel", "tokenProfile", "promptDefense", "outputContract"} {
		value := card.Get(key)
		if p.Includes("recommendedModel|fallbackModel|tokenProfile|promptDefense", key) && value.Nullish() {
			value = p.Str("")
		} else if key == "outputContract" && !value.Truthy() {
			value = p.Str("JSON handoff object")
		}
		s := strings.TrimSpace(value.String())
		if s == "" && !p.Includes("recommendedModel|fallbackModel|tokenProfile|promptDefense", key) {
			return card, fmt.Errorf("%s must be non-empty", key)
		}
		if strings.Contains(s, "AIOS-GENERATED") || strings.Contains(s, "END AIOS-GENERATED") {
			return card, fmt.Errorf("%s must not contain managed marker text", key)
		}
		if !p.Includes("systemPrompt|outputContract|handoffTarget", key) && strings.ContainsAny(s, "\n\r") {
			return card, fmt.Errorf("%s must be single-line", key)
		}
		out.Set(key, p.Str(s))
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
	if utf8.RuneCountInString(body) < 900 {
		return card, fmt.Errorf("systemPrompt must be a rich ECC-style role card with at least 900 characters")
	}
	for _, marker := range []string{"When to use", "Mission", "Workflow", "Hard constraints", "Evidence", "Output contract"} {
		if !strings.Contains(strings.ToLower(body), strings.ToLower(marker)) {
			return card, fmt.Errorf("systemPrompt must include ECC-style section: %s", marker)
		}
	}
	for _, key := range []string{"tools", "activationHints", "workflowSteps"} {
		raw := card.Get(key)
		if raw.Nullish() && key != "tools" {
			raw = p.Arr()
		}
		if raw.Kind != p.ArrayKind {
			return card, fmt.Errorf("%s must be an array of strings", key)
		}
		values := p.Arr()
		for _, x := range raw.Items {
			if x.Kind != p.StringKind || strings.TrimSpace(x.Text) == "" || strings.ContainsAny(x.Text, "\n\r") || strings.Contains(x.Text, "AIOS-GENERATED") {
				return card, fmt.Errorf("%s items must be non-empty single-line strings without managed markers", key)
			}
			values.Items = append(values.Items, p.Str(strings.TrimSpace(x.Text)))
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
func Load(root string) (p.Value, p.Value, error) {
	directory := filepath.Join(root, "agent-sources")
	entries, err := os.ReadDir(directory)
	if err != nil {
		return p.Value{}, p.Value{}, err
	}
	for _, entry := range entries {
		if entry.Name() != "roles" && entry.Name() != "manifest.json" {
			return p.Value{}, p.Value{}, fmt.Errorf("unexpected file in agent-sources: %s", entry.Name())
		}
	}
	raw, err := os.ReadFile(filepath.Join(directory, "manifest.json"))
	if err != nil {
		return p.Value{}, p.Value{}, err
	}
	manifest, err := p.Parse(raw)
	if err != nil {
		return p.Value{}, p.Value{}, err
	}
	if manifest.Get("schemaVersion").Num != 1 || !p.Equal(manifest.Get("generatedTargets"), p.From([]string{"claude", "codex", "opencode", "grok"})) {
		return p.Value{}, p.Value{}, fmt.Errorf("invalid canonical agent manifest")
	}
	entries, err = os.ReadDir(filepath.Join(directory, "roles"))
	if err != nil {
		return p.Value{}, p.Value{}, err
	}
	agents := p.Obj()
	roleIDs := map[string]bool{}
	sort.Slice(entries, func(i, k int) bool { return entries[i].Name() < entries[k].Name() })
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".md" {
			return p.Value{}, p.Value{}, fmt.Errorf("unexpected file in agent-sources/roles: %s", entry.Name())
		}
		card, err := readCard(filepath.Join(directory, "roles", entry.Name()))
		if err != nil {
			return p.Value{}, p.Value{}, err
		}
		id, role := p.S(card.Get("id")), p.S(card.Get("role"))
		if entry.Name() != id+".md" {
			return p.Value{}, p.Value{}, fmt.Errorf("filename mismatch for agent %s", id)
		}
		if roleIDs[role] {
			return p.Value{}, p.Value{}, fmt.Errorf("duplicate role: %s", role)
		}
		roleIDs[role] = true
		agents.Set(id, card)
	}
	for _, role := range []string{"planner", "implementer", "reviewer", "security-reviewer"} {
		if !roleIDs[role] {
			return p.Value{}, p.Value{}, fmt.Errorf("missing required role: %s", role)
		}
	}
	return agents, manifest, nil
}
