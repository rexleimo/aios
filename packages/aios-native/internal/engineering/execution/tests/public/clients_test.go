package execution_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEXEC_A02_ActualNineInvocationsAndHermesAbsence(t *testing.T) {
	s := newScenario(t, "record")
	runner := clients.Runner{Process: clients.NativeProcess{}, Generation: &clients.GenerationCache{}}
	cases := []struct {
		id    string
		args  []string
		stdin int
	}{
		{"codex-cli", []string{"exec", "--fixture-extra", "space value", "-"}, 6},
		{"claude-code", []string{"--print", "PROMPT", "--fixture-extra", "space value"}, 0},
		{"gemini-cli", []string{"-p", "PROMPT", "--fixture-extra", "space value"}, 0},
		{"opencode-cli", []string{"run", "--agent", "aios-build", "--fixture-extra", "space value", "PROMPT"}, 0},
		{"grok-build", []string{"--always-approve", "-p", "PROMPT", "--fixture-extra", "space value"}, 0},
		{"workbuddy-agent", []string{"-p", "PROMPT", "--fixture-extra", "space value"}, 0},
		{"pi-coding-agent", []string{"-p", "--no-session", "--mode", "json", "PROMPT", "--fixture-extra", "space value"}, 0},
		{"zcode-cli", []string{"--mode", "yolo", "-p", "PROMPT", "--fixture-extra", "space value"}, 0},
		{"qoder-cli", []string{"--yolo", "-p", "PROMPT", "--fixture-extra", "space value"}, 0},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			result, err := runner.Invoke(context.Background(), clients.Input{Client: tc.id, Prompt: "PROMPT", ExtraArgs: []string{"--fixture-extra", "space value"}, Caller: s.launch()})
			if err != nil {
				t.Fatal(err)
			}
			defer closeCapture(t, result)
			if result.ExitCode != 0 {
				t.Fatalf("exit=%d diagnostics=%s", result.ExitCode, result.Diagnostics)
			}
			var call struct {
				Args       []string
				Cwd        string
				StdinBytes int
				Marker     string
			}
			if err := json.Unmarshal([]byte(result.ProtocolOutput), &call); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(call.Args, tc.args) || call.Cwd != s.caller || call.StdinBytes != tc.stdin || call.Marker != "synthetic" {
				t.Fatalf("invocation mismatch: %+v", call)
			}
			if !result.Capture.Proof.OwnedTreeGone || !result.Capture.Proof.InputJoined {
				t.Fatal("owner cleanup proof missing")
			}
		})
	}
	before := len(s.calls(t))
	result, err := runner.Invoke(context.Background(), clients.Input{Client: "hermes-agent", Prompt: "PROMPT", Caller: s.launch()})
	if err != nil || result.ExitCode != 1 || result.ProtocolOutput != "" || !strings.Contains(result.Output, "unsupported for one-shot") {
		t.Fatalf("Hermes changed: %+v %v", result, err)
	}
	if len(s.calls(t)) != before {
		t.Fatal("unsupported client was launched")
	}
}
func TestEXEC_A03_CodexExactConfigTokens(t *testing.T) {
	for _, value := range []string{"", "false", "off", "invalid", "true", "1", "YES", "on"} {
		t.Run(value, func(t *testing.T) {
			s := newScenario(t, "record")
			s.set("CTXDB_CODEX_DISABLE_MCP", value)
			result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "codex-cli", Prompt: "P", ExtraArgs: []string{"extra"}, Caller: s.launch()})
			if err != nil {
				t.Fatal(err)
			}
			defer closeCapture(t, result)
			var call struct{ Args []string }
			_ = json.Unmarshal([]byte(result.ProtocolOutput), &call)
			expected := []string{"exec", "extra", "-"}
			if value == "true" || value == "1" || value == "YES" || value == "on" {
				expected = []string{"exec", "-c", "mcp_servers={}", "-c", "features.rmcp_client=false", "extra", "-"}
			}
			if !reflect.DeepEqual(expected, call.Args) {
				t.Fatalf("%v != %v", call.Args, expected)
			}
		})
	}
}
func TestEXEC_A04_OpenCodeStrictOverrides(t *testing.T) {
	for _, major := range []string{"1", "2", "invalid"} {
		t.Run(major, func(t *testing.T) {
			s := newScenario(t, "record")
			s.set("AIOS_OPENCODE_CLI_GENERATION", major)
			result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "opencode-cli", Prompt: "  trim me  ", ExtraArgs: []string{"--agent", "foreign", "--agent=other"}, Caller: s.launch()})
			if err != nil {
				t.Fatal(err)
			}
			defer closeCapture(t, result)
			var call struct{ Args []string }
			_ = json.Unmarshal([]byte(result.ProtocolOutput), &call)
			expected := []string{"run", "--agent", "aios-build", "trim me"}
			if major == "1" {
				expected = []string{"run", "--agent", "aios-build", "--pure", "trim me"}
			}
			if !reflect.DeepEqual(expected, call.Args) {
				t.Fatalf("%v != %v", call.Args, expected)
			}
		})
	}
}
func TestEXEC_A06_SpecialArgvAndDistinctCaller(t *testing.T) {
	s := newScenario(t, "record")
	args := []string{"", "a b", "quote\"value", "tick`value", "$()", "amp&value", "雪😀", "back\\slash"}
	result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "claude-code", Prompt: "p", ExtraArgs: args, Caller: s.launch()})
	if err != nil {
		t.Fatal(err)
	}
	defer closeCapture(t, result)
	var call struct {
		Args []string
		Cwd  string
	}
	_ = json.Unmarshal([]byte(result.ProtocolOutput), &call)
	if !reflect.DeepEqual(call.Args, append([]string{"--print", "p"}, args...)) || call.Cwd != s.caller {
		t.Fatalf("special argv changed: %+v", call)
	}
}
func TestEXEC_A10_PiRawProtocolRemainsDistinct(t *testing.T) {
	s := newScenario(t, "pi")
	result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "pi-coding-agent", Prompt: "p", Caller: s.launch()})
	if err != nil {
		t.Fatal(err)
	}
	defer closeCapture(t, result)
	if result.Output != "PI_REPLY\u2028\u2029" || !strings.Contains(result.ProtocolOutput, "message_end") || len(result.Structured) == 0 {
		t.Fatalf("Pi fields lost: %+v", result)
	}
}
func TestEXEC_A14_LargeStdinAndLegacyOverflow(t *testing.T) {
	s := newScenario(t, "record")
	prompt := strings.Repeat("s", 8388609)
	result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "codex-cli", Prompt: prompt, Caller: s.launch()})
	if err != nil {
		t.Fatal(err)
	}
	closeCapture(t, result)
	var call struct {
		StdinBytes  int
		StdinSHA256 string
	}
	_ = json.Unmarshal([]byte(result.ProtocolOutput), &call)
	sum := sha256.Sum256([]byte(prompt))
	if result.ExitCode != 0 || call.StdinBytes != len(prompt) || call.StdinSHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("finite stdin truncated: %+v", call)
	}
	s.set("EXEC_FIXTURE_MODE", "large")
	result, err = (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "claude-code", Prompt: "p", Caller: s.launch()})
	if err != nil {
		t.Fatal(err)
	}
	defer closeCapture(t, result)
	if result.ExitCode != 1 || result.Capture.Collection != "source-buffer-overflow" || !strings.HasPrefix(result.ProtocolOutput, "xxx") {
		t.Fatalf("overflow became success: %+v", result)
	}
}
func TestEXEC_A15_ExplicitCancellationAndDescendantJoin(t *testing.T) {
	s := newScenario(t, "wait")
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	result, err := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(ctx, clients.Input{Client: "codex-cli", Prompt: "p", Caller: s.launch()})
	if err == nil || result.ExitCode == 0 || result.Capture == nil || !result.Capture.Proof.OwnedTreeGone {
		t.Fatalf("cancellation did not settle: %+v %v", result, err)
	}
	closeCapture(t, result)
	s.set("EXEC_FIXTURE_MODE", "grandchild")
	result, err = (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "codex-cli", Prompt: "p", Caller: s.launch()})
	if err != nil {
		t.Fatal(err)
	}
	defer closeCapture(t, result)
	if result.ExitCode != 0 || result.ProtocolOutput != "SYNTHETIC_DESCENDANT_READY" || !result.Capture.Proof.OwnedTreeGone {
		t.Fatalf("descendant barrier lost: %+v", result)
	}
}

