// Command memory-longmemeval runs the LongMemEval-S retrieval benchmark against
// the native Memo store and emits per-question receipts plus aggregate metrics.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/aging"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

type turn struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type example struct {
	QuestionID         string   `json:"question_id"`
	QuestionType       string   `json:"question_type"`
	Question           string   `json:"question"`
	Answer             any      `json:"answer"`
	QuestionDate       string   `json:"question_date"`
	HaystackDates      []string `json:"haystack_dates"`
	HaystackSessionIDs []string `json:"haystack_session_ids"`
	HaystackSessions   [][]turn `json:"haystack_sessions"`
	AnswerSessionIDs   []string `json:"answer_session_ids"`
}

type receipt struct {
	QuestionID         string   `json:"questionId"`
	QuestionType       string   `json:"questionType"`
	Question           string   `json:"question"`
	ExpectedSessionIDs []string `json:"expectedSessionIds"`
	RetrievedSessions  []string `json:"retrievedSessionIds"`
	MatchedSessionIDs  []string `json:"matchedSessionIds"`
	HitAt5             bool     `json:"hitAt5"`
	RecallAllAt5       bool     `json:"recallAllAt5"`
	SkippedSessions    int      `json:"skippedSessions,omitempty"`
	CompactedSessions  int      `json:"compactedSessions,omitempty"`
	LatencyMs          float64  `json:"latencyMs"`
}

type report struct {
	SchemaVersion     int       `json:"schemaVersion"`
	Dataset           string    `json:"dataset"`
	Revision          string    `json:"revision"`
	Mode              string    `json:"mode"`
	GeneratedAt       string    `json:"generatedAt"`
	Total             int       `json:"total"`
	HitAt5            float64   `json:"hitAt5"`
	RecallAllAt5      float64   `json:"recallAllAt5"`
	P95LatencyMs      float64   `json:"p95LatencyMs"`
	MeanLatencyMs     float64   `json:"meanLatencyMs"`
	CompactedSessions int       `json:"compactedSessions,omitempty"`
	PerQuestion       []receipt `json:"perQuestion"`
}

func contentText(raw any) string {
	switch value := raw.(type) {
	case string:
		return value
	case []any:
		parts := []string{}
		for _, item := range value {
			if object, ok := item.(map[string]any); ok {
				if text, ok := object["text"].(string); ok && text != "" {
					parts = append(parts, text)
					continue
				}
				if nested, ok := object["content"]; ok {
					if text := contentText(nested); text != "" {
						parts = append(parts, text)
					}
				}
			}
		}
		return strings.Join(parts, "\n")
	case nil:
		return ""
	default:
		encoded, _ := json.Marshal(value)
		return string(encoded)
	}
}

func sessionText(turns []turn, date string) string {
	var builder strings.Builder
	if date != "" {
		builder.WriteString("date: ")
		builder.WriteString(date)
		builder.WriteString("\n")
	}
	for _, item := range turns {
		text := strings.TrimSpace(contentText(item.Content))
		if text == "" {
			continue
		}
		builder.WriteString(strings.TrimSpace(item.Role))
		builder.WriteString(": ")
		builder.WriteString(text)
		builder.WriteString("\n")
	}
	return builder.String()
}

func p95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64{}, values...)
	sort.Float64s(sorted)
	index := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}

