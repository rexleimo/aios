package recall

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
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
	var rows strings.Builder
	for _, id := range ids {
		data, err := json.Marshal(struct {
			SchemaVersion int    `json:"schemaVersion"`
			Kind          string `json:"kind"`
			At            string `json:"at"`
			Signal        string `json:"signal"`
			Query         string `json:"query"`
			SessionID     string `json:"sessionId"`
			Agent         string `json:"agent"`
			EventID       string `json:"eventId"`
		}{1, "aios.memory-recall-feedback", at, input.Signal, clip(input.Query, 300, false), clip(input.SessionID, 120, false), clip(input.Agent, 60, true), id})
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
		if row["kind"] != "aios.memory-recall-feedback" || !truthy(row["eventId"]) {
			continue
		}
		entry := scores.Get(row["eventId"])
		if row["signal"] == "useful" {
			entry.Useful++
		} else if row["signal"] == "impression" {
			entry.Impressions++
		}
		scores.set(row["eventId"], entry)
	}
	return scores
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
	value := rootLower(trim(raw))
	switch value {
	case "", "off", "none":
		return nil, nil
	case HashLexicalEmbedder:
		return NewHashLexical(256, icuDirectory), nil
	}
	return nil, fmt.Errorf("%s must be \"%s\" or unset (got \"%s\")", EmbedderEnv, HashLexicalEmbedder, value)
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
