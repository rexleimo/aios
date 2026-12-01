// Package hud normalizes persisted observations for operational presentation.
package hud

import (
	"math"
	"path/filepath"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func text(v j.Value) string { return text16.TrimSpace(j.Coalesce(v, j.Str("")).JSString()) }
func object(v j.Value) bool { return v.Kind == j.Object || v.Kind == j.Array }
func items(v j.Value) []j.Value {
	if v.Kind == j.Array {
		return v.Items
	}
	return nil
}
func count(v j.Value) float64 {
	if finite(v) {
		return math.Max(0, math.Floor(v.Num))
	}
	return 0
}
func finite(v j.Value) bool { return v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) }
func first(values ...j.Value) j.Value {
	for _, v := range values {
		if v.Truthy() {
			return v
		}
	}
	return j.Str("")
}
func Clip(value j.Value, limit int) string {
	units := text16.Units(j.Coalesce(value, j.Str("")).JSString())
	out := []uint16{}
	space := false
	for _, u := range units {
		if text16.TrimSpace(string(rune(u))) == "" {
			space = true
			continue
		}
		if space && len(out) > 0 {
			out = append(out, ' ')
		}
		space = false
		out = append(out, u)
	}
	if len(out) > limit {
		return text16.FromUnits(out[:limit]) + "..."
	}
	return text16.FromUnits(out)
}

func DispatchArtifact(root, absolute string, artifact j.Value) j.Value {
	relative, _ := filepath.Rel(root, absolute)
	relative = strings.ReplaceAll(relative, "\\", "/")
	base := j.Obj(j.Field("artifactPath", j.Str(relative)), j.Field("persistedAt", j.Str("")), j.Field("ok", j.Bool(false)), j.Field("mode", j.Str("")), j.Field("jobCount", j.Num(0)), j.Field("blockedJobs", j.Num(0)), j.Field("blockedJobIds", j.Arr()), j.Field("blocked", j.Arr()), j.Field("executors", j.Arr()), j.Field("finalOutputs", j.Num(0)), j.Field("workItems", j.Value{Kind: j.Null}), j.Field("jobProgress", j.Value{Kind: j.Null}), j.Field("toolProgress", j.Arr()))
	if !object(artifact) {
		base.Set("raw", j.Value{Kind: j.Null})
		base.Set("parseError", j.Str("invalid-json"))
		return base
	}
	run, plan := artifact.Get("dispatchRun"), artifact.Get("dispatchPlan")
	jobs := items(run.Get("jobRuns"))
	telemetry := map[string]j.Value{}
	for _, row := range items(artifact.Get("workItemTelemetry").Get("items")) {
		if id := text(row.Get("itemId")); id != "" {
			telemetry[id] = row
		}
	}
	blocked, ids := j.Arr(), j.Arr()
	for _, job := range jobs {
		if text16.RootLower(text(job.Get("status"))) != "blocked" {
			continue
		}
		id := text(job.Get("jobId"))
		if id == "" {
			continue
		}
		kind, role := text(job.Get("jobType")), text(job.Get("role"))
		if kind == "" {
			kind = "unknown"
		}
		if role == "" {
			role = "unknown"
		}
		refs := j.Arr()
		for _, ref := range items(job.Get("workItemRefs")) {
			if value := text(ref); value != "" {
				refs.Items = append(refs.Items, j.Str(value))
			}
		}
		blocked.Items = append(blocked.Items, j.Obj(j.Field("jobId", j.Str(id)), j.Field("jobType", j.Str(kind)), j.Field("role", j.Str(role)), j.Field("turnId", j.Str(text(job.Get("turnId")))), j.Field("workItemRefs", refs), j.Field("attempts", j.Num(count(job.Get("attempts")))), j.Field("failureClass", j.Str(text(telemetry[id].Get("failureClass")))), j.Field("retryClass", j.Str(text(telemetry[id].Get("retryClass")))), j.Field("error", j.Str(Clip(first(job.Get("output").Get("error"), job.Get("output").Get("rawOutput")), 240)))))
		ids.Items = append(ids.Items, j.Str(id))
	}
	executors := j.Arr()
	for _, item := range items(run.Get("executorRegistry")) {
		if normalized := text(item); normalized != "" {
			executors.Items = append(executors.Items, j.Str(normalized))
		}
	}
	work := j.Value{Kind: j.Null}
	if totals := artifact.Get("workItemTelemetry").Get("totals"); object(totals) {
		work = j.Obj()
		for _, key := range []string{"total", "queued", "running", "blocked", "done"} {
			value := j.Value{Kind: j.Null}
			if finite(totals.Get(key)) {
				value = j.Num(count(totals.Get(key)))
			}
			work.Set(key, value)
		}
	}
	progress := Progress(run, plan)
	base.Set("persistedAt", j.Str(text(first(j.Str(text(artifact.Get("persistedAt"))), j.Str(text(artifact.Get("dispatchEvidence").Get("persistedAt")))))))
	base.Set("ok", j.Bool(run.Get("ok").Kind == j.Boolean && run.Get("ok").Bool))
	base.Set("mode", j.Str(text(first(j.Str(text(run.Get("mode"))), j.Str(text(run.Get("executionMode")))))))
	base.Set("jobCount", j.Num(float64(len(jobs))))
	base.Set("blockedJobs", j.Num(float64(len(blocked.Items))))
	base.Set("blockedJobIds", ids)
	base.Set("blocked", blocked)
	base.Set("executors", executors)
	base.Set("finalOutputs", j.Num(float64(len(items(run.Get("finalOutputs"))))))
	base.Set("workItems", work)
	base.Set("jobProgress", j.First(progress.Get("jobs"), j.Value{Kind: j.Null}))
	base.Set("toolProgress", j.First(progress.Get("tools"), j.Arr()))
	base.Set("dispatchInsights", Insights(artifact.Get("dispatchInsights")))
	base.Set("raw", artifact)
	return base
}
