// Package reporting renders prepared reports and manual review templates.
// Presentation never authorizes execution or changes workflow control state.
package reporting

import (
	"fmt"
	"math"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// ReportJSON preserves source object construction order at CLI and MCP boundaries.
// Report maps remain available to the canonical persistence owner.
func ReportJSON(report map[string]any) ([]byte, error) {
	value := j.Obj()
	keys := []string{
		"blueprint", "description", "taskTitle", "contextSummary", "executionContext", "workItems",
		"learnEvalOverlay", "dispatchPlan", "dispatchRun", "dispatchEvidence", "dispatchPolicy",
		"dispatchPreflight", "effectiveDispatchPolicy", "executorCapabilityManifest", "readiness", "phases",
		"clarityGate", "entropyGc", "workItemTelemetry", "dispatchInsights", "retryReplay", "contextLifecycle",
	}
	if report["kind"] != nil {
		keys = append([]string{"schemaVersion", "generatedAt", "kind", "sessionId", "executionMode", "retryBlocked", "force", "dispatchHindsight", "message"}, keys...)
		keys = append(keys, "suggestedCommands")
	}
	for _, key := range keys {
		item, exists := report[key]
		if !exists {
			continue
		}
		raw, err := text16.Marshal(item)
		if err != nil {
			return nil, err
		}
		field, err := j.Parse(raw)
		if err != nil {
			return nil, err
		}
		field = reportField(key, field)
		value.Set(key, field)
	}
	// 未声明扩展沿用原 map 编码顺序；保留字段，但不把它们算作已验证的源码字节契约。
	raw, err := text16.Marshal(report)
	if err != nil {
		return nil, err
	}
	remaining, err := j.Parse(raw)
	if err != nil {
		return nil, err
	}
	for _, key := range remaining.Keys() {
		if value.Get(key).Kind == j.Undefined {
			value.Set(key, remaining.Get(key))
		}
	}
	return j.Stringify(value, 2)
}

func orderedFields(value j.Value, keys []string) j.Value {
	if value.Kind != j.Object {
		return value
	}
	out := j.Obj()
	for _, key := range keys {
		if field := value.Get(key); field.Kind != j.Undefined {
			out.Set(key, field)
		}
	}
	for _, key := range value.Keys() {
		if out.Get(key).Kind == j.Undefined {
			out.Set(key, value.Get(key))
		}
	}
	return out
}

// reportField restores source construction order for map-valued report sections.
// It preserves values, unknown extensions and omitted fields.
func reportField(key string, value j.Value) j.Value {
	if value.Kind != j.Object {
		return value
	}
	switch key {
	case "dispatchRun":
		value = orderedFields(value, []string{"mode", "runtime", "ok", "executorRegistry", "executorDetails", "jobRuns", "finalOutputs", "error"})
		if runtime := value.Get("runtime"); runtime.Kind == j.Object {
			value.Set("runtime", orderedFields(runtime, []string{"id", "manifestVersion", "label", "description", "requiresModel", "executionMode"}))
		}
		outputs := value.Get("finalOutputs")
		for n, output := range outputs.Items {
			outputs.Items[n] = orderedFields(output, []string{"jobId", "outputType"})
		}
		value.Set("finalOutputs", outputs)
	case "dispatchEvidence":
		value = orderedFields(value, []string{"persisted", "reason", "mode", "sessionId", "artifactPath", "eventId", "checkpointId", "status", "error"})
	case "contextLifecycle":
		value = orderedFields(value, []string{"status", "reason", "activePlan", "eligibleTaskIds", "taskId", "packetRef", "receiptRef", "assembly", "preflight", "error", "reconciliation"})
	}
	return value
}

func val(v j.Value) string { return v.JSString() }
func or(v j.Value, fallback string) string {
	if v.Truthy() {
		return v.JSString()
	}
	return fallback
}
func trim(v j.Value) string { return text16.TrimSpace(j.Coalesce(v, j.Str("")).JSString()) }
func finite(v j.Value) bool { return v.Kind == j.Number && !math.IsNaN(v.Num) && !math.IsInf(v.Num, 0) }
func integer(v j.Value, fallback float64) string {
	n := fallback
	if finite(v) {
		n = math.Max(0, math.Floor(v.Num))
	}
	return j.Num(n).JSString()
}
func list(v j.Value) []j.Value {
	if v.Kind == j.Array {
		return v.Items
	}
	return nil
}
func joined(v j.Value, separator, fallback string) string {
	items := list(v)
	if len(items) == 0 {
		return fallback
	}
	out := []string{}
	for _, item := range items {
		if item.Nullish() {
			out = append(out, "")
		} else {
			out = append(out, item.JSString())
		}
	}
	return strings.Join(out, separator)
}
func object(v j.Value) bool { return v.Kind == j.Object || v.Kind == j.Array }

func Render(plan j.Value) (string, error) {
	if !object(plan) || plan.Get("phases").Kind != j.Array {
		return "", fmt.Errorf("prepared orchestration report requires a phases array")
	}
	lines := []string{"ORCHESTRATION BLUEPRINT: " + val(plan.Get("blueprint")), "Task: " + val(plan.Get("taskTitle")), "Description: " + val(plan.Get("description"))}
	if context := plan.Get("contextSummary"); context.Truthy() {
		lines = append(lines, "", "Context: "+val(context))
	}
	lines = append(lines, "", "Phases:")
	for _, phase := range list(plan.Get("phases")) {
		lines = append(lines, "- ["+val(phase.Get("mode"))+"] "+val(phase.Get("label"))+": "+val(phase.Get("responsibility")))
	}
	lines = append(lines, "")
	if items := list(plan.Get("workItems")); len(items) > 0 {
		lines = append(lines, "Work-Item Plan:", "- items="+fmt.Sprint(len(items)))
		for _, item := range items {
			lines = append(lines, "- ["+or(item.Get("type"), "general")+"] "+or(item.Get("itemId"), "(unknown)")+" "+or(item.Get("title"), "")+" dependsOn="+joined(item.Get("dependsOn"), ", ", "(none)"))
		}
		lines = append(lines, "")
	}
	if overlay := plan.Get("learnEvalOverlay"); overlay.Truthy() {
		lines = append(lines, "Learn-Eval Overlay:", "- session="+or(overlay.Get("sourceSessionId"), "(unknown)"), "- selected="+or(overlay.Get("selectedRecommendationId"), "(none)"))
		if goal := overlay.Get("sourceGoal"); goal.Truthy() {
			lines = append(lines, "- goal="+val(goal))
		}
		if recs := list(overlay.Get("appliedRecommendations")); len(recs) > 0 {
			lines = append(lines, "- applied recommendations:")
			for _, rec := range recs {
				lines = append(lines, "  - ["+val(rec.Get("kind"))+"|"+val(rec.Get("targetId"))+"] "+val(rec.Get("title")))
			}
		} else {
			lines = append(lines, "- applied recommendations: (none)")
		}
		lines = append(lines, "")
	}
	lines = append(lines, policy("Dispatch Policy", plan.Get("dispatchPolicy"))...)
	if preflight := plan.Get("dispatchPreflight"); preflight.Truthy() {
		results := list(preflight.Get("results"))
		lines = append(lines, "Dispatch Preflight:", "- mode="+val(preflight.Get("mode"))+" actions="+fmt.Sprint(len(results)))
		for _, item := range results {
			lines = append(lines, "- ["+val(item.Get("status"))+"] "+val(item.Get("runner"))+" source="+or(item.Get("sourceId"), "(none)")+" "+or(item.Get("summary"), val(item.Get("action"))))
		}
		lines = append(lines, "")
	}
	if ready := plan.Get("readiness"); object(ready) {
		lines = append(lines, "Readiness:", "- verdict="+or(ready.Get("verdict"), "ready")+" blockers="+joined(ready.Get("blockedReasons"), ", ", "(none)"))
		warnings := list(ready.Get("warnings"))
		for _, item := range warnings[:min(4, len(warnings))] {
			lines = append(lines, "- warning="+val(item))
		}
		actions := list(ready.Get("nextActions"))
		if len(actions) > 0 {
			lines = append(lines, "- next actions:")
			for _, item := range actions[:min(4, len(actions))] {
				lines = append(lines, "  - "+val(item))
			}
		}
		evidence := list(ready.Get("evidence"))
		if len(evidence) > 0 {
			lines = append(lines, "- evidence:")
			for _, item := range evidence[:min(4, len(evidence))] {
				lines = append(lines, "  - ["+or(item.Get("type"), "evidence")+"] "+or(item.Get("path"), "(inline)")+" "+or(item.Get("summary"), ""))
			}
		}
		lines = append(lines, "")
	}
	lines = append(lines, policy("Effective Dispatch Policy", plan.Get("effectiveDispatchPolicy"))...)
	lines = append(lines, capabilities(plan.Get("executorCapabilityManifest"))...)
	if dispatch := plan.Get("dispatchPlan"); dispatch.Truthy() {
		jobs := list(dispatch.Get("jobs"))
		ready := "false"
		if dispatch.Get("readyForExecution").Truthy() {
			ready = "true"
		}
		lines = append(lines, "Local Dispatch Skeleton:", "- mode="+val(dispatch.Get("mode"))+" ready="+ready+" jobs="+fmt.Sprint(len(jobs)))
		if len(list(dispatch.Get("executorRegistry"))) > 0 {
			lines = append(lines, "- executors="+joined(dispatch.Get("executorRegistry"), ", ", ""))
		}
		for _, note := range list(dispatch.Get("notes")) {
			lines = append(lines, "- note="+val(note))
		}
		if n := len(list(dispatch.Get("workItems"))); n > 0 {
			lines = append(lines, "- workItems="+fmt.Sprint(n))
		}
		if queue := dispatch.Get("workItemQueue"); queue.Get("enabled").Truthy() {
			lines = append(lines, "- workItemQueue maxParallel="+val(queue.Get("maxParallel"))+" entries="+fmt.Sprint(len(list(queue.Get("entries")))))
		}
		for _, job := range jobs {
			lines = append(lines, "- ["+val(job.Get("jobType"))+"] "+val(job.Get("jobId"))+" role="+val(job.Get("role"))+" dependsOn="+joined(job.Get("dependsOn"), ", ", "(root)")+" executor="+or(job.Get("launchSpec").Get("executor"), "unknown"))
		}
		lines = append(lines, "")
	}
	if run := plan.Get("dispatchRun"); run.Truthy() {
		jobs := list(run.Get("jobRuns"))
		ok := "false"
		if run.Get("ok").Truthy() {
			ok = "true"
		}
		lines = append(lines, "Local Dispatch Run:", "- mode="+val(run.Get("mode"))+" ok="+ok+" jobs="+fmt.Sprint(len(jobs)))
		if runtime := run.Get("runtime"); runtime.Get("id").Truthy() {
			lines = append(lines, "- runtime="+val(runtime.Get("id"))+" executionMode="+or(runtime.Get("executionMode"), val(run.Get("mode"))))
		}
		if len(list(run.Get("executorRegistry"))) > 0 {
			lines = append(lines, "- executors="+joined(run.Get("executorRegistry"), ", ", ""))
		}
		if err := run.Get("error"); err.Truthy() {
			lines = append(lines, "- error="+val(err))
		}
		for _, job := range jobs {
			lines = append(lines, "- ["+val(job.Get("status"))+"] "+val(job.Get("jobId"))+" output="+or(job.Get("output").Get("outputType"), "unknown"))
		}
		lines = append(lines, "")
	}
	if evidence := plan.Get("dispatchEvidence"); evidence.Truthy() {
		persisted := "false"
		if evidence.Get("persisted").Truthy() {
			persisted = "true"
		}
		lines = append(lines, "Dispatch Evidence:", "- persisted="+persisted)
		for _, key := range []string{"mode", "reason", "artifactPath", "eventId", "checkpointId", "error"} {
			if value := evidence.Get(key); value.Truthy() {
				label := map[string]string{"artifactPath": "artifact", "eventId": "event", "checkpointId": "checkpoint"}[key]
				if label == "" {
					label = key
				}
				lines = append(lines, "- "+label+"="+val(value))
			}
		}
		lines = append(lines, "")
	}
	lines = append(lines, telemetry(plan.Get("workItemTelemetry"))...)
	lines = append(lines, insights(plan.Get("dispatchInsights"))...)
	lines = append(lines, "Merge Gate:", "- Block on handoff status = blocked|needs-input", "- Block when read-only roles report filesTouched", "- Block on overlapping file ownership across parallel outputs", "- Merge only findings and recommendations when ownership is clean", "")
	return strings.Join(lines, "\n"), nil
}

func policy(title string, value j.Value) []string {
	if !value.Truthy() {
		return nil
	}
	lines := []string{title + ":", "- status=" + val(value.Get("status")) + " parallelism=" + val(value.Get("parallelism")), "- blockers=" + joined(value.Get("blockerIds"), ", ", "(none)"), "- advisories=" + joined(value.Get("advisoryIds"), ", ", "(none)")}
	if actions := list(value.Get("requiredActions")); len(actions) > 0 {
		lines = append(lines, "- required actions:")
		for _, action := range actions {
			lines = append(lines, "  - ["+val(action.Get("type"))+"] "+val(action.Get("action")))
		}
	}
	if preferences := list(value.Get("executorPreferences")); len(preferences) > 0 {
		lines = append(lines, "- executor preferences:")
		for _, item := range preferences {
			lines = append(lines, "  - "+val(item.Get("executor"))+" confidence="+val(item.Get("confidence"))+" observed="+val(item.Get("observedCount")))
		}
	}
	for _, note := range list(value.Get("notes")) {
		lines = append(lines, "- note="+val(note))
	}
	return append(lines, "")
}
