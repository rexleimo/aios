package recall

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	memindex "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/index"
)

// DefaultTrustResultWeight is the gated candidate weight for tool_result rows.
const DefaultTrustResultWeight = 0.85

func (x *searcher) trustResultWeight(explicit *float64) float64 {
	if explicit != nil && !math.IsNaN(*explicit) && *explicit > 0 {
		return *explicit
	}
	raw := trim(x.s.LookupEnv("AIOS_TRUST_RESULT_WEIGHT"))
	if raw == "" {
		return x.gatedTrustWeight()
	}
	if value, err := strconv.ParseFloat(raw, 64); err == nil && !math.IsNaN(value) && value > 0 {
		return value
	}
	return 1
}

func (x *searcher) gatedTrustWeight() float64 {
	raw := strings.ToLower(trim(x.s.LookupEnv("AIOS_TRUST_RESULT_WEIGHT_DEFAULT")))
	if raw == "on" || raw == "0.85" || raw == "true" || raw == "1" {
		return DefaultTrustResultWeight
	}
	return 1
}

type scoredEvent struct {
	event store.Event
	score float64
}

type MemoQuery struct {
	Options
	EntityBoost                      *bool
	Feedback                         *FeedbackScores
	Embedder                         Embedder
	EmbeddingCandidates              *float64
	Reranker                         Reranker
	MaxCharsPerMemory, MaxTotalChars *float64
	TrustResultWeight                *float64
}

// SearchMemoEvents exposes the canonical memo-only filtering/ranking surface.
// Search additionally applies unified-source weights, excerpts and pinned rows.
func SearchMemoEvents(ctx context.Context, s *store.Store, options Options) ([]store.Event, error) {
	return SearchMemoSelected(ctx, s, "", MemoQuery{Options: options})
}

