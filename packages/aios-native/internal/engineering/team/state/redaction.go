package state

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"sort"
)

const contextRedaction = "[REDACTED_ORCHESTRATOR_CONTEXT]"

func redactionTerms(executionContext j.Value) [][]uint16 {
	out := [][]uint16{}
	seen := map[string]bool{}
	for _, v := range executionContext.Get("redactionTexts").Items {
		if !v.Truthy() {
			continue
		}
		s := v.JSString()
		if s != "" && !seen[s] {
			out = append(out, text16.Units(s))
			seen[s] = true
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return len(out[a]) > len(out[b]) })
	return out
}
func replaceUnits(value, term, replacement []uint16) []uint16 {
	if len(term) == 0 {
		return value
	}
	out := make([]uint16, 0, len(value))
	for i := 0; i < len(value); {
		match := i+len(term) <= len(value)
		if match {
			for k, c := range term {
				if value[i+k] != c {
					match = false
					break
				}
			}
		}
		if match {
			out = append(out, replacement...)
			i += len(term)
		} else {
			out = append(out, value[i])
			i++
		}
	}
	return out
}
func RedactText(value string, executionContext j.Value) string {
	units := text16.Units(value)
	replacement := text16.Units(contextRedaction)
	for _, term := range redactionTerms(executionContext) {
		units = replaceUnits(units, term, replacement)
	}
	return text16.FromUnits(units)
}
func RedactValue(v, executionContext j.Value) j.Value {
	switch v.Kind {
	case j.String:
		return j.Str(RedactText(v.Text, executionContext))
	case j.Array:
		out := j.Arr()
		for _, item := range v.Items {
			out.Items = append(out.Items, RedactValue(item, executionContext))
		}
		return out
	case j.Object:
		out := j.Obj()
		for _, key := range v.Keys() {
			out.Set(key, RedactValue(v.Get(key), executionContext))
		}
		return out
	default:
		return v
	}
}
