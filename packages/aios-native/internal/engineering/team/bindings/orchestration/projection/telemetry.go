package projection

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func object(pairs ...any) j.Value {
	out := j.Obj()
	for n := 0; n+1 < len(pairs); n += 2 {
		var value j.Value
		if v, ok := pairs[n+1].(j.Value); ok {
			value = v
		} else {
			raw, err := text16.Marshal(pairs[n+1])
			if err != nil {
				panic(err)
			}
			value, err = j.Parse(raw)
			if err != nil {
				panic(err)
			}
		}
		out.Set(pairs[n].(string), value)
	}
	return out
}
func text(v j.Value) string { return text16.TrimSpace(j.First(v, j.Str("")).JSString()) }
func numeric(v j.Value) float64 {
	if v.Kind == j.Number {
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
func fallbackText(value j.Value, fallback string) string {
	if result := text(value); result != "" {
		return result
	}
	return fallback
}
func arrayText(value j.Value) j.Value {
	out := j.Arr()
	if value.Kind == j.Array {
		for _, raw := range value.Items {
			if value := text(raw); value != "" {
				out.Items = append(out.Items, j.Str(value))
			}
		}
	}
	return out
}
func count(value j.Value) float64 {
	if value.Kind != j.Number || math.IsNaN(value.Num) || math.IsInf(value.Num, 0) {
		return 0
	}
	return math.Max(0, math.Floor(value.Num))
}
func status(value j.Value) string {
	switch text16.RootLower(text(value)) {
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

func Telemetry(dispatch, run j.Value, now time.Time) j.Value {
	jobs, fromRun := run.Get("jobRuns").Items, true
	if len(jobs) == 0 {
		jobs, fromRun = dispatch.Get("jobs").Items, false
	}
	items := j.Arr()
	totals := object("total", len(jobs), "queued", 0, "running", 0, "blocked", 0, "done", 0)
	for _, job := range jobs {
		state := status(job.Get("status"))
		failure, retry := "none", "none"
		attempts := 0.0
		if fromRun {
			prefix := regexp.MustCompile(`^[+-]?[0-9]+`).FindString(text(j.Coalesce(job.Get("attempts"), j.Num(0))))
			parsed, _ := strconv.ParseFloat(prefix, 64)
			if !math.IsNaN(parsed) && !math.IsInf(parsed, 0) {
				attempts = math.Max(0, parsed)
			}
			if attempts > 1 {
				retry = "same-hypothesis"
			}
			failure = text16.RootLower(text(j.First(job.Get("failureClass"), job.Get("failureCategory"), j.Str(""))))
			if failure == "" {
				failure = "none"
				if state == "blocked" {
					failure = "runtime-error"
				}
			}
		}
		item := object("itemId", fallbackText(job.Get("jobId"), "unknown-item"), "itemType", fallbackText(job.Get("jobType"), "phase"), "role", fallbackText(job.Get("role"), "unknown-role"), "status", state, "failureClass", failure, "retryClass", retry, "attempts", attempts, "dependsOn", arrayText(job.Get("dependsOn")), "artifactRefs", j.Arr())
		if elapsed := job.Get("elapsedMs"); fromRun && elapsed.Kind == j.Number && elapsed.Num >= 0 && !math.IsInf(elapsed.Num, 0) {
			item.Set("elapsedMs", j.Num(math.Floor(elapsed.Num)))
		}
		items.Items = append(items.Items, item)
		totals.Set(state, j.Num(totals.Get(state).Num+1))
	}
	return object("schemaVersion", 1, "generatedAt", stamp(now), "totals", totals, "items", items)
}
