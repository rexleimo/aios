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

func TestGenealogyDifferential(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	events := sampleEvents()
	events = append(events, R{"seq": "8.9", "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "result", "text": "token=synthetic-secret Bearer fake-token " + strings.Repeat("x", 150) + "😀 tail", "refs": []string{}})
	seed(t, o, s, "s1", "project-a", events, sampleCheckpoints())
	seed(t, o, s, "s2", "project-b", nil, nil)
	paths := s.SessionPaths("s1")
	events = append(events, R{"seq": 0.5, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "fractional", "text": "legacy fractional sequence", "refs": []string{}}, R{"seq": 1e30, "ts": "2026-11-27T08:00:00Z", "role": "tool", "kind": "large", "text": "legacy large sequence", "refs": []string{}})
	put(t, paths.Events, lines(events)+"{malformed\n")
	writeJSON(t, paths.ContinuityJSON, R{"summary": "continue migration", "intent": "recall", "touchedFiles": []string{"docs/a.md"}, "nextActions": []string{"go test"}})
	writeJSON(t, filepath.Join(paths.Dir, "handoff.json"), R{"progress": "partial work", "touchedFiles": []string{}, "nextActions": []string{}, "blockers": []string{}})
	writeJSON(t, filepath.Join(s.Root, ".workspace-memory.json"), R{"state": "synthetic"})
	put(t, filepath.Join(s.Root, "sessions", "workspace-memory--default", "pinned.md"), "workspace facts password=placeholder")
	put(t, filepath.Join(s.WorkspaceRoot, "docs", "a.md"), "fixture")
	for i, input := range []R{{}, {"includeEvents": true}, {"includeEvents": true, "eventsPerSession": 1, "project": "project-a"}, {"sessionId": "s2", "includeEvents": true, "limit": 1}, {"project": "absent"}, {"limit": "2", "eventsPerSession": "2", "includeEvents": true}, {"limit": "0x2", "eventsPerSession": "0b10", "includeEvents": true}} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			got, err := query.Genealogy(context.Background(), s, input)
			if err != nil {
				t.Fatal(err)
			}
			o.compare(s, "genealogy", input, got)
		})
	}
}
func TestCancelledQueries(t *testing.T) {
	o := start(t)
	s := newStore(t, o)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, call := range []func(context.Context, *store.Store, R) (R, error){query.SearchEvents, query.SearchCheckpoints, query.SearchMemory, query.RecallSessions, query.Timeline, query.Genealogy} {
		if _, err := call(ctx, s, R{}); err != context.Canceled {
			t.Fatalf("cancel: %v", err)
		}
	}
}

func TestMalformedMetadataWarningDifferential(t *testing.T) {
	for i, raw := range []string{"{bad", `{"a":1,wrong:2}`, `{"a" 1}`, `{"a":1 nope}`, `[1 nope]`, `{"a":`, "invalid"} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			o := start(t)
			s := newStore(t, o)
			put(t, filepath.Join(s.Root, "sessions", "broken", "meta.json"), raw)
			got, err := query.Genealogy(context.Background(), s, R{})
			if err != nil {
				t.Fatal(err)
			}
			o.compare(s, "genealogy", R{}, got)
		})
	}
}
