package learning

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// DispatchFixHint uses the original learning action/target facts for display.
// Its next command remains a suggestion; it cannot authorize retry or replay.
func DispatchFixHint(session string, hindsight j.Value, latest string, now time.Time) j.Value {
	pairs, repeated, regressions := count(hindsight.Get("pairsAnalyzed")), count(hindsight.Get("repeatedBlockedTurns")), count(hindsight.Get("regressions"))
	if pairs <= 0 || repeated == 0 && regressions == 0 {
		return value(nil)
	}
	failure := ""
	if repeated > 0 && len(hindsight.Get("topRepeatedFailureClasses").Items) > 0 {
		failure = s(hindsight.Get("topRepeatedFailureClasses").Items[0].Get("failureClass"))
	}
	actions := facts().Get("actions").Get("DISPATCH_HINDSIGHT_FAILURE_ACTIONS")
	action := actions.Get("default")
	if repeated > 0 && failure != "" && actions.Get(failure).Truthy() {
		action = actions.Get(failure)
	}
	targetID := s(action.Get("targetId"))
	if targetID == "" {
		return value(nil)
	}
	target := facts().Get("targets").Get(targetID)
	parts := []string{"pairs=" + j.Num(pairs).JSString()}
	if repeated > 0 {
		parts = append(parts, "repeatBlocked="+j.Num(repeated).JSString())
	}
	if regressions > 0 {
		parts = append(parts, "regressions="+j.Num(regressions).JSString())
	}
	if failure != "" {
		parts = append(parts, "topFailure="+failure)
	}
	next := first(target.Get("nextCommand"), value(nil))
	if session != "" {
		next = j.Str("aios orchestrate --session " + s(j.Str(session)) + " --dispatch local --execute dry-run --format json")
	}
	title := first(target.Get("title"), j.Str(targetID))
	return object("schemaVersion", 1, "generatedAt", iso(now), "sessionId", first(j.Str(s(j.Str(session))), value(nil)), "targetId", targetID, "targetType", first(target.Get("targetType"), value(nil)), "title", title, "evidence", strings.Join(parts, " "), "nextCommand", next, "nextArtifact", first(j.Str(s(j.Str(latest))), value(nil)))
}

func recommendation(in j.Value) j.Value {
	data := facts()
	target := data.Get("targets").Get(s(in.Get("targetId")))
	out := object("kind", in.Get("kind"), "targetType", in.Get("targetType"), "targetId", in.Get("targetId"), "title", first(in.Get("title"), target.Get("title"), in.Get("targetId")), "reason", in.Get("reason"), "evidence", in.Get("evidence"), "priority", number(data.Get("basePriorities").Get(s(in.Get("kind"))))+count(in.Get("priority")))
	if next := first(in.Get("nextCommand"), target.Get("nextCommand")); next.Truthy() {
		out.Set("nextCommand", next)
	}
	if in.Get("nextArtifact").Truthy() {
		out.Set("nextArtifact", in.Get("nextArtifact"))
	}
	if draft := in.Get("draftAction"); draft.Kind == j.Object {
		out.Set("draftAction", draft)
	}
	return out
}
func finish(recs []j.Value) j.Value {
	strength := func(v j.Value) float64 {
		total := 0.0
		for _, match := range regexp.MustCompile(`-?[0-9]+(?:\.[0-9]+)?`).FindAllString(first(v.Get("evidence"), j.Str("")).JSString(), -1) {
			n, _ := strconv.ParseFloat(match, 64)
			total += n
		}
		return total
	}
	sort.SliceStable(recs, func(a, b int) bool {
		left, right := recs[a], recs[b]
		if number(left.Get("priority")) != number(right.Get("priority")) {
			return number(left.Get("priority")) > number(right.Get("priority"))
		}
		if strength(left) != strength(right) {
			return strength(left) > strength(right)
		}
		if compared := compare(s(left.Get("targetId")), s(right.Get("targetId"))); compared != 0 {
			return compared < 0
		}
		return compare(s(left.Get("title")), s(right.Get("title"))) < 0
	})
	out := object("all", recs, "fix", list(), "observe", list(), "promote", list())
	for _, rec := range recs {
		kind := s(rec.Get("kind"))
		items := out.Get(kind)
		items.Items = append(items.Items, rec)
		out.Set(kind, items)
	}
	return out
}
func replayCommand(session string) string {
	return "aios orchestrate --session " + session + " --dispatch local --execute dry-run --format json"
}
func num(value j.Value) string { return j.Num(number(value)).JSString() }

