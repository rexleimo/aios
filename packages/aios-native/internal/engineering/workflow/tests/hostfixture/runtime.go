// Package hostfixture assembles real filesystem, native Host and independent Rex test peers.
package hostfixture

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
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
func New(t *testing.T) (*workflow.Host, string) {
	t.Helper()
	root := t.TempDir()
	host, err := workflow.Default(root, os.Getenv("AIOS_ROOT_DIR"))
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
	client, err := rex.NewClient(rex.Config{Executable: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Args: []string{os.Getenv("AIOS_WORKFLOW_REX_ENTRY")}, Root: root})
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
