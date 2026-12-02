package policy

import (
	"strings"
	"unicode"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func Terminal(plan p.Value) bool             { return plan.Kind == p.ObjectKind && !Usable(plan) }
func SameSession(plan, request p.Value) bool { return sameSession(plan, request) }
func NewObjective(message string) bool {
	message = Text(p.Str(message))
	for _, prefix := range []bool{true, false} {
		pattern := resume
		if prefix {
			pattern = ack
		}
		if match := pattern.FindString(message); match != "" {
			return strings.TrimSpace(message[len(match):]) != ""
		}
	}
	return false
}
func Acknowledgement(message string) bool {
	compact := strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune(",;:!?()[]{}'\"`~_.-。、，！？", r) {
			return -1
		}
		return r
	}, Text(p.Str(message))))
	return p.Includes("ok|okay|yes|y|sure|approved|approve|confirmed|confirm|goahead|soundsgood|可以|可以的|好|好的|收到|同意|认可|确认|没问题", compact)
}
func Resume(message string) bool { return resume.MatchString(Text(p.Str(message))) }
func Describe(decision p.Value) p.Value {
	id := p.S(decision.Get("capabilityId"))
	route := "implement"
	switch id {
	case "software.design.resolve":
		route = "design"
	case "software.debug.root-cause":
		route = "debug"
	case "software.review.standards-spec", "software.review.specialist":
		route = "verify"
	}
	return p.Object("plannedByDefault", p.Includes("software.requirements.clarify|software.design.resolve|software.planning.sequence|software.testing.design|software.testing.strict-tdd|software.navigation.wayfind", id), "mayEdit", p.Includes("software.testing.design|software.testing.tdd|software.testing.strict-tdd|software.testing.hardening|software.debug.root-cause|software.implementation.execute", id), "routeHint", route)
}
