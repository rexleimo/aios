package reporting

import (
	"math"
	"path/filepath"
	"strings"
	"unicode"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// CandidateFilter returns a presentation view. Draft IDs never authorize a skill
// promotion, a memory write, or a workflow transition.
func CandidateFilter(state p.Value, draft string) p.Value {
	draft = strings.TrimSpace(draft)
	if draft == "" || !object(state) {
		return state
	}
	recent := []p.Value{}
	for _, candidate := range list(state.Get("recentSkillCandidates")) {
		if trim(candidate.Get("sourceDraftTargetId")) == draft {
			recent = append(recent, candidate)
		}
	}
	latest := p.Null()
	if len(recent) > 0 {
		latest = recent[0]
	} else if v := state.Get("latestSkillCandidate"); object(v) && trim(v.Get("sourceDraftTargetId")) == draft {
		latest = v
	}
	out := p.Obj()
	for _, key := range state.Keys() {
		out.Set(key, state.Get(key))
	}
	out.Set("recentSkillCandidates", p.Arr(recent...))
	out.Set("latestSkillCandidate", latest)
	return out
}

func CandidateItems(state, options p.Value) []p.Value {
	state = CandidateFilter(state, trim(options.Get("draftId")))
	items := list(state.Get("recentSkillCandidates"))
	if len(items) == 0 {
		if latest := state.Get("latestSkillCandidate"); object(latest) {
			items = []p.Value{latest}
		}
	}
	limit := 6.0
	if value := options.Get("limit"); finite(value) {
		limit = math.Max(1, math.Floor(value.Num))
	}
	return items[:int(math.Min(float64(len(items)), limit))]
}

func candidateClip(value p.Value, maximum int, suffix string) string {
	runes := []rune{}
	space := false
	for _, r := range []rune(p.Coalesce(value, p.Str("")).String()) {
		if unicode.IsSpace(r) {
			if len(runes) > 0 {
				space = true
			}
			continue
		}
		if space {
			runes = append(runes, ' ')
			space = false
		}
		runes = append(runes, r)
	}
	if len(runes) <= maximum {
		return string(runes)
	}
	return string(runes[:maximum]) + suffix
}

func candidateText(value p.Value, fallback string) string {
	if text := trim(value); text != "" {
		return text
	}
	return fallback
}

func CandidateDetails(state, options p.Value) string {
	lines := []string{"", "Skill Candidates:"}
	if options.Get("standalone").Truthy() {
		lines = lines[1:]
	}
	items := CandidateItems(state, options)
	if len(items) == 0 {
		return strings.Join(append(lines, "- (none)"), "\n")
	}
	for _, candidate := range items {
		bits := []string{"skill=" + candidateText(candidate.Get("skillId"), "unknown-skill"), "scope=" + candidateText(candidate.Get("scope"), "general"), "failure=" + candidateText(candidate.Get("failureClass"), "unknown")}
		if count := integer(candidate.Get("lessonCount"), 0); count != "0" {
			bits = append(bits, "lessons="+count)
		}
		bits = append(bits, "review="+candidateText(candidate.Get("reviewMode"), "manual")+"/"+candidateText(candidate.Get("reviewStatus"), "candidate"))
		for _, entry := range []struct{ key, label string }{{"sourceDraftTargetId", "draft"}, {"artifactPath", "artifact"}} {
			if value := trim(candidate.Get(entry.key)); value != "" {
				bits = append(bits, entry.label+"="+value)
			}
		}
		if hint := candidateClip(candidate.Get("patchHint"), 120, "…"); hint != "" {
			bits = append(bits, "hint=\""+hint+"\"")
		}
		lines = append(lines, "- "+strings.Join(bits, " "))
	}
	return strings.Join(lines, "\n")
}

func CandidateArtifact(root, absolute string, artifact p.Value) (p.Value, error) {
	relative, err := filepath.Rel(root, absolute)
	if err != nil {
		relative = absolute
	}
	if relative == "." {
		relative = ""
	}
	valid := object(artifact)
	source := artifact
	if !valid {
		source = p.Null()
	}
	kind := trim(source.Get("kind"))
	parseError := ""
	if !valid {
		parseError = "invalid-json"
	} else if kind != "" && kind != "learn-eval.skill-candidate" {
		parseError = "kind-mismatch"
	}
	candidate, cluster, evidence, review := source.Get("candidate"), source.Get("lessonCluster"), source.Get("evidence"), source.Get("review")
	out := p.Obj(
		p.Field("artifactPath", p.Str(filepath.ToSlash(relative))),
		p.Field("persistedAt", p.Str(trim(source.Get("persistedAt")))),
		p.Field("generatedAt", p.Str(trim(source.Get("generatedAt")))),
		p.Field("kind", p.Str(kind)),
		p.Field("skillId", p.Str(trim(candidate.Get("skillId")))),
		p.Field("scope", p.Str(trim(candidate.Get("scope")))),
		p.Field("failureClass", p.Str(trim(cluster.Get("failureClass")))),
		p.Field("lessonKind", p.Str(trim(cluster.Get("kind")))),
	)
	count := 0.0
	if value := cluster.Get("count"); finite(value) {
		count = math.Max(0, math.Floor(value.Num))
	}
	out.Set("lessonCount", p.Num(count))
	out.Set("patchHint", p.Str(candidateClip(candidate.Get("patchHint"), 200, "...")))
	for _, entry := range []struct {
		key   string
		value p.Value
	}{
		{"sourceArtifactPath", evidence.Get("sourceArtifactPath")},
		{"sourceDraftTargetId", review.Get("sourceDraftTargetId")},
		{"reviewStatus", review.Get("status")},
		{"reviewMode", review.Get("mode")},
	} {
		out.Set(entry.key, p.Str(trim(entry.value)))
	}
	out.Set("raw", source)
	out.Set("parseError", p.Str(parseError))
	return out, nil
}
