package parity

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func sampleEvents() []R {
	return []R{
		{"seq": 1, "ts": "2026-11-25T08:00:00Z", "role": "user", "kind": "request", "text": "recall database error 中文检索 İ ΟΣ", "refs": []string{"docs/a.md", "trace"}, "turn": R{"turnId": "T1", "parentTurnId": "T0", "turnType": "main", "environment": "test", "workItemRefs": []string{"WI-1"}, "outcome": "correction"}},
		{"seq": 2, "ts": "2026-11-26T08:00:00Z", "role": "assistant", "kind": "analysis", "text": "database error database error details", "refs": []string{"docs/b.md"}},
		{"seq": 3, "ts": "2026-11-26T08:00:00Z", "role": "tool", "kind": "result", "text": "database recall output", "refs": []string{}},
		{"seq": 4, "ts": "2026-11-27T08:00:00Z", "role": "assistant", "kind": "result", "text": "unrelated recent result", "refs": []string{}},
	}
}

func sampleCheckpoints() []R {
	return []R{
		{"seq": 1, "ts": "2026-11-26T08:00:00Z", "status": "blocked", "summary": "recall database error checkpoint 中文检索", "nextActions": []string{"fix database error"}, "artifacts": []string{"docs/a.md"}, "telemetry": R{"verification": R{"result": "failed", "evidence": "test log"}, "retryCount": 2, "failureCategory": "Timeout", "elapsedMs": 125, "cost": R{"inputTokens": 10, "outputTokens": 5, "usd": 0.001}}},
		{"seq": 2, "ts": "2026-11-27T08:00:00Z", "status": "done", "summary": "database fixed", "nextActions": []string{}, "artifacts": []string{"docs/b.md"}, "telemetry": R{"verification": R{"result": "passed"}}},
	}
}

