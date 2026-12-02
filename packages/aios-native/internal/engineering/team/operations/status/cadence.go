// Package status owns operational status/watch presentation policy. Observations,
// exports, clocks, and terminal effects enter through explicit ports.
package status

import (
	"math"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/dates"
)

func text(v p.Value) string { return strings.TrimSpace(p.Coalesce(v, p.Str("")).String()) }
func finite(v p.Value) bool {
	return v.Kind == p.NumberKind && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0)
}
func count(v p.Value) float64 {
	if finite(v) {
		return math.Max(0, math.Floor(v.Num))
	}
	return 0
}
func object(v p.Value) bool { return v.Kind == p.ObjectKind || v.Kind == p.ArrayKind }
func array(v p.Value) []p.Value {
	if v.Kind == p.ArrayKind {
		return v.Items
	}
	return nil
}
func truth(v p.Value) bool { return v.Kind == p.BoolKind && v.Bool }
func clampInterval(v p.Value, fallback float64) float64 {
	parsed := operations.DecimalPrefix(text(v))
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed <= 0 {
		return fallback
	}
	return math.Max(250, parsed)
}
func finiteInterval(v p.Value, fallback float64) float64 {
	if finite(v) {
		return math.Max(1, math.Floor(v.Num))
	}
	return fallback
}

func Cadence(value p.Value, fallback float64) p.Value {
	if strings.ToLower(text(value)) == "auto" {
		return p.Obj(
			p.Field("renderIntervalMs", p.Num(250)),
			p.Field("renderIntervalLabel", p.Str("auto(250-2000ms)")),
			p.Field("adaptiveInterval", p.Obj(
				p.Field("minIntervalMs", p.Num(250)),
				p.Field("maxIntervalMs", p.Num(2000)),
				p.Field("backoffMultiplier", p.Num(2)),
			)),
		)
	}
	interval := clampInterval(value, fallback)
	return p.Obj(
		p.Field("renderIntervalMs", p.Num(interval)),
		p.Field("renderIntervalLabel", p.Str(p.Num(interval).String()+"ms")),
		p.Field("adaptiveInterval", p.Null()),
	)
}

func NextInterval(current, options p.Value) float64 {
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

func WatchMeta(state, options p.Value, now time.Time) p.Value {
	source := text(p.First(state.Get("latestDispatch").Get("persistedAt"), p.Str("")))
	if source == "" {
		source = text(p.First(state.Get("session").Get("updatedAt"), p.Str("")))
	}
	if source == "" {
		source = text(p.First(state.Get("generatedAt"), p.Str("")))
	}
	age := p.Null()
	if stamp, ok := dates.Parse(source); ok {
		nowMS := float64(now.UnixMilli())
		if raw := options.Get("nowMs"); raw.Kind != p.Missing {
			nowMS = raw.Number()
		}
		bucket := finiteInterval(options.Get("ageBucketMs"), 10000)
		delta := math.Max(0, math.Floor(nowMS-float64(stamp.UnixMilli())))
		age = p.Num(math.Floor(delta/bucket) * bucket)
	}
	render, data := finiteInterval(options.Get("renderIntervalMs"), 1000), finiteInterval(options.Get("dataRefreshMs"), 1000)
	renderLabel, dataLabel := text(options.Get("renderIntervalLabel")), text(options.Get("dataRefreshLabel"))
	if renderLabel == "" {
		renderLabel = p.Num(render).String() + "ms"
	}
	if dataLabel == "" {
		dataLabel = p.Num(data).String() + "ms"
	}
	return p.Obj(
		p.Field("renderIntervalMs", p.Num(render)),
		p.Field("dataRefreshMs", p.Num(data)),
		p.Field("renderIntervalLabel", p.Str(renderLabel)),
		p.Field("dataRefreshLabel", p.Str(dataLabel)),
		p.Field("fast", p.Bool(truth(options.Get("fast")))),
		p.Field("dataAgeMs", age),
	)
}

func allowsCI(env map[string]string) bool {
	switch strings.ToLower(strings.TrimSpace(env["CI"])) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
