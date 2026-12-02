package authority_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}

func resolvePublicRex(t *testing.T) (string, string) {
	t.Helper()
	installation := os.Getenv("EXECUTION_AUTHORITY_INSTALLATION")
	if !filepath.IsAbs(installation) {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("cannot resolve authority test source path")
		}
		checkout := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../../../../.."))
		installation = rex.ResolveRoot("", checkout)
		if !rex.HasPublicAPI(installation) {
			t.Fatalf("external rex-harness public API not found from repository root %q", checkout)
		}
	}
	node := os.Getenv("EXECUTION_AUTHORITY_NODE")
	if !filepath.IsAbs(node) {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Fatalf("independent Rex Node runtime unavailable: %v", err)
		}
		abs, err := filepath.Abs(found)
		if err != nil {
			t.Fatal(err)
		}
		node = abs
	}
	return installation, node
}

// The production public Workflow API and external Rex run under a fresh owned
// workspace. This diagnoses the actual transport/configuration boundary without
// changing either owner, copying a state machine or using a fixture authority.
func TestProductionWorkflowUsesActualIndependentRexEnvelope(t *testing.T) {
	installation, nodeRuntime := resolvePublicRex(t)
	t.Setenv("AIOS_REX_RUNTIME", nodeRuntime)
	root := t.TempDir()
	host, err := workflow.Default(root, installation)
	if err != nil {
		t.Fatal(err)
	}
	view, err := host.EvaluateApply(context.Background(), workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Record actual public transport acceptance", Client: "codex-cli", SessionID: "execution-public-rex", ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: json.RawMessage(`"grill"`)}}, Source: "ctx-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Disposition != "planned" || len(view.Command) == 0 {
		t.Fatal("production public API returned no planned Command")
	}
	var command struct {
		ActivationID string `json:"activationId"`
	}
	if json.Unmarshal(view.Command, &command) != nil || command.ActivationID == "" {
		t.Fatal("public Command identity missing")
	}
	client, err := rex.NewClient(rex.Config{Executable: nodeRuntime, Args: []string{filepath.Join(installation, "rex-harness", "bin", "rex-harness.mjs")}, Root: root, PublicErrors: true})
	if err != nil {
		t.Fatal(err)
	}
	read := func() []byte {
		t.Helper()
		raw, err := client.Call(context.Background(), "workflow.find", map[string]any{"activationId": command.ActivationID})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	before := read()
	nonzero, err := host.IngestProviderOutput(context.Background(), workflow.ProviderOutput{Command: view.Command, Output: "invalid evidence", ExitCode: 7})
	if err != nil || nonzero.Ingested || nonzero.Reason != "provider-exit-nonzero" || !bytes.Equal(before, read()) {
		t.Fatal("nonzero provider changed authority")
	}
	envelope, _ := json.Marshal(map[string]any{"schemaVersion": 1, "activationId": command.ActivationID, "evidence": []any{map[string]any{"kind": "acceptance-criteria-recorded", "refs": []string{"artifact:execution-public-scope"}}}})
	accepted, err := host.IngestProviderOutput(context.Background(), workflow.ProviderOutput{Command: view.Command, Output: workflow.Text("AIOS_REX_EVIDENCE=" + string(envelope)), ExitCode: 0})
	if err != nil || !accepted.Ingested || len(accepted.Result) == 0 || len(accepted.Ingestion) == 0 {
		t.Fatalf("public ingestion failed ingested=%t err=%v", accepted.Ingested, err)
	}
	after := read()
	if bytes.Equal(before, after) {
		t.Fatal("independent public authority did not change")
	}
	replay, replayErr := host.IngestProviderOutput(context.Background(), workflow.ProviderOutput{Command: view.Command, Output: workflow.Text("AIOS_REX_EVIDENCE=" + string(envelope)), ExitCode: 0})
	if replayErr == nil || replay.Ingested || !bytes.Equal(after, read()) {
		t.Fatal("consumed evidence replay mutated authority")
	}
	var result struct{ Kind, Outcome string }
	if json.Unmarshal(accepted.Result, &result) != nil || result.Kind != "aios.rex-capability-result.v1" || result.Outcome != "blocked" {
		t.Fatal("incomplete requirements were promoted to ready")
	}
	t.Logf("PUBLIC_REX_ACTUAL beforeSHA256=%x afterSHA256=%x resultSHA256=%x ingestionSHA256=%x readiness=blocked consumedReplayRejected=true", sha256.Sum256(before), sha256.Sum256(after), sha256.Sum256(accepted.Result), sha256.Sum256(accepted.Ingestion))
}
