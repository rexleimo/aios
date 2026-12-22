package recall

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func number(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	default:
		n, _ := strconv.ParseFloat(strings.TrimSpace(str(value)), 64)
		return n
	}
}

func cjk(r rune) bool {
	return r >= 0x3400 && r <= 0x4DBF || r >= 0x4E00 && r <= 0x9FFF || r >= 0xF900 && r <= 0xFAFF || r >= 0x3040 && r <= 0x30FF
}

// TokenizeForMatch preserves the current JS global-regexp lastIndex behavior.
// In particular, successive mixed-script lexical runs may keep one whole run.
func TokenizeForMatch(value string) ([]string, error) {
	u, err := newUnicode()
	if err != nil {
		return nil, err
	}
	defer u.Close()
	x := &searcher{u: u}
	out := x.tokenize(value)
	if x.err != nil {
		return nil, x.err
	}
	return out, u.Err()
}

func (x *searcher) tokenize(value string) []string {
	text := x.u.Lower(value)
	out := []string{}
	seen := map[string]bool{}
	add := func(token string) {
		if !seen[token] {
			seen[token] = true
			out = append(out, token)
		}
	}
	lastIndex := 0
	for _, latin := range lexical(text, true) {
		units := utf16.Encode([]rune(latin))
		found := -1
		for i := lastIndex; i < len(units); i++ {
			if cjk(rune(units[i])) {
				found = i
				break
			}
		}
		if found < 0 {
			lastIndex = 0
			if len(units) >= 2 {
				add(latin)
			}
			continue
		}
		lastIndex = found + 1
		for lastIndex < len(units) && cjk(rune(units[lastIndex])) {
			lastIndex++
		}
	}
	for _, run := range strings.FieldsFunc(text, func(r rune) bool { return !cjk(r) }) {
		words, err := x.u.Words(run)
		if err != nil {
			x.err = err
			return nil
		}
		for _, word := range words {
			word = x.u.Lower(word)
			if utfLength(word) >= 2 {
				add(word)
			}
		}
		chars := []rune(run)
		if len(chars) == 1 {
			add(run)
			continue
		}
		for i := 0; i < len(chars)-1; i++ {
			add(string(chars[i : i+2]))
		}
	}
	return out
}

func (x *searcher) entities(event store.Event) []string {
	out := []string{}
	for _, value := range list(event["entities"]) {
		value = x.u.Lower(trim(value))
		if value != "" && !contains(out, value) {
			out = append(out, value)
		}
	}
	return out
}

func (x *searcher) memoMatches(event store.Event, query string) bool {
	return x.memoMatchesWithEntity(event, query, true)
}
func (x *searcher) memoMatchesWithEntity(event store.Event, query string, entity bool) bool {
	query = x.u.Lower(trim(query))
	if query == "" {
		return true
	}
	parts := append([]string{str(event["text"])}, list(event["refs"])...)
	entityText := ""
	if entity {
		entityText = strings.Join(x.entities(event), " ")
	}
	parts = append(parts, entityText, str(event["eventId"]))
	haystack := x.u.Lower(strings.Join(parts, " "))
	if strings.Contains(haystack, query) {
		return true
	}
	tokens := x.tokenize(query)
	if len(tokens) == 0 {
		return false
	}
	hits := 0
	for _, token := range tokens {
		if strings.Contains(haystack, token) {
			hits++
		}
	}
	threshold := 0.34
	if len(tokens) <= 2 {
		threshold = 1
	} else if len(tokens) <= 6 {
		threshold = 0.5
	}
	return float64(hits)/float64(len(tokens)) >= threshold
}

func (x *searcher) bm25(events []store.Event, tokens []string) []float64 {
	return x.bm25Weighted(events, tokens, nil)
}

