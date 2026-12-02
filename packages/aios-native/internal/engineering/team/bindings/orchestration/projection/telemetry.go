package projection

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func object(pairs ...any) p.Value {
	out := p.Obj()
	for n := 0; n+1 < len(pairs); n += 2 {
		var value p.Value
		if v, ok := pairs[n+1].(p.Value); ok {
			value = v
		} else {
			raw, err := p.MarshalJSONValue(pairs[n+1])
			if err != nil {
				panic(err)
			}
			value, err = p.Parse(raw)
			if err != nil {
				panic(err)
			}
		}
		out.Set(pairs[n].(string), value)
	}
	return out
}
func text(v p.Value) string { return strings.TrimSpace(p.First(v, p.Str("")).String()) }
func numeric(v p.Value) float64 {
	if v.Kind == p.NumberKind {
		return v.Num
	}
	return 0
}
func has(values []string, value string) bool {
	for _, old := range values {
		if old == value {
			return true
		}
	}
	return false
}
func join(values []string, separator string) string { return strings.Join(values, separator) }
func fallbackText(value p.Value, fallback string) string {
	if result := text(value); result != "" {
		return result
	}
	return fallback
}
func arrayText(value p.Value) p.Value {
	out := p.Arr()
	if value.Kind == p.ArrayKind {
		for _, raw := range value.Items {
			if value := text(raw); value != "" {
				out.Items = append(out.Items, p.Str(value))
			}
		}
	}
	return out
}
func count(value p.Value) float64 {
	if value.Kind != p.NumberKind || math.IsNaN(value.Num) || math.IsInf(value.Num, 0) {
		return 0
	}
	return math.Max(0, math.Floor(value.Num))
}
func status(value p.Value) string {
	switch strings.ToLower(text(value)) {
	case "completed", "simulated", "done":
		return "done"
	case "running":
		return "running"
	case "blocked", "needs-input":
		return "blocked"
	default:
		return "queued"
	}
}

func Telemetry(dispatch, run p.Value, now time.Time) p.Value {
	jobs, fromRun := run.Get("jobRuns").Items, true
	if len(jobs) == 0 {
		jobs, fromRun = dispatch.Get("jobs").Items, false
	}
	items := p.Arr()
	totals := object("total", len(jobs), "queued", 0, "running", 0, "blocked", 0, "done", 0)
	for _, job := range jobs {
		state := status(job.Get("status"))
		failure, retry := "none", "none"
		attempts := 0.0
		if fromRun {
			prefix := regexp.MustCompile(`^[+-]?[0-9]+`).FindString(text(p.Coalesce(job.Get("attempts"), p.Num(0))))
			parsed, _ := strconv.ParseFloat(prefix, 64)
			if !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
				attempts = math.Max(0, parsed)
			}
			if attempts > 1 {
				retry = "same-hypothesis"
			}
			failure = strings.ToLower(text(p.First(job.Get("failureClass"), job.Get("failureCategory"), p.Str(""))))
			if failure == "" {
				failure = "none"
				if state == "blocked" {
					failure = "runtime-error"
				}
			}
		}
		item := object("itemId", fallbackText(job.Get("jobId"), "unknown-item"), "itemType", fallbackText(job.Get("jobType"), "phase"), "role", fallbackText(job.Get("role"), "unknown-role"), "status", state, "failureClass", failure, "retryClass", retry, "attempts", attempts, "dependsOn", arrayText(job.Get("dependsOn")), "artifactRefs", p.Arr())
		if elapsed := job.Get("elapsedMs"); fromRun && elapsed.Kind == p.NumberKind && elapsed.Num >= 0 && !math.IsInf(elapsed.Num, 0) {
			item.Set("elapsedMs", p.Num(math.Floor(elapsed.Num)))
		}
		items.Items = append(items.Items, item)
		totals.Set(state, p.Num(totals.Get(state).Num+1))
	}
	return object("schemaVersion", 1, "generatedAt", stamp(now), "totals", totals, "items", items)
}
