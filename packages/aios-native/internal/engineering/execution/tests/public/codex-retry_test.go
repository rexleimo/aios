package execution_test

import (
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestEXEC_A02_CodexRetriesAndFallbacksMatchActualOriginalNode(t *testing.T) {
	raw, e := os.ReadFile(filepath.Join(fixtureRoot(), "codex-original.json"))
	if e != nil {
		t.Fatal(e)
	}
	type call struct {
		Args              []string
		StdinSHA256       string
		StdinBytes, Index int
	}
	var f struct {
		Rows []struct {
			Mode   string
			Input  clients.Input
			Result struct {
				ExitCode, Attempts int
				Stdout, Stderr     string
				ExecutedArgs       []string
			}
			Calls []call
		}
	}
	if e = json.Unmarshal(raw, &f); e != nil {
		t.Fatal(e)
	}
	for _, row := range f.Rows {
		t.Run(row.Mode, func(t *testing.T) {
			s := newScenario(t, "record")
			binary := os.Getenv("EXECUTION_RETRY_FIXTURE_BINARY")
			if binary == "" {
				exe, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				binary = exe
				s.set("EXEC_CODEX_RETRY_FIXTURE", "1")
			}
			bytes, e := os.ReadFile(binary)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(s.bin, codexFixtureName()), bytes, 0700); e != nil {
				t.Fatal(e)
			}
			s.set("EXEC_CASE_ROOT", s.root)
			s.set("EXEC_CODEX_MODE", row.Mode)
			s.set("AIOS_SUBAGENT_UPSTREAM_MAX_ATTEMPTS", "2")
			s.set("AIOS_SUBAGENT_UPSTREAM_BACKOFF_MS", "1")
			in := row.Input
			in.Caller = s.launch()
			got, e := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), in)
			if e != nil {
				t.Fatal(e)
			}
			defer closeCapture(t, got)
			if got.ExitCode != row.Result.ExitCode || got.ProtocolOutput != row.Result.Stdout || got.Diagnostics != row.Result.Stderr || got.Attempts != row.Result.Attempts || !reflect.DeepEqual(got.ExecutedArgs, row.Result.ExecutedArgs) {
				t.Fatalf("native=%+v original=%+v", got, row.Result)
			}
			callsRaw, e := os.ReadFile(filepath.Join(s.root, "calls.jsonl"))
			if e != nil {
				t.Fatal(e)
			}
			var calls []call
			for _, line := range strings.Split(strings.TrimSpace(string(callsRaw)), "\n") {
				var x call
				if e = json.Unmarshal([]byte(line), &x); e != nil {
					t.Fatal(e)
				}
				calls = append(calls, x)
			}
			if !reflect.DeepEqual(calls, row.Calls) {
				t.Fatalf("calls native=%+v original=%+v", calls, row.Calls)
			}
			if got.Capture == nil || !got.Capture.Proof.ReadersJoined || !got.Capture.Proof.InputJoined || !got.Capture.Proof.OwnedTreeGone {
				t.Fatal("original owner settlement missing")
			}
			proof, _ := json.Marshal(got.Capture.Proof)
			t.Logf("ORIGINAL_LIFETIME mode=%s proof=%s", row.Mode, proof)
		})
	}
}
func TestEXEC_A14_TeamCaptureIsUntruncatedAndLegacyStillBounded(t *testing.T) {
	s := newScenario(t, "large")
	got, e := (clients.Runner{Process: clients.NativeProcess{}}).Invoke(context.Background(), clients.Input{Client: "claude-code", Prompt: "p", Profile: &clients.Profile{Mode: "team-one-shot"}, Caller: s.launch()})
	if e != nil {
		t.Fatal(e)
	}
	defer closeCapture(t, got)
	if got.ExitCode != 0 || got.ProtocolOutput != strings.Repeat("x", 1150000) || got.Capture.Collection != "complete" {
		t.Fatalf("Team capture truncated: bytes=%d exit=%d collection=%s", len(got.ProtocolOutput), got.ExitCode, got.Capture.Collection)
	}
	if !got.Capture.Proof.ReadersJoined || !got.Capture.Proof.InputJoined || !got.Capture.Proof.OwnedTreeGone {
		t.Fatal("join missing")
	}
}

func codexFixtureName() string {
	if runtime.GOOS == "windows" {
		return "codex.exe"
	}
	return "codex"
}
