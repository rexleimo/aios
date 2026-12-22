package recall

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func recallFixture(t *testing.T) *store.Store {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(store.Config{
		Workspace:    root,
		Env:          map[string]string{"AIOS_HOME": filepath.Join(root, "home")},
		LockTimeout:  300 * time.Millisecond,
		PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFeedbackLegacyRowsRemainCompatible(t *testing.T) {
	s := recallFixture(t)
	ledger := FeedbackPath(s)
	if err := os.MkdirAll(filepath.Dir(ledger), 0755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"schemaVersion":1,"kind":"aios.memory-recall-feedback","at":"2026-01-01T00:00:00.000Z","signal":"useful","eventId":"evt-1"}` + "\n" +
		`{"schemaVersion":1,"kind":"aios.memory-recall-feedback","at":"2026-01-01T00:00:01.000Z","signal":"useful","eventId":"evt-1"}` + "\n" +
		`{"schemaVersion":1,"kind":"aios.memory-recall-feedback","at":"2026-01-01T00:00:02.000Z","signal":"useful","event_id":"evt-snake"}` + "\n"
	if err := os.WriteFile(ledger, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	scores := ReadFeedbackScores(context.Background(), s)
	if got := scores.ApplyScore(1, "evt-1", FeedbackQuery{Query: "totally unrelated words"}); math.Abs(got-4) > 1e-9 {
		t.Fatalf("legacy useful boost mismatch: %v", got)
	}
	if got := scores.ApplyScore(1, "evt-snake", FeedbackQuery{Query: "totally unrelated words"}); math.Abs(got-2.5) > 1e-9 {
		t.Fatalf("snake_case event_id boost mismatch: %v", got)
	}
}

func TestFeedbackQueryScopeDedupAndSessionCap(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		result := RecordFeedback(ctx, s, FeedbackInput{
			EventIDs:  []string{"hot"},
			Query:     "project alpha deploy",
			SessionID: "s" + string(rune('a'+i)),
			Signal:    "useful",
		})
		if result.Status != "recorded" {
			t.Fatalf("record failed: %+v", result)
		}
	}
	// Duplicate signals in one session must count once.
	for i := 0; i < 3; i++ {
		RecordFeedback(ctx, s, FeedbackInput{EventIDs: []string{"dedup"}, Query: "project alpha deploy", SessionID: "same", Signal: "useful"})
	}
	for i := 0; i < 5; i++ {
		RecordFeedback(ctx, s, FeedbackInput{EventIDs: []string{"stale"}, Query: "project alpha deploy", SessionID: "imp" + string(rune('a'+i)), Signal: "impression"})
	}
	scores := ReadFeedbackScores(ctx, s)
	related := FeedbackQuery{Query: "project alpha deploy", Tokens: FeedbackTokens("project alpha deploy")}
	if got := scores.ApplyScore(0, "hot", related); math.Abs(got-4.5) > 1e-9 {
		t.Fatalf("cap=4 should clamp useful boost to 4.5, got %v", got)
	}
	if got := scores.ApplyScore(0, "dedup", related); math.Abs(got-1.5) > 1e-9 {
		t.Fatalf("same-session useful must count once, got %v", got)
	}
	unrelated := FeedbackQuery{Query: "gardening tomatoes", Tokens: FeedbackTokens("gardening tomatoes")}
	if got := scores.ApplyScore(1, "hot", unrelated); got != 1 {
		t.Fatalf("unrelated query must not inherit boost: %v", got)
	}
	partial := FeedbackQuery{Query: "alpha only", Tokens: FeedbackTokens("alpha only")}
	if got := scores.ApplyScore(1, "dedup", partial); got <= 1 || got >= 2.5 {
		t.Fatalf("similarity should scale boost, got %v", got)
	}
	if got := scores.ApplyScore(1, "stale", related); math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("5 matching impression sessions without useful should decay: %v", got)
	}
	if got := scores.ApplyScore(1, "stale", unrelated); got != 1 {
		t.Fatalf("impression decay leaked across queries: %v", got)
	}
}

func TestFeedbackRecordWritesQueryHashAndTokens(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	result := RecordFeedback(ctx, s, FeedbackInput{EventIDs: []string{"e1"}, Query: "  记住 部署 流程  ", SessionID: "sess", Signal: "useful"})
	if result.Status != "recorded" || result.Recorded != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	scores := ReadFeedbackScores(ctx, s)
	entry := scores.Get("e1")
	if len(entry.rows) != 1 || entry.rows[0].QueryHash != FeedbackQueryHash("记住 部署 流程") || len(entry.rows[0].Tokens) == 0 || entry.rows[0].SessionID != "sess" {
		t.Fatalf("query hash/tokens/session not recorded: %+v", entry.rows)
	}
}
