package text16_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/cli"
	query "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	cstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func numericStrings() []string {
	values := []string{"", " ", "-0", "+0", "-0.0", "-.0", ".5", "1.", "01", "077", "08",
		"Infinity", "+Infinity", "-Infinity", "NaN", "nan", "Inf", "+Inf", "-Inf", "infinity", "INFINITY",
		"1e400", "-1e400", "1e-400", "-1e-400", "0e9999999999999999999999999", "-0e9999999999999999999999999",
		"4.9406564584124654e-324", "2.4703282292062327e-324", "2.4703282292062328e-324",
		"1.7976931348623157e308", "1.7976931348623158e308", "1.7976931348623159e308",
		"9007199254740993", "9007199254740995", "1.00000000000000011102230246251565404236316680908203125",
		"1.000000000000000111022302462515654042363166809082031251",
		"+", "-", ".", "+.", "1e", "1e+", "1e-", "1e 2", "1 2", "1\x00", "1\n2", "1_0", "1_0.2", "0x1p2", "0X1P+2",
		"0x", "0b", "0o", "0x+1", "0x-1", "0x:", "0x?", "0b2", "0o8", "0xg", "0b1_0", "0o1_0", "0x1_0",
		"+0x10", "-0x10", "+0b10", "-0b10", "+0o10", "-0o10", "0x1.0", "0b1.0", "0o1e2", "０１", "١٢",
		"\u00851", "1\u0085", "\ufeff1\ufeff", "\u180e1", "\u200b1", "\u20281\u2029", "\ufeff \ufeff-0 \ufeff",
		text16.FromUnits([]uint16{0xd800}), "1" + text16.FromUnits([]uint16{0xdfff})}
	for _, sign := range []string{"", "+", "-"} {
		for _, integer := range []string{"", "0", "00", "1", "12345", "9007199254740993"} {
			for _, fraction := range []string{"", ".", ".0", ".5", ".00001"} {
				for _, exponent := range []string{"", "e0", "E+3", "e-324", "e309", "e-999999999999", "e+999999999999"} {
					values = append(values, sign+integer+fraction+exponent)
				}
			}
		}
	}
	for _, width := range []uint{1, 52, 53, 54, 63, 64, 127, 255, 1023, 1024, 1025, 4096} {
		power := new(big.Int).Lsh(big.NewInt(1), width)
		for _, delta := range []int64{-3, -1, 0, 1, 3} {
			integer := new(big.Int).Add(power, big.NewInt(delta))
			if integer.Sign() < 0 {
				continue
			}
			for _, base := range []int{2, 8, 16} {
				prefix := map[int]string{2: "0b", 8: "0o", 16: "0x"}[base]
				raw := prefix + integer.Text(base)
				values = append(values, raw, strings.ToUpper(raw), prefix+"000"+integer.Text(base))
			}
		}
	}
	for _, raw := range []string{"0", "-0", "1.5", "0x10", "0b10", "0o10", "Infinity", "invalid"} {
		for _, r := range []rune{'\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2000, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff, 0x85, 0x180e, 0x200b} {
			values = append(values, string(r)+raw+string(r))
		}
	}
	return values
}

func numberClass(n float64) (string, string) {
	switch {
	case math.IsNaN(n):
		return "NaN", ""
	case math.IsInf(n, 1):
		return "+Infinity", ""
	case math.IsInf(n, -1):
		return "-Infinity", ""
	case n == 0 && math.Signbit(n):
		return "-0", fmt.Sprintf("%016x", math.Float64bits(n))
	default:
		return "finite", fmt.Sprintf("%016x", math.Float64bits(n))
	}
}

