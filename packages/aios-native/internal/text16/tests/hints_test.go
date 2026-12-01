package text16_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Keep hint properties separate from the existing five-bit predicate record:
// each new predicate has one byte per code point, with only values 0 and 1.
const hintOracle = `
const {createHash}=await import('node:crypto');
const versions=process.versions;
if(!versions.node.startsWith('24.16.')||versions.unicode!=='17.0'){
  console.log(JSON.stringify({blocked:'Node 24.16 with Unicode 17.0 required',versions}));
}else{
  const count=0x110000,unspaced=Buffer.alloc(count),separator=Buffer.alloc(count);
  let unspacedCount=0,separatorCount=0;
  for(let cp=0;cp<count;cp++){
    const text=String.fromCodePoint(cp);
    unspaced[cp]=Number(/[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]/u.test(text));
    separator[cp]=Number(/[\p{P}\p{S}]/u.test(text));
    unspacedCount+=unspaced[cp];separatorCount+=separator[cp];
  }
  console.log(JSON.stringify({versions,codePoints:count,unspacedChecks:count,separatorChecks:count,
    unspacedCount,separatorCount,unspacedHash:createHash('sha256').update(unspaced).digest('hex'),
    separatorHash:createHash('sha256').update(separator).digest('hex')}));
}`

func TestMemoHintUnicode17ExhaustiveNodeDifferential(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", hintOracle)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("BLOCKED: memo hint Unicode 17 oracle unavailable: %v: %s", err, output)
	}
	var want struct {
		Blocked                                     string
		Versions                                    map[string]string
		CodePoints, UnspacedChecks, SeparatorChecks int
		UnspacedCount, SeparatorCount               int
		UnspacedHash, SeparatorHash                 string
	}
	if err := json.Unmarshal(output, &want); err != nil {
		t.Fatalf("invalid hint oracle output: %v: %s", err, output)
	}
	if want.Blocked != "" || !strings.HasPrefix(want.Versions["node"], "24.16.") || want.Versions["unicode"] != "17.0" {
		t.Fatalf("BLOCKED: Node 24.16/Unicode 17 baseline required: %s: %v", want.Blocked, want.Versions)
	}
	const count = 0x110000
	if want.CodePoints != count || want.UnspacedChecks != count || want.SeparatorChecks != count {
		t.Fatalf("hint corpus narrowed: codepoints=%d unspaced=%d separators=%d", want.CodePoints, want.UnspacedChecks, want.SeparatorChecks)
	}
	unspaced, separator := make([]byte, count), make([]byte, count)
	unspacedCount, separatorCount := 0, 0
	for cp := rune(0); cp < count; cp++ {
		if text16.IsUnspacedScript(cp) {
			unspaced[cp] = 1
			unspacedCount++
		}
		if text16.IsPunctuationOrSymbol(cp) {
			separator[cp] = 1
			separatorCount++
		}
	}
	for _, check := range []struct {
		name, wantHash string
		bits           []byte
		got, want      int
	}{
		{"three-script union", want.UnspacedHash, unspaced, unspacedCount, want.UnspacedCount},
		{"P/S union", want.SeparatorHash, separator, separatorCount, want.SeparatorCount},
	} {
		digest := sha256.Sum256(check.bits)
		if gotHash := hex.EncodeToString(digest[:]); gotHash != check.wantHash || check.got != check.want {
			t.Errorf("%s: got %s/count%d Node %s/count%d", check.name, gotHash, check.got, check.wantHash, check.want)
		}
	}
	t.Logf("Node %s ICU %s Unicode %s: unspaced_checks=%d separator_checks=%d matches=%d/%d unspaced=%s separator=%s", want.Versions["node"], want.Versions["icu"], want.Versions["unicode"], want.UnspacedChecks, want.SeparatorChecks, unspacedCount, separatorCount, want.UnspacedHash, want.SeparatorHash)
}

func TestMemoHintPredicateBoundsAndScriptDistinctions(t *testing.T) {
	for _, r := range []rune{-1, -0x80000000, 0x110000, 0x7fffffff, 0xd800, 0xdfff} {
		if text16.IsUnspacedScript(r) || text16.IsPunctuationOrSymbol(r) {
			t.Fatalf("invalid/unpaired rune U+%X classified as a hint property", r)
		}
	}
	for _, r := range []rune{0x4e00, 0x3042, 0x30a2, 0x323b0, 0x1b001} {
		if !text16.IsUnspacedScript(r) || !text16.IsCJKScript(r) {
			t.Fatalf("unspaced Script member missing U+%X", r)
		}
	}
	if text16.IsUnspacedScript(0xac00) || !text16.IsCJKScript(0xac00) {
		t.Fatal("Hangul distinction changed")
	}
	for _, r := range []rune{0x30fc, 0x3099, 'A'} {
		if text16.IsUnspacedScript(r) {
			t.Fatalf("Script_Extensions or another Script included U+%X", r)
		}
	}
	for _, r := range []rune{'!', '_', '+', '$', 0x1f600, 0x1f3fb, 0x1f6d8} {
		if !text16.IsPunctuationOrSymbol(r) {
			t.Fatalf("P/S member missing U+%X", r)
		}
	}
	for _, r := range []rune{' ', 'A', '0', 0x3099, 0x200d, 0xfe0f, 0x20e3} {
		if text16.IsPunctuationOrSymbol(r) {
			t.Fatalf("non-P/S category included U+%X", r)
		}
	}
}
