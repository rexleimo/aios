package interception_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	i "github.com/rexleimo/aios/packages/aios-native/internal/interception"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

func TestEnginePublicOracleAndFiles(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	cases := []string{
		`{"request":{"kind":"mcp.tools_call","host":"fixture","sessionId":"fixture","cwd":"fixture-cwd","payload":{"output":"Result from src/native.ts\nError: synthetic failure","exitCode":1,"toolName":"fixture_tool"}}}`,
		`{"request":{"kind":" agent.post_receive ","host":" \ufeff ","sessionId":" ../bad/😀 ","cwd":"fixture-cwd","payload":{"stdout":{"z":1,"2":"two","1":1,"z":2,"a":1000000000000000128,"s":"\ud800","lines":"\u2028\u2029"},"stderr":[1,null,"x"],"exit_code":" -17tail","command":{"x":1},"toolName":[1,2]},"metadata":{"clientId":{"k":1},"eventKind":77,"agentId":9,"hostLevel":{},"mode":[],"fallbackReason":true,"uncontrolled":true,"policyViolation":true,"complianceStatus":"audit","layer":"custom"},"capabilities":{"targetLevel":"L2"}},"thresholds":{"minRawBytes":0},"metrics":{"enabled":true}}`,
		`{"request":{"kind":3,"host":[],"sessionId":{},"payload":{"stdout":false,"stderr":true,"exitCode":2.5}},"thresholds":{"minRawBytes":null}}`,
		`{"request":{"kind":"shell","payload":{"output":"ok","exitCode":"0x10"}},"metrics":{"enabled":"true"}}`,
		`{"request":{"kind":"browser","payload":{"stdout":"","output":"ignored","status":true}},"thresholds":{"minRawBytes":"bad"},"metrics":{"enabled":true}}`,
		`{"request":{"kind":"agent.pre_send","payload":[1,2],"capabilities":{"effectiveLevel":"L1"},"metadata":{"uncontrolled":"true"}},"metrics":{"enabled":true}}`,
		`{"request":{"kind":"shell","payload":{"stdout":1e400,"stderr":-1e400}},"thresholds":{"minRawBytes":0},"metrics":{"enabled":true}}`,
		`{"request":{"kind":"shell","payload":{"result":{"z":1,"a":2,"2":2,"1":1},"exitCode":false}},"thresholds":{"minRawBytes":[]},"metrics":{"enabled":true}}`,
		`{}`,
		`{"request":[]}`, `{"request":null}`, `{"request":"x"}`, `{"request":{}}`,
	}
	for _, status := range []string{`null`, `""`, `false`, `[]`, `[3]`, `{}`, `1e400`, `"+2.9"`, `"-0"`, `"Infinity"`, `"12error"`, `-0`, `"  \ufeff-3xx"`} {
		cases = append(cases, fmt.Sprintf(`{"request":{"kind":"shell","payload":{"output":"\n\n","status":%s}},"thresholds":{"minRawBytes":0},"metrics":{"enabled":true}}`, status))
	}
	long := j.Obj(j.Field("request", j.Obj(j.Field("kind", j.Str("shell")), j.Field("cwd", j.Str("fixture-cwd")), j.Field("payload", j.Obj(j.Field("stdout", j.Str("Error src/a.ts:42\n"+strings.Repeat("PRIVATE_BINARY_BODY_SENTINEL", 100))), j.Field("exitCode", j.Num(1)))))), j.Field("metrics", parse(t, `{"enabled":true}`)))
	cases = append(cases, encode(t, long))
	for _, size := range []int{2047, 2048, 2049} {
		cases = append(cases, encode(t, j.Obj(j.Field("request", j.Obj(j.Field("kind", j.Str("shell")), j.Field("payload", j.Obj(j.Field("output", j.Str(strings.Repeat("x", size))))))), j.Field("metrics", parse(t, `{"enabled":true}`)))))
	}
	for n, input := range cases {
		t.Run(fmt.Sprint(n), func(t *testing.T) { differential(t, "tool-result", input, true) })
	}
}
func TestStateOverridesAndNodeRecall(t *testing.T) {
	for _, override := range []string{"relative-state", " .state/nested ", "absolute", "~/interception-fixture"} {
		t.Run(override, func(t *testing.T) {
			goRoot, nodeRoot := t.TempDir(), t.TempDir()
			goHome, nodeHome := t.TempDir(), t.TempDir()
			state := override
			if state == "absolute" {
				state = filepath.Join(goHome, "absolute-state")
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", state)
			t.Setenv("USERPROFILE", goHome)
			t.Setenv("HOME", goHome)
			input := `{"request":{"kind":"agent.post_receive","sessionId":"../😀/unsafe","cwd":"logical-cwd","payload":{"output":"\ud800 Raw body\udfff","command":"read","toolName":"fixture"}},"thresholds":{"minRawBytes":0},"metrics":{"enabled":true},"now":"` + fixedClock + `"}`
			actual, err := i.Transform(context.Background(), "tool-result", []byte(input), goRoot)
			if err != nil {
				t.Fatal(err)
			}
			goState, err := i.StateRoot(goRoot)
			if err != nil {
				t.Fatal(err)
			}
			ref := parse(t, string(actual)).Get("refs").Items[0].Get("ref_id").Text
			readInput := encode(t, j.Obj(j.Field("sessionId", j.Str("../😀/unsafe")), j.Field("refId", j.Str(ref))))
			read := oracle(t, []oracleCase{{"read-ref", readInput, goRoot}})[0]
			if read.Error != "" {
				t.Fatal(read.Error)
			}
			if parse(t, read.ValueJSON).Get("raw").Text != "� Raw body�" {
				t.Fatal(read.ValueJSON)
			}
			nodeState := state
			if override == "absolute" {
				nodeState = filepath.Join(nodeHome, "absolute-state")
			}
			t.Setenv("AIOS_PROJECT_STATE_DIR", nodeState)
			t.Setenv("USERPROFILE", nodeHome)
			t.Setenv("HOME", nodeHome)
			expected := oracle(t, []oracleCase{{"tool-result", input, nodeRoot}})[0]
			if expected.Error != "" {
				t.Fatal(expected.Error)
			}
			checkJSON(t, actual, expected.ValueJSON)
			nodeStateRoot, err := i.StateRoot(nodeRoot)
			if err != nil {
				t.Fatal(err)
			}
			compareFiles(t, goState, nodeStateRoot)
		})
	}
}
func TestWriteFailuresAndCancellation(t *testing.T) {
	root := t.TempDir()
	state := filepath.Join(root, "state-is-file")
	if err := os.WriteFile(state, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", state)
	for _, input := range []string{`{"request":{"kind":"shell","payload":{"output":"ok"}},"thresholds":{"minRawBytes":0}}`, `{"request":{"kind":"shell","payload":{"output":"ok"}},"metrics":{"enabled":true}}`} {
		if _, err := i.Transform(context.Background(), "tool-result", []byte(input), root); err == nil {
			t.Fatal("storage failure swallowed")
		}
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	now := func() time.Time { n, _ := time.Parse(time.RFC3339Nano, fixedClock); return n }
	e := i.New(i.Config{WorkspaceRoot: root, Now: now})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.Intercept(ctx, []byte(`{"kind":"shell"}`)); err != context.Canceled {
		t.Fatalf("cancellation %v", err)
	}
}

func TestStateRootPathResolutionPublicOracle(t *testing.T) {
	workspace := t.TempDir()
	cases := []string{"", ".", "relative/../state", "  \ufeffrelative-state\ufeff  ", "~", "~/nested/../state", `~\literal`, filepath.Join(workspace, "absolute")}
	if runtime.GOOS == "windows" {
		cases = append(cases, `\rooted-state`, "/rooted-state", filepath.VolumeName(workspace)+"relative-state", "C:drive-state", "C:", `\\server\share\state`)
	}
	for _, state := range cases {
		t.Run(state, func(t *testing.T) {
			t.Setenv("AIOS_PROJECT_STATE_DIR", state)
			actual, err := i.StateRoot(workspace)
			if err != nil {
				t.Fatal(err)
			}
			expected := oracle(t, []oracleCase{{"state-root", `{}`, workspace}})[0]
			if expected.Error != "" {
				t.Fatal(expected.Error)
			}
			if actual != parse(t, expected.ValueJSON).Text {
				t.Fatalf("Go %q JS %s", actual, expected.ValueJSON)
			}
		})
	}
}

func TestMetadataFailureLeavesRawAndDoesNotWriteMetrics(t *testing.T) {
	t.Setenv("AIOS_PROJECT_STATE_DIR", "")
	root := t.TempDir()
	input := `{"request":{"kind":"shell","sessionId":"partial","payload":{"output":"raw-evidence"}},"thresholds":{"minRawBytes":0},"metrics":{"enabled":true},"now":"` + fixedClock + `"}`
	packet, err := i.Transform(context.Background(), "tool-result", []byte(input), root)
	if err != nil {
		t.Fatal(err)
	}
	id := parse(t, string(packet)).Get("refs").Items[0].Get("ref_id").Text
	meta := filepath.Join(root, ".aios", "interception", "refs", "partial", id+".meta.json")
	metrics := filepath.Join(root, ".aios", "interception", "metrics", "partial.jsonl")
	if err = os.Remove(meta); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(metrics); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(meta, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = i.Transform(context.Background(), "tool-result", []byte(input), root); err == nil {
		t.Fatal("meta failure swallowed")
	}
	raw := strings.TrimSuffix(meta, ".meta.json") + ".raw"
	body, err := os.ReadFile(raw)
	if err != nil || string(body) != "raw-evidence" {
		t.Fatalf("partial raw %q %v", body, err)
	}
	if _, err = os.Stat(metrics); !os.IsNotExist(err) {
		t.Fatalf("metrics written after meta failure: %v", err)
	}
	result := oracle(t, []oracleCase{{"tool-result", input, root}})[0]
	if result.Error == "" {
		t.Fatal("Node did not report metadata failure")
	}
}
