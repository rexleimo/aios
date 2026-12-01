package hud

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

func sessionLine(state j.Value) string {
	session, selection := state.Get("session"), state.Get("selection")
	parts := []string{}
	for _, entry := range []struct {
		key   string
		value j.Value
	}{{"session", first(selection.Get("sessionId"), session.Get("sessionId"))}, {"provider", selection.Get("provider")}, {"agent", first(selection.Get("agent"), session.Get("agent"))}, {"status", session.Get("status")}, {"updatedAt", session.Get("updatedAt")}} {
		if value := text(entry.value); value != "" {
			parts = append(parts, entry.key+"="+value)
		}
	}
	if len(parts) == 0 {
		return "(no session selected)"
	}
	return strings.Join(parts, " | ")
}
func telemetry(value j.Value) string {
	if !object(value) {
		return ""
	}
	parts := []string{}
	if result := value.Get("verification").Get("result"); result.Truthy() {
		parts = append(parts, "verify="+text(result))
	}
	if finite(value.Get("retryCount")) {
		parts = append(parts, "retries="+integer(value.Get("retryCount")))
	}
	if value.Get("failureCategory").Truthy() {
		parts = append(parts, "fail="+text(value.Get("failureCategory")))
	}
	if finite(value.Get("elapsedMs")) {
		parts = append(parts, "elapsedMs="+integer(value.Get("elapsedMs")))
	}
	cost := value.Get("cost")
	if object(cost) {
		bits := []string{}
		if n := cost.Get("totalTokens"); finite(n) && n.Num > 0 {
			bits = append(bits, "tokens="+integer(n))
		}
		if n := cost.Get("usd"); finite(n) && n.Num > 0 {
			bits = append(bits, "usd="+fixed(n.Num, 4))
		}
		if len(bits) > 0 {
			parts = append(parts, "cost("+strings.Join(bits, " ")+")")
		}
	}
	return strings.Join(parts, " ")
}
func checkpointLine(state j.Value) string {
	checkpoint := state.Get("latestCheckpoint")
	if !checkpoint.Truthy() {
		return "Checkpoint: (none)"
	}
	seq := ""
	if finite(checkpoint.Get("seq")) {
		seq = "#" + checkpoint.Get("seq").JSString()
	}
	telemetry, summary := telemetry(checkpoint.Get("telemetry")), Clip(checkpoint.Get("summary"), 120)
	if telemetry != "" {
		telemetry = "[" + telemetry + "]"
	}
	if summary != "" {
		summary = "- " + summary
	}
	return join([]string{"Checkpoint:", seq, text(checkpoint.Get("status")), telemetry, summary}, " ")
}
func harnessLine(state j.Value) string {
	harness := state.Get("latestHarnessRun")
	if !object(harness) {
		return ""
	}
	parts := []string{"status=" + label(harness.Get("status"), "unknown")}
	if finite(harness.Get("iterationCount")) {
		parts = append(parts, "iteration="+integer(harness.Get("iterationCount")))
	}
	for _, entry := range []struct{ key, label string }{{"lastOutcome", "outcome"}, {"lastFailureClass", "fail"}} {
		if value := text(harness.Get(entry.key)); value != "" {
			parts = append(parts, entry.label+"="+value)
		}
	}
	if delay := harness.Get("backoff").Get("nextDelayMs"); finite(delay) {
		parts = append(parts, "backoff="+integer(delay)+"ms")
	}
	stop := "false"
	if strictTrue(state.Get("harnessControl").Get("stopRequested")) || strictTrue(harness.Get("stopRequested")) {
		stop = "true"
	}
	parts = append(parts, "stopRequested="+stop)
	if work := harness.Get("worktree"); strictTrue(work.Get("enabled")) {
		value := "enabled"
		if strictTrue(work.Get("preserved")) {
			value = "preserved"
		}
		parts = append(parts, "worktree="+value)
	}
	return Clip(j.Str("Harness: "+strings.Join(parts, " ")), 220)
}
func outcome(raw j.Value) string {
	value := text16.RootLower(text(raw))
	if value == "retry-needed" {
		return "failed"
	}
	if value == "success" {
		return "ok"
	}
	return value
}
func qualityLine(state j.Value, minimal bool) string {
	value := state.Get("latestQualityGate")
	if !object(value) {
		return ""
	}
	outcome := outcome(value.Get("outcome"))
	if outcome == "" || minimal && outcome == "ok" {
		return ""
	}
	if minimal {
		suffix := ""
		if category := text(value.Get("categoryRef")); category != "" {
			suffix = "(" + category + ")"
		}
		return "quality=" + outcome + suffix
	}
	category := text(value.Get("failureCategory"))
	if category == "" {
		category = strings.TrimPrefix(text(value.Get("categoryRef")), "category:")
	}
	if category != "" {
		return "Quality: " + outcome + " (" + category + ")"
	}
	return "Quality: " + outcome
}
func candidateLine(state j.Value, minimal bool) string {
	value := state.Get("latestSkillCandidate")
	if !object(value) {
		return ""
	}
	skill := text(value.Get("skillId"))
	if minimal {
		if skill == "" {
			return ""
		}
		suffix := label(value.Get("failureClass"), text(value.Get("scope")))
		if suffix != "" {
			skill += "/" + suffix
		}
		if count(value.Get("lessonCount")) > 0 {
			skill += "#" + integer(value.Get("lessonCount"))
		}
		return "skill=" + skill
	}
	parts := []string{}
	for _, entry := range []struct{ key, label string }{{"skillId", "skill"}, {"scope", "scope"}, {"failureClass", "failure"}, {"lessonCount", "lessons"}, {"reviewMode", "review"}, {"reviewStatus", "status"}, {"sourceDraftTargetId", "draft"}, {"sourceArtifactPath", "source"}, {"artifactPath", "artifact"}} {
		normalized := text(value.Get(entry.key))
		if entry.key == "lessonCount" {
			if count(value.Get(entry.key)) <= 0 {
				continue
			}
			normalized = integer(value.Get(entry.key))
		}
		if normalized != "" {
			parts = append(parts, entry.label+"="+normalized)
		}
	}
	if hint := Clip(value.Get("patchHint"), 100); hint != "" {
		parts = append(parts, "hint=\""+hint+"\"")
	}
	if len(parts) == 0 {
		return ""
	}
	return Clip(j.Str("SkillCandidate: "+strings.Join(parts, " ")), 260)
}
