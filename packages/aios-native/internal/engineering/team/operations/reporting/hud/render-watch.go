package hud

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func watchdogLine(state j.Value) string {
	value := state.Get("watchdog")
	if !object(value) {
		return ""
	}
	parts := []string{"Watchdog:"}
	if decision := text(value.Get("decision")); decision != "" {
		parts = append(parts, "decision="+decision)
	}
	if verdict := text(value.Get("readiness").Get("verdict")); verdict != "" {
		parts = append(parts, "readiness="+verdict)
	}
	if len(parts) == 1 {
		return ""
	}
	return join(parts, " ")
}
func watchLine(value j.Value) string {
	if !object(value) {
		return ""
	}
	render, data := text(value.Get("renderIntervalLabel")), text(value.Get("dataRefreshLabel"))
	milliseconds := func(v j.Value) string {
		if finite(v) {
			n := count(v)
			if n < 1 {
				n = 1
			}
			return j.Num(n).JSString() + "ms"
		}
		return ""
	}
	if render == "" {
		render = milliseconds(value.Get("renderIntervalMs"))
	}
	if data == "" {
		data = milliseconds(value.Get("dataRefreshMs"))
	}
	if render == "" || data == "" {
		return ""
	}
	fast := "off"
	if strictTrue(value.Get("fast")) {
		fast = "on"
	}
	age := "n/a"
	if finite(value.Get("dataAgeMs")) {
		age = integer(value.Get("dataAgeMs")) + "ms"
	}
	stalled := ""
	if strictTrue(value.Get("stalled")) {
		threshold := "0"
		if finite(value.Get("stalledThresholdMs")) {
			threshold = j.Num(count(value.Get("stalledThresholdMs"))).JSString()
			if count(value.Get("stalledThresholdMs")) < 1 {
				threshold = "1"
			}
		}
		tools := ""
		if summary := text(value.Get("stalledToolSummary")); summary != "" {
			tools = " tools=" + summary
		}
		stalled = " stalled=on(" + integer(value.Get("stalledForMs")) + "ms>=" + threshold + "ms" + tools + ")"
	}
	return "watch: render=" + render + " data-refresh=" + data + " fast=" + fast + " data-age=" + age + stalled
}
