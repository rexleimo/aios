package parity

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/icu"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestFullRootIdentifierLowercaseAgainstNode(t *testing.T) {
	inputs := []string{"ΟΣ", "ΟΣΑ", "Σ", "AΣ", "AΣ\u0301", "AΣ\u0301A", "AΣ'", "AΣ'A", "AΣ\u034f", "AΣ\u200d", "İIıi", "𐐀𐐁", "ＡΣ", "AΣ\x00", "\ufeff ΟΣ \ufeff", "AΣ" + text16.FromUnits([]uint16{0xd800}), "A" + text16.FromUnits([]uint16{0xd800}) + "Σ", "ΟΣ" + text16.FromUnits([]uint16{0xdc00}), "Ɤ", "Ᲊ", "Ꟍ", "Ꟛ", "ᲊΣ", "AΣᲊ", "\u0345Σ", "A\u0897Σ", "\U00010d50Σ"}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.IsUpper(r) {
			inputs = append(inputs, string(r), "A"+string(r)+"Σ\u034f", "AΣ\u0301"+string(r))
		}
	}
	var want []string
	nodeJSON(t, inputs, `if(process.versions.unicode!=='17.0'||!process.versions.node.startsWith('24.'))throw new Error('BLOCKED: Node 24/Unicode 17 required');console.log(JSON.stringify(input.map(x=>x.trim().toLowerCase())));`, &want)
	t.Logf("Node full root lowercase differential: %d strings; Go Unicode %s", len(inputs), unicode.Version)
	for i, input := range inputs {
		if got := store.NormalizeAgent(input); got != want[i] {
			t.Errorf("root lowercase %x: got %x want %x", text16.Units(input), text16.Units(got), text16.Units(want[i]))
		}
	}
	// No ICU library may be loaded merely for public identifier normalization or
	// an ordinary file append, even when Unicode casing needs contextual mappings.
	missingICU := t.TempDir()
	t.Setenv("AIOS_ICU_LIBRARY_DIR", missingICU)
	s, err := store.Open(store.Config{Workspace: t.TempDir(), Env: map[string]string{"AIOS_ICU_LIBRARY_DIR": missingICU}})
	if err != nil {
		t.Fatal(err)
	}
	for _, storage := range []string{"file", "split"} {
		for _, agent := range []string{"ASCII-Agent", "ΟΣ", "Another-Agent", "Ɤ", "Ᲊ", "Ꟍ", "Ꟛ", "ᲊΣ", "AΣᲊ", "\u0345Σ"} {
			row, err := s.Append(context.Background(), map[string]any{"storage": storage, "text": "repairneedle", "agent": agent})
			if err != nil {
				t.Fatalf("%s append should not initialize ICU: %v", storage, err)
			}
			if row["agent"] != store.NormalizeAgent(agent) {
				t.Fatal("append did not use canonical casing owner")
			}
		}
	}
}

func TestICUPreservesIncomingSurrogateUnits(t *testing.T) {
	u, err := icu.New()
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	hi := text16.FromUnits([]uint16{0xd800})
	lo := text16.FromUnits([]uint16{0xdc00})
	cases := []struct {
		input string
		lower string
		words []string
	}{
		{hi, hi, []string{}},
		{lo, lo, []string{}},
		{"A" + hi + "Σ", "a" + hi + "σ", []string{"A", "Σ"}},
		{"ΟΣ" + lo, "ος" + lo, []string{"ΟΣ"}},
		{"中文" + hi + "İ😀\x00TAIL", "中文" + hi + "i\u0307😀\x00tail", []string{"中文", "İ", "TAIL"}},
	}
	for _, tc := range cases {
		if got := u.Lower(tc.input); got != tc.lower {
			t.Fatalf("ICU lowercase changed units: %x want %x", text16.Units(got), text16.Units(tc.lower))
		}
		words, err := u.Words(tc.input)
		if err != nil || !reflect.DeepEqual(words, tc.words) {
			t.Fatalf("ICU word units: %q want %q: %v", words, tc.words, err)
		}
		if got := u.Compare(tc.input, tc.input); got != 0 {
			t.Fatalf("ICU self-collation %x: %d want 0", text16.Units(tc.input), got)
		}
	}
	if got := u.Compare(hi, lo); got != -1 {
		t.Fatalf("ICU surrogate collation [d800]/[dc00]: %d want -1", got)
	}
	if got := u.Compare(lo, hi); got != 1 {
		t.Fatalf("ICU surrogate collation [dc00]/[d800]: %d want 1", got)
	}
	for i := range cases {
		for j := range cases {
			ab := u.Compare(cases[i].input, cases[j].input)
			ba := u.Compare(cases[j].input, cases[i].input)
			if ab != -ba {
				t.Fatalf("ICU collation antisymmetry %d/%d: %d vs %d", i, j, ab, ba)
			}
		}
	}
	if err := u.Err(); err != nil {
		t.Fatal(err)
	}
}

func TestLegacySplitTraversalAndStableTieAgainstJavaScript(t *testing.T) {
	s := fixture(t, "split")
	base := filepath.Join(s.MemoRoot, "split", "events", "default")
	for _, sample := range []struct{ file, id, word string }{{"a.json", "memo:é", "alpha"}, {"B.json", "memo:é", "bravo"}} {
		encoded, err := text16.Marshal(map[string]any{"eventId": sample.id, "text": "repairneedle " + sample.word, "ts": "2020-01-01T00:00:00.000Z"})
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
	// Compare recursive directory traversal with the actual JS filesystem owner.
	for _, file := range []string{"a-dir/z.json", "a-dir/A.json", "b-dir/inner/x.json", "b-dir/a.json", "É.json", "z.json"} {
		encoded, _ := text16.Marshal(map[string]any{"text": file, "ts": "2020-01-01T00:00:00Z"})
		put(t, filepath.Join(base, filepath.FromSlash(file)), string(encoded))
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	nodeJSON(t, map[string]any{"repo": repo, "root": base}, `const {pathToFileURL}=await import('node:url');const path=await import('node:path');const fs=await import('node:fs/promises');const mod=await import(pathToFileURL(path.join(input.repo,'scripts/lib/memory/memo/storage/base/fs-io.mjs')));const files=await mod.collectRecursiveFiles(input.root,p=>p.endsWith('.json'));console.log(JSON.stringify(await Promise.all(files.map(async p=>JSON.parse(await fs.readFile(p,'utf8')).text))));`, &want)
	rows, err := s.Collect(context.Background(), "split", "default")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(rows))
	for i, row := range rows {
		got[i] = row["text"].(string)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recursive traversal got %q want %q", got, want)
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