func parseDatasetDate(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if len(raw) < 10 {
		return time.Time{}
	}
	parsed, err := time.Parse("2006/01/02", raw[:10])
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func runQuestion(ctx context.Context, item example, tagToolStride int, trustWeight float64, compact bool, compactScope string) (receipt, error) {
	root, err := os.MkdirTemp("", "aios-longmemeval-*")
	if err != nil {
		return receipt{}, err
	}
	defer os.RemoveAll(root)
	env := map[string]string{"AIOS_HOME": filepath.Join(root, ".home")}
	if trustWeight > 0 {
		env["AIOS_TRUST_RESULT_WEIGHT"] = strconv.FormatFloat(trustWeight, 'f', -1, 64)
	}
	s, err := store.Open(store.Config{
		Workspace:   root,
		Env:         env,
		LockTimeout: 5 * time.Second,
	})
	if err != nil {
		return receipt{}, err
	}
	refBySession := map[string]string{}
	skipped := 0
	compacted := 0
	now := parseDatasetDate(item.QuestionDate)
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for index, turns := range item.HaystackSessions {
		if index >= len(item.HaystackSessionIDs) {
			break
		}
		id := item.HaystackSessionIDs[index]
		date := ""
		if index < len(item.HaystackDates) {
			date = item.HaystackDates[index]
		}
		text := sessionText(turns, date)
		if strings.TrimSpace(text) == "" {
			continue
		}
		if compact {
			updated := parseDatasetDate(date)
			if updated.IsZero() {
				updated = now
			}
			cfg := aging.ConfigFor(compactScope, "")
			score := aging.Score(aging.Input{Salience: 1.0, LastUpdated: updated, Now: now, Config: cfg})
			if aging.IsCold(score) {
				compactedText := aging.Compact(text).Text
				if compactedText != "" && compactedText != text {
					text = compactedText
					compacted++
				}
			}
		}
		ref := "evalsess-" + id
		refBySession[ref] = id
		record := map[string]any{
			"storage": "file",
			"text":    text,
			"refs":    []any{ref},
			"date":    date,
		}
		if tagToolStride > 0 && index%tagToolStride == 0 {
			record["trustChannel"] = "tool"
		}
		if _, err := s.Append(ctx, record); err != nil {
			var refusal *safety.Refusal
			if errors.As(err, &refusal) {
				skipped++
				delete(refBySession, ref)
				continue
			}
			return receipt{}, err
		}
	}
	if _, err := recall.ListMemoEvents(ctx, s, "file", recall.Options{Space: "default", Limit: 1}); err != nil {
		return receipt{}, err
	}
	started := time.Now()
	rows, err := recall.SearchMemoSelected(ctx, s, "file", recall.MemoQuery{
		Options: recall.Options{
			Query: item.Question,
			Limit: 5,
			Space: "default",
		},
	})
	if err != nil {
		return receipt{}, err
	}
	latency := float64(time.Since(started).Microseconds()) / 1000
	retrieved := []string{}
	matched := []string{}
	expectedSet := map[string]bool{}
	for _, id := range item.AnswerSessionIDs {
		expectedSet[id] = true
	}
	matchedSet := map[string]bool{}
	for _, row := range rows {
		for _, ref := range store.Refs(row["refs"]) {
			if sessionID, ok := refBySession[ref]; ok {
				if !contains(retrieved, sessionID) {
					retrieved = append(retrieved, sessionID)
				}
				if expectedSet[sessionID] && !matchedSet[sessionID] {
					matchedSet[sessionID] = true
					matched = append(matched, sessionID)
				}
			}
		}
	}
	hit := len(matched) > 0
	recallAll := len(expectedSet) > 0 && len(matched) == len(expectedSet)
	return receipt{
		QuestionID:         item.QuestionID,
		QuestionType:       item.QuestionType,
		Question:           item.Question,
		ExpectedSessionIDs: item.AnswerSessionIDs,
		RetrievedSessions:  retrieved,
		MatchedSessionIDs:  matched,
		HitAt5:             hit,
		RecallAllAt5:       recallAll,
		SkippedSessions:    skipped,
		CompactedSessions:  compacted,
		LatencyMs:          math.Round(latency*1000) / 1000,
	}, nil
}

func contains(values []string, value string) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}

