package parity

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestUTF16ProjectionDifferential(t *testing.T) {
	beginCut := strings.Repeat("a", 100) + "😀" + strings.Repeat("x", 79) + "needle"
	bothCuts := beginCut + strings.Repeat("y", 193) + "😀 trailing"
	endCut := "needle" + strings.Repeat("x", 273) + "😀 trailing"
	fallback := "alpha " + strings.Repeat("x", 272) + "😀 more beta"
	type sample struct {
		name, kind, text, query string
		first, last             uint16
	}
	cases := []sample{
		{"compact-high", "memo", strings.Repeat("x", 278) + "😀 ending", "boundary", 'x', 0xD83D},
		{"compact-leading-pair", "memo", "😀" + strings.Repeat("x", 276) + "😀 ending", "boundary", 0xD83D, 0xD83D},
		{"compact-complete-pair", "memo", strings.Repeat("x", 277) + "😀 ending", "boundary", 'x', 0xDE00},
		{"compact-trim-end", "memo", strings.Repeat("x", 278) + " \t😀 ending", "boundary", 'x', 'x'},
		{"compact-short", "memo", "😀 short", "boundary", 0, 0},
		{"excerpt-begin", "docs", beginCut + strings.Repeat("y", 250), "needle", 0xDE00, 0},
		{"excerpt-end", "docs", endCut, "needle", 0, 0xD83D},
		{"excerpt-lower-expansion", "docs", strings.Repeat("İ", 100) + "needle", "needle", 0, 0},
		{"excerpt-json-escapes", "context-event", "needle\x00\"\\" + strings.Repeat("x", 270) + "😀 tail", "needle", 0, 0},
		{"excerpt-empty", "context-event", "", "boundary", 0, 0},
	}
	for _, kind := range []string{"docs", "plans", "code", "pinned", "context-event", "context-checkpoint"} {
		cases = append(cases, sample{"excerpt-both-" + kind, kind, bothCuts, "needle", 0xDE00, 0xD83D}, sample{"fallback-" + kind, kind, fallback, "alpha beta", 'a', 0xD83D})
	}
	for _, storage := range []string{"file", "split"} {
		t.Run(storage, func(t *testing.T) {
			for _, test := range cases {
				t.Run(test.name, func(t *testing.T) {
					rows := []store.Event{}
					if test.kind == "memo" {
						rows = append(rows, store.Event{"eventId": "boundary", "text": test.text, "ts": "2025-01-01T00:00:00Z"})
					}
					s, env := fixture(t, storage, rows)
					source := test.kind
					switch test.kind {
					case "memo":
						source = "memory"
					case "pinned":
						source = "memory"
						put(t, filepath.Join(s.MemoRoot, storage, "pinned", "default.md"), test.text)
					case "context-event":
						source = "contextdb"
						put(t, filepath.Join(s.StateRoot, "context-db", "index", "events.jsonl"), jsonLines([]store.Event{{"eventId": "boundary", "text": test.text, "sessionId": "boundary"}}))
					case "context-checkpoint":
						source = "contextdb"
						put(t, filepath.Join(s.StateRoot, "context-db", "index", "checkpoints.jsonl"), jsonLines([]store.Event{{"checkpointId": "boundary", "summary": test.text, "sessionId": "boundary"}}))
					default:
						file := map[string]string{"docs": "docs/boundary.md", "plans": "docs/plans/boundary.md", "code": "scripts/boundary.mjs"}[test.kind]
						put(t, filepath.Join(s.WorkspaceRoot, filepath.FromSlash(file)), test.text)
					}
					o := Options{Query: test.query, Sources: []string{source}}
					got, err := Search(context.Background(), s, o)
					if err != nil {
						t.Fatal(err)
					}
					var want []struct {
						Source, Kind, Wire string
						Units              []uint16
					}
					// JSON.stringify(text) is itself returned as an escaped string, and
					// units are numbers: neither oracle representation decodes a surrogate.
					expression := `(await mod.searchAiosProject(input.root,input.options)).results.map(row=>({source:row.source,kind:row.kind,wire:JSON.stringify(row.text),units:Array.from({length:row.text.length},(_,i)=>row.text.charCodeAt(i))}))`
					oracle(t, s, env, "scripts/lib/memory/search/unified-search.mjs", expression, optionJSON(o), &want)
					if len(got) != 1 || len(want) != 1 {
						t.Fatalf("expected one result; got %d want %d", len(got), len(want))
					}
					if got[0].Source != want[0].Source || got[0].Kind != want[0].Kind {
						t.Fatalf("wrong projection: got %s/%s want %s/%s", got[0].Source, got[0].Kind, want[0].Source, want[0].Kind)
					}
					if !reflect.DeepEqual(got[0].TextUTF16, want[0].Units) {
						t.Fatalf("UTF-16 mismatch\ngot %x\nwant %x", got[0].TextUTF16, want[0].Units)
					}
					if got[0].Text != string(utf16.Decode(want[0].Units)) {
						t.Fatal("Go string compatibility view changed")
					}
					if test.first != 0 {
						index := 0
						if strings.HasPrefix(test.name, "excerpt-") {
							index = 3
						}
						if got[0].TextUTF16[index] != test.first {
							t.Errorf("first slice unit %x want %x", got[0].TextUTF16[index], test.first)
						}
					}
					if test.last != 0 && got[0].TextUTF16[len(got[0].TextUTF16)-4] != test.last {
						t.Errorf("last slice unit %x want %x", got[0].TextUTF16[len(got[0].TextUTF16)-4], test.last)
					}
					assertTextWire(t, got[0], want[0].Wire)
				})
			}
		})
	}
}

func assertTextWire(t *testing.T, result Result, want string) {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if got := string(fields["text"]); got != want {
		t.Errorf("raw JSON text mismatch\ngot %s\nwant %s", got, want)
	}
	for _, key := range []string{"TextUTF16", "textUTF16"} {
		if _, exists := fields[key]; exists {
			t.Fatalf("Go-only units field leaked: %s", encoded)
		}
	}
}

func TestResultJSONUnitOverride(t *testing.T) {
	s, env := fixture(t, "file", nil)
	cases := [][]uint16{{0xD800}, {0xDC00}, {0xD800, 'a', 0xDC00}, {0xD800, 0xD83D, 0xDE00, 0xDC00}, {'a', 0, '"', '\\', 0xD83D, 0xDE00}, {}}
	var want []string
	oracle(t, s, env, "scripts/lib/memory/search/unified-search.mjs", `input.options.map(units=>JSON.stringify(String.fromCharCode(...units)))`, cases, &want)
	for i, units := range cases {
		assertTextWire(t, Result{Text: "ignored decoded view", TextUTF16: units}, want[i])
	}
	assertTextWire(t, Result{Text: "legacy caller"}, `"legacy caller"`)
}
