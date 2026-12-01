// Package status owns operational status/watch presentation policy. Observations,
// exports, clocks, and terminal effects enter through explicit ports.
package status

import (
	"math"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func text(v j.Value) string { return text16.TrimSpace(j.Coalesce(v, j.Str("")).JSString()) }
func finite(v j.Value) bool { return v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) }
func count(v j.Value) float64 {
	if finite(v) {
		return math.Max(0, math.Floor(v.Num))
	}
	return 0
}
func object(v j.Value) bool { return v.Kind == j.Object || v.Kind == j.Array }
func array(v j.Value) []j.Value {
	if v.Kind == j.Array {
		return v.Items
	}
	return nil
}
func truth(v j.Value) bool { return v.Kind == j.Boolean && v.Bool }
func clampInterval(v j.Value, fallback float64) float64 {
	parsed := operations.DecimalPrefix(text(v))
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
		return fallback
	}
	return math.Max(250, parsed)
}
func finiteInterval(v j.Value, fallback float64) float64 {
	if finite(v) {
		return math.Max(1, math.Floor(v.Num))
	}
	return fallback
}

func Cadence(value j.Value, fallback float64) j.Value {
	if text16.RootLower(text(value)) == "auto" {
		return j.Obj(j.Field("renderIntervalMs", j.Num(250)), j.Field("renderIntervalLabel", j.Str("auto(250-2000ms)")), j.Field("adaptiveInterval", j.Obj(j.Field("minIntervalMs", j.Num(250)), j.Field("maxIntervalMs", j.Num(2000)), j.Field("backoffMultiplier", j.Num(2)))))
	}
	interval := clampInterval(value, fallback)
	return j.Obj(j.Field("renderIntervalMs", j.Num(interval)), j.Field("renderIntervalLabel", j.Str(j.Num(interval).JSString()+"ms")), j.Field("adaptiveInterval", j.Value{Kind: j.Null}))
}
func NextInterval(current, options j.Value) float64 {
	minimum := clampInterval(options.Get("minIntervalMs"), 250)
	maximum := math.Max(minimum, clampInterval(options.Get("maxIntervalMs"), minimum))
	if value := options.Get("changed"); value.Truthy() {
		return minimum
	}
	at := minimum
	if finite(current) {
		at = math.Min(maximum, math.Max(minimum, math.Floor(current.Num)))
	}
	multiplier := options.Get("backoffMultiplier")
	m := 2.0
	if finite(multiplier) && multiplier.Num > 1 {
		m = multiplier.Num
	}
	return math.Min(maximum, math.Max(minimum, math.Floor(at*m)))
}
func WatchMeta(state, options j.Value, now time.Time) j.Value {
	source := text(j.First(state.Get("latestDispatch").Get("persistedAt"), j.Str("")))
	if source == "" {
		source = text(j.First(state.Get("session").Get("updatedAt"), j.Str("")))
	}
	if source == "" {
		source = text(j.First(state.Get("generatedAt"), j.Str("")))
	}
	age := j.Value{Kind: j.Null}
	if stamp, ok := dates.Parse(source); ok {
		nowMS := float64(now.UnixMilli())
		if raw := options.Get("nowMs"); raw.Kind != j.Undefined {
			nowMS = raw.JSNumber()
		}
		bucket := finiteInterval(options.Get("ageBucketMs"), 10000)
		delta := math.Max(0, math.Floor(nowMS-float64(stamp.UnixMilli())))
		age = j.Num(math.Floor(delta/bucket) * bucket)
	}
	render, data := finiteInterval(options.Get("renderIntervalMs"), 1000), finiteInterval(options.Get("dataRefreshMs"), 1000)
	renderLabel, dataLabel := text(options.Get("renderIntervalLabel")), text(options.Get("dataRefreshLabel"))
	if renderLabel == "" {
		renderLabel = j.Num(render).JSString() + "ms"
	}
	if dataLabel == "" {
		dataLabel = j.Num(data).JSString() + "ms"
	}
	return j.Obj(j.Field("renderIntervalMs", j.Num(render)), j.Field("dataRefreshMs", j.Num(data)), j.Field("renderIntervalLabel", j.Str(renderLabel)), j.Field("dataRefreshLabel", j.Str(dataLabel)), j.Field("fast", j.Bool(truth(options.Get("fast")))), j.Field("dataAgeMs", age))
}
func allowsCI(env map[string]string) bool {
	switch strings.ToLower(text16.TrimSpace(env["CI"])) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
