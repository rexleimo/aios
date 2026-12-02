package hud

import (
	"math"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func dispatchLine(state p.Value) string {
	value := state.Get("latestDispatch")
	if !value.Truthy() {
		return "Dispatch: (none)"
	}
	status := "blocked"
	if strictTrue(value.Get("ok")) {
		status = "ok"
	}
	executors := []string{}
	for _, executor := range items(value.Get("executors")) {
		if executor.Nullish() {
			executors = append(executors, "")
		} else {
			executors = append(executors, executor.String())
		}
	}
	executorLabel := "none"
	if len(executors) > 0 {
		executorLabel = strings.Join(executors, ",")
	}
	artifact := ""
	if path := text(value.Get("artifactPath")); path != "" {
		artifact = "artifact=" + path
	}
	return join([]string{"Dispatch:", status, "mode=" + label(value.Get("mode"), "unknown"), "jobs=" + numeric(value.Get("jobCount"), "0"), "blocked=" + numeric(value.Get("blockedJobs"), "0"), "executors=" + executorLabel, artifact}, " ")
}

func insightsLine(state p.Value) string {
	value := state.Get("latestDispatch").Get("dispatchInsights")
	if !object(value) {
		return ""
	}
	signals, actions := []string{}, []string{}
	rawSignals, rawActions := items(value.Get("signals")), items(value.Get("suggestedActions"))
	for _, signal := range rawSignals[:min(3, len(rawSignals))] {
		part := label(signal.Get("id"), "unknown") + ":" + label(signal.Get("severity"), "info")
		if n := signal.Get("count"); finite(n) && n.Num > 1 {
			part += "#" + integer(n)
		}
		signals = append(signals, part)
	}
	for _, action := range rawActions[:min(3, len(rawActions))] {
		actions = append(actions, label(action.Get("id"), label(action.Get("label"), "unknown")))
	}
	signalLabel, actionLabel := "(none)", "(none)"
	if len(signals) > 0 {
		signalLabel = strings.Join(signals, ", ")
	}
	if len(actions) > 0 {
		actionLabel = strings.Join(actions, ", ")
	}
	return Clip(p.Str("Dispatch Insights: status="+label(value.Get("status"), "attention")+" score="+integer(value.Get("score"))+" signals="+signalLabel+" actions="+actionLabel), 260)
}

func minimalProgress(state p.Value) string {
	dispatch := state.Get("latestDispatch")
	progress := normalizedProgress(dispatch.Get("jobProgress"))
	if !dispatch.Truthy() || progress.Nullish() {
		return ""
	}
	parts := []string{"jobs=" + integer(progress.Get("done")) + "/" + integer(progress.Get("total"))}
	for _, entry := range []struct{ key, label string }{{"running", "run"}, {"blocked", "blk"}, {"queued", "q"}} {
		if count(progress.Get(entry.key)) > 0 {
			parts = append(parts, entry.label+"="+integer(progress.Get(entry.key)))
		}
	}
	tools := []p.Value{}
	for _, tool := range items(dispatch.Get("toolProgress")) {
		if text(tool.Get("tool")) != "" && !normalizedProgress(tool).Nullish() {
			tools = append(tools, tool)
		}
	}
	if len(tools) > 0 {
		parts = append(parts, "tool="+text(tools[0].Get("tool"))+":"+integer(tools[0].Get("done"))+"/"+integer(tools[0].Get("total")))
		if len(tools) > 1 {
			parts = append(parts, "+"+p.Num(float64(len(tools)-1)).String())
		}
	}
	return strings.Join(parts, " ")
}

func progressLine(state p.Value) string {
	progress := normalizedProgress(state.Get("latestDispatch").Get("jobProgress"))
	if progress.Nullish() {
		return ""
	}
	return "Dispatch Progress: jobs total=" + integer(progress.Get("total")) + " done=" + integer(progress.Get("done")) + " running=" + integer(progress.Get("running")) + " blocked=" + integer(progress.Get("blocked")) + " queued=" + integer(progress.Get("queued")) + " completion=" + p.Num(math.Floor(progress.Get("completionRatio").Num*100+0.5)).String() + "%"
}

func toolLine(state p.Value) string {
	tools := []p.Value{}
	for _, tool := range items(state.Get("latestDispatch").Get("toolProgress")) {
		if text(tool.Get("tool")) != "" && !normalizedProgress(tool).Nullish() {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		return ""
	}
	top := []string{}
	for _, tool := range tools[:min(3, len(tools))] {
		top = append(top, text(tool.Get("tool"))+" "+integer(tool.Get("done"))+"/"+integer(tool.Get("total"))+" (r="+integer(tool.Get("running"))+" b="+integer(tool.Get("blocked"))+" q="+integer(tool.Get("queued"))+")")
	}
	if len(tools) > 3 {
		top = append(top, "+"+p.Num(float64(len(tools)-3)).String()+" more")
	}
	return Clip(p.Str("Tool Progress: "+strings.Join(top, " | ")), 220)
}

func hindsightLine(state p.Value) string {
	value := state.Get("dispatchHindsight")
	if !object(value) || count(value.Get("pairsAnalyzed")) <= 0 {
		return ""
	}
	top := func(key, id string) string {
		rows := items(value.Get(key))
		if len(rows) == 0 {
			return "none"
		}
		out := []string{}
		for _, row := range rows[:min(3, len(rows))] {
			out = append(out, label(row.Get(id), "unknown")+"="+integer(row.Get("count")))
		}
		return strings.Join(out, ", ")
	}
	return Clip(p.Str("Dispatch Hindsight: pairs="+integer(value.Get("pairsAnalyzed"))+" comparedJobs="+integer(value.Get("comparedJobs"))+" repeatBlocked="+integer(value.Get("repeatedBlockedTurns"))+" regressions="+integer(value.Get("regressions"))+" resolved="+integer(value.Get("resolvedBlockedTurns"))+" topFailures="+top("topRepeatedFailureClasses", "failureClass")+" topJobs="+top("topRepeatedJobs", "jobId")), 200)
}

func fixLine(state p.Value) string {
	value := state.Get("dispatchFixHint")
	if !object(value) || text(value.Get("targetId")) == "" {
		return ""
	}
	suffix := []string{}
	if evidence := text(value.Get("evidence")); evidence != "" {
		suffix = append(suffix, "("+evidence+")")
	}
	if command := text(value.Get("nextCommand")); command != "" {
		suffix = append(suffix, "Next: "+command)
	}
	end := ""
	if len(suffix) > 0 {
		end = " " + strings.Join(suffix, " ")
	}
	return Clip(p.Str("FixHint: ["+text(value.Get("targetId"))+"] "+label(value.Get("title"), text(value.Get("targetId")))+end), 200)
}

func workLine(state p.Value) string {
	totals := state.Get("latestDispatch").Get("workItems")
	if !totals.Truthy() {
		return ""
	}
	parts := []string{}
	for _, key := range []string{"total", "queued", "running", "blocked", "done"} {
		if finite(totals.Get(key)) {
			parts = append(parts, key+"="+totals.Get(key).String())
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "WorkItems: " + strings.Join(parts, " ")
}

func blockedLines(state p.Value) []string {
	rows := items(state.Get("latestDispatch").Get("blocked"))
	if len(rows) == 0 {
		return nil
	}
	lines := []string{"Blocked jobs:"}
	for _, job := range rows[:min(10, len(rows))] {
		suffix := []string{}
		refs := []string{}
		for _, ref := range items(job.Get("workItemRefs")) {
			if value := text(ref); value != "" {
				refs = append(refs, value)
			}
		}
		if len(refs) > 0 {
			suffix = append(suffix, "wi="+strings.Join(refs, ","))
		}
		if count(job.Get("attempts")) > 0 {
			suffix = append(suffix, "a="+integer(job.Get("attempts")))
		}
		for _, entry := range []struct{ key, label string }{{"failureClass", "fail"}, {"retryClass", "retry"}} {
			if value := text(job.Get(entry.key)); value != "" {
				suffix = append(suffix, entry.label+"="+value)
			}
		}
		extra := ""
		if len(suffix) > 0 {
			extra = " " + strings.Join(suffix, " ")
		}
		turn, errText := "", ""
		if text(job.Get("turnId")) != "" {
			turn = " turn=" + Clip(job.Get("turnId"), 90)
		}
		if text(job.Get("error")) != "" {
			errText = ": " + Clip(job.Get("error"), 120)
		}
		lines = append(lines, "- "+job.Get("jobId").String()+" ("+label(job.Get("role"), "unknown")+"/"+label(job.Get("jobType"), "unknown")+extra+")"+turn+errText)
	}
	if len(rows) > 10 {
		lines = append(lines, "- +"+p.Num(float64(len(rows)-10)).String()+" more")
	}
	return lines
}

func lessonLines(state p.Value) []string {
	rows := items(state.Get("dispatchHindsight").Get("lessons"))
	if len(rows) == 0 {
		return nil
	}
	lines := []string{"Hindsight lessons:"}
	for _, row := range rows[:min(3, len(rows))] {
		refs := []string{}
		for _, ref := range items(row.Get("workItemRefs")) {
			if value := text(ref); value != "" {
				refs = append(refs, value)
			}
		}
		extra := ""
		if len(refs) > 0 {
			extra = " wi=" + strings.Join(refs, ",")
		}
		if text(row.Get("hint")) != "" {
			extra += ": " + Clip(row.Get("hint"), 120)
		}
		lines = append(lines, "- "+label(row.Get("kind"), "unknown")+" job="+label(row.Get("jobId"), "unknown")+" fail="+label(row.Get("from").Get("failureClass"), "unknown")+extra)
	}
	return lines
}
