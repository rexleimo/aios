// Package hud normalizes persisted observations for operational presentation.
package hud

import (
	"math"
	"path/filepath"
	"strings"
	"unicode"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func text(v p.Value) string { return strings.TrimSpace(p.Coalesce(v, p.Str("")).String()) }
func object(v p.Value) bool { return v.Kind == p.ObjectKind || v.Kind == p.ArrayKind }
func items(v p.Value) []p.Value {
	if v.Kind == p.ArrayKind {
		return v.Items
	}
	return nil
}
func count(v p.Value) float64 {
	if finite(v) {
		return math.Max(0, math.Floor(v.Num))
	}
	return 0
}
func finite(v p.Value) bool {
	return v.Kind == p.NumberKind && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0)
}
func first(values ...p.Value) p.Value {
	for _, v := range values {
		if v.Truthy() {
			return v
		}
	}
	return p.Str("")
}

func Clip(value p.Value, limit int) string {
	runes := []rune(p.Coalesce(value, p.Str("")).String())
	out := []rune{}
	space := false
	for _, r := range runes {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space && len(out) > 0 {
			out = append(out, ' ')
		}
		space = false
		out = append(out, r)
	}
	if len(out) > limit {
		return string(out[:limit]) + "..."
	}
	return string(out)
}

func DispatchArtifact(root, absolute string, artifact p.Value) p.Value {
	relative, _ := filepath.Rel(root, absolute)
	relative = strings.ReplaceAll(relative, "\\", "/")
	base := p.Obj(
		p.Field("artifactPath", p.Str(relative)),
		p.Field("persistedAt", p.Str("")),
		p.Field("ok", p.Bool(false)),
		p.Field("mode", p.Str("")),
		p.Field("jobCount", p.Num(0)),
		p.Field("blockedJobs", p.Num(0)),
		p.Field("blockedJobIds", p.Arr()),
		p.Field("blocked", p.Arr()),
		p.Field("executors", p.Arr()),
		p.Field("finalOutputs", p.Num(0)),
		p.Field("workItems", p.Null()),
		p.Field("jobProgress", p.Null()),
		p.Field("toolProgress", p.Arr()),
	)
	if !object(artifact) {
		base.Set("raw", p.Null())
		base.Set("parseError", p.Str("invalid-json"))
		return base
	}
	run, plan := artifact.Get("dispatchRun"), artifact.Get("dispatchPlan")
	jobs := items(run.Get("jobRuns"))
	telemetry := map[string]p.Value{}
	for _, row := range items(artifact.Get("workItemTelemetry").Get("items")) {
		if id := text(row.Get("itemId")); id != "" {
			telemetry[id] = row
		}
	}
	blocked, ids := p.Arr(), p.Arr()
	for _, job := range jobs {
		if strings.ToLower(text(job.Get("status"))) != "blocked" {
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
		refs := p.Arr()
		for _, ref := range items(job.Get("workItemRefs")) {
			if value := text(ref); value != "" {
				refs.Items = append(refs.Items, p.Str(value))
			}
		}
		blocked.Items = append(blocked.Items, p.Obj(
			p.Field("jobId", p.Str(id)),
			p.Field("jobType", p.Str(kind)),
			p.Field("role", p.Str(role)),
			p.Field("turnId", p.Str(text(job.Get("turnId")))),
			p.Field("workItemRefs", refs),
			p.Field("attempts", p.Num(count(job.Get("attempts")))),
			p.Field("failureClass", p.Str(text(telemetry[id].Get("failureClass")))),
			p.Field("retryClass", p.Str(text(telemetry[id].Get("retryClass")))),
			p.Field("error", p.Str(Clip(first(job.Get("output").Get("error"), job.Get("output").Get("rawOutput")), 240))),
		))
		ids.Items = append(ids.Items, p.Str(id))
	}
	executors := p.Arr()
	for _, item := range items(run.Get("executorRegistry")) {
		if normalized := text(item); normalized != "" {
			executors.Items = append(executors.Items, p.Str(normalized))
		}
	}
	work := p.Null()
	if totals := artifact.Get("workItemTelemetry").Get("totals"); object(totals) {
		work = p.Obj()
		for _, key := range []string{"total", "queued", "running", "blocked", "done"} {
			value := p.Null()
			if finite(totals.Get(key)) {
				value = p.Num(count(totals.Get(key)))
			}
			work.Set(key, value)
		}
	}
	progress := Progress(run, plan)
	base.Set("persistedAt", p.Str(text(first(p.Str(text(artifact.Get("persistedAt"))), p.Str(text(artifact.Get("dispatchEvidence").Get("persistedAt")))))))
	base.Set("ok", p.Bool(run.Get("ok").Kind == p.BoolKind && run.Get("ok").Bool))
	base.Set("mode", p.Str(text(first(p.Str(text(run.Get("mode"))), p.Str(text(run.Get("executionMode")))))))
	base.Set("jobCount", p.Num(float64(len(jobs))))
	base.Set("blockedJobs", p.Num(float64(len(blocked.Items))))
	base.Set("blockedJobIds", ids)
	base.Set("blocked", blocked)
	base.Set("executors", executors)
	base.Set("finalOutputs", p.Num(float64(len(items(run.Get("finalOutputs"))))))
	base.Set("workItems", work)
	base.Set("jobProgress", p.First(progress.Get("jobs"), p.Null()))
	base.Set("toolProgress", p.First(progress.Get("tools"), p.Arr()))
	base.Set("dispatchInsights", Insights(artifact.Get("dispatchInsights")))
	base.Set("raw", artifact)
	return base
}
