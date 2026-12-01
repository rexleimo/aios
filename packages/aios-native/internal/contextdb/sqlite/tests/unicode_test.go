package sqlite_test

import (
	"path/filepath"
	"testing"
	"unicode/utf8"
)

func TestUnicodeSearchAndFilter(t *testing.T) {
	goPath := filepath.Join(t.TempDir(), "go.sqlite")
	texts := []string{"ος", "οσa", "i\u0307stanbul", "𠀀𠀁𠀂𠀃𠀄", "ひらがな カタカナ 한글검색", "abc中def文", "ΟΣΟΣ", "aσ\u0301b"}
	ops := make([]record, 0, len(texts))
	for i, text := range texts {
		ops = append(ops, record{"op": "event", "row": event(text, i+1, i+1, "note", text, []string{"\u0085ref\u0085", "\u00a0ref\u00a0"})})
	}
	native(t, goPath, ops)

	// FTS5 Unicode search: Greek sigma/case folding, Turkish dotted I, astral CJK,
	// Hiragana/Katakana/Hangul, and mixed Latin+CJK.
	cases := []struct {
		query   string
		wantIDs []string
	}{
		{"ΟΣ", []string{"ος", "οσa", "ΟΣΟΣ"}},
		{"ΟΣa", []string{"οσa"}},
		{"İSTANBUL", []string{"i\u0307stanbul"}},
		{"𠀀𠀁𠀂𠀃𠀄", []string{"𠀀𠀁𠀂𠀃𠀄"}},
		{"ひらがな", []string{"ひらがな カタカナ 한글검색"}},
		{"カタカナ", []string{"ひらがな カタカナ 한글검색"}},
		{"한글검색", []string{"ひらがな カタカナ 한글검색"}},
		{"abc中def文", []string{"abc中def文"}},
		{"中", []string{"abc中def文"}},
		{"ΟΣΟΣ", []string{"ΟΣΟΣ"}},
		{"AΣ\u0301B", []string{"aσ\u0301b"}},
	}
	for _, tc := range cases {
		res := native(t, goPath, []record{{"op": "events", "options": record{"query": tc.query}}})
		got := rowIDs(t, res[0], "eventId")
		for _, wantID := range tc.wantIDs {
			found := false
			for _, id := range got {
				if id == wantID {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("FTS query %q missing %q in %v", tc.query, wantID, got)
			}
		}
	}

	// Ref trimming preserves U+0085 (NEL) while trimming NBSP (U+00A0) and BOM (U+FEFF).
	refRes := native(t, goPath, []record{
		{"op": "events", "options": record{"refs": []string{"\u0085ref\u0085"}}},
		{"op": "events", "options": record{"refs": []string{"ref"}}},
		{"op": "events", "options": record{"refs": []string{"\u00a0ref\u00a0"}}},
		{"op": "events", "options": record{"refs": []string{"\ufeffref\ufeff"}}},
	})
	for i, raw := range refRes {
		if got := len(raw.([]any)); got != len(texts) {
			t.Fatalf("ref query %d returned %d rows, want %d", i, got, len(texts))
		}
	}

	// LIKE fallback handles Unicode queries cleanly when FTS table is unavailable.
	// Query tokens are Unicode-lowercased (matching lowercase DB text), while
	// SQLite's built-in LOWER() is ASCII-only (unlike FTS5 unicode61 folding).
	execRawSQL(t, goPath, "DROP TABLE events_fts; CREATE TABLE events_fts (event_id, kind, text, refs);")
	likeCases := []struct {
		query  string
		wantID string
	}{
		{"ΟΣ", "ος"},
		{"ΟΣa", "οσa"},
		{"İSTANBUL", "i\u0307stanbul"},
		{"AΣ\u0301B", "aσ\u0301b"},
		{"𠀀𠀁𠀂𠀃𠀄", "𠀀𠀁𠀂𠀃𠀄"},
		{"ひらがな", "ひらがな カタカナ 한글검색"},
		{"カタカナ", "ひらがな カタカナ 한글검색"},
		{"한글검색", "ひらがな カタカナ 한글검색"},
		{"中", "abc中def文"},
	}
	for _, tc := range likeCases {
		res := native(t, goPath, []record{{"op": "events", "options": record{"query": tc.query}}})
		got := rowIDs(t, res[0], "eventId")
		if len(got) == 0 || got[0] != tc.wantID {
			t.Fatalf("LIKE fallback query %q got %v, want %q", tc.query, got, tc.wantID)
		}
	}
	upperGreek := native(t, goPath, []record{{"op": "events", "options": record{"query": "ΟΣΟΣ"}}})
	same(t, rowIDs(t, upperGreek[0], "eventId"), []string{})
}

func TestJSONSearchEscapingAndBackfill(t *testing.T) {
	goPath := filepath.Join(t.TempDir(), "go.sqlite")
	cp := checkpoint("json", 1, 1, "done", "plain")
	cp["nextActions"] = []string{"<alpha>&", "\u2028", "\u2029"}
	cp["artifacts"] = []string{"<artifact>"}
	literal := checkpoint("literal", 2, 2, "literal", "plain")
	literal["nextActions"] = []string{`\u2028`, `\u2029`}
	native(t, goPath, []record{{"op": "checkpoint", "row": cp}, {"op": "checkpoint", "row": literal}})

	verify := func(phase string) {
		out := native(t, goPath, []record{
			{"op": "checkpoints", "options": record{"query": "alpha", "statuses": []string{"done"}}},
			{"op": "checkpoints", "options": record{"query": "artifact", "statuses": []string{"done"}}},
			{"op": "checkpoints", "options": record{"query": "u003c", "statuses": []string{"done"}}},
			{"op": "checkpoints", "options": record{"query": "u003e", "statuses": []string{"done"}}},
			{"op": "checkpoints", "options": record{"query": "u0026", "statuses": []string{"done"}}},
			{"op": "checkpoints", "options": record{"query": "u2028", "statuses": []string{"done"}}},
			{"op": "checkpoints", "options": record{"query": "u2028", "statuses": []string{"literal"}}},
			{"op": "checkpoints", "options": record{"query": "u2029", "statuses": []string{"literal"}}},
		})
		same(t, rowIDs(t, out[0], "checkpointId"), []string{"json"})
		same(t, rowIDs(t, out[1], "checkpointId"), []string{"json"})
		// JSON serialization must not HTML-escape <, >, or & into \u003c/\u003e/\u0026.
		for _, idx := range []int{2, 3, 4, 5} {
			if got := rowIDs(t, out[idx], "checkpointId"); len(got) != 0 {
				t.Fatalf("%s: unexpected HTML/separator escape hit at %d: %v", phase, idx, got)
			}
		}
		same(t, rowIDs(t, out[6], "checkpointId"), []string{"literal"})
		same(t, rowIDs(t, out[7], "checkpointId"), []string{"literal"})
	}

	verify("after-upsert")
	// Backfill from JSON columns preserves the exact same search contract.
	execRawSQL(t, goPath, "DELETE FROM checkpoints_fts;")
	verify("after-backfill")
}

func TestRawSQLiteInvalidUTF8Sanitization(t *testing.T) {
	goPath := filepath.Join(t.TempDir(), "go.sqlite")
	native(t, goPath, []record{{"op": "event", "row": event("raw", 1, 1, "note", "initial", []string{})}})

	// Invalid UTF-8 sequences in SQLite TEXT are sanitized to valid UTF-8 on read
	// (using U+FFFD replacement) without failing or corrupting surrounding data.
	cases := []struct {
		name     string
		hex      string
		wantText string
	}{
		{"truncated-3byte", "E282", "\ufffd"},
		{"truncated-followed-by-ascii", "E28241", "\ufffdA"},
		{"truncated-4byte", "F09F98", "\ufffd"},
		{"overlong-nul", "C080", "\ufffd\ufffd"},
		{"out-of-range", "F4908080", "\ufffd\ufffd\ufffd\ufffd"},
		{"bom", "EFBBBF", "\ufeff"},
		{"embedded-nul", "610062", "a\x00b"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			execRawSQL(t, goPath, "UPDATE events SET text=CAST(X'"+tc.hex+"' AS TEXT), turn_json=CAST(X'7B2278223A22"+tc.hex+"227D' AS TEXT);")
			got := native(t, goPath, []record{{"op": "get", "id": "raw"}})
			row := got[0].(map[string]any)
			text := row["text"].(string)
			if !utf8.ValidString(text) {
				t.Fatalf("decoded text is not valid UTF-8: %q", text)
			}
			same(t, text, tc.wantText)
		})
	}
}
