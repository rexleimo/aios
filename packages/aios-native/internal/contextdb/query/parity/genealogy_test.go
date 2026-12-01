package parity

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestGenealogyGraphContracts(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	events := sampleEvents()
	events = append(events, R{
		"seq": "8.9", "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result",
		"text": "token=synthetic-secret Bearer fake-token " + strings.Repeat("x", 150) + "😀 tail",
		"refs": []string{},
	})
	seed(t, s, "s1", "project-a", events, sampleCheckpoints())
	seed(t, s, "s2", "project-b", nil, nil)

	paths := s.SessionPaths("s1")
	events = append(events,
		R{"seq": 0.5, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "fractional", "text": "legacy fractional sequence", "refs": []string{}},
		R{"seq": 1e30, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "large", "text": "legacy large sequence", "refs": []string{}},
	)
	put(t, paths.Events, lines(events)+"{malformed\n")
	writeJSON(t, paths.ContinuityJSON, R{"summary": "continue migration", "intent": "recall", "touchedFiles": []string{"docs/a.md"}, "nextActions": []string{"go test"}})
	writeJSON(t, filepath.Join(paths.Dir, "handoff.json"), R{"progress": "partial work", "touchedFiles": []string{}, "nextActions": []string{}, "blockers": []string{}})
	writeJSON(t, filepath.Join(s.Root, ".workspace-memory.json"), R{"state": "synthetic"})
	put(t, filepath.Join(s.Root, "sessions", "workspace-memory--default", "pinned.md"), "workspace facts password=placeholder")
	put(t, filepath.Join(s.WorkspaceRoot, "docs", "a.md"), "fixture")

	t.Run("default-hides-events-and-redacts-secrets", func(t *testing.T) {
		got, err := query.Genealogy(context.Background(), s, R{})
		if err != nil {
			t.Fatal(err)
		}
		if floatOf(got, "schemaVersion") != 1 || stringOf(got, "root") != "project:workspace" {
			t.Fatalf("unexpected header: %+v", got)
		}
		summary := got["summary"].(R)
		if floatOf(summary, "sessions") != 2 || floatOf(summary, "events") != 0 || floatOf(summary, "hiddenEvents") != 7 {
			t.Fatalf("unexpected summary counts: %+v", summary)
		}
		warnings := got["warnings"].([]string)
		if len(warnings) == 0 || !strings.Contains(warnings[0], "malformed JSONL") {
			t.Fatalf("expected malformed JSONL warning, got %v", warnings)
		}
		byID := map[string]R{}
		var foundPinned, foundDocA, foundDocB bool
		for _, n := range recordsOf(t, got["nodes"]) {
			byID[stringOf(n, "id")] = n
			if strings.Contains(stringOf(n, "summary"), "password=[redacted]") {
				foundPinned = true
			}
			if strings.Contains(stringOf(n, "summary"), "placeholder") {
				t.Fatalf("secret password was not redacted: %+v", n)
			}
			if stringOf(n, "type") == "ref" && stringOf(n, "sourcePath") == "docs/a.md" {
				foundDocA = true
				if meta, ok := n["metadata"].(R); !ok || meta["exists"] != true {
					t.Fatalf("existing ref docs/a.md should have exists=true: %+v", n)
				}
			}
			if stringOf(n, "type") == "ref" && stringOf(n, "sourcePath") == "docs/b.md" {
				foundDocB = true
				if meta, ok := n["metadata"].(R); !ok || meta["exists"] != false {
					t.Fatalf("missing ref docs/b.md should have exists=false: %+v", n)
				}
			}
		}
		if !foundPinned || !foundDocA || !foundDocB {
			t.Fatalf("missing expected nodes: pinned=%v docA=%v docB=%v", foundPinned, foundDocA, foundDocB)
		}
		cp1 := byID["checkpoint:s1#C1"]
		cp2 := byID["checkpoint:s1#C2"]
		if cp1 == nil || stringOf(cp1, "risk") != "failed" || floatOf(cp1, "trust") != 0.25 {
			t.Fatalf("checkpoint 1 risk/trust mismatch: %+v", cp1)
		}
		if cp2 == nil || stringOf(cp2, "risk") != "none" || floatOf(cp2, "trust") != 0.95 {
			t.Fatalf("checkpoint 2 risk/trust mismatch: %+v", cp2)
		}
	})

	t.Run("include-events-redacts-tokens-and-flags-missing-evidence", func(t *testing.T) {
		got, err := query.Genealogy(context.Background(), s, R{"includeEvents": true})
		if err != nil {
			t.Fatal(err)
		}
		summary := got["summary"].(R)
		if floatOf(summary, "events") != 7 || floatOf(summary, "hiddenEvents") != 0 {
			t.Fatalf("unexpected includeEvents summary: %+v", summary)
		}
		var sawRedacted, sawMissingEvidence bool
		for _, n := range recordsOf(t, got["nodes"]) {
			if stringOf(n, "type") != "event" {
				continue
			}
			sum := stringOf(n, "summary")
			if strings.Contains(sum, "synthetic-secret") || strings.Contains(sum, "fake-token") {
				t.Fatalf("event secret leaked: %s", sum)
			}
			if strings.Contains(sum, "token=[redacted]") && strings.Contains(sum, "Bearer [redacted]") {
				sawRedacted = true
			}
			if stringOf(n, "risk") == "missing-evidence" {
				sawMissingEvidence = true
			}
		}
		if !sawRedacted || !sawMissingEvidence {
			t.Fatalf("expected redacted token (%v) and missing-evidence risk (%v)", sawRedacted, sawMissingEvidence)
		}
	})

	t.Run("filters-and-limit-coercion", func(t *testing.T) {
		cases := []struct {
			name         string
			input        R
			wantSessions float64
			wantEvents   float64
			wantHidden   float64
		}{
			{"project-per-session", R{"includeEvents": true, "eventsPerSession": 1, "project": "project-a"}, 1, 1, 6},
			{"session-filter", R{"sessionId": "s2", "includeEvents": true, "limit": 1}, 1, 0, 0},
			{"absent-project", R{"project": "absent"}, 0, 0, 0},
			{"string-limits", R{"limit": "2", "eventsPerSession": "2", "includeEvents": true}, 2, 2, 5},
			{"radix-string-limits", R{"limit": "0x2", "eventsPerSession": "0b10", "includeEvents": true}, 2, 2, 5},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := query.Genealogy(context.Background(), s, tc.input)
				if err != nil {
					t.Fatal(err)
				}
				summary := got["summary"].(R)
				if floatOf(summary, "sessions") != tc.wantSessions || floatOf(summary, "events") != tc.wantEvents || floatOf(summary, "hiddenEvents") != tc.wantHidden {
					t.Fatalf("got summary %+v, want sessions=%v events=%v hidden=%v", summary, tc.wantSessions, tc.wantEvents, tc.wantHidden)
				}
			})
		}
	})
}

