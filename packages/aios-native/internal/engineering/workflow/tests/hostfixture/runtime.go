// Package hostfixture assembles real filesystem, native Host and independent Rex test peers.
package hostfixture

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func Main(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}

// RepoRoot resolves the repository root containing an API-capable rex-harness
// installation, working transparently across both main checkouts and git worktrees.
func RepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve hostfixture source path")
	}
	checkout := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../../../../.."))
	root := rex.ResolveRoot("", checkout)
	if !rex.HasPublicAPI(root) {
		t.Fatalf("external rex-harness public API not found from repository root %q", checkout)
	}
	return root
}

// RexRuntime resolves the local Node executable and the repository's rex-harness
// CLI entrypoint without requiring external harness environment variables.
func RexRuntime(t *testing.T) (string, string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("independent Rex Node runtime unavailable: %v", err)
	}
	absNode, err := filepath.Abs(node)
	if err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(RepoRoot(t), "rex-harness", "bin", "rex-harness.mjs")
	return absNode, entry
}

func New(t *testing.T) (*workflow.Host, string) {
	t.Helper()
	root := t.TempDir()
	host, err := workflow.Default(root, RepoRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	return host, root
}

func Plan(t *testing.T, host *workflow.Host, kind string, options j.Value) j.Value {
	t.Helper()
	raw, err := host.Plan(context.Background(), workflow.PlanOperation{Kind: workflow.PlanOperationKind(kind), Parameters: p.Bytes(options, 0)})
	if err != nil {
		t.Fatal(err)
	}
	value, err := j.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func Authority(t *testing.T, root string, command j.Value) json.RawMessage {
	t.Helper()
	node, entry := RexRuntime(t)
	client, err := rex.NewClient(rex.Config{Executable: node, Args: []string{entry}, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := client.Call(context.Background(), "workflow.find", json.RawMessage(p.Bytes(p.Object("activationId", command.Get("activationId")), 0)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func BeginSkill(t *testing.T, host *workflow.Host) j.Value {
	t.Helper()
	return Plan(t, host, "auto-gate", p.Object("message", "Record observable acceptance in the owned fixture", "explicitIntent", "grill", "client", "opencode", "sessionId", "sdk", "workItem", "sdk-scope")).Get("capabilityCommand")
}

func AssertUnaccepted(t *testing.T, host *workflow.Host, completion workflow.ProviderCompletion, wantError bool, read func() []byte) {
	t.Helper()
	before := append([]byte(nil), read()...)
	_, err := host.Ingest(context.Background(), completion)
	if wantError && err == nil {
		t.Fatal("malformed/identity-mismatched Provider report was not refused")
	}
	if !bytes.Equal(before, read()) {
		t.Fatal("unaccepted Provider report changed real authority/projection")
	}
}
