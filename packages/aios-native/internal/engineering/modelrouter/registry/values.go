// Package registry owns model reference and protocol vocabulary shared by native
// CLI selection and Gateway. It has no HTTP, process or credential dependencies.
package registry

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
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
func Normalize(value j.Value) string { return text16.RootLower(text16.TrimSpace(StringOr(value, ""))) }
func StringOr(value j.Value, fallback string) string {
	if !value.Truthy() {
		return fallback
	}
	if err := value.CheckCoercion(); err != nil {
		panic(err)
	}
	return value.JSString()
}
func Trim(value j.Value) string { return text16.TrimSpace(StringOr(value, "")) }
func NormalizeProtocol(value j.Value) Protocol {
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
func Protocols(model j.Value) []Protocol {
	raw := model.Get("protocols")
	if raw.Kind != j.Array {
		raw = j.Arr()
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
	return strings.ReplaceAll(text16.RootUpper(text16.TrimSpace(value)), "-", "_")
}
func Clone(value j.Value) j.Value {
	if value.Kind == j.Array {
		out := j.Arr()
		for _, child := range value.Items {
			out.Items = append(out.Items, Clone(child))
		}
		return out
	}
	if value.Kind == j.Object {
		out := j.Obj()
		for _, key := range value.Keys() {
			out.Set(key, Clone(value.Get(key)))
		}
		return out
	}
	return value
}
