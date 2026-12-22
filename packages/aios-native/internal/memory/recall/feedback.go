package recall

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	case int64:
		return x != 0
	default:
		return true
	}
}

func jsNumber(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case bool:
		if x {
			return 1
		}
		return 0
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		s := trim(x)
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	default:
		return math.NaN()
	}
}

func rootLower(s string) string { return cases.Lower(language.Und).String(s) }

const RecallFeedbackFile = "memory-recall-feedback.jsonl"

type Feedback struct {
	Impressions int `json:"impressions"`
	Useful      int `json:"useful"`
	rows        []feedbackRow
}

type feedbackRow struct {
	EventID   string
	Signal    string
	SessionID string
	Query     string
	QueryHash string
	Tokens    []string
}
type FeedbackEntry struct {
	Key   any
	Value Feedback
}
type FeedbackScores []FeedbackEntry

func sameKey(left, right any) bool {
	if reflect.TypeOf(left) != reflect.TypeOf(right) {
		return false
	}
	if left == nil {
		return right == nil
	}
	if a, ok := left.(float64); ok {
		b := right.(float64)
		return a == b || math.IsNaN(a) && math.IsNaN(b)
	}
	typ := reflect.TypeOf(left)
	if typ.Comparable() {
		return left == right
	}
	return false
}
func (scores FeedbackScores) Get(key any) Feedback {
	for _, entry := range scores {
		if sameKey(entry.Key, key) {
			return entry.Value
		}
	}
	return Feedback{}
}
func (scores *FeedbackScores) set(key any, value Feedback) {
	for i := range *scores {
		if sameKey((*scores)[i].Key, key) {
			(*scores)[i].Value = value
			return
		}
	}
	*scores = append(*scores, FeedbackEntry{key, value})
}
func FeedbackPath(s *store.Store) string {
	return filepath.Join((&searcher{s: s}).contextRoot(), "telemetry", RecallFeedbackFile)
}

type FeedbackInput struct {
	EventIDs                any
	Query, SessionID, Agent any
	Signal                  string
}
type FeedbackResult struct {
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	Recorded int    `json:"recorded"`
	Signal   string `json:"signal,omitempty"`
}

func RecordFeedback(ctx context.Context, s *store.Store, input FeedbackInput) FeedbackResult {
	if s == nil || (input.Signal != "impression" && input.Signal != "useful") {
		return FeedbackResult{Status: "skipped", Reason: "missing-root-or-signal"}
	}
	ids, seen := []string{}, map[string]bool{}
	var list []any
	switch x := input.EventIDs.(type) {
	case []any:
		list = x
	case []string:
		for _, id := range x {
			list = append(list, id)
		}
	default:
		list = []any{input.EventIDs}
	}
	for _, id := range list {
		if !truthy(id) {
			continue
		}
		value := trim(str(id))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		ids = append(ids, value)
		if len(ids) == 32 {
			break
		}
	}
	if len(ids) == 0 {
		return FeedbackResult{Status: "skipped", Reason: "no-event-ids"}
	}
	clip := func(value any, n int, lower bool) string {
		if !truthy(value) {
			return ""
		}
		text := str(value)
		if lower {
			text = rootLower(text)
		}
		return store.SliceUTF16(text, 0, n)
	}
	at := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	queryText := clip(input.Query, 300, false)
	queryTokens := FeedbackTokens(queryText)
	queryHash := FeedbackQueryHash(queryText)
	var rows strings.Builder
	for _, id := range ids {
		data, err := json.Marshal(struct {
			SchemaVersion int      `json:"schemaVersion"`
			Kind          string   `json:"kind"`
			At            string   `json:"at"`
			Signal        string   `json:"signal"`
			Query         string   `json:"query"`
			QueryHash     string   `json:"queryHash"`
			QueryTokens   []string `json:"queryTokens"`
			SessionID     string   `json:"sessionId"`
			Agent         string   `json:"agent"`
			EventID       string   `json:"eventId"`
		}{2, "aios.memory-recall-feedback", at, input.Signal, queryText, queryHash, queryTokens, clip(input.SessionID, 120, false), clip(input.Agent, 60, true), id})
		if err != nil {
			return FeedbackResult{Status: "error", Reason: "write-failed"}
		}
		rows.Write(data)
		rows.WriteByte('\n')
	}
	if ctx.Err() != nil || files.AppendText(FeedbackPath(s), rows.String()) != nil {
		return FeedbackResult{Status: "error", Reason: "write-failed"}
	}
	return FeedbackResult{Status: "recorded", Recorded: len(ids), Signal: input.Signal}
}
func ReadFeedbackScores(ctx context.Context, s *store.Store) FeedbackScores {
	scores := FeedbackScores{}
	if s == nil {
		return scores
	}
	rows, err := files.DefaultReader.ReadJSONL(ctx, FeedbackPath(s), true)
	if err != nil {
		return scores
	}
	for _, raw := range rows.Events {
		row := store.Fields(raw)
		if row["kind"] != "aios.memory-recall-feedback" {
			continue
		}
		eventID := firstText(row["eventId"], row["event_id"])
		if eventID == "" {
			continue
		}
		signal := textValue(row["signal"])
		detail := feedbackRow{
			EventID:   eventID,
			Signal:    signal,
			SessionID: firstText(row["sessionId"], row["session_id"]),
			Query:     textValue(row["query"]),
			QueryHash: firstText(row["queryHash"], row["query_hash"]),
			Tokens:    feedbackTokenList(row["queryTokens"], row["query_tokens"], textValue(row["query"])),
		}
		entry := scores.Get(eventID)
		entry.rows = append(entry.rows, detail)
		if signal == "useful" {
			entry.Useful++
		} else if signal == "impression" {
			entry.Impressions++
		}
		scores.set(eventID, entry)
	}
	return scores
}

