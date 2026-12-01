package query

import (
	"context"
	"sort"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

type R = contextdb.Record

func queryText(input R) string { s, _ := input["query"].(string); return value.TrimString(s) }
func trimmed(v any) []string {
	out := []string{}
	for _, s := range value.Strings(v) {
		if s = value.TrimString(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
func search(ctx context.Context, s *store.Store, input R, checkpoint bool) (R, error) {
	if _, err := s.Ensure(ctx); err != nil {
		return nil, err
	}
	limit := value.LimitNumber(input, "limit", 20, 0)
	text := queryText(input)
	semantic := input["semantic"] == true && text != ""
	candidates := limit
	if semantic {
		candidates = max(limit*10, 100)
	}
	opts := contextdb.SearchOptions{Project: stringField(input, "project"), SessionID: stringField(input, "sessionId"), Query: text, Limit: candidates}
	if checkpoint {
		opts.Statuses = trimmed(input["statuses"])
	} else {
		opts.Role = stringField(input, "role")
		opts.Kinds = trimmed(input["kinds"])
		opts.Refs = value.Refs(input["refs"])
	}
	read := func() ([]R, error) {
		var rows []R
		err := s.WithSidecarRead(ctx, func(index contextdb.Index) error {
			var err error
			if checkpoint {
				rows, err = index.SearchCheckpoints(ctx, opts)
			} else {
				rows, err = index.SearchEvents(ctx, opts)
			}
			return err
		})
		if rows == nil {
			rows = []R{}
		}
		return rows, err
	}
	rows, err := read()
	if err != nil {
		return nil, err
	}
	selected := value.TakeNumber(rows, limit)
	provider := strings.ToLower(s.LookupEnv("CONTEXTDB_SEMANTIC_PROVIDER"))
	enabled := s.LookupEnv("CONTEXTDB_SEMANTIC") == "1" && (provider == "" || provider == "token")
	var language *value.Language
	if semantic && enabled || input["explain"] == true {
		language, err = value.NewLanguage(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
		if err != nil {
			return nil, err
		}
		defer language.Close()
	}
	if semantic {
		if enabled && len(rows) > 0 {
			tokens := language.Tokens(text)
			type scored struct {
				row   R
				score float64
			}
			ranked := make([]scored, len(rows))
			for i, row := range rows {
				body := value.String(value.Field(row, "kind")) + " " + value.String(value.Field(row, "text"))
				if checkpoint {
					body = value.String(value.Field(row, "status")) + " " + value.String(value.Field(row, "summary")) + " " + value.Join(row["nextActions"], " ") + " " + value.Join(row["artifacts"], " ")
				}
				ranked[i] = scored{row, language.Score(tokens, body)}
			}
			sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
			selected = []R{}
			for _, item := range value.TakeNumber(ranked, limit) {
				selected = append(selected, item.row)
			}
		} else {
			opts.Limit = limit
			selected, err = read()
			if err != nil {
				return nil, err
			}
		}
	}
	results := []R{}
	for _, row := range selected {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		keys := []string{"eventId", "sessionId", "seq", "ts", "tsEpoch", "project", "agent", "role", "kind", "text", "refs", "textHash", "signatureHash"}
		if checkpoint {
			keys = []string{"checkpointId", "sessionId", "seq", "ts", "tsEpoch", "project", "agent", "status", "summary", "nextActions", "artifacts", "telemetry"}
		}
		item := value.Pick(row, keys...)
		if input["explain"] == true {
			body := value.String(value.Field(row, "kind")) + " " + value.String(value.Field(row, "text")) + " " + value.Join(row["refs"], " ")
			if checkpoint {
				body = value.String(value.Field(row, "status")) + " " + value.String(value.Field(row, "summary")) + " " + value.Join(row["nextActions"], " ") + " " + value.Join(row["artifacts"], " ") + " " + value.String(value.Or(value.Object(row["telemetry"])["failureCategory"], ""))
			}
			item["explain"] = explain(language, text, body, semantic)
		}
		results = append(results, item)
	}
	if language != nil && language.Err() != nil {
		return nil, language.Err()
	}
	return R{"results": results}, nil
}
func stringField(r R, key string) string { s, _ := r[key].(string); return s }
func explain(l *value.Language, query, text string, semantic bool) R {
	tokens := l.Tokens(query)
	other := l.Tokens(text)
	seen := map[string]bool{}
	for _, t := range other {
		seen[t] = true
	}
	matched := []string{}
	for _, t := range tokens {
		if seen[t] {
			matched = append(matched, t)
		}
	}
	score := 0.0
	if len(tokens) > 0 {
		score = float64(len(matched)) / float64(len(tokens))
	}
	mode, sem := "lexical", 0
	if semantic {
		mode = "semantic"
		sem = 1
	}
	return R{"retrievalMode": mode, "queryTokens": tokens, "matchedTokens": matched, "scoreParts": R{"textMatch": score, "semantic": sem, "recency": 0}, "suppressionReasons": []string{}}
}
func SearchEvents(ctx context.Context, s *store.Store, input R) (R, error) {
	return search(ctx, s, input, false)
}
func SearchCheckpoints(ctx context.Context, s *store.Store, input R) (R, error) {
	return search(ctx, s, input, true)
}
func records(v any) []R {
	if rows, ok := v.([]R); ok {
		return rows
	}
	out := []R{}
	for _, raw := range value.List(v) {
		if row := value.Object(raw); row != nil {
			out = append(out, row)
		}
	}
	return out
}
func SearchMemory(ctx context.Context, s *store.Store, input R) (R, error) {
	scope := value.Field(input, "scope")
	if value.Nullish(scope) {
		scope = "all"
	}
	limit := value.LimitNumber(input, "limit", 20, 0)
	results := []R{}
	for _, kind := range []string{"events", "checkpoints"} {
		if scope != "all" && scope != kind {
			continue
		}
		options := value.Clone(input)
		options["limit"] = limit
		if scope == "all" {
			options["limit"] = max(limit*2, 50)
		}
		out, err := search(ctx, s, options, kind == "checkpoints")
		if err != nil {
			return nil, err
		}
		for _, row := range records(out["results"]) {
			row = value.Clone(row)
			row["itemType"] = "event"
			if kind == "checkpoints" {
				row["itemType"] = "checkpoint"
			}
			results = append(results, row)
		}
	}
	sort.SliceStable(results, func(i, j int) bool { return value.Number(results[i]["tsEpoch"]) > value.Number(results[j]["tsEpoch"]) })
	return R{"results": value.TakeNumber(results, limit)}, nil
}
