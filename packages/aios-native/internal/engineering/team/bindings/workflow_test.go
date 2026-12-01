package bindings

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}

func fixture(t *testing.T) (string, string) {
	t.Helper()
	installation := os.Getenv("TEAM_COMPLETION_INSTALLATION")
	parent := os.Getenv("TEAM_COMPLETION_SANDBOX")
	if installation == "" || parent == "" {
		t.Fatal("owned completion installation and sandbox required")
	}
	if _, err := os.Stat(filepath.Join(parent, ".owner.json")); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(parent, "workflow-binding-")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Logf("retained owned fixture=%s; realRootTouched=false", root)
	return root, installation
}
func object(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err, string(raw))
	}
	return value
}

func TestDefaultFactoryUsesRealWorkflowAndManagedDryRun(t *testing.T) {
	root, installation := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	executor, owner, adapter, err := NewExecution(root, installation, execution.LaunchContext{CWD: root, Env: os.Environ()}, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if owner.Data != nil {
			if err := owner.Data.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	if _, err = os.Stat(filepath.Join(root, ".aios")); !os.IsNotExist(err) {
		t.Fatal("constructor initialized state", err)
	}
	intent := "read-only"
	view, err := adapter.EvaluateApply(ctx, turn.WorkflowRequest{Options: execution.Options{Agent: "codex", Prompt: "Inspect synthetic fixture"}, ExplicitIntent: &intent, Source: "team-fixture", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if view.Disposition != "direct" || string(view.Command) != "null" {
		t.Fatalf("real direct policy: %+v", view)
	}
	options := turn.Defaults()
	options.Agent = "codex-cli"
	options.Project = "synthetic"
	options.Goal = "owned fixture"
	options.Prompt = "/single inspect synthetic fixture"
	options.Route = "single"
	options.DryRun = true
	options.Workspace = root
	options.Bootstrap = false
	out, err := executor.Run(ctx, execution.TurnInput{Options: options, Caller: execution.LaunchContext{CWD: root, Env: os.Environ()}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Session == "" || out.ExitCode != 0 || out.Presentation == "" {
		t.Fatalf("actual managed dry-run result: %+v", out)
	}
	catalogue, err := adapter.Catalogue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(object(t, catalogue)) == 0 {
		t.Fatal("canonical catalogue empty")
	}
}

func TestCanonicalWorkflowCommandAndProviderErrorsRemainOwned(t *testing.T) {
	root, installation := fixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	_, owner, adapter, err := NewExecution(root, installation, execution.LaunchContext{CWD: root, Env: os.Environ()}, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if owner.Data != nil {
			_ = owner.Data.Close()
		}
	}()
	intent := "grill"
	view, err := adapter.EvaluateApply(ctx, turn.WorkflowRequest{Options: execution.Options{Agent: "codex", Prompt: "Clarify disposable fixture acceptance", Session: "synthetic"}, ExplicitIntent: &intent, Source: "team-fixture"})
	if err != nil {
		t.Fatal(err)
	}
	command := object(t, view.Command)
	if view.Disposition != "planned" || command["executionToken"] == nil || command["activationId"] == nil {
		t.Fatal("actual current Command missing", string(view.Command))
	}
	result, err := adapter.Ingest(ctx, view.Command, "completed handoff", 1)
	if err != nil || !result.Required || result.Ingested || result.Reason != "provider-exit-nonzero" {
		t.Fatalf("nonzero provider result=%+v err=%v", result, err)
	}
	full, err := adapter.IngestProviderOutput(ctx, workflow.ProviderOutput{Command: view.Command, Output: "completed handoff", ExitCode: 0})
	if err != nil {
		t.Fatal(err)
	}
	if !full.Required || full.Ingested {
		t.Fatalf("handoff authorized evidence: %+v", full)
	}
	tampered := object(t, view.Command)
	tampered["executionToken"] = "synthetic-invalid-token"
	encoded, _ := json.Marshal(tampered)
	if _, err = adapter.PrepareAgent(ctx, encoded, "fixture directive", "fixture task"); err == nil {
		t.Fatal("tampered full Command accepted")
	}
	native, err := adapter.Host.EvaluateApply(ctx, workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "inspect fixture", Client: "codex-cli", ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(`"read-only"`)}}, Source: "team-fixture", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(object(t, native.Result)["decision"].(map[string]any)["disposition"], "direct") {
		t.Fatal(string(native.Result))
	}
	if _, err = adapter.RecoverProjection(ctx, workflow.TransactionID("nonexistent-fixture-transaction")); err == nil {
		t.Fatal("missing transaction fabricated recovery")
	}
	t.Log("actual default Host: EvaluateApply, catalogue, nonzero and missing-envelope ingestion, full Command rejection, projection recovery rejection")
}
