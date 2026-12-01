package parity

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
)

func TestSemanticCandidateProtocol(t *testing.T) {
	f := start(t)
	base := newStore(t, f)
	seed(t, base, "s1", "project-a", sampleEvents(), sampleCheckpoints())
	for _, provider := range []string{"token", "off"} {
		f.env["CONTEXTDB_SEMANTIC"], f.env["CONTEXTDB_SEMANTIC_PROVIDER"] = "1", provider
		s := newStore(t, f)
		for _, checkpoint := range []bool{false, true} {
			for _, limit := range []int{3, 18} {
				t.Run(provider+fmt.Sprint(checkpoint, limit), func(t *testing.T) {
					f.requests = nil
					input := R{
						"query":     " database ",
						"semantic":  true,
						"limit":     limit,
						"project":   "project-a",
						"sessionId": "s1",
						"role":      "user",
						"kinds":     []string{" request "},
						"refs":      []string{" docs/a.md "},
						"statuses":  []string{" blocked "},
					}
					var got R
					var err error
					if checkpoint {
						got, err = query.SearchCheckpoints(context.Background(), s, input)
					} else {
						got, err = query.SearchEvents(context.Background(), s, input)
					}
					if err != nil {
						t.Fatal(err)
					}
					if len(f.requests) == 0 {
						t.Fatal("sidecar not read")
					}
					first := f.requests[0]
					if first["limit"] != float64(max(limit*10, 100)) || first["query"] != "database" || first["project"] != "project-a" || first["sessionId"] != "s1" {
						t.Fatalf("candidate request: %+v", first)
					}
					if checkpoint && first["role"] != "" {
						t.Fatal("event role leaked into checkpoint prefilter")
					}
					if provider == "off" && (len(f.requests) != 2 || f.requests[1]["limit"] != float64(limit)) {
						t.Fatalf("fallback read protocol: %+v", f.requests)
					}
					if provider == "token" && len(f.requests) != 1 {
						t.Fatalf("token semantic provider should only read sidecar once: %+v", f.requests)
					}
					results := recordsOf(t, got["results"])
					if len(results) != 1 {
						t.Fatalf("expected 1 filtered match, got %d: %+v", len(results), results)
					}
					if checkpoint && stringOf(results[0], "checkpointId") != "s1#C1" {
						t.Fatalf("unexpected checkpoint hit: %+v", results[0])
					}
					if !checkpoint && stringOf(results[0], "eventId") != "s1#1" {
						t.Fatalf("unexpected event hit: %+v", results[0])
					}
				})
			}
		}
	}
}

func TestLegacyEventLookupFallback(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	events := []R{
		{"seq": 3, "ts": "2026-11-27T08:00:00Z", "role": "user", "kind": "legacy", "text": "first physical row", "refs": []string{}, "extra": "preserved"},
		{"seq": 1, "ts": "2026-11-27T08:00:00Z", "role": "assistant", "kind": "legacy", "text": "second physical row", "refs": []string{}, "turn": R{"turnId": "untrimmed "}, "extra": "fallback"},
	}
	seed(t, s, "legacy", "project-a", events, nil)

	// "legacy#02": not in index and no seq==2 row -> falls back to 2nd physical row.
	got, err := query.GetEvent(context.Background(), s, R{"eventId": "legacy#02"})
	if err != nil {
		t.Fatal(err)
	}
	ev := got["event"].(R)
	if stringOf(ev, "text") != "second physical row" || stringOf(ev, "extra") != "fallback" {
		t.Fatalf("physical row fallback mismatch: %+v", ev)
	}

	// "legacy#0001": leading zeros miss SQLite ID -> falls back to canonical seq==1 match.
	got, err = query.GetEvent(context.Background(), s, R{"eventId": "legacy#0001"})
	if err != nil {
		t.Fatal(err)
	}
	ev = got["event"].(R)
	if stringOf(ev, "text") != "second physical row" || stringOf(ev, "extra") != "fallback" {
		t.Fatalf("seq match fallback mismatch: %+v", ev)
	}
	if turn, ok := ev["turn"].(map[string]any); !ok || turn["turnId"] != "untrimmed " {
		t.Fatalf("canonical fallback should retain raw turn: %+v", ev)
	}

	// "legacy#1": hits SQLite index directly (projected fields only, normalized turn).
	got, err = query.GetEvent(context.Background(), s, R{"eventId": "legacy#1"})
	if err != nil {
		t.Fatal(err)
	}
	ev = got["event"].(R)
	if stringOf(ev, "text") != "second physical row" {
		t.Fatalf("indexed lookup mismatch: %+v", ev)
	}
	if _, hasExtra := ev["extra"]; hasExtra {
		t.Fatalf("indexed lookup should project canonical event fields only: %+v", ev)
	}
	if turn, ok := ev["turn"].(map[string]any); !ok || turn["turnId"] != "untrimmed" {
		t.Fatalf("indexed lookup should return normalized turn: %+v", ev)
	}
}

func TestLegacyRecallLatestRows(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	seed(t, s, "legacy", "project-a", sampleEvents(), nil)

	for _, raw := range []string{"false", "0"} {
		put(t, s.SessionPaths("legacy").Checkpoints, raw+"\n")
		got, err := query.RecallSessions(context.Background(), s, R{})
		if err != nil {
			t.Fatalf("falsy checkpoint row %s: %v", raw, err)
		}
		rows := recordsOf(t, got["results"])
		if len(rows) != 1 || !strings.HasPrefix(stringOf(rows[0], "summary"), "Latest event") {
			t.Fatalf("falsy checkpoint row %s should fall back to latest event: %+v", raw, rows)
		}
	}

	for _, raw := range []string{"true", `"legacy"`, `[]`, `{}`} {
		put(t, s.SessionPaths("legacy").Checkpoints, raw+"\n")
		got, err := query.RecallSessions(context.Background(), s, R{})
		if err != nil {
			t.Fatalf("non-object/empty checkpoint row %s: %v", raw, err)
		}
		rows := recordsOf(t, got["results"])
		if len(rows) != 1 || !strings.HasPrefix(stringOf(rows[0], "summary"), "Latest checkpoint") {
			t.Fatalf("truthy checkpoint row %s should yield checkpoint summary: %+v", raw, rows)
		}
	}

	// Malformed JSON in latest checkpoint line must fail strictly.
	put(t, s.SessionPaths("legacy").Checkpoints, "{bad\n")
	if _, err := query.RecallSessions(context.Background(), s, R{}); err == nil {
		t.Fatal("expected error for malformed latest checkpoint JSON row")
	}
}