type profileCase struct {
	Input    clients.Input
	Expected *clients.InvocationPlan
}

func profileCases(t *testing.T) []profileCase {
	t.Helper()
	raw, e := os.ReadFile(filepath.Join(fixtureRoot(), "team-profile-original.json"))
	if e != nil {
		t.Fatal(e)
	}
	var x struct{ Rows []profileCase }
	if e = json.Unmarshal(raw, &x); e != nil {
		t.Fatal(e)
	}
	return x.Rows
}
func TestEXEC_A02_TeamProfilesOriginalNodeDifferential(t *testing.T) {
	for i, row := range profileCases(t) {
		t.Run(strconv.Itoa(i)+"-"+row.Input.Client, func(t *testing.T) {
			got, ok, e := clients.PlanInvocation(row.Input, 2)
			if e != nil {
				t.Fatal(e)
			}
			if ok != (row.Expected != nil) {
				t.Fatalf("supported=%v expected=%v", ok, row.Expected != nil)
			}
			if ok && !reflect.DeepEqual(got, *row.Expected) {
				t.Fatalf("actual=%+v expected=%+v", got, *row.Expected)
			}
		})
	}
}
func TestEXEC_A02_TeamProfilesActualProcesses(t *testing.T) {
	for i, row := range profileCases(t) {
		if row.Expected == nil {
			continue
		}
		t.Run(strconv.Itoa(i)+"-"+row.Input.Client, func(t *testing.T) {
			s := newScenario(t, "record")
			in := row.Input
			in.Caller = s.launch()
			got, e := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), in)
			if e != nil {
				t.Fatal(e)
			}
			defer closeCapture(t, got)
			if got.ExitCode != 0 {
				t.Fatalf("exit=%d %s", got.ExitCode, got.Diagnostics)
			}
			var call struct {
				Args        []string
				Cwd         string
				StdinBytes  int
				StdinSHA256 string
			}
			if e = json.Unmarshal([]byte(got.ProtocolOutput), &call); e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(call.Args, row.Expected.Args) || call.Cwd != s.caller {
				t.Fatalf("actual=%+v expected=%+v", call, row.Expected)
			}
			if row.Expected.Runner == "codex-exec" {
				sum := sha256.Sum256([]byte(row.Expected.FullPrompt))
				if call.StdinBytes != len(row.Expected.FullPrompt) || call.StdinSHA256 != hex.EncodeToString(sum[:]) {
					t.Fatal("source full prompt stdin changed")
				}
			}
			if !got.Capture.Proof.ReadersJoined || !got.Capture.Proof.InputJoined || !got.Capture.Proof.OwnedTreeGone {
				t.Fatal("original owner join missing")
			}
		})
	}
}