func recommendations(summary j.Value) j.Value {
	recs := []j.Value{}
	add := func(input j.Value) { recs = append(recs, recommendation(input)) }
	sample, signals, session := summary.Get("sample"), summary.Get("signals"), summary.Get("session")
	verification, retry, dispatch := signals.Get("verification"), signals.Get("retry"), signals.Get("dispatch")
	commands := facts().Get("commands")
	if number(sample.Get("analyzedCheckpoints")) == 0 {
		add(object("kind", "observe", "targetType", "sample", "targetId", "sample.no-checkpoints", "title", "no checkpoints yet", "reason", "There are no checkpoints to evaluate for this session.", "evidence", "analyzed=0", "priority", 50))
		return finish(recs)
	}
	if number(sample.Get("telemetryCheckpoints")) == 0 {
		add(object("kind", "observe", "targetType", "sample", "targetId", "sample.telemetry-missing", "title", "telemetry missing", "reason", "Recent checkpoints have no structured telemetry yet.", "evidence", "checkpoints="+num(sample.Get("analyzedCheckpoints"))+" telemetry=0", "priority", 40))
		return finish(recs)
	}
	if number(sample.Get("telemetryCheckpoints")) < 3 {
		add(object("kind", "observe", "targetType", "sample", "targetId", "sample.insufficient-sample", "title", "insufficient sample", "reason", "Keep collecting telemetry before promoting this workflow.", "evidence", "telemetry="+num(sample.Get("telemetryCheckpoints")), "priority", 30))
	}
	if number(verification.Get("knownCount")) == 0 || number(verification.Get("unknownRate")) >= 0.5 {
		add(object("kind", "fix", "targetType", "gate", "targetId", "gate.verification-results", "title", "wire real verification results", "reason", "Most checkpoints are still unknown, so learn-eval cannot trust the outcome signal yet.", "evidence", "unknown="+num(verification.Get("counts").Get("unknown"))+"/"+num(sample.Get("analyzedCheckpoints")), "nextCommand", commands.Get("verification"), "priority", 50))
	}
	dominant := j.Value{}
	if values := signals.Get("failures").Get("top").Items; len(values) > 0 {
		dominant = values[0]
	}
	blocked := number(summary.Get("status").Get("counts").Get("blocked"))
	if dominant.Truthy() && (number(verification.Get("counts").Get("failed")) > 0 || blocked > 0) {
		category := s(dominant.Get("category"))
		if category == "merge-gate-blocked" {
			add(object("kind", "fix", "targetType", "runbook", "targetId", "runbook.dispatch-merge-triage", "title", "dispatch merge triage runbook", "reason", "Dry-run orchestration is blocking at the merge gate; resolve ownership or blocked handoff issues before enabling a real runtime.", "evidence", category+"="+num(dominant.Get("count"))+" blockedRuns="+num(dispatch.Get("blockedRuns"))+" blockedJobs="+num(dispatch.Get("blockedJobs")), "nextCommand", replayCommand(s(session.Get("sessionId"))), "nextArtifact", dispatch.Get("latestArtifactPath"), "priority", 45))
		} else {
			action := facts().Get("actions").Get("FAILURE_CATEGORY_ACTIONS").Get(category)
			if !action.Truthy() {
				action = facts().Get("actions").Get("FAILURE_CATEGORY_ACTIONS").Get("default")
			}
			input := object("kind", "fix", "evidence", category+"="+num(dominant.Get("count")))
			for _, key := range []string{"targetType", "targetId", "title", "reason", "nextCommand", "priority"} {
				input.Set(key, action.Get(key))
			}
			add(input)
		}
	} else if blocked > 0 {
		add(object("kind", "fix", "targetType", "gate", "targetId", "gate.blocked-triage", "title", "blocked-path triage gate", "reason", "Blocked checkpoints exist without a clear dominant failure category; add a preflight gate or runbook.", "evidence", "blocked="+j.Num(blocked).JSString(), "nextCommand", commands.Get("qualityFix"), "priority", 30))
	}
	if number(retry.Get("average")) >= 2 || number(retry.Get("max")) >= 3 {
		add(object("kind", "fix", "targetType", "runbook", "targetId", "runbook.retry-budget-policy", "title", "retry budget policy", "reason", "Retries are trending high; add retry limits and a standard escalation path.", "evidence", "avg="+num(retry.Get("average"))+" max="+num(retry.Get("max")), "nextCommand", commands.Get("doctor"), "priority", 20))
	}
	hindsight := dispatch.Get("hindsight")
	pairs, regressions, repeated := count(hindsight.Get("pairsAnalyzed")), count(hindsight.Get("regressions")), count(hindsight.Get("repeatedBlockedTurns"))
	if pairs > 0 && (regressions > 0 || repeated > 0) {
		failure := ""
		if values := hindsight.Get("topRepeatedFailureClasses").Items; len(values) > 0 {
			failure = s(values[0].Get("failureClass"))
		}
		actions := facts().Get("actions").Get("DISPATCH_HINDSIGHT_FAILURE_ACTIONS")
		action := actions.Get("default")
		if repeated > 0 && failure != "" && actions.Get(failure).Truthy() {
			action = actions.Get(failure)
		}
		already := false
		for _, rec := range recs {
			already = already || (s(rec.Get("kind")) == "fix" && s(rec.Get("targetId")) == s(action.Get("targetId")))
		}
		if !already {
			evidence := []string{"pairs=" + j.Num(pairs).JSString()}
			if repeated > 0 {
				evidence = append(evidence, "repeatBlocked="+j.Num(repeated).JSString())
			}
			if regressions > 0 {
				evidence = append(evidence, "regressions="+j.Num(regressions).JSString())
			}
			if failure != "" {
				evidence = append(evidence, "topFailure="+failure)
			}
			input := object("kind", "fix", "evidence", strings.Join(evidence, " "), "nextArtifact", dispatch.Get("latestArtifactPath"))
			for _, key := range []string{"targetType", "targetId", "reason", "priority"} {
				input.Set(key, action.Get(key))
			}
			if s(action.Get("targetType")) == "runbook" {
				input.Set("nextCommand", j.Str(replayCommand(s(session.Get("sessionId")))))
			}
			add(input)
		}
	}
	recs = append(recs, draftRecommendations(summary, recs)...)
	if number(sample.Get("telemetryCheckpoints")) >= 3 && number(verification.Get("knownCount")) >= 3 && number(verification.Get("passRate")) >= 0.8 && number(verification.Get("counts").Get("failed")) == 0 && number(verification.Get("counts").Get("partial")) == 0 && blocked == 0 && number(dispatch.Get("blockedRuns")) == 0 && number(retry.Get("average")) <= 1 && regressions == 0 && repeated == 0 {
		context := "learn-eval promotion candidate for feature; passRate=" + num(verification.Get("passRate")) + "; retries=" + num(retry.Get("average"))
		goalArgument := ""
		if goal := session.Get("goal"); goal.Kind != j.Undefined {
			raw, _ := j.Stringify(goal, 0)
			goalArgument = string(raw)
		}
		command := "aios orchestrate feature --task " + goalArgument + " --context " + q(context)
		add(object("kind", "promote", "targetType", "blueprint", "targetId", "blueprint.feature", "title", "promote workflow blueprint", "reason", "This flow is stable enough to capture as a reusable subagent blueprint.", "evidence", "passRate="+num(verification.Get("passRate"))+" retries="+num(retry.Get("average")), "nextCommand", command, "priority", 20))
		add(object("kind", "promote", "targetType", "checklist", "targetId", "checklist.verification-standard", "title", "promote verification checklist", "reason", "Verification is consistent enough to standardize into a reusable quality gate checklist.", "evidence", "known="+num(verification.Get("knownCount"))+" passed="+num(verification.Get("counts").Get("passed")), "nextCommand", commands.Get("qualityPromote"), "priority", 10))
	}
	if number(dispatch.Get("runs")) > 0 && number(dispatch.Get("blockedRuns")) == 0 {
		used := []string{}
		for _, item := range dispatch.Get("executorUsage").Items {
			used = append(used, item.Get("executor").JSString()+"="+num(item.Get("count")))
		}
		executors := strings.Join(used, ",")
		if executors == "" {
			executors = "none"
		}
		add(object("kind", "observe", "targetType", "sample", "targetId", "sample.dispatch-evidence-present", "title", "dispatch evidence present", "reason", "Dry-run orchestration evidence is flowing into ContextDB; keep collecting runs before enabling a real runtime.", "evidence", "runs="+num(dispatch.Get("runs"))+" executors="+executors, "nextArtifact", dispatch.Get("latestArtifactPath"), "priority", 15))
	}
	if number(signals.Get("elapsed").Get("average")) >= 120000 && number(sample.Get("telemetryCheckpoints")) >= 3 {
		add(object("kind", "observe", "targetType", "sample", "targetId", "sample.latency-watch", "title", "slow-path watch", "reason", "The workflow is succeeding but remains slow; keep tracking elapsed time before tightening budgets.", "evidence", "avgElapsedMs="+num(signals.Get("elapsed").Get("average")), "priority", 20))
	}
	if len(recs) == 0 {
		add(object("kind", "observe", "targetType", "sample", "targetId", "sample.no-strong-signal", "title", "no strong signal yet", "reason", "Current telemetry does not yet justify promotion or corrective action.", "evidence", "telemetry="+num(sample.Get("telemetryCheckpoints")), "priority", 10))
	}
	return finish(recs)
}
