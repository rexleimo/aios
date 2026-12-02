package compatibility_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/registry"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("EXEC_COMPAT_FIXTURE") == "1" {
		for _, arg := range os.Args[1:] {
			if arg == "--version" {
				fmt.Print("v2.0.32")
				return
			}
		}
		raw, _ := json.Marshal(map[string]any{"args": os.Args[1:]})
		_, _ = os.Stdout.Write(raw)
		return
	}
	os.Exit(m.Run())
}

func fixtureClient(t *testing.T, name string) turn.LaunchContext {
	t.Helper()
	source := os.Getenv("EXECUTION_FIXTURE_BINARY")
	selfExec := false
	if source == "" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		source = exe
		selfExec = true
	}
	root := t.TempDir()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, name), raw, 0700); err != nil {
		t.Fatal(err)
	}
	env := []string{}
	for _, pair := range os.Environ() {
		key, _, _ := strings.Cut(pair, "=")
		if !strings.EqualFold(key, "PATH") && !strings.EqualFold(key, "HOME") && !strings.EqualFold(key, "USERPROFILE") && !strings.EqualFold(key, "APPDATA") && !strings.EqualFold(key, "LOCALAPPDATA") {
			env = append(env, pair)
		}
	}
	env = append(env, "PATH="+root, "HOME="+root, "USERPROFILE="+root, "APPDATA="+root, "LOCALAPPDATA="+root)
	if selfExec {
		env = append(env, "EXEC_COMPAT_FIXTURE=1")
	}
	return turn.LaunchContext{CWD: root, Env: env}
}

func TestConsumerCataloguePreservesMetadataWithoutGrantingUnsupportedHandlers(t *testing.T) {
	catalogue := clients.Catalogue{}
	ctx := context.Background()
	for _, id := range registry.RuntimeIDs() {
		provider, supported, err := catalogue.Runtime(ctx, id)
		want, _ := registry.Provider(id)
		if err != nil || provider != want {
			t.Fatalf("runtime %s: %q %v", id, provider, err)
		}
		if (id == "hermes-agent" || id == "workbuddy-agent") && supported {
			t.Fatalf("Team handler fabricated for %s", id)
		}
		command, err := catalogue.Command(ctx, provider)
		expected, _ := registry.CommandName(provider)
		if err != nil || command != expected {
			t.Fatalf("command %s: %q %v", id, command, err)
		}
	}
	first, _ := catalogue.Presentation(ctx, "codex", "codex")
	if len(first.Unattended) != 1 || first.Unattended[0] != "--dangerously-bypass-approvals-and-sandbox" {
		t.Fatal("source Codex profile changed")
	}
	first.Unattended[0] = "mutated"
	second, _ := catalogue.Presentation(ctx, "codex", "codex")
	if second.Unattended[0] == "mutated" {
		t.Fatal("caller mutated canonical metadata")
	}
}

func TestConsumerHostProbeUsesControlledVersionExecutableAndRealOwnerBarrier(t *testing.T) {
	caller := fixtureClient(t, "codex")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	probe := clients.HostProbe{Process: clients.NativeProcess{}, Caller: caller}
	registered, ok, detail, err := probe.Probe(ctx, "codex")
	if err != nil || !registered || !ok || detail != "codex v2.0.32" {
		t.Fatalf("version observation: %t %t %q %v", registered, ok, detail, err)
	}
	registered, ok, detail, err = probe.Probe(ctx, "pi")
	if err != nil || !registered || ok || !strings.Contains(detail, "not runnable") {
		t.Fatalf("missing client observation: %t %t %q %v", registered, ok, detail, err)
	}
	_, _, _, err = (clients.HostProbe{Caller: caller}).Probe(ctx, "codex")
	if err == nil {
		t.Fatal("missing process port became successful readiness")
	}
}

func TestConsumerPiRPCProfileKeepsFramingOutsideExecution(t *testing.T) {
	caller := turn.LaunchContext{CWD: t.TempDir(), Env: []string{"PATH="}}
	in := clients.PiRPCInvocation(caller)
	if in.Command != "pi" || strings.Join(in.Args, "|") != "--mode|rpc|--no-session" || in.Input != nil || in.Caller.CWD != caller.CWD {
		t.Fatalf("RPC launch contract changed: %+v", in)
	}
}

func TestConsumerFailedLaunchRetainsCaptureUntilProcessOwnerSuppliesSettlementProof(t *testing.T) {
	caller := fixtureClient(t, "codex")
	caller.CWD = filepath.Join(caller.CWD, "missing-working-directory")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := (clients.NativeProcess{}).Capture(ctx, clients.Invocation{Command: "codex", Caller: caller})
	var failure *clients.StartupError
	if !errors.As(err, &failure) || failure.Capture == nil || failure.Capture != result.Capture || !failure.Capture.LaunchAttempted {
		t.Fatalf("startup attempt lost typed capture: %T %v", err, err)
	}
	if failure.Capture.Close() == nil {
		t.Fatal("unproved attempted launch authorized capture cleanup")
	}
	if _, statErr := os.Stat(filepath.Join(failure.Capture.Directory, "owner.json")); statErr != nil {
		t.Fatal("retained capture disappeared", statErr)
	}
	t.Logf("STARTUP_ATTEMPT_RETAINED directory=%s collection=%s typedSettlementProof=unavailable", failure.Capture.Directory, failure.Capture.Collection)
}
