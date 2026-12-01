package recall

import (
	"context"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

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
		if !text16.JSTruthy(id) {
			continue
		}
		value := text16.TrimSpace(text16.JSString(id))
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
		if !text16.JSTruthy(value) {
			return ""
		}
		text := text16.JSString(value)
		if lower {
			text = text16.RootLower(text)
		}
		return store.SliceUTF16(text, 0, n)
	}
	at := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	var rows strings.Builder
	for _, id := range ids {
		data, err := text16.Stringify(struct {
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
		if row["kind"] != "aios.memory-recall-feedback" || !text16.JSTruthy(row["eventId"]) {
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