func TestPublicQueries(t *testing.T) {
	f := start(t)
	base := newStore(t, f)
	seed(t, base, "s1", "project-a", sampleEvents(), sampleCheckpoints())
	seed(t, base, "s2", "project-b", sampleEvents(), sampleCheckpoints())
	ctx := context.Background()

	for _, config := range []struct{ enabled, provider string }{{"0", "token"}, {"1", "token"}, {"1", "off"}, {"1", "unknown"}} {
		t.Run("cfg-"+config.enabled+"-"+config.provider, func(t *testing.T) {
			f.env["CONTEXTDB_SEMANTIC"], f.env["CONTEXTDB_SEMANTIC_PROVIDER"] = config.enabled, config.provider
			s := newStore(t, f)

			// Unfiltered counts.
			allEvents, err := query.SearchEvents(ctx, s, R{})
			if err != nil || len(recordsOf(t, allEvents["results"])) != 8 {
				t.Fatalf("unfiltered events: len=%d err=%v", len(recordsOf(t, allEvents["results"])), err)
			}
			allCPs, err := query.SearchCheckpoints(ctx, s, R{})
			if err != nil || len(recordsOf(t, allCPs["results"])) != 4 {
				t.Fatalf("unfiltered checkpoints: len=%d err=%v", len(recordsOf(t, allCPs["results"])), err)
			}
			allMem, err := query.SearchMemory(ctx, s, R{})
			if err != nil || len(recordsOf(t, allMem["results"])) != 12 {
				t.Fatalf("unfiltered memory: len=%d err=%v", len(recordsOf(t, allMem["results"])), err)
			}

			// Semantic + explain contract.
			semEv, err := query.SearchEvents(ctx, s, R{"query": "database", "limit": 1, "semantic": true, "explain": true})
			if err != nil {
				t.Fatal(err)
			}
			rows := recordsOf(t, semEv["results"])
			if len(rows) != 1 {
				t.Fatalf("expected 1 semantic event, got %d", len(rows))
			}
			exp := rows[0]["explain"].(R)
			if stringOf(exp, "retrievalMode") != "semantic" {
				t.Fatalf("expected semantic retrievalMode, got %+v", exp)
			}

			// CJK + Unicode queries.
			cjkCP, err := query.SearchCheckpoints(ctx, s, R{"query": "中文检索", "semantic": true, "explain": true})
			if err != nil || len(recordsOf(t, cjkCP["results"])) != 2 {
				t.Fatalf("CJK checkpoints: %+v err=%v", cjkCP, err)
			}
			uniEv, err := query.SearchEvents(ctx, s, R{"query": "İ ΟΣ", "explain": true})
			if err != nil || len(recordsOf(t, uniEv["results"])) != 2 {
				t.Fatalf("Unicode events: %+v err=%v", uniEv, err)
			}

			// Combined filter narrowing across events, checkpoints, and memory.
			filter := R{
				"query": "database", "project": "project-a", "sessionId": "s1",
				"role": "user", "kinds": []string{" request "}, "refs": []string{" docs/a.md ", "trace"},
				"statuses": []string{"blocked"}, "scope": "all", "explain": true,
			}
			evRes, err := query.SearchEvents(ctx, s, filter)
			if err != nil {
				t.Fatal(err)
			}
			if r := recordsOf(t, evRes["results"]); len(r) != 1 || stringOf(r[0], "eventId") != "s1#1" {
				t.Fatalf("filtered events mismatch: %+v", r)
			}
			cpRes, err := query.SearchCheckpoints(ctx, s, filter)
			if err != nil {
				t.Fatal(err)
			}
			if r := recordsOf(t, cpRes["results"]); len(r) != 1 || stringOf(r[0], "checkpointId") != "s1#C1" {
				t.Fatalf("filtered checkpoints mismatch: %+v", r)
			}
			memRes, err := query.SearchMemory(ctx, s, filter)
			if err != nil {
				t.Fatal(err)
			}
			if r := recordsOf(t, memRes["results"]); len(r) != 2 {
				t.Fatalf("filtered memory mismatch: %+v", r)
			}

			// Empty/absent/whitespace queries, limit coercion, and invalid scope.
			absent, err := query.SearchEvents(ctx, s, R{"query": "absent", "semantic": true, "limit": 3})
			if err != nil || len(recordsOf(t, absent["results"])) != 0 {
				t.Fatalf("absent query should return 0 results: %+v %v", absent, err)
			}
			ws, err := query.SearchEvents(ctx, s, R{"query": " ", "semantic": true, "explain": true})
			if err != nil {
				t.Fatal(err)
			}
			if wsRows := recordsOf(t, ws["results"]); len(wsRows) != 8 || stringOf(wsRows[0]["explain"].(R), "retrievalMode") != "lexical" {
				t.Fatalf("whitespace query should fall back to lexical mode")
			}
			for _, tc := range []struct {
				limit any
				want  int
			}{{-2, 1}, {2.9, 2}, {json.Number("2.9"), 2}} {
				res, err := query.SearchEvents(ctx, s, R{"query": "database", "limit": tc.limit})
				if err != nil || len(recordsOf(t, res["results"])) != tc.want {
					t.Fatalf("limit %v: got %d want %d (err=%v)", tc.limit, len(recordsOf(t, res["results"])), tc.want, err)
				}
			}
			badScope, err := query.SearchMemory(ctx, s, R{"query": "database", "scope": "invalid"})
			if err != nil || len(recordsOf(t, badScope["results"])) != 0 {
				t.Fatalf("invalid memory scope should return 0 results: %+v %v", badScope, err)
			}
		})
	}

	// Timeline queries.
	t.Run("timeline", func(t *testing.T) {
		all, err := query.Timeline(ctx, base, R{})
		if err != nil || len(recordsOf(t, all["items"])) != 12 {
			t.Fatalf("timeline all: %+v %v", all, err)
		}
		proj, err := query.Timeline(ctx, base, R{"project": "project-a", "limit": 3})
		if err != nil {
			t.Fatal(err)
		}
		items := recordsOf(t, proj["items"])
		if len(items) != 3 {
			t.Fatalf("timeline project-a limit 3: got %d", len(items))
		}
		for _, item := range items {
			if stringOf(item, "project") != "project-a" {
				t.Fatalf("timeline project filter leaked: %+v", item)
			}
		}
		sess, err := query.Timeline(ctx, base, R{"sessionId": "s1", "limit": 1})
		if err != nil || len(recordsOf(t, sess["items"])) != 1 {
			t.Fatalf("timeline session s1: %+v %v", sess, err)
		}
		absent, err := query.Timeline(ctx, base, R{"sessionId": "absent"})
		if err != nil || len(recordsOf(t, absent["items"])) != 0 {
			t.Fatalf("timeline absent: %+v %v", absent, err)
		}
	})

	// GetEvent valid lookups, missing seq, and invalid ID validation.
	t.Run("get-event", func(t *testing.T) {
		for _, tc := range []struct {
			id      string
			wantSeq float64
			wantNil bool
		}{
			{"s1#1", 1, false},
			{"s1#0001", 1, false},
			{"s1#4", 4, false},
			{"s1#999", 0, true},
		} {
			got, err := query.GetEvent(ctx, base, R{"eventId": tc.id})
			if err != nil {
				t.Fatalf("GetEvent(%s): %v", tc.id, err)
			}
			if stringOf(got, "sessionId") != "s1" || stringOf(got, "project") != "project-a" {
				t.Fatalf("GetEvent(%s) envelope mismatch: %+v", tc.id, got)
			}
			if tc.wantNil {
				if ev, ok := got["event"].(R); got["event"] != nil && (!ok || ev != nil) {
					t.Fatalf("GetEvent(%s) expected nil event, got %+v", tc.id, got["event"])
				}
				continue
			}
			ev := got["event"].(R)
			if floatOf(ev, "seq") != tc.wantSeq {
				t.Fatalf("GetEvent(%s) seq=%v want=%v", tc.id, ev["seq"], tc.wantSeq)
			}
		}
		for _, bad := range []string{"invalid", "s1#0", "s1#-1"} {
			if _, err := query.GetEvent(ctx, base, R{"eventId": bad}); err == nil {
				t.Fatalf("GetEvent(%s) expected error", bad)
			}
		}
	})
}

