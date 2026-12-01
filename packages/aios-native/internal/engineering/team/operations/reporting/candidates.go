package reporting

import (
	"math"
	"path/filepath"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// CandidateFilter returns a presentation view. Draft IDs never authorize a skill
// promotion, a memory write, or a workflow transition.
func CandidateFilter(state j.Value, draft string) j.Value {
	draft = text16.TrimSpace(draft)
	if draft == "" || !object(state) {
		return state
	}
	recent := []j.Value{}
	for _, candidate := range list(state.Get("recentSkillCandidates")) {
		if trim(candidate.Get("sourceDraftTargetId")) == draft {
			recent = append(recent, candidate)
		}
	}
	latest := j.Value{Kind: j.Null}
	if len(recent) > 0 {
		latest = recent[0]
	} else if v := state.Get("latestSkillCandidate"); object(v) && trim(v.Get("sourceDraftTargetId")) == draft {
		latest = v
	}
	out := j.Obj()
	for _, key := range state.Keys() {
		out.Set(key, state.Get(key))
	}
	out.Set("recentSkillCandidates", j.Arr(recent...))
	out.Set("latestSkillCandidate", latest)
	return out
}
func CandidateItems(state, options j.Value) []j.Value {
	state = CandidateFilter(state, trim(options.Get("draftId")))
	items := list(state.Get("recentSkillCandidates"))
	if len(items) == 0 {
		if latest := state.Get("latestSkillCandidate"); object(latest) {
			items = []j.Value{latest}
		}
	}
	limit := 6.0
	if value := options.Get("limit"); finite(value) {
		limit = math.Max(1, math.Floor(value.Num))
	}
	return items[:int(math.Min(float64(len(items)), limit))]
}
func candidateClip(value j.Value, maximum int, suffix string) string {
	units := []uint16{}
	space := false
	for _, unit := range text16.Units(j.Coalesce(value, j.Str("")).JSString()) {
		if text16.IsSpace(rune(unit)) {
			if len(units) > 0 {
				space = true
			}
			continue
		}
		if space {
			units = append(units, ' ')
			space = false
		}
		units = append(units, unit)
	}
	if len(units) <= maximum {
		return text16.FromUnits(units)
	}
	return text16.FromUnits(units[:maximum]) + suffix
}
func candidateText(value j.Value, fallback string) string {
	if text := trim(value); text != "" {
		return text
	}
	return fallback
}

func CandidateDetails(state, options j.Value) string {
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

func CandidateArtifact(root, absolute string, artifact j.Value) (j.Value, error) {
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
		source = j.Value{Kind: j.Null}
	}
	kind := trim(source.Get("kind"))
	parseError := ""
	if !valid {
		parseError = "invalid-json"
	} else if kind != "" && kind != "learn-eval.skill-candidate" {
		parseError = "kind-mismatch"
	}
	candidate, cluster, evidence, review := source.Get("candidate"), source.Get("lessonCluster"), source.Get("evidence"), source.Get("review")
	out := j.Obj(j.Field("artifactPath", j.Str(filepath.ToSlash(relative))), j.Field("persistedAt", j.Str(trim(source.Get("persistedAt")))), j.Field("generatedAt", j.Str(trim(source.Get("generatedAt")))), j.Field("kind", j.Str(kind)), j.Field("skillId", j.Str(trim(candidate.Get("skillId")))), j.Field("scope", j.Str(trim(candidate.Get("scope")))), j.Field("failureClass", j.Str(trim(cluster.Get("failureClass")))), j.Field("lessonKind", j.Str(trim(cluster.Get("kind")))))
	count := 0.0
	if value := cluster.Get("count"); finite(value) {
		count = math.Max(0, math.Floor(value.Num))
	}
	out.Set("lessonCount", j.Num(count))
	out.Set("patchHint", j.Str(candidateClip(candidate.Get("patchHint"), 200, "...")))
	for _, entry := range []struct {
		key   string
		value j.Value
	}{{"sourceArtifactPath", evidence.Get("sourceArtifactPath")}, {"sourceDraftTargetId", review.Get("sourceDraftTargetId")}, {"reviewStatus", review.Get("status")}, {"reviewMode", review.Get("mode")}} {
		out.Set(entry.key, j.Str(trim(entry.value)))
	}
	out.Set("raw", source)
	out.Set("parseError", j.Str(parseError))
	return out, nil
}
