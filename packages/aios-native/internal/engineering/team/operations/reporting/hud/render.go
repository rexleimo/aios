package hud

import (
	"math"
	"math/big"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func Preset(raw j.Value) string {
	value := text16.RootLower(text(raw))
	if value == "minimal" || value == "full" {
		return value
	}
	return "focused"
}
func label(v j.Value, fallback string) string {
	if value := text(v); value != "" {
		return value
	}
	return fallback
}
func numeric(v j.Value, fallback string) string {
	if finite(v) {
		return v.JSString()
	}
	return fallback
}
func integer(v j.Value) string { return j.Num(count(v)).JSString() }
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
	return strings.TrimRightFunc(value, func(r rune) bool { return text16.TrimSpace(string(r)) == "" })
}
func fixed(value float64, digits int) string {
	if math.Abs(value) >= 1e21 {
		return j.Num(value).JSString()
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	rational := new(big.Rat).SetFloat64(math.Abs(value))
	rational.Mul(rational, new(big.Rat).SetInt(scale))
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(rational.Num(), rational.Denom(), remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(rational.Denom()) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	out := quotient.String()
	for len(out) <= digits {
		out = "0" + out
	}
	if digits > 0 {
		out = out[:len(out)-digits] + "." + out[len(out)-digits:]
	}
	if math.Signbit(value) && value != 0 {
		out = "-" + out
	}
	return out
}
func normalizedProgress(value j.Value) j.Value {
	if !object(value) || count(value.Get("total")) <= 0 {
		return j.Value{Kind: j.Null}
	}
	out := counts()
	for _, key := range out.Keys() {
		out.Set(key, j.Num(count(value.Get(key))))
	}
	ratio := value.Get("completionRatio")
	if !finite(ratio) {
		ratio = j.Num(out.Get("done").Num / out.Get("total").Num)
	}
	out.Set("completionRatio", j.Num(math.Max(0, math.Min(1, ratio.Num))))
	return out
}

func Render(state, options j.Value) string {
	preset := Preset(options.Get("preset"))
	watch := first(options.Get("watchMeta"), state.Get("watchMeta"))
	watchLine := watchLine(watch)
	if preset == "minimal" {
		dispatch := state.Get("latestDispatch")
		dispatchLabel := "dispatch=none"
		if dispatch.Truthy() {
			dispatchLabel = "dispatch=ok"
			if !strictTrue(dispatch.Get("ok")) {
				dispatchLabel = "dispatch=blocked(" + first(dispatch.Get("blockedJobs"), j.Num(0)).JSString() + ")"
			}
		}
		insights := ""
		if value := dispatch.Get("dispatchInsights"); object(value) && value.Get("status").Truthy() && value.Get("status").JSString() != "clear" {
			insights = "insights=" + text(value.Get("status")) + "(" + integer(value.Get("score")) + ")"
		}
		readiness := ""
		if value := text(state.Get("watchdog").Get("readiness").Get("verdict")); value != "" {
			readiness = "readiness=" + value
		}
		result := sessionLine(state) + "\n" + join([]string{harnessLine(state), dispatchLabel, insights, minimalProgress(state), qualityLine(state, true), candidateLine(state, true), readiness}, " ") + "\n"
		if watchLine != "" {
			result += watchLine + "\n"
		}
		return result
	}
	lines := []string{"AIOS HUD (" + preset + ")", sessionLine(state)}
	if watchLine != "" {
		lines = append(lines, watchLine)
	}
	lines = append(lines, "", "Goal: "+label(j.Str(Clip(state.Get("session").Get("goal"), 200)), "(none)"), checkpointLine(state), harnessLine(state), dispatchLine(state), insightsLine(state), watchdogLine(state))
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
			lines = append(lines, "- "+warning.JSString())
		}
	}
	commands := append(append([]j.Value{}, items(state.Get("harnessSuggestedCommands"))...), items(state.Get("suggestedCommands"))...)
	if len(commands) > 0 {
		lines = append(lines, "", "Next:")
		for _, command := range commands[:min(4, len(commands))] {
			lines = append(lines, "- "+command.JSString())
		}
	}
	return trimEnd(strings.Join(lines, "\n")) + "\n"
}
func strictTrue(value j.Value) bool { return value.Kind == j.Boolean && value.Bool }
