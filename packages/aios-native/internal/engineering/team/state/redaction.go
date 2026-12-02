package state

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"sort"
	"strings"
)

const contextRedaction = "[REDACTED_ORCHESTRATOR_CONTEXT]"

func redactionTerms(executionContext p.Value) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range executionContext.Get("redactionTexts").Items {
		if !v.Truthy() {
			continue
		}
		s := v.String()
		if s != "" && !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return len([]rune(out[a])) > len([]rune(out[b])) })
	return out
}
func RedactText(value string, executionContext p.Value) string {
	for _, term := range redactionTerms(executionContext) {
		value = strings.ReplaceAll(value, term, contextRedaction)
	}
	return value
}
func RedactValue(v, executionContext p.Value) p.Value {
	switch v.Kind {
	case p.StringKind:
		return p.Str(RedactText(v.Text, executionContext))
	case p.ArrayKind:
		out := p.Arr()
		for _, item := range v.Items {
			out.Items = append(out.Items, RedactValue(item, executionContext))
		}
		return out
	case p.ObjectKind:
		out := p.Obj()
		for _, key := range v.Keys() {
			out.Set(key, RedactValue(v.Get(key), executionContext))
		}
		return out
	default:
		return v
	}
}
