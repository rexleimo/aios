// Package registry owns model reference and protocol vocabulary shared by native
// CLI selection and Gateway. It has no HTTP, process or credential dependencies.
package registry

import (
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Protocol string

const (
	Claude    Protocol = "claude"
	Chat      Protocol = "openai-chat"
	Responses Protocol = "openai-response"
	Gemini    Protocol = "gemini"
)

type Error struct {
	Code, Message string
	Status        int
}

func (e *Error) Error() string { return e.Message }
func Fail(message, code string, status int) {
	panic(&Error{Message: message, Code: code, Status: status})
}
func Normalize(value p.Value) string { return strings.ToLower(strings.TrimSpace(StringOr(value, ""))) }
func StringOr(value p.Value, fallback string) string {
	if !value.Truthy() {
		return fallback
	}
	return value.String()
}
func Trim(value p.Value) string { return strings.TrimSpace(StringOr(value, "")) }
func NormalizeProtocol(value p.Value) Protocol {
	token := strings.NewReplacer(".", "-", "_", "-").Replace(Normalize(value))
	switch {
	case strings.Contains(token, "anthropic") || token == "claude" || token == "messages":
		return Claude
	case strings.Contains(token, "responses") || token == "openai-response" || token == "responses-api":
		return Responses
	case strings.Contains(token, "gemini") || token == "google":
		return Gemini
	case strings.Contains(token, "completion") || token == "openai-chat" || token == "openai" || token == "compatible":
		return Chat
	}
	return ""
}
func Protocols(model p.Value) []Protocol {
	raw := model.Get("protocols")
	if raw.Kind != p.ArrayKind {
		raw = p.Arr()
		if value := model.Get("protocol"); value.Truthy() {
			raw.Items = append(raw.Items, value)
		}
	}
	out := []Protocol{}
	for _, value := range raw.Items {
		protocol := NormalizeProtocol(value)
		if protocol != "" && !HasProtocol(out, protocol) {
			out = append(out, protocol)
		}
	}
	return out
}
func HasProtocol(values []Protocol, value Protocol) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
func EnvKey(value string) string {
	return strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(value)), "-", "_")
}
func Clone(value p.Value) p.Value { return p.Clone(value) }