func (x *searcher) bm25Weighted(events []store.Event, tokens []string, tokenWeights []float64) []float64 {
	scores := make([]float64, len(events))
	if len(events) == 0 || len(tokens) == 0 {
		return scores
	}
	docs, lengths := make([]string, len(events)), make([]float64, len(events))
	average := 0.0
	for i, event := range events {
		if x.ctx != nil && x.ctx.Err() != nil {
			x.err = x.ctx.Err()
			return scores
		}
		text, refs := x.u.Lower(str(event["text"])), x.u.Lower(strings.Join(list(event["refs"]), " "))
		docs[i] = text + " " + refs
		lengths[i] = float64(utfLength(text) + utfLength(refs))
		average += lengths[i]
	}
	average /= float64(len(events))
	if average == 0 {
		average = 1
	}
	weights := make([]float64, len(tokens))
	maxScore := 0.0
	for i, token := range tokens {
		if x.ctx != nil && x.ctx.Err() != nil {
			x.err = x.ctx.Err()
			return scores
		}
		frequency := 0
		for _, doc := range docs {
			if strings.Contains(doc, token) {
				frequency++
			}
		}
		if frequency == 0 {
			continue
		}
		weights[i] = math.Log(1 + (float64(len(events)-frequency)+0.5)/(float64(frequency)+0.5))
		if tokenWeights != nil && i < len(tokenWeights) && tokenWeights[i] > 0 {
			weights[i] *= tokenWeights[i]
		}
		maxScore += weights[i]
	}
	if maxScore <= 0 {
		return scores
	}
	for i, doc := range docs {
		if x.ctx != nil && x.ctx.Err() != nil {
			x.err = x.ctx.Err()
			return scores
		}
		lengthRatio := lengths[i] / average
		for j, token := range tokens {
			frequency := float64(strings.Count(doc, token))
			if frequency == 0 || weights[j] == 0 {
				continue
			}
			scores[i] += weights[j] * ((frequency * (1.2 + 1)) / (frequency + 1.2*(1-0.75+0.75*lengthRatio)))
		}
		scores[i] /= maxScore
	}
	return scores
}

func (x *searcher) entityScores(events []store.Event, tokens []string) []float64 {
	direct := make([]float64, len(events))
	if len(events) == 0 || len(tokens) == 0 {
		return direct
	}
	entities := make([][]string, len(events))
	indices := map[string][]int{}
	for i, event := range events {
		if x.ctx != nil && x.ctx.Err() != nil {
			x.err = x.ctx.Err()
			return direct
		}
		entities[i] = x.entities(event)
		entityTokens := x.tokenize(strings.Join(entities[i], " "))
		hits := 0
		for _, token := range tokens {
			if contains(entityTokens, token) {
				hits++
			}
		}
		direct[i] = float64(hits) / float64(len(tokens))
		for _, entity := range entities[i] {
			indices[entity] = append(indices[entity], i)
		}
	}
	output := append([]float64{}, direct...)
	for i, list := range entities {
		if direct[i] > 0 {
			continue
		}
		for _, entity := range list {
			for _, other := range indices[entity] {
				if other != i && direct[other]*0.5 > output[i] {
					output[i] = math.Min(direct[other]*0.5, 0.5)
				}
			}
		}
	}
	return output
}

func EventEntityList(event store.Event) ([]string, error) {
	u, err := newUnicode()
	if err != nil {
		return nil, err
	}
	defer u.Close()
	x := &searcher{u: u}
	return x.entities(event), u.Err()
}

func ScoreEventsWithEntity(events []store.Event, queryTokens []any) ([]float64, error) {
	u, err := newUnicode()
	if err != nil {
		return nil, err
	}
	defer u.Close()
	tokens := []string{}
	for _, raw := range queryTokens {
		token := ""
		if truthy(raw) {
			token = u.Lower(str(raw))
		}
		if token != "" && !contains(tokens, token) {
			tokens = append(tokens, token)
		}
	}
	x := &searcher{u: u}
	scores := x.entityScores(events, tokens)
	if x.err != nil {
		return nil, x.err
	}
	return scores, u.Err()
}