func TestRecallSessions(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	seed(t, s, "s1", "project-a", sampleEvents(), sampleCheckpoints())
	seed(t, s, "s2", "project-a", sampleEvents(), nil)
	seed(t, s, "s3", "project-b", nil, nil)

	meta, err := store.ReadJSON(s.SessionPaths("s1").Meta)
	if err != nil {
		t.Fatal(err)
	}
	meta["updatedAt"] = "2026-11-24T12:00:00.000Z"
	writeJSON(t, s.SessionPaths("s1").Meta, meta)
	put(t, filepath.Join(s.Root, "sessions", "broken", "meta.json"), "{bad")

	ctx := context.Background()

	// No query: returns valid sessions ordered by updatedAt DESC, skips broken meta.
	all, err := query.RecallSessions(ctx, s, R{})
	if err != nil {
		t.Fatal(err)
	}
	rows := recordsOf(t, all["results"])
	if len(rows) != 3 || stringOf(rows[2], "sessionId") != "s1" {
		t.Fatalf("expected 3 sessions with oldest s1 last, got %+v", rows)
	}
	if stringOf(rows[2], "status") != "done" {
		t.Fatalf("s1 status should reflect latest checkpoint status done, got %+v", rows[2])
	}

	// Query with score explanation.
	scored, err := query.RecallSessions(ctx, s, R{"query": "database", "explainScore": true})
	if err != nil {
		t.Fatal(err)
	}
	sRows := recordsOf(t, scored["results"])
	if len(sRows) != 2 {
		t.Fatalf("expected 2 matching sessions (s1, s2), got %d", len(sRows))
	}
	for _, row := range sRows {
		if floatOf(row, "matchScore") <= 0 {
			t.Fatalf("expected positive matchScore, got %+v", row)
		}
		exp, ok := row["scoreExplanation"].(R)
		if !ok || !strings.Contains(stringOf(exp, "formula"), "lexical") {
			t.Fatalf("missing scoreExplanation: %+v", row)
		}
	}

	// Limit, highlightLimit, CJK query, sessionId/excludeSessionId/project filters.
	cjk, err := query.RecallSessions(ctx, s, R{"query": "中文检索", "limit": 1, "highlightLimit": 2, "explainScore": true})
	if err != nil {
		t.Fatal(err)
	}
	cjkRows := recordsOf(t, cjk["results"])
	if len(cjkRows) != 1 || len(recordsOf(t, cjkRows[0]["highlights"])) > 2 {
		t.Fatalf("CJK limit/highlightLimit failed: %+v", cjkRows)
	}

	narrowed, err := query.RecallSessions(ctx, s, R{"query": "database", "sessionId": "s2", "excludeSessionId": "s1", "project": "project-a", "explainScore": true})
	if err != nil {
		t.Fatal(err)
	}
	if nr := recordsOf(t, narrowed["results"]); len(nr) != 1 || stringOf(nr[0], "sessionId") != "s2" {
		t.Fatalf("narrowed recall mismatch: %+v", nr)
	}

	// Punctuation-only query has no tokens -> falls back to recency recall.
	punct, err := query.RecallSessions(ctx, s, R{"query": "!", "highlightLimit": 1})
	if err != nil || len(recordsOf(t, punct["results"])) != 3 {
		t.Fatalf("punctuation query recall mismatch: %+v %v", punct, err)
	}

	// Absent query / absent project -> 0 results.
	for _, input := range []R{{"query": "absent"}, {"project": "absent"}} {
		empty, err := query.RecallSessions(ctx, s, input)
		if err != nil || len(recordsOf(t, empty["results"])) != 0 {
			t.Fatalf("expected empty recall for %+v, got %+v %v", input, empty, err)
		}
	}

	// High limits clamped safely (highlightLimit capped at 8).
	capped, err := query.RecallSessions(ctx, s, R{"query": "database", "limit": 100, "highlightLimit": 100})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range recordsOf(t, capped["results"]) {
		if len(recordsOf(t, row["highlights"])) > 8 {
			t.Fatalf("highlights exceeded max cap 8: %+v", row["highlights"])
		}
	}
}
