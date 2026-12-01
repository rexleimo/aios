package orchestration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
)

func TestMain(m *testing.M) {
	if os.Getenv("ORCHESTRATION_OWNED_FIXTURE") == "1" {
		file, err := os.OpenFile(os.Getenv("ORCHESTRATION_OWNED_OBSERVATION"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			os.Exit(3)
		}
		_, err = file.WriteString("one actual Execution invocation\n")
		if err != nil {
			os.Exit(4)
		}
		if err = file.Close(); err != nil {
			os.Exit(5)
		}
		fmt.Print(`{"type":"result","subtype":"success","result":"owned cleanup fixture"}`)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestPublicRetryRequiresActualSealedExecutionJoinBeforeProfilePort(t *testing.T) {
	fixturePath := os.Getenv("TEAM_COMPLETION_PREPARATION_FIXTURES")
	if fixturePath == "" {
		t.Fatal("fresh replay source fixture required")
	}
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var fixtures struct {
		Cases []struct{ Name, NativeRoot string }
	}
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	seed := ""
	for _, c := range fixtures.Cases {
		if c.Name == "retry-real-artifact" {
			seed = c.NativeRoot
		}
	}
	if seed == "" {
		t.Fatal("actual replay artifact fixture missing")
	}
	root := t.TempDir()
	copyFixture(t, seed, root)
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	t.Setenv("AIOS_SUBAGENT_CLIENT", "")
	t.Setenv("AIOS_EXECUTE_LIVE", "1")
	t.Setenv("AIOS_SUBAGENT_SIMULATE", "0")
	caller := execution.LaunchContext{CWD: root, InstallRoot: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Env: os.Environ()}
	owner, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: caller, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	ledger, err := state.NewInvocationLedger(owner.Execution)
	if err != nil {
		t.Fatal(err)
	}
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: caller, Cleanup: ledger, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	options := application.Options{Session: "synthetic", Retry: true, Force: true, Mode: "live", Dispatch: "local", Format: "json"}
	if _, err = app.Team.Orchestrate(context.Background(), options); err == nil || !strings.Contains(err.Error(), "no sealed live-owner cleanup permit") {
		t.Fatal("stored report authorized replay", err)
	}
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(root, name)
	input, err := os.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(output, input); err != nil {
		t.Fatal(err)
	}
	if err = output.Close(); err != nil {
		t.Fatal(err)
	}
	observation := filepath.Join(root, "owned-invocation.txt")
	environment := []string{"PATH=" + root, "ORCHESTRATION_OWNED_FIXTURE=1", "ORCHESTRATION_OWNED_OBSERVATION=" + observation, "TEMP=" + root, "TMP=" + root, "TMPDIR=" + root, "HOME=" + root, "USERPROFILE=" + root}
	if system := os.Getenv("SystemRoot"); system != "" {
		environment = append(environment, "SystemRoot="+system)
	}
	artifact := ".aios/context-db/sessions/synthetic/artifacts/dispatch-run-2026-11-28T00-00-00-000Z.json"
	result, err := ledger.Invoke(context.Background(), artifact, execution.InvocationInput{Client: "claude-code", Prompt: "owned fixture only", Caller: execution.LaunchContext{CWD: root, InstallRoot: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Env: environment}})
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Capture == nil || !result.Capture.Proof.OwnedTreeGone {
		t.Fatal(result)
	}
	if _, err = app.Team.Orchestrate(context.Background(), options); err == nil || !strings.Contains(err.Error(), "no sealed live-owner cleanup permit") {
		t.Fatal("unsealed join authorized replay", err)
	}
	if _, err = ledger.Seal(context.Background(), artifact); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Team.Orchestrate(context.Background(), options); err == nil || err.Error() != "accepted Team profile ExecutionPort unavailable" {
		t.Fatal("sealed cleanup did not reach actual profile boundary", err)
	}
	observed, err := os.ReadFile(observation)
	if err != nil {
		t.Fatal(err)
	}
	if string(observed) != "one actual Execution invocation\n" {
		t.Fatal("prior run was replayed by cleanup authorization", string(observed))
	}
}