func textValue(v any) string {
	if !truthy(v) {
		return ""
	}
	return trim(str(v))
}
func firstText(values ...any) string {
	for _, value := range values {
		if text := textValue(value); text != "" {
			return text
		}
	}
	return ""
}

const FeedbackSessionCap = 4

// FeedbackQuery carries the current recall query's lexical representation.
type FeedbackQuery struct {
	Query  string
	Tokens []string
}

// FeedbackQueryHash returns a stable short hash of the normalized query.
func FeedbackQueryHash(query string) string {
	normalized := strings.ToLower(strings.Join(strings.Fields(query), " "))
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normalized))
	return fmt.Sprintf("%x", sum[:8])
}

// FeedbackTokens derives lightweight lexical tokens without ICU access.
func FeedbackTokens(query string) []string {
	lower := strings.ToLower(query)
	seen := map[string]bool{}
	out := []string{}
	for _, word := range strings.FieldsFunc(lower, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' || r >= 0x4e00 && r <= 0x9fff)
	}) {
		runes := []rune(word)
		if len(runes) == 0 {
			continue
		}
		hasCJK := false
		for _, r := range runes {
			if r >= 0x4e00 && r <= 0x9fff {
				hasCJK = true
				break
			}
		}
		if !hasCJK {
			if len(runes) >= 2 && !seen[word] {
				seen[word] = true
				out = append(out, word)
			}
			continue
		}
		if len(runes) >= 2 && !seen[word] {
			seen[word] = true
			out = append(out, word)
		}
		for i := 0; i+1 < len(runes); i++ {
			gram := string(runes[i : i+2])
			if !seen[gram] {
				seen[gram] = true
				out = append(out, gram)
			}
		}
	}
	return out
}

func feedbackTokenList(raw any, snake any, query string) []string {
	for _, value := range []any{raw, snake} {
		switch list := value.(type) {
		case []any:
			out := []string{}
			for _, item := range list {
				if token := textValue(item); token != "" {
					out = append(out, token)
				}
			}
			if len(out) > 0 {
				return out
			}
		case []string:
			if len(list) > 0 {
				return append([]string{}, list...)
			}
		}
	}
	if query != "" {
		return FeedbackTokens(query)
	}
	return nil
}

func querySimilarity(current FeedbackQuery, row feedbackRow) float64 {
	if len(row.Tokens) == 0 && row.Query == "" {
		// Legacy rows predate query-scoped signals; keep them globally valid.
		return 1
	}
	currentTokens := current.Tokens
	if len(currentTokens) == 0 {
		currentTokens = FeedbackTokens(current.Query)
	}
	historical := row.Tokens
	if len(historical) == 0 {
		historical = FeedbackTokens(row.Query)
	}
	if len(currentTokens) == 0 || len(historical) == 0 {
		if strings.TrimSpace(strings.ToLower(current.Query)) == strings.TrimSpace(strings.ToLower(row.Query)) && current.Query != "" {
			return 1
		}
		return 0
	}
	set := map[string]bool{}
	for _, token := range historical {
		set[token] = true
	}
	hits := 0
	for _, token := range currentTokens {
		if set[token] {
			hits++
		}
	}
	union := len(currentTokens) + len(set) - hits
	if union == 0 {
		return 0
	}
	return float64(hits) / float64(union)
}

