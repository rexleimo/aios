// Package history renders operational history observations without granting
// execution, replay, process, or candidate-promotion authority.
package history

import (
	"fmt"
	"math"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func text(value j.Value) string { return text16.TrimSpace(j.Coalesce(value, j.Str("")).JSString()) }
func object(value j.Value) bool { return value.Kind == j.Object || value.Kind == j.Array }
func array(value j.Value) []j.Value {
	if value.Kind == j.Array {
		return value.Items
	}
	return nil
}
func count(value j.Value) float64 {
	if value.Kind == j.Number && !math.IsNaN(value.Num) && !math.IsInf(value.Num, 0) {
		return math.Max(0, math.Floor(value.Num))
	}
	return 0
}
func nullable(value j.Value) j.Value {
	if normalized := text(value); normalized != "" {
		return j.Str(normalized)
	}
	return j.Value{Kind: j.Null}
}
func number(value j.Value) string { return j.Num(count(value)).JSString() }
func quality(value j.Value) string {
	normalized := text16.RootLower(text(value))
	if normalized == "retry-needed" {
		return "failed"
	}
	if normalized == "success" {
		return "ok"
	}
	return normalized
}

func Insights(value j.Value) j.Value {
	if !object(value) {
		return j.Value{Kind: j.Null}
	}
	signals, actions := array(value.Get("signals")), array(value.Get("suggestedActions"))
	topSignal, topAction := j.Value{}, j.Value{}
	if len(signals) > 0 {
		topSignal = signals[0]
	}
	if len(actions) > 0 {
		topAction = actions[0]
	}
	return j.Obj(j.Field("status", nullable(value.Get("status"))), j.Field("score", j.Num(count(value.Get("score")))), j.Field("topSignalId", nullable(topSignal.Get("id"))), j.Field("topSignalSeverity", nullable(topSignal.Get("severity"))), j.Field("signalCount", j.Num(float64(len(signals)))), j.Field("topActionId", nullable(topAction.Get("id"))))
}

func Line(record j.Value) (string, error) {
	if record.Nullish() {
		return "", fmt.Errorf("Cannot read properties of %s (reading 'updatedAt')", record.JSString())
	}
	updated, status, session, goal := text(record.Get("updatedAt")), text(record.Get("status")), text(record.Get("sessionId")), text(record.Get("goal"))
	dispatch := "dispatch=none"
	if value := record.Get("dispatch"); value.Truthy() {
		if ok := value.Get("ok"); ok.Kind == j.Boolean && ok.Bool {
			dispatch = "dispatch=ok jobs=" + value.Get("jobCount").JSString()
		} else {
			dispatch = "dispatch=blocked blocked=" + value.Get("blockedJobs").JSString() + " jobs=" + value.Get("jobCount").JSString()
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
		units := text16.Units(goal)
		if len(units) > 80 {
			goal = text16.FromUnits(units[:79]) + "..."
		}
		bits = append(bits, "goal=\""+goal+"\"")
	}
	return "- " + strings.Join(bits, " | "), nil
}
