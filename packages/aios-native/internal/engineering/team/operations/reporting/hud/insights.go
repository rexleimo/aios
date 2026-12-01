package hud

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func Insights(value j.Value) j.Value {
	status := text16.RootLower(text(value.Get("status")))
	if !object(value) || !finite(value.Get("score")) || (status != "clear" && status != "attention" && status != "blocked") {
		return j.Value{Kind: j.Null}
	}
	signals, actions := j.Arr(), j.Arr()
	for _, raw := range items(value.Get("signals")) {
		id, severity := text(raw.Get("id")), text16.RootLower(text(raw.Get("severity")))
		if !object(raw) || id == "" || (severity != "block" && severity != "warn" && severity != "info") {
			continue
		}
		row := j.Obj(j.Field("id", j.Str(id)), j.Field("severity", j.Str(severity)), j.Field("message", j.Str(text(raw.Get("message")))))
		if finite(raw.Get("count")) {
			row.Set("count", j.Num(count(raw.Get("count"))))
		}
		if evidence := text(raw.Get("evidence")); evidence != "" {
			row.Set("evidence", j.Str(evidence))
		}
		signals.Items = append(signals.Items, row)
		if len(signals.Items) == 3 {
			break
		}
	}
	for _, raw := range items(value.Get("suggestedActions")) {
		id := text(raw.Get("id"))
		if !object(raw) || id == "" {
			continue
		}
		row := j.Obj(j.Field("id", j.Str(id)), j.Field("label", j.Str(text(raw.Get("label")))))
		if command := text(raw.Get("command")); command != "" {
			row.Set("command", j.Str(command))
		}
		actions.Items = append(actions.Items, row)
		if len(actions.Items) == 3 {
			break
		}
	}
	return j.Obj(j.Field("status", j.Str(status)), j.Field("score", j.Num(count(value.Get("score")))), j.Field("signals", signals), j.Field("suggestedActions", actions))
}

func QualityGate(raw j.Value) j.Value {
	turn := raw.Get("turn")
	if !object(raw) || text(raw.Get("kind")) != "verification.quality-gate" || !object(turn) {
		return j.Value{Kind: j.Null}
	}
	refs := j.Arr()
	seen := map[string]bool{}
	category := ""
	for _, ref := range items(turn.Get("nextStateRefs")) {
		normalized := text(ref)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		refs.Items = append(refs.Items, j.Str(normalized))
		if category == "" && len(normalized) >= 9 && normalized[:9] == "category:" {
			category = normalized
		}
	}
	failure := ""
	if category != "" {
		failure = category[9:]
	}
	return j.Obj(j.Field("kind", j.Str("verification.quality-gate")), j.Field("eventId", j.Str(text(raw.Get("id")))), j.Field("seq", j.Num(count(raw.Get("seq")))), j.Field("ts", j.Str(text(raw.Get("ts")))), j.Field("turnId", j.Str(text(turn.Get("turnId")))), j.Field("outcome", j.Str(text(turn.Get("outcome")))), j.Field("environment", j.Str(text(turn.Get("environment")))), j.Field("nextStateRefs", refs), j.Field("categoryRef", j.Str(category)), j.Field("failureCategory", j.Str(failure)))
}
