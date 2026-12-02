package hud

import (
	"math"
	"strconv"
	"strings"
	"unicode"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func Preset(raw p.Value) string {
	value := strings.ToLower(text(raw))
	if value == "minimal" || value == "full" {
		return value
	}
	return "focused"
}

func label(v p.Value, fallback string) string {
	if value := text(v); value != "" {
		return value
	}
	return fallback
}

func numeric(v p.Value, fallback string) string {
	if finite(v) {
		return v.String()
	}
	return fallback
}

func integer(v p.Value) string { return p.Num(count(v)).String() }

func join(parts []string, separator string) string {
	out := []string{}
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, separator)
}

func trimEnd(value string) string {
	return strings.TrimRightFunc(value, unicode.IsSpace)
}

func fixed(value float64, digits int) string {
	return strconv.FormatFloat(value, 'f', digits, 64)
}

func normalizedProgress(value p.Value) p.Value {
	if !object(value) || count(value.Get("total")) <= 0 {
		return p.Null()
	}
	out := counts()
	for _, key := range out.Keys() {
		out.Set(key, p.Num(count(value.Get(key))))
	}
	ratio := value.Get("completionRatio")
	if !finite(ratio) {
		ratio = p.Num(out.Get("done").Num / out.Get("total").Num)
	}
	out.Set("completionRatio", p.Num(math.Max(0, math.Min(1, ratio.Num))))
	return out
}

func Render(state, options p.Value) string {
	preset := Preset(options.Get("preset"))
	watch := first(options.Get("watchMeta"), state.Get("watchMeta"))
	watchLineText := watchLine(watch)
	if preset == "minimal" {
		dispatch := state.Get("latestDispatch")
		dispatchLabel := "dispatch=none"
		if dispatch.Truthy() {
			dispatchLabel = "dispatch=ok"
			if !strictTrue(dispatch.Get("ok")) {
				dispatchLabel = "dispatch=blocked(" + p.Coalesce(dispatch.Get("blockedJobs"), p.Num(0)).String() + ")"
			}
		}
		insights := ""
		if value := dispatch.Get("dispatchInsights"); object(value) && value.Get("status").Truthy() && value.Get("status").String() != "clear" {
			insights = "insights=" + text(value.Get("status")) + "(" + integer(value.Get("score")) + ")"
		}
		readiness := ""
		if value := text(state.Get("watchdog").Get("readiness").Get("verdict")); value != "" {
			readiness = "readiness=" + value
		}
		result := sessionLine(state) + "\n" + join([]string{harnessLine(state), dispatchLabel, insights, minimalProgress(state), qualityLine(state, true), candidateLine(state, true), readiness}, " ") + "\n"
		if watchLineText != "" {
			result += watchLineText + "\n"
		}
		return result
	}
	lines := []string{"AIOS HUD (" + preset + ")", sessionLine(state)}
	if watchLineText != "" {
		lines = append(lines, watchLineText)
	}
	lines = append(lines, "", "Goal: "+label(p.Str(Clip(state.Get("session").Get("goal"), 200)), "(none)"), checkpointLine(state), harnessLine(state), dispatchLine(state), insightsLine(state), watchdogLine(state))
	for _, line := range []string{progressLine(state), toolLine(state), qualityLine(state, false), hindsightLine(state), fixLine(state), candidateLine(state, false), workLine(state)} {
		if line != "" {
			lines = append(lines, line)
		}
	}
	if preset == "full" {
		lines = append(lines, "")
		lines = append(lines, blockedLines(state)...)
		if lessons := lessonLines(state); len(lessons) > 0 {
			lines = append(lines, "")
			lines = append(lines, lessons...)
		}
	}
	if warnings := items(state.Get("warnings")); len(warnings) > 0 {
		lines = append(lines, "", "Warnings:")
		for _, warning := range warnings[:min(4, len(warnings))] {
			lines = append(lines, "- "+warning.String())
		}
	}
	commands := append(append([]p.Value{}, items(state.Get("harnessSuggestedCommands"))...), items(state.Get("suggestedCommands"))...)
	if len(commands) > 0 {
		lines = append(lines, "", "Next:")
		for _, command := range commands[:min(4, len(commands))] {
			lines = append(lines, "- "+command.String())
		}
	}
	return trimEnd(strings.Join(lines, "\n")) + "\n"
}

func strictTrue(value p.Value) bool { return value.Kind == p.BoolKind && value.Bool }
