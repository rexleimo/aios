package packet

import (
	"math"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type R = value.R

func turn(raw any) R {
	r := value.Object(raw)
	out := R{}
	for _, key := range []string{"turnId", "parentTurnId", "environment"} {
		if s, ok := r[key].(string); ok {
			if s = value.TrimString(s); s != "" {
				out[key] = s
			}
		}
	}
	for key, allowed := range map[string]string{"turnType": "main side system-maintenance verification", "outcome": "success correction retry-needed ambiguous unknown", "hindsightStatus": "pending evaluated na failed"} {
		if s, ok := r[key].(string); ok {
			s = strings.ToLower(value.TrimString(s))
			for _, a := range strings.Fields(allowed) {
				if s == a {
					out[key] = s
				}
			}
		}
	}
	for _, key := range []string{"workItemRefs", "nextStateRefs"} {
		refs := value.Refs(value.List(r[key]))
		if len(refs) > 0 {
			out[key] = refs
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
func signature(event R) string {
	t := turn(event["turn"])
	serialized := ""
	if t != nil {
		normalized := R{}
		for _, key := range []string{"turnId", "parentTurnId", "turnType", "environment", "hindsightStatus", "outcome"} {
			normalized[key] = value.Or(t[key], "")
		}
		for _, key := range []string{"workItemRefs", "nextStateRefs"} {
			normalized[key] = value.Or(t[key], []string{})
		}
		raw, _ := text16.Marshal(normalized)
		serialized = string(raw)
	}
	return value.String(value.Field(event, "role")) + "|" + value.String(value.Field(event, "kind")) + "|" + value.Inline(event["text"]).String() + "|" + strings.Join(value.Refs(event["refs"]), ",") + "|" + serialized
}
func orderedFilters(raw any) []string {
	out := []string{}
	for _, item := range value.List(raw) {
		if s, ok := item.(string); ok {
			if s = value.TrimString(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return value.Unique(out)
}
func contains(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}
func selectEvents(events []R, input, meta, checkpoint R, l *value.Language) ([]R, []R, []string, []string) {
	kinds, refs := orderedFilters(input["kinds"]), value.Refs(input["refs"])
	filtered := []R{}
	for _, event := range events {
		if len(kinds) > 0 && !contains(kinds, value.String(event["kind"])) {
			continue
		}
		if len(refs) > 0 {
			hit := false
			for _, ref := range value.Refs(event["refs"]) {
				hit = hit || contains(refs, ref)
			}
			if !hit {
				continue
			}
		}
		filtered = append(filtered, event)
	}
	if input["dedupeEvents"] != false {
		seen := map[string]bool{}
		deduped := []R{}
		for i := len(filtered) - 1; i >= 0; i-- {
			key := signature(filtered[i])
			if !seen[key] {
				seen[key] = true
				deduped = append(deduped, filtered[i])
			}
		}
		for i, j := 0, len(deduped)-1; i < j; i, j = i+1, j-1 {
			deduped[i], deduped[j] = deduped[j], deduped[i]
		}
		filtered = deduped
	}
	selected := filtered
	cap := 30.0
	if !value.Nullish(value.Field(input, "eventLimit")) {
		cap = value.Number(input["eventLimit"])
	}
	if cap > 0 && value.Finite(cap) {
		if input["recallStrategy"] == "tail" {
			offset := max(0, int(float64(len(filtered))-cap))
			selected = filtered[offset:]
		} else {
			window := math.Max(cap*6, 50)
			offset := max(0, int(float64(len(filtered))-window))
			pool := filtered[offset:]
			recent := min(len(pool), max(2, int(math.Floor(cap/2))))
			indexes := map[int]bool{}
			for i := len(pool) - recent; i < len(pool); i++ {
				indexes[i] = true
			}
			recallQuery := value.String(value.Coalesce(meta["goal"], "")) + " " + value.String(value.Coalesce(checkpoint["summary"], "")) + " " + value.Join(checkpoint["nextActions"], " ") + " " + value.String(value.Coalesce(value.Object(checkpoint["telemetry"])["failureCategory"], ""))
			tokens := l.Tokens(recallQuery)
			type candidate struct {
				index int
				score float64
			}
			ranked := []candidate{}
			for i, event := range pool {
				body := value.String(value.Field(event, "role")) + " " + value.String(value.Field(event, "kind")) + " " + value.Inline(event["text"]).String() + " " + strings.Join(value.Refs(event["refs"]), " ")
				ranked = append(ranked, candidate{i, l.Score(tokens, body)})
			}
			sort.SliceStable(ranked, func(i, j int) bool {
				if ranked[i].score != ranked[j].score {
					return ranked[i].score > ranked[j].score
				}
				return ranked[i].index > ranked[j].index
			})
			for _, c := range ranked {
				if float64(len(indexes)) >= cap {
					break
				}
				indexes[c.index] = true
			}
			selected = []R{}
			for i, event := range pool {
				if indexes[i] {
					selected = append(selected, event)
				}
			}
		}
	}
	return selected, filtered, kinds, refs
}