func main() {
	dataset := flag.String("dataset", "", "path to longmemeval_s_cleaned.json")
	limit := flag.Int("limit", 0, "maximum number of questions (0 = all)")
	smoke := flag.Bool("smoke", false, "run the fixed smoke subset (up to 5 questions)")
	mode := flag.String("mode", "baseline", "report mode label")
	revision := flag.String("revision", "98d7416c24c778c2fee6e6f3006e7a073259d48f", "dataset revision")
	out := flag.String("out", "", "path for JSON report (default stdout)")
	tagToolStride := flag.Int("tag-tool-stride", 0, "tag every Nth haystack session as tool_result (0 = off)")
	trustWeight := flag.Float64("trust-weight", 0, "set AIOS_TRUST_RESULT_WEIGHT for the run (0 = default gate)")
	ids := flag.String("ids", "", "comma-separated question ids to run")
	compact := flag.Bool("compact-cold", false, "compact haystack sessions that are cold under aging config relative to question date")
	compactScope := flag.String("compact-scope", "project_shared", "memo scope used for cold-aging evaluation")
	flag.Parse()
	if *dataset == "" {
		fmt.Fprintln(os.Stderr, "--dataset is required")
		os.Exit(2)
	}
	raw, err := os.ReadFile(*dataset)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var items []example
	if err := json.Unmarshal(raw, &items); err != nil {
		fmt.Fprintln(os.Stderr, "decode dataset:", err)
		os.Exit(1)
	}
	answerable := make([]example, 0, len(items))
	for _, item := range items {
		if strings.HasSuffix(item.QuestionID, "_abs") {
			continue
		}
		answerable = append(answerable, item)
	}
	selected := answerable
	if strings.TrimSpace(*ids) != "" {
		wanted := map[string]bool{}
		for _, id := range strings.Split(*ids, ",") {
			if id = strings.TrimSpace(id); id != "" {
				wanted[id] = true
			}
		}
		filtered := make([]example, 0, len(wanted))
		for _, item := range answerable {
			if wanted[item.QuestionID] {
				filtered = append(filtered, item)
			}
		}
		selected = filtered
	}
	if *smoke || *limit > 0 {
		max := 5
		if *limit > 0 {
			max = *limit
		}
		if max > len(selected) {
			max = len(selected)
		}
		selected = selected[:max]
	}
	ctx := context.Background()
	receipts := make([]receipt, 0, len(selected))
	latencies := make([]float64, 0, len(selected))
	hits, recallAll, compactedTotal := 0, 0, 0
	for index, item := range selected {
		row, err := runQuestion(ctx, item, *tagToolStride, *trustWeight, *compact, *compactScope)
		if err != nil {
			fmt.Fprintf(os.Stderr, "question %s (%d/%d): %v\n", item.QuestionID, index+1, len(selected), err)
			os.Exit(1)
		}
		receipts = append(receipts, row)
		latencies = append(latencies, row.LatencyMs)
		if row.HitAt5 {
			hits++
		}
		if row.RecallAllAt5 {
			recallAll++
		}
		compactedTotal += row.CompactedSessions
	}
	mean := 0.0
	for _, value := range latencies {
		mean += value
	}
	if len(latencies) > 0 {
		mean /= float64(len(latencies))
	}
	result := report{
		SchemaVersion:     1,
		Dataset:           "longmemeval_s_cleaned",
		Revision:          *revision,
		Mode:              *mode,
		GeneratedAt:       time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Total:             len(receipts),
		HitAt5:            round4(float64(hits) / float64(max(1, len(receipts)))),
		RecallAllAt5:      round4(float64(recallAll) / float64(max(1, len(receipts)))),
		P95LatencyMs:      round3(p95(latencies)),
		MeanLatencyMs:     round3(mean),
		CompactedSessions: compactedTotal,
		PerQuestion:       receipts,
	}
	encoded, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	encoded = append(encoded, '\n')
	if *out == "" || *out == "-" {
		os.Stdout.Write(encoded)
		return
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, encoded, 0644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func round4(value float64) float64 { return math.Round(value*10000) / 10000 }
func round3(value float64) float64 { return math.Round(value*1000) / 1000 }
