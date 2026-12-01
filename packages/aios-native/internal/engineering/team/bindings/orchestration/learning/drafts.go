package learning

import (
	"regexp"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type lessonGroup struct {
	kind, failure               string
	count                       int
	jobs, refs, hints, commands []string
}

func appendUnique(dst []string, text string) []string {
	if text == "" {
		return dst
	}
	for _, old := range dst {
		if old == text {
			return dst
		}
	}
	return append(dst, text)
}
func token(text string) string {
	text = regexp.MustCompile(`[^a-z0-9._-]+`).ReplaceAllString(strings.ToLower(strings.TrimSpace(text)), "-")
	text = regexp.MustCompile(`-+`).ReplaceAllString(text, "-")
	text = strings.Trim(text, "-")
	if text == "" {
		return "unknown"
	}
	return text
}
func draftGroups(lessons j.Value) []lessonGroup {
	groups := []lessonGroup{}
	indices := map[string]int{}
	for _, lesson := range lessons.Items {
		kind := strings.ToLower(s(lesson.Get("kind")))
		if kind != "repeat-blocked" && kind != "regression" {
			continue
		}
		failure := strings.ToLower(s(first(lesson.Get("from").Get("failureClass"), lesson.Get("to").Get("failureClass"))))
		if failure == "" {
			failure = "unknown"
		}
		key := kind + "::" + failure
		index, ok := indices[key]
		if !ok {
			index = len(groups)
			indices[key] = index
			groups = append(groups, lessonGroup{kind: kind, failure: failure})
		}
		g := &groups[index]
		g.count++
		g.jobs = appendUnique(g.jobs, s(lesson.Get("jobId")))
		g.hints = appendUnique(g.hints, s(lesson.Get("hint")))
		for _, ref := range lesson.Get("workItemRefs").Items {
			g.refs = appendUnique(g.refs, s(ref))
		}
		for _, command := range lesson.Get("suggestedCommands").Items {
			g.commands = appendUnique(g.commands, s(command))
		}
	}
	filtered := []lessonGroup{}
	for _, g := range groups {
		if g.count >= 2 {
			filtered = append(filtered, g)
		}
	}
	sort.SliceStable(filtered, func(a, b int) bool {
		left, right := filtered[a], filtered[b]
		if left.count != right.count {
			return left.count > right.count
		}
		if left.kind != right.kind {
			return left.kind == "repeat-blocked"
		}
		return compare(left.failure, right.failure) < 0
	})
	return filtered
}

func draftRecommendations(summary j.Value, recs []j.Value) []j.Value {
	dispatch := summary.Get("signals").Get("dispatch")
	hindsight := dispatch.Get("hindsight")
	groups := draftGroups(hindsight.Get("lessons"))
	if len(groups) == 0 {
		return []j.Value{}
	}
	g := groups[0]
	session := s(summary.Get("session").Get("sessionId"))
	latest := s(dispatch.Get("latestArtifactPath"))
	showSession := session
	if showSession == "" {
		showSession = "unknown-session"
	}
	kind, failure := token(g.kind), token(g.failure)
	join := func(values []string) string {
		if len(values) == 0 {
			return "none"
		}
		return strings.Join(values[:min(4, len(values))], ",")
	}
	countText := j.Num(float64(g.count)).JSString()
	evidence := []string{"kind=" + g.kind, "failure=" + g.failure, "lessons=" + countText, "jobs=" + j.Num(float64(len(g.jobs))).JSString(), "workItems=" + j.Num(float64(len(g.refs))).JSString()}
	if len(groups) > 1 {
		evidence = append(evidence, "groups="+j.Num(float64(len(groups))).JSString())
	}
	topHint := "Review the distilled lesson and keep it in advisory mode until manually approved."
	memoHint := "Review dispatch hindsight evidence before promoting this workflow."
	if len(g.hints) > 0 {
		topHint, memoHint = g.hints[0], g.hints[0]
	}
	memoText := "[hindsight-draft] session=" + showSession + " kind=" + kind + " failure=" + failure + " count=" + countText + " jobs=" + join(g.jobs) + " workItems=" + join(g.refs) + "; hint=" + memoHint + " #hindsight #draft #dispatch"
	drafts := []j.Value{recommendation(object("kind", "observe", "targetType", "sample", "targetId", "draft.memo."+kind+"."+failure, "title", "hindsight memo candidate", "reason", "High-confidence hindsight lesson cluster detected. Review this memo draft before persisting it. "+topHint, "evidence", strings.Join(evidence, " "), "nextCommand", "aios memo add "+q(memoText), "draftAction", object("kind", "memo-add", "text", memoText), "nextArtifact", latest, "priority", 20))}
	actions := facts().Get("actions")
	if target := s(actions.Get("HINDSIGHT_DRAFT_GATE_TARGETS").Get(g.failure)); target != "" {
		exists := false
		for _, rec := range recs {
			exists = exists || (s(rec.Get("kind")) == "fix" && s(rec.Get("targetId")) == target)
		}
		if !exists {
			drafts = append(drafts, recommendation(object("kind", "observe", "targetType", "gate", "targetId", "draft.gate."+kind+"."+failure, "title", "hindsight gate candidate", "reason", "Hindsight evidence is stable enough to draft "+target+"; keep manual review in the loop before enforcing it.", "evidence", strings.Join(append(append([]string{}, evidence...), "candidate="+target), " "), "nextCommand", facts().Get("commands").Get("qualityFix"), "draftAction", object("kind", "quality-gate", "mode", "pre-pr", "candidateTargetId", target), "nextArtifact", latest, "priority", 15)))
		}
	}
	if candidate := actions.Get("HINDSIGHT_DRAFT_SKILL_PATCH_CANDIDATES").Get(g.failure); candidate.Kind == j.Object {
		target := "draft.skill." + kind + "." + failure
		skill, scope, patchHint := s(candidate.Get("skillId")), s(candidate.Get("scope")), s(candidate.Get("patchHint"))
		if skill == "" {
			skill = "unknown-skill"
		}
		if scope == "" {
			scope = "general"
		}
		if patchHint == "" {
			patchHint = "Review hindsight cluster and produce a manual skill patch proposal."
		}
		skillMemo := "[skill-candidate] session=" + showSession + " kind=" + kind + " failure=" + failure + " skill=" + skill + " scope=" + scope + " count=" + countText + " jobs=" + join(g.jobs) + " workItems=" + join(g.refs) + "; patchHint=" + patchHint + " #skill-candidate #hindsight #draft"
		var artifactPath any
		if latest != "" {
			artifactPath = latest
		}
		artifact := object("schemaVersion", 1, "kind", "learn-eval.skill-candidate", "sessionId", showSession, "lessonCluster", object("kind", kind, "failureClass", failure, "count", g.count, "jobIds", g.jobs[:min(4, len(g.jobs))], "workItemRefs", g.refs[:min(4, len(g.refs))], "hints", g.hints[:min(4, len(g.hints))]), "candidate", object("skillId", skill, "scope", scope, "patchHint", patchHint), "evidence", object("sourceArtifactPath", artifactPath), "review", object("status", "candidate", "mode", "manual", "sourceDraftTargetId", target))
		if generated := s(first(hindsight.Get("generatedAt"), summary.Get("session").Get("updatedAt"))); generated != "" {
			artifact.Set("generatedAt", j.Str(generated))
		}
		drafts = append(drafts, recommendation(object("kind", "observe", "targetType", "sample", "targetId", target, "title", "hindsight skill patch candidate", "reason", "Hindsight evidence suggests a reusable "+s(candidate.Get("skillId"))+" patch candidate; keep manual review before editing skill docs.", "evidence", strings.Join(append(append([]string{}, evidence...), "skill="+s(candidate.Get("skillId")), "scope="+s(candidate.Get("scope"))), " "), "nextCommand", "aios memo add "+q(skillMemo), "draftAction", object("kind", "skill-candidate", "skillId", candidate.Get("skillId"), "scope", candidate.Get("scope"), "patchHint", candidate.Get("patchHint"), "failureClass", g.failure, "lessonKind", g.kind, "artifactDraft", artifact, "text", skillMemo), "nextArtifact", latest, "priority", 14)))
	}
	return drafts
}
