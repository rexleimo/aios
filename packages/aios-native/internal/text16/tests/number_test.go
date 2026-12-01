package text16_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	query "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/query/value"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/sqlite"
	cstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type numberResult struct{ Text, JSON string }

func numberOracle(t *testing.T, values []float64) []numberResult {
	t.Helper()
	bits := make([]string, len(values))
	for i, value := range values {
		bits[i] = fmt.Sprintf("%016x", math.Float64bits(value))
	}
	encoded, _ := json.Marshal(bits)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", `
let raw='';process.stdin.setEncoding('utf8');for await(const part of process.stdin)raw+=part;
if(!process.versions.node.startsWith('24.16.'))throw new Error('BLOCKED: Node 24.16 numeric oracle required');
const values=JSON.parse(raw).map(bits=>Buffer.from(bits,'hex').readDoubleBE());
console.log(JSON.stringify({node:process.versions.node,values:values.map(n=>({text:String(n),json:JSON.stringify(n)}))}));`)
	command.Stdin = bytes.NewReader(encoded)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node numeric oracle: %v: %s", err, output)
	}
	var result struct {
		Node   string
		Values []numberResult
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.Values) != len(values) || !strings.HasPrefix(result.Node, "24.16.") {
		t.Fatalf("invalid Node numeric evidence: %s: %v", output, err)
	}
	t.Logf("Node %s numeric oracle: %d exact float64 bit patterns", result.Node, len(values))
	return result.Values
}

func finiteSamples() []float64 {
	values := []float64{}
	seen := map[uint64]bool{}
	add := func(n float64) {
		bits := math.Float64bits(n)
		if !seen[bits] && !math.IsNaN(n) && !math.IsInf(n, 0) {
			seen[bits] = true
			values = append(values, n)
		}
	}
	for _, n := range []float64{0, math.Copysign(0, -1), math.SmallestNonzeroFloat64, math.MaxFloat64, 1e-6, 1e21, 1e-7, 1e20, 1, 0.1, 1000000000000000128, 9007199254740992, math.Float64frombits(0x0010000000000000)} {
		for _, edge := range []float64{math.Nextafter(n, math.Inf(-1)), n, math.Nextafter(n, math.Inf(1))} {
			add(edge)
			add(-edge)
		}
	}
	random := rand.New(rand.NewSource(2726)) // Same seed as interception's existing JSON corpus.
	for added := 0; added < 4096; {
		before := len(values)
		add(math.Float64frombits(random.Uint64()))
		if len(values) != before {
			added++
		}
	}
	return values
}

func TestFiniteNumberFormattingAgainstNode(t *testing.T) {
	values := finiteSamples()
	want := numberOracle(t, values)
	formatters := []struct {
		name string
		call func(float64) string
	}{
		{"text16", text16.FiniteNumberString},
		{"interception", j.NumberString},
		{"contextdb query", func(n float64) string { return query.String(n) }},
	}
	for i, n := range values {
		for _, formatter := range formatters {
			if got := formatter.call(n); got != want[i].Text {
				t.Fatalf("%s bits=%016x: got %s Node %s", formatter.name, math.Float64bits(n), got, want[i].Text)
			}
		}
		encoded, err := j.Stringify(j.Num(n), 0)
		if err != nil || string(encoded) != want[i].JSON {
			t.Fatalf("JSON bits=%016x: got %s Node %s: %v", math.Float64bits(n), encoded, want[i].JSON, err)
		}
	}
}

func TestFiniteNumberStringPrecondition(t *testing.T) {
	for _, n := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("nonfinite helper input %v must panic", n)
				}
			}()
			_ = text16.FiniteNumberString(n)
		}()
	}
}

func TestNumberBoundaryPolicies(t *testing.T) {
	values := []float64{math.NaN(), math.Inf(1), math.Inf(-1)}
	want := numberOracle(t, values)
	for i, n := range values {
		if got := j.Num(n).JSString(); got != want[i].Text {
			t.Fatalf("interception nonfinite string: %s want %s", got, want[i].Text)
		}
		if got := query.String(n); got != want[i].Text {
			t.Fatalf("query nonfinite string: %s want %s", got, want[i].Text)
		}
		encoded, err := j.Stringify(j.Num(n), 0)
		if err != nil || string(encoded) != want[i].JSON {
			t.Fatalf("nonfinite JSON: %s want %s: %v", encoded, want[i].JSON, err)
		}
	}
	if got := query.String(json.Number("1e400")); got != want[1].Text {
		t.Fatalf("query overflow coercion changed: %s", got)
	}
	t.Run("memory tool numeric arguments", testMemoryNumberArguments)
	t.Run("store numeric session identifiers", testStoreNumberIdentifiers)
}

func testMemoryNumberArguments(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("AIOS_PROJECT_STATE_DIR", workspace)
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	service, err := memory.NewService(workspace)
	if err != nil {
		t.Fatal(err)
	}
	values := []float64{0, math.Copysign(0, -1), math.SmallestNonzeroFloat64, 1e-7, 1e-6, math.Nextafter(1e-6, 0), 1e20, math.Nextafter(1e21, 0), 1e21, math.MaxFloat64, math.Inf(1), math.Inf(-1)}
	want := numberOracle(t, values)
	for i, n := range values {
		raw := strconv.FormatFloat(n, 'g', -1, 64)
		if math.IsInf(n, 1) {
			raw = "1e400" // Valid JSON overflow reaches the existing Infinity guard.
		} else if math.IsInf(n, -1) {
			raw = "-1e400"
		}
		result, rpcError := service.Call(context.Background(), "memory_write", json.RawMessage(`{"text":`+raw+`}`))
		if rpcError != nil {
			t.Fatal(rpcError)
		}
		text, isError := numberToolResult(t, result)
		if n == 0 {
			if !isError || text != "memory tool error: text is required" {
				t.Fatalf("zero truthiness changed: %s error=%t", text, isError)
			}
		} else if isError || !strings.HasSuffix(text, " — "+want[i].Text) {
			t.Fatalf("numeric memory input %s: %s error=%t", raw, text, isError)
		}
	}
	for _, invalid := range []string{"NaN", "Infinity", "-Infinity"} {
		result, rpcError := service.Call(context.Background(), "memory_write", json.RawMessage(`{"text":`+invalid+`}`))
		if rpcError != nil {
			t.Fatal(rpcError)
		}
		text, isError := numberToolResult(t, result)
		if !isError || text != "memory tool error: invalid tool arguments" {
			t.Fatalf("invalid JSON number policy changed: %s error=%t", text, isError)
		}
	}
}

func numberToolResult(t *testing.T, value any) (string, bool) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Content []struct{ Text string }
		IsError bool
	}
	if err := text16.Unmarshal(encoded, &result); err != nil || len(result.Content) != 1 {
		t.Fatalf("invalid tool result: %s: %v", encoded, err)
	}
	return result.Content[0].Text, result.IsError
}

func testStoreNumberIdentifiers(t *testing.T) {
	store, err := cstore.Open(cstore.Config{Workspace: t.TempDir(), Env: map[string]string{}, IndexFactory: func(path string) (contextdb.Index, error) { return sqlite.Open(path) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	values := []float64{0, math.Copysign(0, -1), math.SmallestNonzeroFloat64, 1e-7, 1e-6, math.Nextafter(1e-6, 0), 1e20, math.Nextafter(1e21, 0), 1e21, math.MaxFloat64}
	oracle := numberOracle(t, values)
	cases := []struct {
		value any
		want  string
	}{}
	for i, value := range values {
		cases = append(cases, struct {
			value any
			want  string
		}{value, oracle[i].Text})
	}
	for _, test := range []struct {
		value any
		want  string
	}{{math.NaN(), "NaN"}, {math.Inf(1), "+Inf"}, {math.Inf(-1), "-Inf"}, {json.Number("1e400"), "1e400"}, {json.Number("NaN"), "NaN"}} {
		cases = append(cases, test)
	}
	for i, test := range cases {
		prefix := "case-" + strconv.Itoa(i)
		// Array coercion reaches stringValue even for falsy scalar zero/NaN.
		row, err := store.CreateSession(context.Background(), contextdb.Record{"sessionId": []any{prefix, test.value}, "agent": "number-test", "project": "test", "goal": "formatting"})
		if err != nil || row["sessionId"] != prefix+","+test.want {
			t.Fatalf("store number policy: got %#v want %s,%s: %v", row, prefix, test.want, err)
		}
	}
}