func TestECMAScriptNumberAndWhitespaceAgainstNode(t *testing.T) {
	values := numericStrings()
	encoded, err := text16.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
import {createHash} from 'node:crypto';
if(!process.versions.node.startsWith('24.16.'))throw new Error('BLOCKED: Node 24.16 required');
let raw='';for await(const part of process.stdin)raw+=part;
const inputs=JSON.parse(raw),count=0x110000,white=Buffer.alloc(count);let members=0;
for(let cp=0;cp<count;cp++){white[cp]=Number(/\s/u.test(String.fromCodePoint(cp)));members+=white[cp];}
const values=inputs.map(s=>{const n=Number(s),b=Buffer.alloc(8);b.writeDoubleBE(n);
 return {kind:Number.isNaN(n)?'NaN':n===Infinity?'+Infinity':n===-Infinity?'-Infinity':Object.is(n,-0)?'-0':'finite',
 bits:Number.isFinite(n)?b.toString('hex'):'',trim:s.trim()};});
console.log(JSON.stringify({node:process.versions.node,unicode:process.versions.unicode,values,whiteChecks:count,members,
 whiteHash:createHash('sha256').update(white).digest('hex')}));`)
	command.Stdin = bytes.NewReader(encoded)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node coercion oracle: %v: %s", err, output)
	}
	var want struct {
		Node, Unicode, WhiteHash string
		WhiteChecks, Members     int
		Values                   []struct{ Kind, Bits, Trim string }
	}
	if err := text16.Unmarshal(output, &want); err != nil || len(want.Values) != len(values) || !strings.HasPrefix(want.Node, "24.16.") || want.WhiteChecks != 0x110000 {
		t.Fatalf("invalid/narrowed oracle: %v, node=%s values=%d whitespace=%d", err, want.Node, len(want.Values), want.WhiteChecks)
	}
	for i, raw := range values {
		for _, parser := range []struct {
			name  string
			parse func(string) float64
		}{{"shared", text16.ParseNumber}, {"query string", func(s string) float64 { return query.Number(s) }}} {
			kind, bits := numberClass(parser.parse(raw))
			if kind != want.Values[i].Kind || bits != want.Values[i].Bits {
				t.Fatalf("%s input %q: %s/%s Node %s/%s", parser.name, raw, kind, bits, want.Values[i].Kind, want.Values[i].Bits)
			}
		}
		if got := text16.TrimSpace(raw); got != want.Values[i].Trim {
			t.Fatalf("trim %q: %q Node %q", raw, got, want.Values[i].Trim)
		}
	}
	white, members := make([]byte, 0x110000), 0
	for r := rune(0); r < 0x110000; r++ {
		if text16.IsSpace(r) {
			white[r] = 1
			members++
		}
	}
	digest := sha256.Sum256(white)
	if hex.EncodeToString(digest[:]) != want.WhiteHash || members != want.Members || members != 25 {
		t.Fatalf("complete whitespace corpus: hash=%x Node=%s members=%d/%d", digest, want.WhiteHash, members, want.Members)
	}
	for _, r := range []rune{-1, -0x80000000, 0x110000, 0x7fffffff} {
		if text16.IsSpace(r) {
			t.Fatalf("invalid rune U+%X is whitespace", r)
		}
	}
	t.Logf("Node %s Unicode %s: numeric_strings=%d shared+query class/finite-bits/negative-zero match; trim_checks=%d whitespace_checks=%d members=%d sha256=%s", want.Node, want.Unicode, len(values), len(values), want.WhiteChecks, members, want.WhiteHash)
}

func TestContextDBMixedRadixCountersPreserveSQLiteHistory(t *testing.T) {
	ctx := context.Background()
	data, err := cstore.Open(cstore.Config{Workspace: t.TempDir(), Env: map[string]string{}, IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = data.Close() })
	if _, err := data.CreateSession(ctx, contextdb.Record{"sessionId": "numeric", "agent": "test", "project": "test", "goal": "history"}); err != nil {
		t.Fatal(err)
	}
	texts := []string{"original one", "original two", "after binary counter"}
	for _, text := range texts[:2] {
		if _, err := data.AppendEvent(ctx, contextdb.Record{"sessionId": "numeric", "role": "user", "text": text}); err != nil {
			t.Fatal(err)
		}
	}
	statePath := data.SessionPaths("numeric").State
	state, err := cstore.ReadJSON(statePath)
	if err != nil {
		t.Fatal(err)
	}
	state["lastEventSeq"], state["lastCheckpointSeq"], state["futureField"] = "0b10", "0o10", "retained"
	encoded, err := text16.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	appended, err := data.AppendEvent(ctx, contextdb.Record{"sessionId": "numeric", "role": "user", "text": texts[2]})
	if err != nil || appended["seq"] != float64(3) {
		t.Fatalf("binary counter: %#v %v", appended, err)
	}
	checkpoint, err := data.WriteCheckpoint(ctx, contextdb.Record{"sessionId": "numeric", "summary": "octal counter"})
	if err != nil || checkpoint["seq"] != float64(9) {
		t.Fatalf("octal counter: %#v %v", checkpoint, err)
	}
	state, err = cstore.ReadJSON(statePath)
	if err != nil || query.Number(state["lastEventSeq"]) != 3 || query.Number(state["lastCheckpointSeq"]) != 9 || state["futureField"] != "retained" {
		t.Fatalf("state lost: %#v %v", state, err)
	}
	canonical, err := data.ReadSessionEvents(ctx, "numeric")
	if err != nil || len(canonical) != 3 {
		t.Fatalf("canonical history: %#v %v", canonical, err)
	}
	indexed, err := data.Index.SearchEvents(ctx, contextdb.SearchOptions{SessionID: "numeric", Limit: 10})
	if err != nil || len(indexed) != 3 {
		t.Fatalf("indexed history: %#v %v", indexed, err)
	}
	sort.Slice(indexed, func(i, j int) bool { return query.Number(indexed[i]["seq"]) < query.Number(indexed[j]["seq"]) })
	for i := range texts {
		if query.Number(canonical[i]["seq"]) != float64(i+1) || canonical[i]["text"] != texts[i] || indexed[i]["eventId"] != fmt.Sprintf("numeric#%d", i+1) || indexed[i]["text"] != texts[i] {
			t.Fatalf("history changed: canonical=%#v indexed=%#v", canonical, indexed)
		}
	}
	t.Log("real SQLite: canonical seqs=[1,2,3], indexed IDs=[numeric#1,numeric#2,numeric#3], checkpoint=9, unknown state retained")
}

func TestContextDBCLIWhitespaceAndNumericFlags(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	run := func(args ...string) contextdb.Record {
		t.Helper()
		var output bytes.Buffer
		if err := cli.Run(context.Background(), append(args, "--workspace", workspace), &output); err != nil {
			t.Fatal(err)
		}
		var result contextdb.Record
		if err := text16.Unmarshal(output.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	created := run("session:new", "--agent", "test", "--project", "test", "--goal", "flags", "--session-id", "cli", "--tags", "\ufeffGo\ufeff, SQL ,\u0085NEL\u0085")
	if got := query.String(created["tags"]); got != "Go,SQL,\u0085NEL\u0085" {
		t.Fatalf("CSV whitespace: %q", got)
	}
	meta, err := cstore.ReadJSON(filepath.Join(workspace, ".aios", "context-db", "sessions", "cli", "meta.json"))
	if err != nil || query.String(meta["tags"]) != query.String(created["tags"]) {
		t.Fatalf("stored tags: %#v %v", meta, err)
	}
	for i, test := range []struct {
		raw  string
		want float64
	}{{"2", 2}, {" +2 ", 2}, {"2e0", 2}, {"0x2", 2}, {"0b10", 2}, {"0o10", 8}, {"2.9", 2}, {" ", 0}, {"\ufeff1\ufeff", 1}, {"\ufeff \ufeff1 \ufeff", 1}, {"\u00851", -1}, {"1\u0085", -1}, {"invalid", -1}, {"Infinity", -1}, {"1e400", -1}, {"-1", -1}, {"+0x2", -1}, {"0x1p2", -1}, {"1_0", -1}} {
		row := run("checkpoint", "--session", "cli", "--summary", fmt.Sprintf("case %d", i), "--retry-count", test.raw)
		stored, err := cstore.ReadJSONL(filepath.Join(workspace, ".aios", "context-db", "sessions", "cli", "l1-checkpoints.jsonl"))
		if err != nil || len(stored) != i+1 {
			t.Fatalf("stored checkpoints: %d %v", len(stored), err)
		}
		for _, record := range []contextdb.Record{row, stored[i]} {
			telemetry := query.Object(record["telemetry"])
			if test.want < 0 && len(telemetry) != 0 || test.want >= 0 && query.Number(query.Field(telemetry, "retryCount")) != test.want {
				t.Fatalf("CLI input %q: telemetry=%#v want retry=%v", test.raw, telemetry, test.want)
			}
		}
	}
	t.Log("public cli.Run: BOM/NEL CSV and 19 numeric flag cases match production result and stored checkpoint")
}
