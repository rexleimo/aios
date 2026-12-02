// Package history renders operational history observations without granting
// execution, replay, process, or candidate-promotion authority.
package history

import (
	"fmt"
	"math"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func text(value p.Value) string { return strings.TrimSpace(p.Coalesce(value, p.Str("")).String()) }
func object(value p.Value) bool { return value.Kind == p.ObjectKind || value.Kind == p.ArrayKind }
func array(value p.Value) []p.Value {
	if value.Kind == p.ArrayKind {
		return value.Items
	}
	return nil
}
func count(value p.Value) float64 {
	if value.Kind == p.NumberKind && !math.IsNaN(value.Num) && !math.IsInf(value.Num, 0) {
		return math.Max(0, math.Floor(value.Num))
	}
	return 0
}
func nullable(value p.Value) p.Value {
	if normalized := text(value); normalized != "" {
		return p.Str(normalized)
	}
	return p.Null()
}
func number(value p.Value) string { return p.Num(count(value)).String() }
func quality(value p.Value) string {
	normalized := strings.ToLower(text(value))
	if normalized == "retry-needed" {
		return "failed"
	}
	if normalized == "success" {
		return "ok"
	}
	return normalized
}

func Insights(value p.Value) p.Value {
	if !object(value) {
		return p.Null()
	}
	signals, actions := array(value.Get("signals")), array(value.Get("suggestedActions"))
	topSignal, topAction := p.Value{}, p.Value{}
	if len(signals) > 0 {
		topSignal = signals[0]
	}
	if len(actions) > 0 {
		topAction = actions[0]
	}
	return p.Obj(
		p.Field("status", nullable(value.Get("status"))),
		p.Field("score", p.Num(count(value.Get("score")))),
		p.Field("topSignalId", nullable(topSignal.Get("id"))),
		p.Field("topSignalSeverity", nullable(topSignal.Get("severity"))),
		p.Field("signalCount", p.Num(float64(len(signals)))),
		p.Field("topActionId", nullable(topAction.Get("id"))),
	)
}

func Line(record p.Value) (string, error) {
	if record.Nullish() {
		return "", fmt.Errorf("Cannot read properties of %s (reading 'updatedAt')", record.String())
	}
	updated, status, session, goal := text(record.Get("updatedAt")), text(record.Get("status")), text(record.Get("sessionId")), text(record.Get("goal"))
	dispatch := "dispatch=none"
	if value := record.Get("dispatch"); value.Truthy() {
		if ok := value.Get("ok"); ok.Kind == p.BoolKind && ok.Bool {
			dispatch = "dispatch=ok jobs=" + value.Get("jobCount").String()
		} else {
			dispatch = "dispatch=blocked blocked=" + value.Get("blockedJobs").String() + " jobs=" + value.Get("jobCount").String()
		}
	}
	qualityLabel := ""
	gate := record.Get("qualityGate")
	if object(gate) {
		outcome, category := quality(gate.Get("outcome")), text(gate.Get("failureCategory"))
		if category == "" {
			category = text(gate.Get("categoryRef"))
		}
		if outcome != "" {
			qualityLabel = "quality=" + outcome
			if category != "" {
				qualityLabel += "(" + category + ")"
			}
		}
	}
	hindsight := ""
	if value := record.Get("dispatchHindsight"); object(value) && count(value.Get("pairsAnalyzed")) > 0 {
		bits := []string{"hindsight pairs=" + number(value.Get("pairsAnalyzed"))}
		for _, entry := range []struct{ key, label string }{{"repeatedBlockedTurns", "repeatBlocked"}, {"regressions", "regressions"}} {
			if count(value.Get(entry.key)) > 0 {
				bits = append(bits, entry.label+"="+number(value.Get(entry.key)))
			}
		}
		for _, entry := range []struct{ key, label string }{{"topFailureClass", "topFailure"}, {"topRepeatedJobId", "topJob"}} {
			if normalized := text(value.Get(entry.key)); normalized != "" {
				bits = append(bits, entry.label+"="+normalized)
			}
		}
		hindsight = strings.Join(bits, " ")
	}
	fix := ""
	if value := record.Get("dispatchFixHint"); object(value) && text(value.Get("targetId")) != "" {
		fix = "fixHint=" + text(value.Get("targetId"))
	}
	skill := ""
	if value := record.Get("skillCandidate"); object(value) && text(value.Get("skillId")) != "" {
		skill = "skillCandidate=" + text(value.Get("skillId"))
		scope := text(value.Get("failureClass"))
		if scope == "" {
			scope = text(value.Get("scope"))
		}
		if scope != "" {
			skill += "/" + scope
		}
		if count(value.Get("lessonCount")) > 0 {
			skill += "#" + number(value.Get("lessonCount"))
		}
	}
	insights := ""
	if value := record.Get("dispatchInsights"); object(value) && text(value.Get("status")) != "" {
		status := text(value.Get("status"))
		insights = "insights=" + status + "(" + number(value.Get("score")) + ")"
		if status != "clear" {
			if signal := text(value.Get("topSignalId")); signal != "" {
				severity := text(value.Get("topSignalSeverity"))
				if severity == "" {
					severity = "info"
				}
				insights += " signal=" + signal + "/" + severity
			}
			if action := text(value.Get("topActionId")); action != "" {
				insights += " action=" + action
			}
		}
	}
	bits := []string{}
	if updated != "" {
		bits = append(bits, "["+updated+"]")
	}
	if session != "" {
		bits = append(bits, "session="+session)
	}
	if status != "" {
		bits = append(bits, "status="+status)
	}
	bits = append(bits, dispatch)
	for _, part := range []string{insights, qualityLabel, hindsight, fix, skill} {
		if part != "" {
			bits = append(bits, part)
		}
	}
	if goal != "" {
		runes := []rune(goal)
		if len(runes) > 80 {
			goal = string(runes[:79]) + "..."
		}
		bits = append(bits, "goal=\""+goal+"\"")
	}
	return "- " + strings.Join(bits, " | "), nil
}
