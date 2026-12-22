package parity

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestExcerptAndCompactProjection(t *testing.T) {
	longDoc := strings.Repeat("alpha ", 50) + "needle target 😀 " + strings.Repeat("omega ", 60)
	fallbackDoc := "alpha " + strings.Repeat("x", 320) + "😀 more beta"
	cases := []struct {
		name, kind, text, query string
		wantSubstr              string
	}{
		{"compact-short", "memo", "😀 short boundary", "boundary", "short boundary"},
		{"compact-long", "memo", strings.Repeat("x", 270) + " 😀 boundary ending", "boundary", "..."},
		{"excerpt-docs", "docs", longDoc, "needle", "needle"},
		{"excerpt-plans", "plans", longDoc, "needle", "needle"},
		{"excerpt-code", "code", longDoc, "needle", "needle"},
		{"excerpt-pinned", "pinned", longDoc, "needle", "needle"},
		{"excerpt-context-event", "context-event", longDoc, "needle", "needle"},
		{"excerpt-context-checkpoint", "context-checkpoint", longDoc, "needle", "needle"},
		{"excerpt-lower-expansion", "docs", strings.Repeat("İ", 100) + "needle", "needle", "..."},
		{"fallback-docs", "docs", fallbackDoc, "alpha beta", "alpha"},
	}
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					rows := []store.Event{}
					if tc.kind == "memo" {
						rows = append(rows, store.Event{"eventId": "boundary", "text": tc.text, "ts": "2025-01-01T00:00:00Z"})
					}
					s, _ := fixture(t, storage, rows)
					source := tc.kind
					switch tc.kind {
					case "memo":
						source = "memory"
					case "pinned":
						source = "memory"
						put(t, filepath.Join(s.MemoRoot, storage, "pinned", "default.md"), tc.text)
					case "context-event":
						source = "contextdb"
						put(t, filepath.Join(s.StateRoot, "context-db", "index", "events.jsonl"), jsonLines([]store.Event{{"eventId": "boundary", "text": tc.text, "sessionId": "boundary"}}))
					case "context-checkpoint":
						source = "contextdb"
						put(t, filepath.Join(s.StateRoot, "context-db", "index", "checkpoints.jsonl"), jsonLines([]store.Event{{"checkpointId": "boundary", "summary": tc.text, "sessionId": "boundary"}}))
					default:
						file := map[string]string{"docs": "docs/boundary.md", "plans": "docs/plans/boundary.md", "code": "scripts/boundary.mjs"}[tc.kind]
						put(t, filepath.Join(s.WorkspaceRoot, filepath.FromSlash(file)), tc.text)
					}
					got, err := Search(context.Background(), s, Options{Query: tc.query, Sources: []string{source}})
					if err != nil {
						t.Fatal(err)
					}
					if len(got) != 1 {
						t.Fatalf("expected 1 result, got %d", len(got))
					}
					if !strings.Contains(got[0].Text, tc.wantSubstr) {
						t.Fatalf("result text %q missing %q", got[0].Text, tc.wantSubstr)
					}
					assertNoInternalFieldsLeaked(t, got[0])
				})
			}
		})
	}
}

func assertNoInternalFieldsLeaked(t *testing.T, result Result) {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"TextUTF16", "textUTF16"} {
		if _, exists := fields[key]; exists {
			t.Fatalf("Go-only units field leaked: %s", encoded)
		}
	}
}

func TestResultJSONSerialization(t *testing.T) {
	encoded, err := json.Marshal(Result{Text: "plain caller 中文 😀"})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["text"] != "plain caller 中文 😀" {
		t.Fatalf("unexpected text field: %v", fields["text"])
	}
	assertNoInternalFieldsLeaked(t, Result{Text: "plain caller"})
}