// ApplyScore applies query-scoped signals: independent sessions are deduped
// and capped at FeedbackSessionCap, and each signal is scaled by the lexical
// similarity between the current query and the historical query.
func (scores FeedbackScores) ApplyScore(base float64, eventID string, query FeedbackQuery) float64 {
	feedback := scores.Get(eventID)
	if len(feedback.rows) == 0 {
		return ApplyFeedbackBoost(base, feedback)
	}
	if strings.TrimSpace(query.Query) == "" && len(query.Tokens) == 0 {
		return ApplyFeedbackBoost(base, feedback)
	}
	usefulSessions := map[string]bool{}
	usefulWeight := 0.0
	usefulSessionsCount := 0
	impressionSessions := map[string]bool{}
	orderedUseful := []float64{}
	for index, row := range feedback.rows {
		similarity := querySimilarity(query, row)
		if similarity <= 0 {
			continue
		}
		session := row.SessionID
		if session == "" {
			session = fmt.Sprintf("legacy:%d", index)
		}
		if row.Signal == "useful" {
			if usefulSessions[session] {
				continue
			}
			usefulSessions[session] = true
			orderedUseful = append(orderedUseful, similarity)
		} else if row.Signal == "impression" {
			impressionSessions[session] = true
		}
	}
	if len(orderedUseful) > FeedbackSessionCap {
		orderedUseful = orderedUseful[len(orderedUseful)-FeedbackSessionCap:]
	}
	for _, similarity := range orderedUseful {
		usefulWeight += similarity
		usefulSessionsCount++
	}
	if usefulSessionsCount > 0 {
		base += math.Min(usefulWeight*1.5, 4.5)
	}
	if len(impressionSessions) >= 5 && usefulSessionsCount == 0 {
		base *= 0.6
	}
	return base
}
func ApplyFeedbackBoost(base float64, feedback Feedback) float64 {
	if feedback.Useful > 0 {
		base += math.Min(float64(feedback.Useful)*1.5, 4.5)
	}
	if feedback.Impressions >= 5 && feedback.Useful <= 0 {
		base *= 0.6
	}
	return base
}
func (x *searcher) feedback() FeedbackScores { return ReadFeedbackScores(x.ctx, x.s) }

const EmbedderEnv = "AIOS_MEMO_EMBEDDER"
const HashLexicalEmbedder = "hash-lexical"

type Vector struct {
	Values   []float64
	Float32  bool
	Elements []any
}
type Embedder interface {
	EmbedText(context.Context, string) (Vector, error)
}
type HashLexical struct {
	Dims         int
	ICUDirectory string
}

func NewHashLexical(dims any, icuDirectory string) *HashLexical {
	n := jsNumber(dims)
	if n == 0 || math.IsNaN(n) {
		n = 256
	}
	n = math.Min(4096, math.Max(16, math.Floor(n)))
	return &HashLexical{int(n), icuDirectory}
}
func ResolveEmbedder(raw, icuDirectory string) (Embedder, error) {
	return ResolveEmbedderWithEnv(raw, icuDirectory, os.Getenv)
}
func (e *HashLexical) EmbedText(ctx context.Context, text string) (Vector, error) {
	u, err := icu.NewWithDirectory(e.ICUDirectory)
	if err != nil {
		return Vector{}, err
	}
	defer u.Close()
	x := &searcher{ctx: ctx, u: u}
	tokens := x.tokenize(text)
	if x.err != nil {
		return Vector{}, x.err
	}
	if err = u.Err(); err != nil {
		return Vector{}, err
	}
	elements := make([]float32, e.Dims)
	for _, token := range tokens {
		if err = ctx.Err(); err != nil {
			return Vector{}, err
		}
		digest := sha256.Sum256([]byte(token))
		bucket := int(binary.BigEndian.Uint32(digest[:4])) % e.Dims
		sign := float32(-1)
		if digest[4]&1 == 0 {
			sign = 1
		}
		elements[bucket] += sign
	}
	norm := 0.0
	for _, element := range elements {
		norm += float64(element) * float64(element)
	}
	norm = math.Sqrt(norm)
	if norm > 0 {
		for i := range elements {
			elements[i] = float32(float64(elements[i]) / norm)
		}
	}
	output := Vector{Values: make([]float64, e.Dims), Float32: true}
	for i, element := range elements {
		output.Values[i] = float64(element)
	}
	return output, nil
}
func CosineSimilarity(a, b Vector) float64 {
	if len(a.Values) != len(b.Values) {
		return 0
	}
	dot := 0.0
	for i, value := range a.Values {
		dot += value * b.Values[i]
	}
	return dot
}

func CosineSource(a, b Vector) (float64, error) {
	if len(a.Values) != len(b.Values) {
		return 0, nil
	}
	dot := 0.0
	for index := range a.Values {
		left, right := any(a.Values[index]), any(b.Values[index])
		if a.Elements != nil {
			left = a.Elements[index]
		}
		if b.Elements != nil {
			right = b.Elements[index]
		}
		dot += jsNumber(left) * jsNumber(right)
	}
	return dot, nil
}
