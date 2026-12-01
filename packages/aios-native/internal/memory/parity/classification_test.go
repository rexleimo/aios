package parity

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
)

func TestUnicode17MemoLexicalDifferential(t *testing.T) {
	inputs := []string{
		"Ɤ_client", "Ᲊ-agent", "Ꟍ.foo", "Ꟛ-case", "ᲊΣ α",
		"\U00010d40\U00010d41", "garay_\U00010d40\U00010d49", "\U00010d50Σ",
		"\U0002ebf0", "\U000323b0", "汉\U000323b0", "\u0345Σ",
		"ー", "\u3099", "a.b-c _",
	}
	repo, err := filepath.Abs(filepath.Join("..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var want [][]string
	nodeJSON(t, map[string]any{"repo": repo, "inputs": inputs}, `if(process.versions.unicode!=='17.0'||!process.versions.node.startsWith('24.'))throw new Error('BLOCKED: Node 24/Unicode 17 required');const {pathToFileURL}=await import('node:url');const path=await import('node:path');const mod=await import(pathToFileURL(path.join(input.repo,'scripts/lib/memory/memo/storage/views/query.mjs')));console.log(JSON.stringify(input.inputs.map(x=>[...mod.tokenizeForMatch(x)])));`, &want)
	for i, input := range inputs {
		got, err := recall.TokenizeForMatch(input)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want[i]) {
			t.Errorf("tokenize %q: got %q want %q", input, got, want[i])
		}
	}
	// Pure-Go CJK tokenization retains the full Han run plus overlapping bigrams without an external ICU dictionary.
	cjkGot, err := recall.TokenizeForMatch("中文 中文 abc 数据库")
	if err != nil {
		t.Fatal(err)
	}
	cjkWant := []string{"中文", "abc", "数据库", "数据", "据库"}
	if !reflect.DeepEqual(cjkGot, cjkWant) {
		t.Errorf("tokenize CJK: got %q want %q", cjkGot, cjkWant)
	}
}