func SearchMemoSelected(ctx context.Context, s *store.Store, storage string, query MemoQuery) ([]store.Event, error) {
	options := query.Options
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	x := &searcher{ctx: ctx, s: s, u: u}
	defer x.closeIndex()
	if options.Space == "" {
		options.Space = "default"
	}
	if options.Limit <= 0 {
		options.Limit = 20
	}
	if storage == "" {
		storage, err = s.ActiveStorage()
	} else {
		storage, err = store.NormalizeStorage(storage)
	}
	if err != nil {
		return nil, err
	}
	query.Options = options
	rows, err := x.memoRowsQuery(storage, query, options.Limit)
	if err != nil {
		return nil, err
	}
	if err := u.Err(); err != nil {
		return nil, err
	}
	if x.err != nil {
		return nil, x.err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	output := make([]store.Event, len(rows))
	for i, row := range rows {
		output[i] = row.event
		output[i]["matchScore"] = row.score
	}
	return x.applyBudget(output, query), nil
}

// ListMemoEvents returns the canonical newest-first view without search scores
// or feedback ranking. Explicit storage preserves the CLI's status selection.
func ListMemoEvents(ctx context.Context, s *store.Store, storage string, options Options) ([]store.Event, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if options.Space == "" {
		options.Space = "default"
	}
	if options.Limit <= 0 {
		options.Limit = 20
	}
	u, err := icu.NewWithDirectory(s.LookupEnv("AIOS_ICU_LIBRARY_DIR"))
	if err != nil {
		return nil, err
	}
	defer u.Close()
	x := &searcher{ctx: ctx, s: s, u: u}
	defer x.closeIndex()
	rows, err := x.memoPool(storage, options)
	if err != nil {
		return nil, err
	}
	if err := u.Err(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(rows) > options.Limit {
		rows = rows[:options.Limit]
	}
	return rows, nil
}

func (x *searcher) memoPool(storage string, options Options) ([]store.Event, error) {
	var rows []store.Event
	var err error
	if indexed, ok := x.derivedPool(storage, options); ok {
		rows = indexed
	} else if options.SourceValues {
		var view store.EventView
		view, err = x.s.ReadSourceEvents(x.ctx, store.ReadOptions{Storage: storage, Space: options.Space})
		rows = view.Events
	} else {
		rows, err = x.s.Collect(x.ctx, storage, options.Space)
	}
	if err != nil {
		return nil, err
	}
	archived := map[string]bool{}
	if !options.IncludeArchived {
		archived, err = x.archived()
		if err != nil {
			return nil, err
		}
	}
	pool := []store.Event{}
	for _, row := range rows {
		if !archived[str(row["eventId"])] {
			pool = append(pool, row)
		}
	}
	pool, err = x.visible(pool, options)
	if err != nil {
		return nil, err
	}
	// The canonical ascending stable sort is reversed as a whole, including ties.
	sort.SliceStable(pool, func(i, j int) bool {
		a, b := pool[i], pool[j]
		if c := x.u.Compare(str(a["ts"]), str(b["ts"])); c != 0 {
			return c < 0
		}
		if d := number(a["seq"]) - number(b["seq"]); d != 0 {
			return d < 0
		}
		return x.u.Compare(str(a["eventId"]), str(b["eventId"])) < 0
	})
	for i, j := 0, len(pool)-1; i < j; i, j = i+1, j-1 {
		pool[i], pool[j] = pool[j], pool[i]
	}
	return pool, nil
}

func (x *searcher) memoRows(storage string, options Options, limit int) ([]scoredEvent, error) {
	return x.memoRowsQuery(storage, MemoQuery{Options: options}, limit)
}
func (x *searcher) memoRowsQuery(storage string, queryOptions MemoQuery, limit int) ([]scoredEvent, error) {
	options := queryOptions.Options
	enableEntity := queryOptions.EntityBoost == nil || *queryOptions.EntityBoost
	pool, err := x.memoPool(storage, options)
	if err != nil {
		return nil, err
	}
	matched := []store.Event{}
	for _, row := range pool {
		if err := x.ctx.Err(); err != nil {
			return nil, err
		}
		if x.memoMatchesWithEntity(row, options.Query, enableEntity) {
			matched = append(matched, row)
		}
	}
	if queryOptions.Embedder != nil && trim(options.Query) != "" {
		wanted := 40.0
		if queryOptions.EmbeddingCandidates != nil {
			wanted = math.Floor(*queryOptions.EmbeddingCandidates)
		}
		if math.IsNaN(wanted) || wanted < 0 {
			wanted = 0
		}
		if wanted > 0 {
			ids := map[string]bool{}
			for _, row := range matched {
				ids[str(row["eventId"])] = true
			}
			vector, err := x.embedCached(x.ctx, queryOptions.Embedder, options.Query)
			if err != nil {
				return nil, err
			}
			neighbours := []scoredEvent{}
			for _, row := range pool {
				if ids[str(row["eventId"])] {
					continue
				}
				other, err := x.embedCached(x.ctx, queryOptions.Embedder, str(row["text"]))
				if err != nil {
					return nil, err
				}
				score, err := CosineSource(vector, other)
				if err != nil {
					return nil, err
				}
				if score > 0 {
					neighbours = append(neighbours, scoredEvent{row, score})
				}
			}
			sort.SliceStable(neighbours, func(i, j int) bool {
				if diff := neighbours[j].score - neighbours[i].score; diff != 0 {
					return diff < 0
				}
				return x.u.Compare(str(neighbours[j].event["ts"]), str(neighbours[i].event["ts"])) < 0
			})
			for i, row := range neighbours {
				if float64(i) >= wanted {
					break
				}
				matched = append(matched, row.event)
			}
		}
	}
	tokens := x.tokenize(x.u.Lower(trim(options.Query)))
	// Question scaffolding terms remain in scoring with damped weight so they
	// contribute weak context without drowning content-word matches.
	const stopwordWeight = 0.5
	scoreWeights := make([]float64, len(tokens))
	for i, token := range tokens {
		if memindex.IsQueryStopword(token) {
			scoreWeights[i] = stopwordWeight
		} else {
			scoreWeights[i] = 1
		}
	}
	bm25, entity := x.bm25Weighted(matched, tokens, scoreWeights), make([]float64, len(matched))
	if enableEntity {
		entity = x.entityScores(matched, tokens)
	}
	var feedback FeedbackScores
	if queryOptions.Feedback != nil {
		feedback = *queryOptions.Feedback
	} else {
		feedback = x.feedback()
	}
	if err := x.ctx.Err(); err != nil {
		return nil, err
	}
	scored := make([]scoredEvent, len(matched))
	query := x.u.Lower(trim(options.Query))
	trustWeight := x.trustResultWeight(queryOptions.TrustResultWeight)
	feedbackQuery := FeedbackQuery{Query: options.Query, Tokens: tokens}
	for i, event := range matched {
		score := 0.0
		if query != "" {
			if strings.Contains(x.u.Lower(str(event["text"])), query) {
				score += 2
			}
			if strings.Contains(x.u.Lower(strings.Join(list(event["refs"]), " ")), query) {
				score += 1
			}
			score += bm25[i] * 4
			score += entity[i]
		}
		score = feedback.ApplyScore(score, str(event["eventId"]), feedbackQuery)
		if str(event["trustClass"]) == "tool_result" {
			score *= trustWeight
		}
		scored[i] = scoredEvent{event: event, score: score}
	}
	slices.SortStableFunc(scored, func(a, b scoredEvent) int {
		if x.ctx.Err() != nil {
			return 0
		}
		if diff := b.score - a.score; math.Abs(diff) >= 0.2 {
			if diff < 0 {
				return -1
			}
			return 1
		}
		return x.u.Compare(str(b.event["ts"]), str(a.event["ts"]))
	})
	if trim(options.Query) != "" && len(scored) > 1 {
		reranker := queryOptions.Reranker
		if reranker == nil {
			resolved, err := ResolveRerankerWithEnv(x.s.LookupEnv(RerankerEnv), x.s.LookupEnv)
			if err != nil {
				return nil, err
			}
			reranker = resolved
		}
		if reranker != nil {
			documents := make([]string, len(scored))
			for i, item := range scored {
				documents[i] = str(item.event["text"])
			}
			scores, err := reranker.Rerank(x.ctx, options.Query, documents)
			if err != nil {
				return nil, err
			}
			if len(scores) != len(scored) {
				return nil, fmt.Errorf("reranker returned %d scores for %d documents", len(scores), len(scored))
			}
			for i, score := range scores {
				if math.IsNaN(score) || math.IsInf(score, 0) {
					return nil, fmt.Errorf("reranker returned non-finite score at index %d", i)
				}
				scored[i].score = score
			}
			slices.SortStableFunc(scored, func(a, b scoredEvent) int {
				if x.ctx.Err() != nil {
					return 0
				}
				if a.score > b.score {
					return -1
				}
				if a.score < b.score {
					return 1
				}
				return 0
			})
		}
	}
	if len(scored) > limit {
		scored = scored[:limit]
	}
	surfaced := make([]store.Event, len(scored))
	for i, item := range scored {
		surfaced[i] = item.event
	}
	x.recordAccess(surfaced)
	return scored, nil
}

func (x *searcher) applyBudget(events []store.Event, options MemoQuery) []store.Event {
	finite := func(value *float64) bool { return value != nil && !math.IsInf(*value, 0) && !math.IsNaN(*value) }
	if !finite(options.MaxCharsPerMemory) && !finite(options.MaxTotalChars) {
		return events
	}
	rows := append([]store.Event{}, events...)
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := number(rows[i]["matchScore"]), number(rows[j]["matchScore"])
		if a != b {
			return a > b
		}
		return x.u.Compare(str(rows[j]["ts"]), str(rows[i]["ts"])) < 0
	})
	output, total := []store.Event{}, 0
	for _, row := range rows {
		text := str(row["text"])
		if finite(options.MaxCharsPerMemory) && *options.MaxCharsPerMemory > 0 && float64(utfLength(text)) > *options.MaxCharsPerMemory {
			limit := int(math.Min(float64(utfLength(text)), math.Trunc(*options.MaxCharsPerMemory)))
			text = store.SliceUTF16(text, 0, limit) + "…"
		}
		length := utfLength(text)
		if finite(options.MaxTotalChars) && *options.MaxTotalChars > 0 && float64(total+length) > *options.MaxTotalChars && len(output) > 0 {
			break
		}
		copy := store.Event{}
		for key, value := range row {
			copy[key] = value
		}
		copy["text"] = text
		output = append(output, copy)
		total += length
	}
	return output
}

