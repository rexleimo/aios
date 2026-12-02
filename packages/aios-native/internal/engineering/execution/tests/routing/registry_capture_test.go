package routing_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("EXEC_ROUTING_FIXTURE") == "1" {
		cwd, _ := os.Getwd()
		if root := os.Getenv("EXEC_FIXTURE_ROOT"); root != "" {
			raw, _ := json.Marshal(map[string]any{"args": os.Args[1:], "cwd": cwd})
			if f, err := os.OpenFile(filepath.Join(root, "calls.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
				_, _ = f.Write(append(raw, '\n'))
				_ = f.Close()
			}
		}
		fmt.Fprint(os.Stdout, os.Getenv("EXEC_FIXTURE_STDOUT"))
		fmt.Fprint(os.Stderr, os.Getenv("EXEC_FIXTURE_STDERR"))
		if raw := os.Getenv("EXEC_FIXTURE_EXIT"); raw != "" {
			code, _ := strconv.Atoi(raw)
			os.Exit(code)
		}
		return
	}
	os.Exit(m.Run())
}

func TestCanonicalRuntimeRegistryPreservesOriginalTeacherProjection(t *testing.T) {
	want := []string{"codex-cli", "claude-code", "gemini-cli", "opencode-cli", "hermes-agent", "grok-build", "workbuddy-agent", "pi-coding-agent", "zcode-cli", "qoder-cli"}
	if !reflect.DeepEqual(registry.RuntimeIDs(), want) || !reflect.DeepEqual(turn.RuntimeIDs, want) {
		t.Fatal("original runtime selection order changed")
	}
	providers := registry.RuntimeClientProviders()
	for _, runtimeID := range want {
		provider, ok := registry.Provider(" " + runtimeID + " ")
		if !ok || provider != providers[runtimeID] {
			t.Fatal("runtime/provider reverse map diverged", runtimeID)
		}
		name, err := registry.CommandName(provider)
		if err != nil || name == "" || provider == "workbuddy" && name != "codebuddy" {
			t.Fatal("canonical command name lost", provider, name, err)
		}
	}
	// Original teacher's explicit backend override uses the provider opencode.
	if name, err := registry.CommandName("opencode"); err != nil || name != "opencode" {
		t.Fatal(name, err)
	}
	providers["codex-cli"] = "forged"
	ids := registry.RuntimeIDs()
	ids[0] = "forged"
	if registry.RuntimeClientProviders()["codex-cli"] != "codex" || registry.RuntimeIDs()[0] != "codex-cli" {
		t.Fatal("caller acquired catalogue mutation authority")
	}
	if _, ok := registry.Provider("unknown"); ok {
		t.Fatal("unknown runtime accepted")
	}
}

func TestTeacherCaptureKeepsExactArgsExplicitContextAndOriginalLifetime(t *testing.T) {
	binary := os.Getenv("EXECUTION_FIXTURE_BINARY")
	root := t.TempDir()
	prompt := "teacher prompt with spaces; literal $() and 😀"
	env := append(os.Environ(), "EXEC_FIXTURE_ROOT="+root, "EXEC_FIXTURE_MODE=plain", "EXEC_FIXTURE_STDOUT=TEACHER_RAW", "EXEC_FIXTURE_STDERR=TEACHER_DIAGNOSTIC", "EXEC_FIXTURE_EXIT=7")
	if binary == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		binary = exe
		env = append(env, "EXEC_ROUTING_FIXTURE=1")
	}
	got, err := (clients.NativeProcess{}).Capture(context.Background(), clients.Invocation{Command: binary, Args: []string{"exec", prompt}, Caller: turn.LaunchContext{CWD: root, Env: env}})
	if err != nil || got.ExitCode != 7 || got.ProtocolOutput != "TEACHER_RAW" || got.Diagnostics != "TEACHER_DIAGNOSTIC" || got.Capture == nil {
		t.Fatalf("inward capture: %+v %v", got, err)
	}
	defer func() {
		if err := got.Capture.Close(); err != nil {
			t.Error(err)
		}
	}()
	p := got.Capture.Proof
	if !p.ReadersJoined || !p.InputJoined || !p.OwnedTreeGone || p.CleanupError != nil {
		t.Fatalf("original process barriers missing: %+v", p)
	}
	raw, err := os.ReadFile(filepath.Join(root, "calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var call struct {
		Args []string `json:"args"`
		CWD  string   `json:"cwd"`
	}
	if err = json.Unmarshal(raw, &call); err != nil || !reflect.DeepEqual(call.Args, []string{"exec", prompt}) || call.CWD != root {
		t.Fatalf("teacher transport rewrote invocation: %s %v", raw, err)
	}
	metadata, err := os.ReadFile(filepath.Join(got.Capture.Directory, "capture.json"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ACTUAL_TEACHER_CAPTURE %s", metadata)
}
