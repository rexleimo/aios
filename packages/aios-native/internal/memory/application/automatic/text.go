package automatic

import (
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func text(value any) string {
	if text16.Nullish(value) {
		return ""
	}
	return strings.Join(strings.FieldsFunc(text16.JSString(value), text16.IsSpace), " ")
}
func clip(value any, maximum int) string {
	valueText := text(value)
	if store.LengthUTF16(valueText) <= maximum {
		return valueText
	}
	return strings.TrimRightFunc(store.SliceUTF16(valueText, 0, max(0, maximum-3)), text16.IsSpace) + "..."
}

var secretAssignment = regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|auth(?:orization)?|password|secret|private[_-]?key)` + text16.RegexpSpace + `*[:=]` + text16.RegexpSpace + `*)[^` + spaceInside + `,;]+`)
var secretToken = regexp.MustCompile(`\b(?:sk|rk|ghp|xoxb|xapp)-[A-Za-z0-9_-]{12,}\b`)

func redact(value any) string {
	raw := ""
	if !text16.Nullish(value) {
		raw = text16.JSString(value)
	}
	return secretToken.ReplaceAllString(secretAssignment.ReplaceAllString(raw, "${1}[REDACTED]"), "[REDACTED_TOKEN]")
}
func refs(value any) []string {
	var list []any
	switch v := value.(type) {
	case []any:
		list = v
	case []string:
		for _, item := range v {
			list = append(list, item)
		}
	default:
		list = []any{v}
	}
	seen := map[string]bool{}
	out := []string{}
	for _, item := range list {
		value := text(item)
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
			if len(out) == 24 {
				break
			}
		}
	}
	return out
}
func ExtractConclusion(declared any) string {
	if value := text(declared); value != "" {
		return clip(value, 400)
	}
	return ""
}

type TextInput struct{ Prompt, Response, Summary, Outcome, Refs, DirectText, DeclaredConclusion any }

func BuildText(input TextInput) string {
	if text16.JSTruthy(input.DirectText) {
		return clip(redact(input.DirectText), 2000)
	}
	response := input.Response
	if !text16.JSTruthy(response) {
		response = input.Summary
	}
	source := redact(StripDeclaration(response))
	task, result, conclusion := clip(redact(input.Prompt), 420), clip(source, 900), ExtractConclusion(input.DeclaredConclusion)
	references := refs(input.Refs)
	changed := []string{}
	for _, ref := range references {
		if !strings.HasPrefix(ref, "auto-") && !strings.HasPrefix(ref, "contextdb:") {
			changed = append(changed, ref)
		}
	}
	lines := []string{}
	if len(changed) > 0 {
		lines = append(lines, "Changed: "+strings.Join(changed[:min(8, len(changed))], ", "))
	}
	if conclusion != "" {
		lines = append(lines, "Conclusion: "+conclusion)
	}
	if task != "" {
		lines = append(lines, "Task: "+task)
	}
	if result != "" {
		lines = append(lines, "Result: "+result)
	}
	outcome := text(input.Outcome)
	if outcome == "" {
		outcome = "success"
	}
	lines = append(lines, "Outcome: "+outcome)
	if len(references) > 0 {
		lines = append(lines, "Refs: "+strings.Join(references, ", "))
	}
	return clip(strings.Join(lines, "\n"), 2000)
}
