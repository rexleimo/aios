package hud

import (
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func Insights(value p.Value) p.Value {
	status := strings.ToLower(text(value.Get("status")))
	if !object(value) || !finite(value.Get("score")) || (status != "clear" && status != "attention" && status != "blocked") {
		return p.Null()
	}
	signals, actions := p.Arr(), p.Arr()
	for _, raw := range items(value.Get("signals")) {
		id, severity := text(raw.Get("id")), strings.ToLower(text(raw.Get("severity")))
		if !object(raw) || id == "" || (severity != "block" && severity != "warn" && severity != "info") {
			continue
		}
		row := p.Obj(p.Field("id", p.Str(id)), p.Field("severity", p.Str(severity)), p.Field("message", p.Str(text(raw.Get("message")))))
		if finite(raw.Get("count")) {
			row.Set("count", p.Num(count(raw.Get("count"))))
		}
		if evidence := text(raw.Get("evidence")); evidence != "" {
			row.Set("evidence", p.Str(evidence))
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
		row := p.Obj(p.Field("id", p.Str(id)), p.Field("label", p.Str(text(raw.Get("label")))))
		if command := text(raw.Get("command")); command != "" {
			row.Set("command", p.Str(command))
		}
		actions.Items = append(actions.Items, row)
		if len(actions.Items) == 3 {
			break
		}
	}
	return p.Obj(p.Field("status", p.Str(status)), p.Field("score", p.Num(count(value.Get("score")))), p.Field("signals", signals), p.Field("suggestedActions", actions))
}

func QualityGate(raw p.Value) p.Value {
	turn := raw.Get("turn")
	if !object(raw) || text(raw.Get("kind")) != "verification.quality-gate" || !object(turn) {
		return p.Null()
	}
	refs := p.Arr()
	seen := map[string]bool{}
	category := ""
	for _, ref := range items(turn.Get("nextStateRefs")) {
		normalized := text(ref)
		if normalized == "" || seen[normalized] {
			continue
		}
		seen[normalized] = true
		refs.Items = append(refs.Items, p.Str(normalized))
		if category == "" && len(normalized) >= 9 && normalized[:9] == "category:" {
			category = normalized
		}
	}
	failure := ""
	if category != "" {
		failure = category[9:]
	}
	return p.Obj(
		p.Field("kind", p.Str("verification.quality-gate")),
		p.Field("eventId", p.Str(text(raw.Get("id")))),
		p.Field("seq", p.Num(count(raw.Get("seq")))),
		p.Field("ts", p.Str(text(raw.Get("ts")))),
		p.Field("turnId", p.Str(text(turn.Get("turnId")))),
		p.Field("outcome", p.Str(text(turn.Get("outcome")))),
		p.Field("environment", p.Str(text(turn.Get("environment")))),
		p.Field("nextStateRefs", refs),
		p.Field("categoryRef", p.Str(category)),
		p.Field("failureCategory", p.Str(failure)),
	)
}