func ApplyRecallBudget(events []store.Event, perMemory, total *float64) ([]store.Event, error) {
	u, err := newUnicode()
	if err != nil {
		return nil, err
	}
	defer u.Close()
	x := &searcher{u: u}
	result := x.applyBudget(events, MemoQuery{MaxCharsPerMemory: perMemory, MaxTotalChars: total})
	return result, u.Err()
}

func (x *searcher) memory(options Options, limit int) ([]Result, error) {
	storage, err := x.s.ActiveStorage()
	if err != nil {
		return nil, err
	}
	rows, err := x.memoRows(storage, options, limit)
	if err != nil {
		return nil, err
	}
	results := []Result{}
	for _, row := range rows {
		event := row.event
		text, refs, id := str(event["text"]), list(event["refs"]), str(event["eventId"])
		results = append(results, Result{Source: "memory", Kind: "memo", EventID: id, Title: fallback(id, "memo"), Score: x.score(text+" "+strings.Join(refs, " "), options.Query, "memory") + row.score, TS: str(event["ts"]), Refs: refs, Scope: fallback(str(event["scope"]), "project_shared"), Agent: str(event["agent"])}.withText(compact(text)))
	}
	if x.u.Lower(trim(options.Scope)) != "agent_private" {
		pinned, err := x.s.ReadPinned(storage, options.Space)
		if err != nil {
			return nil, err
		}
		if pinned != "" && x.matches(pinned, options.Query) {
			results = append(results, Result{Source: "memory", Kind: "pinned", Title: "pinned:" + options.Space, Score: x.score(pinned, options.Query, "memory") + 1, Scope: "project_shared"}.withText(x.excerpt(pinned, options.Query)))
		}
	}
	x.sort(results)
	return take(results, limit), nil
}
