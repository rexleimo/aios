package clarity

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"math"
	"regexp"
	"strconv"
	"strings"
)

func Positive(text string, fallback int) int {
	prefix := regexp.MustCompile(`^[+-]?[0-9]+`).FindString(strings.TrimSpace(text))
	value, err := strconv.Atoi(prefix)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
func num(v p.Value) float64 {
	if v.Kind == p.NumberKind && !math.IsInf(v.Num, 0) && !math.IsNaN(v.Num) {
		return v.Num
	}
	return 0
}
func decimal(value float64) string { return p.Num(value).String() }
func Evaluate(session string, report, run p.Value, env map[string]string) p.Value {
	threshold, maxFiles := Positive(env["AIOS_HUMAN_GATE_BLOCKED_THRESHOLD"], 2), Positive(env["AIOS_HUMAN_GATE_MAX_FILES"], 25)
	total := num(report.Get("status").Get("counts").Get("blocked"))
	excluded := 0.0
	for _, row := range report.Get("signals").Get("failures").Get("top").Items {
		if strings.ToLower(str(row.Get("category"))) == "clarity-needs-input" {
			excluded = math.Max(0, math.Min(total, math.Floor(num(row.Get("count")))))
			break
		}
	}
	blocked := math.Max(0, total-excluded)
	fix, promote := len(report.Get("recommendations").Get("fix").Items), len(report.Get("recommendations").Get("promote").Items)
	conflict := fix > 0 && promote > 0
	touched := files(run)
	payload, boundary := snippets(run, false), snippets(run, true)
	commands, boundaries := patternSignals(payload, sensitive), patternSignals(boundary, boundaries)
	external := p.Arr()
	for _, file := range touched {
		value := strings.ReplaceAll(file, "\\", "/")
		if regexp.MustCompile(`^[A-Za-z]:/`).MatchString(value) || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "~") || strings.HasPrefix(value, "../") || strings.Contains(value, "/../") {
			external.Items = append(external.Items, obj("id", "path-outside-repo", "label", "outside-repo write target", "sample", clip(file)))
			if len(external.Items) >= 8 {
				break
			}
		}
	}
	reasons := []string{}
	if blocked >= float64(threshold) {
		suffix := ""
		if excluded > 0 {
			suffix = " after excluding clarity checkpoints (" + decimal(excluded) + ")"
		}
		reasons = append(reasons, "blocked checkpoints ("+decimal(blocked)+") reached threshold ("+strconv.Itoa(threshold)+")"+suffix)
	}
	if conflict {
		reasons = append(reasons, "learn-eval has conflicting fix ("+strconv.Itoa(fix)+") and promote ("+strconv.Itoa(promote)+") recommendations")
	}
	if len(touched) > maxFiles {
		reasons = append(reasons, "files touched ("+strconv.Itoa(len(touched))+") exceed safety threshold ("+strconv.Itoa(maxFiles)+")")
	}
	for _, row := range []struct {
		prefix string
		count  int
	}{{"sensitive command signals detected", len(commands.Items)}, {"external write signals detected", len(external.Items)}, {"auth/payment/policy boundary signals detected", len(boundaries.Items)}} {
		if row.count > 0 {
			reasons = append(reasons, row.prefix+" ("+strconv.Itoa(row.count)+")")
		}
	}
	needs := len(reasons) > 0
	decision, status, question, recommended, resume := "allow", "clear", "", "Continue automation.", ""
	next := []string{"Continue automation"}
	if needs {
		decision, status, recommended = "clarify", "needs-input", "Pause automation until the operator answers the gate question."
		if len(commands.Items)+len(external.Items)+len(boundaries.Items) > 0 {
			decision = "approval-required"
		}
		resume = "aios orchestrate --dispatch local --execute live --format json"
		if session != "" {
			resume = "aios orchestrate --session " + session + " --dispatch local --execute live --format json"
		}
		question = "Please clarify before automation continues: how should the harness resolve this gate? Reason: " + reasons[0]
		next = []string{"Answer the clarity-gate question or resolve the unclear signal", "Rerun: " + resume, "Checkpoint the decision before retrying automation"}
		if decision == "approval-required" {
			question = "Please confirm before automation continues: may the harness proceed past this sensitive gate? Reason: " + reasons[0]
			next = []string{"Review the gate question and confirm whether the sensitive next action is allowed", "Rerun: " + resume, "If not approved, revise the plan to avoid the sensitive action"}
		}
	}
	metrics := obj("blockedCheckpoints", blocked, "blockedCheckpointsTotal", total, "blockedCheckpointsExcluded", excluded, "conflictingRecommendations", conflict, "fixRecommendations", fix, "promoteRecommendations", promote, "filesTouched", len(touched), "filesTouchedList", touched, "blockedCheckpointThreshold", threshold, "maxFilesTouched", maxFiles, "payloadSnippetCount", len(payload), "boundarySnippetCount", len(boundary), "sensitiveCommandSignals", commands, "externalWriteSignals", external, "boundaryCrossingSignals", boundaries, "riskSignalCount", len(commands.Items)+len(external.Items)+len(boundaries.Items), "dispatchTurnIds", refs(run, "turnId"), "dispatchWorkItemRefs", refs(run, "workItemRefs"))
	return obj("sessionId", session, "needsHuman", needs, "decision", decision, "status", status, "reasons", reasons, "warnings", []string{}, "question", question, "recommendedAction", recommended, "resumeCommand", resume, "metrics", metrics, "nextActions", next)
}
