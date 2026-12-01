// Package toml preserves the source's deliberately limited entry/table dialect.
// It is not a new general TOML parser or a whole-document validation gate.
package toml

import (
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
var decimal = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

func EscapeString(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, `\`, `\\`), `"`, `\"`)
}
func FormatKey(key string) string {
	if bareKey.MatchString(key) {
		return key
	}
	return `"` + EscapeString(key) + `"`
}
func FormatValue(value *values.Value) string {
	if value == nil {
		return `""`
	}
	switch value.Kind {
	case values.String:
		return `"` + EscapeString(value.Text) + `"`
	case values.Number, values.Boolean:
		return value.CoerceString()
	case values.Array:
		parts := []string{}
		for _, item := range value.Items {
			parts = append(parts, FormatValue(item))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case values.Object:
		parts := []string{}
		for _, key := range value.Keys() {
			parts = append(parts, FormatKey(key)+" = "+FormatValue(value.Get(key)))
		}
		if len(parts) == 0 {
			return "{}"
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	default:
		return `""`
	}
}
func splitTopLevel(text string) []string {
	parts := []string{}
	depth, start := 0, 0
	inString := false
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if inString {
			if ch == '\\' {
				i++
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			continue
		}
		if ch == '[' || ch == '{' {
			depth++
		}
		if ch == ']' || ch == '}' {
			depth--
		}
		if ch == ',' && depth == 0 {
			parts = append(parts, text[start:i])
			start = i + 1
		}
	}
	if text16.TrimSpace(text[start:]) != "" {
		parts = append(parts, text[start:])
	}
	return parts
}
func unquoteKey(text string) string {
	if len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"' {
		return text[1 : len(text)-1]
	}
	return text
}
func ParseValue(text string) *values.Value {
	trimmed := text16.TrimSpace(text)
	if strings.HasPrefix(trimmed, `"`) {
		body := ""
		if len(trimmed) >= 2 {
			body = trimmed[1 : len(trimmed)-1]
		}
		body = strings.ReplaceAll(strings.ReplaceAll(body, `\"`, `"`), `\\`, `\`)
		return values.NewString(body)
	}
	if strings.HasPrefix(trimmed, "[") {
		result := values.NewArray()
		body := ""
		if len(trimmed) >= 2 {
			body = trimmed[1 : len(trimmed)-1]
		}
		for _, item := range splitTopLevel(body) {
			result.Items = append(result.Items, ParseValue(item))
		}
		return result
	}
	if strings.HasPrefix(trimmed, "{") {
		result := values.NewObject()
		body := ""
		if len(trimmed) >= 2 {
			body = trimmed[1 : len(trimmed)-1]
		}
		for _, part := range splitTopLevel(body) {
			eq := strings.IndexByte(part, '=')
			if eq < 0 {
				continue
			}
			key := unquoteKey(text16.TrimSpace(part[:eq]))
			if key != "__proto__" {
				result.Set(key, ParseValue(part[eq+1:]))
			}
		}
		return result
	}
	if trimmed == "true" || trimmed == "false" {
		return values.NewBool(trimmed == "true")
	}
	if decimal.MatchString(trimmed) {
		return values.NewNumber(text16.ParseNumber(trimmed))
	}
	return values.NewString(trimmed)
}
