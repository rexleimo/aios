package parity

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

func TestRootIdentifierLowercase(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"ΟΣ", "ος"},
		{"ΟΣΑ", "οσα"},
		{"Σ", "σ"},
		{"AΣ", "aς"},
		{"AΣ\u0301", "aς\u0301"},
		{"AΣ\u0301A", "aσ\u0301a"},
		{"AΣ'", "aς'"},
		{"AΣ'A", "aσ'a"},
		{"İIıi", "i\u0307iıi"},
		{"𐐀𐐁", "𐐨𐐩"},
		{"ＡΣ", "ａς"},
		{"\ufeff ΟΣ \ufeff", "ος"},
		{"  Agent-Alpha  ", "agent-alpha"},
	}
	for _, tc := range cases {
		if got := store.NormalizeAgent(tc.input); got != tc.want {
			t.Errorf("NormalizeAgent(%q) = %q; want %q", tc.input, got, tc.want)
		}
	}
	// Public identifier normalization and ordinary appends never require an external ICU dir.
	missingICU := t.TempDir()
	t.Setenv("AIOS_ICU_LIBRARY_DIR", missingICU)
	s, err := store.Open(store.Config{Workspace: t.TempDir(), Env: map[string]string{"AIOS_ICU_LIBRARY_DIR": missingICU}})
	if err != nil {
		t.Fatal(err)
	}
	for _, storage := range []string{"file", "split"} {
		for _, agent := range []string{"ASCII-Agent", "ΟΣ", "Another-Agent", "İ-Agent"} {
			row, err := s.Append(context.Background(), map[string]any{"storage": storage, "text": "repairneedle", "agent": agent})
			if err != nil {
				t.Fatalf("%s append failed without external ICU: %v", storage, err)
			}
			if row["agent"] != store.NormalizeAgent(agent) {
				t.Fatalf("append agent %q != normalized %q", row["agent"], store.NormalizeAgent(agent))
			}
		}
	}
}

func TestICULowerWordsAndCollation(t *testing.T) {
	u, err := icu.New()
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	cases := []struct {
		input string
		lower string
		words []string
	}{
		{"Hello World", "hello world", []string{"Hello", "World"}},
		{"ΟΣΑ", "οσα", []string{"ΟΣΑ"}},
		{"中文 İ😀 TAIL", "中文 i\u0307😀 tail", []string{"中文", "İ", "TAIL"}},
	}
	for _, tc := range cases {
		if got := u.Lower(tc.input); got != tc.lower {
			t.Fatalf("Lower(%q) = %q; want %q", tc.input, got, tc.lower)
		}
		words, err := u.Words(tc.input)
		if err != nil || !reflect.DeepEqual(words, tc.words) {
			t.Fatalf("Words(%q) = %q (%v); want %q", tc.input, words, err, tc.words)
		}
		if got := u.Compare(tc.input, tc.input); got != 0 {
			t.Fatalf("Compare self %q = %d; want 0", tc.input, got)
		}
	}
	for i := range cases {
		for j := range cases {
			ab := u.Compare(cases[i].input, cases[j].input)
			ba := u.Compare(cases[j].input, cases[i].input)
			if ab != -ba {
				t.Fatalf("collation antisymmetry %d/%d: %d vs %d", i, j, ab, ba)
			}
		}
	}
	if err := u.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestSplitRecursiveTraversalAndCollation(t *testing.T) {
	s := fixture(t, "split")
	base := filepath.Join(s.MemoRoot, "split", "events", "default")
	for _, sample := range []struct{ file, id, word string }{{"a.json", "memo:é", "alpha"}, {"B.json", "memo:e\u0301", "bravo"}} {
		encoded, err := json.Marshal(map[string]any{"eventId": sample.id, "text": "repairneedle " + sample.word, "ts": "2020-01-01T00:00:00.000Z"})
		if err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(base, sample.file), string(encoded))
	}
	results, err := recall.Search(context.Background(), s, recall.Options{Query: "repairneedle", Sources: []string{"memory"}})
	if err != nil || len(results) != 2 {
		t.Fatalf("split recall: %#v: %v", results, err)
	}
	if !strings.HasSuffix(results[0].Text, "bravo") || !strings.HasSuffix(results[1].Text, "alpha") {
		t.Fatalf("stable canonical-equivalent ID tie changed: %#v", results)
	}
	files := []string{"a-dir/z.json", "a-dir/A.json", "b-dir/inner/x.json", "b-dir/a.json", "É.json", "z.json"}
	for _, file := range files {
		encoded, _ := json.Marshal(map[string]any{"text": file, "ts": "2020-01-01T00:00:00Z"})
		put(t, filepath.Join(base, filepath.FromSlash(file)), string(encoded))
	}
	rows, err := s.Collect(context.Background(), "split", "default")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(files)+2 {
		t.Fatalf("expected %d rows, got %d", len(files)+2, len(rows))
	}
	// Verify deterministic ordering across repeated Collect calls.
	rowsAgain, err := s.Collect(context.Background(), "split", "default")
	if err != nil {
		t.Fatal(err)
	}
	got1, got2 := make([]string, len(rows)), make([]string, len(rowsAgain))
	for i := range rows {
		got1[i] = rows[i]["text"].(string)
		got2[i] = rowsAgain[i]["text"].(string)
	}
	if !reflect.DeepEqual(got1, got2) {
		t.Fatalf("non-deterministic split traversal:\n1: %q\n2: %q", got1, got2)
	}
}

func TestSplitCollationWorksWithoutICUDirectory(t *testing.T) {
	root := t.TempDir()
	s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_ICU_LIBRARY_DIR": t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"B.json", "a.json"} {
		put(t, filepath.Join(s.MemoRoot, "split", "events", "default", file), `{"text":"`+file+`"}`)
	}
	rows, err := s.Collect(context.Background(), "split", "default")
	if err != nil {
		t.Fatalf("pure-Go split collation must succeed without external ICU dir: %v", err)
	}
	if len(rows) != 2 || rows[0]["text"] != "a.json" || rows[1]["text"] != "B.json" {
		t.Fatalf("unexpected pure-Go split collation order: %#v", rows)
	}
}
