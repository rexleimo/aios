package parity

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestListMemoEvents(t *testing.T) {
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			s, _ := fixture(t, storage, testMemoRows())
			setupGovernance(t, s)

			// Default view: excludes invalid/superseded, future, private, candidates, archived, other-space.
			defaultRows, err := recall.ListMemoEvents(context.Background(), s, storage, Options{Limit: 500})
			if err != nil {
				t.Fatal(err)
			}
			ids := eventIDSet(defaultRows)
			for _, want := range []string{"replacement", "restored", "useful", "ignored", "cjk", "latin", "promotion"} {
				if !ids[want] {
					t.Errorf("default list missing expected event %q (got %v)", want, eventIDs(defaultRows))
				}
			}
			for _, forbid := range []string{"original", "draft", "private", "private-old", "ephemeral", "future", "other-space", "archived", "private-promoted"} {
				if ids[forbid] {
					t.Errorf("default list should exclude %q", forbid)
				}
			}
			for _, row := range defaultRows {
				if _, ranked := row["matchScore"]; ranked {
					t.Fatal("list must not attach search feedback scores")
				}
			}

			// Limit=1 caps returned rows to 1.
			one, err := recall.ListMemoEvents(context.Background(), s, storage, Options{Limit: 1})
			if err != nil || len(one) != 1 {
				t.Fatalf("Limit=1 got %d rows (err=%v)", len(one), err)
			}

			// Agent filter exposes active own private/ephemeral plus private-old after the 30-day TTL removal.
			agentRows, err := recall.ListMemoEvents(context.Background(), s, storage, Options{Agent: "AGENT-A", Limit: 500})
			if err != nil {
				t.Fatal(err)
			}
			agentIDs := eventIDSet(agentRows)
			if !agentIDs["private"] || !agentIDs["ephemeral"] || !agentIDs["private-old"] {
				t.Fatalf("agent-a visibility mismatch: %v", eventIDs(agentRows))
			}

			// IncludeInvalid + IncludeCandidates + IncludeArchived exposes all in-space rows for agent-a.
			allRows, err := recall.ListMemoEvents(context.Background(), s, storage, Options{
				Agent: "agent-a", IncludeInvalid: true, IncludeCandidates: true, IncludeArchived: true, Limit: 500,
			})
			if err != nil {
				t.Fatal(err)
			}
			allIDs := eventIDSet(allRows)
			for _, want := range []string{"original", "draft", "private-old", "archived", "future"} {
				if !allIDs[want] {
					t.Errorf("include-all missing %q", want)
				}
			}

			// Historical asOf sees original before replacement superseded it in 2025-02.
			histRows, err := recall.ListMemoEvents(context.Background(), s, storage, Options{
				AsOf: "2025-01-15T00:00:00Z", IncludeArchived: true, Limit: 500,
			})
			if err != nil {
				t.Fatal(err)
			}
			histIDs := eventIDSet(histRows)
			if !histIDs["original"] || histIDs["replacement"] {
				t.Fatalf("asOf 2025-01-15 mismatch: %v", eventIDs(histRows))
			}

			// Scope filters isolate agent_private and agent_ephemeral.
			privRows, err := recall.ListMemoEvents(context.Background(), s, storage, Options{Scope: "agent-private", Agent: "agent-a", IncludeInvalid: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range privRows {
				if row["scope"] != "agent_private" {
					t.Fatalf("expected only agent_private, got %#v", row)
				}
			}
			ephRows, err := recall.ListMemoEvents(context.Background(), s, storage, Options{Scope: "agent_ephemeral", Agent: "agent-a"})
			if err != nil || len(ephRows) != 1 || str(ephRows[0]["eventId"]) != "ephemeral" {
				t.Fatalf("agent_ephemeral scope mismatch: %v (err=%v)", eventIDs(ephRows), err)
			}

			// Explicit selected storage ignores corrupted active config.json.
			put(t, filepath.Join(s.MemoRoot, "config.json"), `{"active":"unsupported"}`)
			if _, err := recall.ListMemoEvents(context.Background(), s, storage, Options{}); err != nil {
				t.Fatalf("explicit selected storage must not re-read strict active config: %v", err)
			}
		})
	}
}

func eventIDs(rows []store.Event) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = str(row["eventId"])
	}
	return out
}

func eventIDSet(rows []store.Event) map[string]bool {
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[str(row["eventId"])] = true
	}
	return out
}