func TestCancelledQueries(t *testing.T) {
	f := start(t)
	s := newStore(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, call := range []func(context.Context, *store.Store, R) (R, error){query.SearchEvents, query.SearchCheckpoints, query.SearchMemory, query.RecallSessions, query.Timeline, query.Genealogy} {
		if _, err := call(ctx, s, R{}); err != context.Canceled {
			t.Fatalf("cancel: %v", err)
		}
	}
}

func TestMalformedMetadataWarnings(t *testing.T) {
	for i, raw := range []string{"{bad", `{"a":1,wrong:2}`, `{"a" 1}`, `{"a":1 nope}`, `[1 nope]`, `{"a":`, "invalid"} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := start(t)
			s := newStore(t, f)
			put(t, filepath.Join(s.Root, "sessions", "broken", "meta.json"), raw)
			got, err := query.Genealogy(context.Background(), s, R{})
			if err != nil {
				t.Fatal(err)
			}
			summary := got["summary"].(R)
			if floatOf(summary, "sessions") != 0 {
				t.Fatalf("malformed meta should be skipped, got sessions=%v", summary["sessions"])
			}
			warnings := got["warnings"].([]string)
			if len(warnings) != 1 || !strings.Contains(warnings[0], "meta.json") {
				t.Fatalf("expected 1 warning mentioning meta.json, got %v", warnings)
			}
		})
	}
}
