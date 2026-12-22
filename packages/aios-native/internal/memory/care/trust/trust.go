// Package trust owns the TrustClass partial order and write-channel mapping.
package trust

import "strings"

// TrustClass is an immutable provenance rank recorded at ingress.
type TrustClass string

const (
	ToolResult       TrustClass = "tool_result"
	ModelGenerated   TrustClass = "model_generated"
	OperatorAuthored TrustClass = "operator_authored"
)

func rank(c TrustClass) int {
	switch c {
	case ToolResult:
		return 0
	case ModelGenerated:
		return 1
	case OperatorAuthored:
		return 2
	}
	return -1
}

// Normalize maps unknown values to the conservative legacy default.
func Normalize(value string) TrustClass {
	switch TrustClass(strings.ToLower(strings.TrimSpace(value))) {
	case ToolResult:
		return ToolResult
	case ModelGenerated:
		return ModelGenerated
	case OperatorAuthored:
		return OperatorAuthored
	}
	return ModelGenerated
}

// FromChannel maps a fixed write channel to its assigned class. Callers cannot
// request a higher class; unknown channels default to model_generated.
func FromChannel(channel string) TrustClass {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "cli", "operator", "operator_authored", "manual", "human":
		return OperatorAuthored
	case "tool", "tool_result", "tool_output":
		return ToolResult
	}
	return ModelGenerated
}

// Resolve clamps any caller-requested class to the channel ceiling.
func Resolve(channel, requested string) TrustClass {
	assigned := FromChannel(channel)
	if strings.TrimSpace(requested) == "" {
		return assigned
	}
	want := Normalize(requested)
	if rank(want) < rank(assigned) {
		return want
	}
	return assigned
}

// LeastTrusted returns the minimum rank among classes; empty input yields the
// conservative legacy default.
func LeastTrusted(classes ...TrustClass) TrustClass {
	if len(classes) == 0 {
		return ModelGenerated
	}
	lowest := Normalize(string(classes[0]))
	for _, class := range classes[1:] {
		next := Normalize(string(class))
		if rank(next) < rank(lowest) {
			lowest = next
		}
	}
	return lowest
}
