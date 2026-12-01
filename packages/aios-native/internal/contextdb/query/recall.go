package query

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

type accumulator struct {
	eventHits, checkpointHits                            int
	eventRank, eventText, checkpointRank, checkpointText float64
}

func round(n float64, digits int) float64 {
	if !value.Finite(n) {
		return 0
	}
	scale := math.Pow10(digits)
	return math.Round(n*scale) / scale
}
func clip(text any, limit int) value.Text {
	t := value.Inline(text)
	if len(t) <= limit {
		return t
	}
	return value.Concat(t.Slice(0, max(24, limit)).TrimEnd(), "…")
}
func recallMetas(ctx context.Context, s *store.Store, input R, l *value.Language) []R {
	entries, _ := os.ReadDir(filepath.Join(s.Root, "sessions"))
	out := []R{}
	for _, entry := range entries {
		if ctx.Err() != nil {
			break
		}
		if !entry.IsDir() || value.Truth(input["sessionId"]) && entry.Name() != stringField(input, "sessionId") || value.Truth(input["excludeSessionId"]) && entry.Name() == stringField(input, "excludeSessionId") {
			continue
		}
		meta, err := store.ReadJSON(filepath.Join(s.Root, "sessions", entry.Name(), "meta.json"))
		if err != nil {
			continue
		}
		if value.Truth(input["project"]) && meta["project"] != input["project"] {
			continue
		}
		out = append(out, meta)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return l.Compare(value.String(value.Field(out[j], "updatedAt")), value.String(value.Field(out[i], "updatedAt"))) < 0
	})
	return out
}
func RecallSessions(ctx context.Context, s *store.Store, input R) (R, error) {
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	l, err := value.NewLanguage(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer l.Close()
	metas := recallMetas(ctx, s, input, l)
	results := []R{}
	if len(metas) == 0 {
		return R{"results": results}, ctx.Err()
	}
	query := queryText(input)
	limit, highlights := value.Limit(input, "limit", 3, 20), value.Limit(input, "highlightLimit", 3, 8)
	tokens := l.Tokens(query)
	hasQuery := len(tokens) > 0
	byID := map[string]bool{}
	for _, m := range metas {
		byID[value.String(m["sessionId"])] = true
	}
	acc := map[string]*accumulator{}
	eventHits, checkpointHits := map[string][]R{}, map[string][]R{}
	if hasQuery {
		cap := min(500, max(limit*40, 120))
		for _, isCheckpoint := range []bool{false, true} {
			out, e := search(ctx, s, R{"query": query, "project": input["project"], "limit": cap}, isCheckpoint)
			if e != nil {
				return nil, e
			}
			for i, hit := range records(out["results"]) {
				id := value.String(hit["sessionId"])
				if !byID[id] {
					continue
				}
				a := acc[id]
				if a == nil {
					a = &accumulator{}
					acc[id] = a
				}
				rank := 1 / float64(i+1)
				if isCheckpoint {
					if len(checkpointHits[id]) < highlights*4 {
						checkpointHits[id] = append(checkpointHits[id], hit)
					}
					a.checkpointHits++
					a.checkpointRank += rank * 0.65
					a.checkpointText += l.Score(tokens, value.String(hit["status"])+" "+value.String(hit["summary"])+" "+value.Join(hit["nextActions"], " ")+" "+value.Join(hit["artifacts"], " ")) * 0.55
				} else {
					if len(eventHits[id]) < highlights*4 {
						eventHits[id] = append(eventHits[id], hit)
					}
					a.eventHits++
					a.eventRank += rank * 0.55
					a.eventText += l.Score(tokens, value.String(hit["kind"])+" "+value.String(hit["text"])+" "+value.Join(hit["refs"], " ")) * 0.45
				}
			}
		}
	}
	candidates := []R{}
	for _, m := range metas {
		if !hasQuery || acc[value.String(m["sessionId"])] != nil {
			candidates = append(candidates, m)
		}
	}
	candidateCap := max(limit, 10)
	if hasQuery {
		candidateCap = max(limit*6, 30)
	}
	candidates = value.Take(candidates, candidateCap)
	for _, m := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := value.String(m["sessionId"])
		paths := s.SessionPaths(id)
		checkpoint, e := readLast(paths.Checkpoints)
		if e != nil {
			return nil, e
		}
		event, e := readLast(paths.Events)
		if e != nil {
			return nil, e
		}
		h := []R{}
		for _, cp := range value.Take(checkpointHits[id], highlights) {
			h = append(h, highlight(cp, true, round(1/float64(len(h)+1), 4)))
		}
		for i, ev := range value.Take(eventHits[id], max(0, highlights-len(h))) {
			h = append(h, highlight(ev, false, round(1/float64(i+1), 4)))
		}
		if !hasQuery {
			if checkpoint != nil {
				cp := value.Clone(checkpoint)
				cp["checkpointId"] = id + "#C" + value.String(value.Or(cp["seq"], "?"))
				h = append(h, highlight(cp, true, 0))
			} else if event != nil {
				ev := value.Clone(event)
				ev["eventId"] = id + "#" + value.String(value.Or(ev["seq"], "?"))
				h = append(h, highlight(ev, false, 0))
			}
		}
		summary := recallSummary(query, checkpoint, event, h)
		a := acc[id]
		if a == nil {
			a = &accumulator{}
		}
		lexical := a.eventRank + a.eventText + a.checkpointRank + a.checkpointText
		goal, project, recency, age, weight, score := 0.0, 0.0, 0.0, 0.0, 1.0, 0.0
		if hasQuery {
			goal = l.Score(tokens, value.String(value.Field(m, "goal")))
			project = l.Score(tokens, value.String(value.Field(m, "project")))
			if parsed, e := time.Parse(time.RFC3339Nano, value.String(m["updatedAt"])); e == nil && parsed.UnixMilli() > 0 && s.Now().UnixMilli() > 0 {
				age = math.Max(0, float64(s.Now().UnixMilli()-parsed.UnixMilli())/3600000)
				recency = round(math.Exp(-age/72), 4)
				age = round(age, 2)
			}
			weight = 1 + project*0.35
			score = round((lexical+goal*0.35+recency*0.25)*weight, 4)
		}
		row := value.Pick(m, "sessionId", "agent", "project", "goal", "createdAt", "updatedAt")
		row["status"] = m["status"]
		if checkpoint != nil && !value.Nullish(value.Field(checkpoint, "status")) {
			row["status"] = checkpoint["status"]
		}
		row["summary"] = summary.String()
		row["highlights"] = value.Take(h, highlights)
		row["matchScore"] = score
		if hasQuery && input["explainScore"] == true {
			row["scoreExplanation"] = R{"formula": "total=(lexical + goalMatch*0.35 + recencyDecay*0.25) * (1 + projectMatch*0.35)", "lexical": round(lexical, 4), "lexicalEventRank": round(a.eventRank, 4), "lexicalEventText": round(a.eventText, 4), "lexicalCheckpointRank": round(a.checkpointRank, 4), "lexicalCheckpointText": round(a.checkpointText, 4), "goalMatch": round(goal, 4), "projectMatch": round(project, 4), "projectWeight": round(weight, 4), "recencyDecay": recency, "recencyAgeHours": age, "matchedEvents": a.eventHits, "matchedCheckpoints": a.checkpointHits}
		}
		results = append(results, row)
	}
	sort.SliceStable(results, func(i, j int) bool {
		if hasQuery && results[i]["matchScore"] != results[j]["matchScore"] {
			return value.Number(results[i]["matchScore"]) > value.Number(results[j]["matchScore"])
		}
		return l.Compare(value.String(results[j]["updatedAt"]), value.String(results[i]["updatedAt"])) < 0
	})
	if l.Err() != nil {
		return nil, l.Err()
	}
	return R{"results": value.Take(results, limit)}, ctx.Err()
}
func highlight(row R, checkpoint bool, score float64) R {
	kind, id, label, text, refs := "event", row["eventId"], value.String(value.Field(row, "role"))+"/"+value.String(value.Field(row, "kind")), row["text"], value.Refs(row["refs"])
	if checkpoint {
		kind = "checkpoint"
		id = row["checkpointId"]
		label = "checkpoint/" + value.String(value.Field(row, "status"))
		text = row["summary"]
		refs = value.Refs(row["artifacts"])
	}
	result := R{"itemType": kind, "id": id, "label": label, "text": clip(text, 180).String(), "refs": refs, "score": score}
	if ts, ok := row["ts"]; ok {
		result["ts"] = ts
	}
	return result
}
func recallSummary(query string, cp, ev R, h []R) value.Text {
	if query != "" {
		for _, kind := range []string{"checkpoint", "event"} {
			for _, item := range h {
				if item["itemType"] == kind && value.Number(item["score"]) > 0 {
					return value.Concat("Matched ", kind, ": ", item["text"])
				}
			}
		}
	}
	prefix := "Latest "
	if query != "" {
		prefix = "No direct query hit; latest "
	}
	if cp != nil {
		return value.Concat(prefix, "checkpoint (", value.String(value.Field(cp, "status")), "): ", clip(cp["summary"], 180))
	}
	if ev != nil {
		return value.Concat(prefix, "event (", value.String(value.Field(ev, "role")), "/", value.String(value.Field(ev, "kind")), "): ", clip(ev["text"], 180))
	}
	return value.Units("No checkpoints or events recorded yet.")
}
