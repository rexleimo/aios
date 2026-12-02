package automatic

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func isSpace(r rune) bool       { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' }
func trimSpace(s string) string { return strings.TrimFunc(s, isSpace) }
func rootLower(s string) string { return cases.Lower(language.Und).String(s) }

func jsString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		if x == 0 {
			return "0"
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return fmt.Sprint(x)
	}
}

func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	case int64:
		return x != 0
	default:
		return true
	}
}

func text(value any) string {
	if value == nil {
		return ""
	}
	return strings.Join(strings.FieldsFunc(jsString(value), isSpace), " ")
}
func clip(value any, maximum int) string {
	valueText := text(value)
	if store.LengthUTF16(valueText) <= maximum {
		return valueText
	}
	return strings.TrimRightFunc(store.SliceUTF16(valueText, 0, max(0, maximum-3)), isSpace) + "..."
}

var secretAssignment = regexp.MustCompile(`(?i)((?:api[_-]?key|access[_-]?token|auth(?:orization)?|password|secret|private[_-]?key)` + jsSpaceClass + `*[:=]` + jsSpaceClass + `*)[^` + spaceInside + `,;]+`)
var secretToken = regexp.MustCompile(`\b(?:sk|rk|ghp|xoxb|xapp)-[A-Za-z0-9_-]{12,}\b`)

func redact(value any) string {
	raw := ""
	if value != nil {
		raw = jsString(value)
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
	if jsTruthy(input.DirectText) {
		return clip(redact(input.DirectText), 2000)
	}
	response := input.Response
	if !jsTruthy(response) {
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
