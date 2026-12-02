package consumers_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
)

func resolveConsumerRex(t *testing.T) (string, string) {
	t.Helper()
	installation := os.Getenv("EXECUTION_AUTHORITY_INSTALLATION")
	if !filepath.IsAbs(installation) {
		_, file, _, ok := runtime.Caller(0)
		if !ok {
			t.Fatal("cannot resolve consumers test source path")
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

func hash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

// Every authority operation below targets a new t.TempDir. The live project
// supplies public Rex code only; no live activation, token or receipt is used.
func TestEXEC_A11_RealRexAcceptanceRefusalAndConsumedReplay(t *testing.T) {
	installation, nodeRuntime := resolveConsumerRex(t)
	t.Setenv("AIOS_REX_RUNTIME", nodeRuntime)
	root := t.TempDir()
	adapter := adapters.NativeWorkflow{Workspace: root, Installation: installation}
	intent := "grill"
	opts := turn.Defaults()
	opts.Agent, opts.Session, opts.Prompt = "codex-cli", "execution-real-rex", "Record observable acceptance in isolated Execution fixture"
	view, err := adapter.EvaluateApply(context.Background(), turn.WorkflowRequest{Options: opts, Source: "ctx-agent", ExplicitIntent: &intent})
	if err != nil {
		t.Fatal(err)
	}
	if view.Disposition != "planned" || len(view.Command) == 0 || len(view.Result) == 0 || view.Directive == "" {
		t.Fatalf("missing real current Command disposition=%s", view.Disposition)
	}
	var command struct {
		ActivationID string `json:"activationId"`
	}
	if json.Unmarshal(view.Command, &command) != nil || command.ActivationID == "" {
		t.Fatal("invalid real Command")
	}
	client, err := rex.NewClient(rex.Config{Executable: nodeRuntime, Args: []string{filepath.Join(installation, "rex-harness", "bin", "rex-harness.mjs")}, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	params := map[string]any{"activationId": command.ActivationID}
	read := func() []byte {
		t.Helper()
		value, err := client.Call(context.Background(), "workflow.find", params)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := read()
	failed, err := adapter.Ingest(context.Background(), view.Command, "invalid evidence", 7)
	if err != nil || failed.Ingested || failed.Reason != "provider-exit-nonzero" || !bytes.Equal(before, read()) {
		t.Fatal("nonzero invocation changed independent authority")
	}
	bad, err := adapter.Ingest(context.Background(), view.Command, "AIOS_REX_EVIDENCE={\"schemaVersion\":1,\"activationId\":\"foreign\",\"evidence\":[]}", 0)
	if err == nil || bad.Ingested || !bytes.Equal(before, read()) {
		t.Fatal("foreign evidence accepted or authority mutated")
	}
	envelope, _ := json.Marshal(map[string]any{"schemaVersion": 1, "activationId": command.ActivationID, "evidence": []any{map[string]any{"kind": "acceptance-criteria-recorded", "refs": []string{"fixture:execution-recorded-scope"}}}})
	accepted, err := adapter.Ingest(context.Background(), view.Command, "AIOS_REX_EVIDENCE="+string(envelope), 0)
	if err != nil || !accepted.Required || !accepted.Ingested || len(accepted.Result) == 0 || len(accepted.Ingestion) == 0 {
		t.Fatalf("real canonical submission rejected required=%t ingested=%t error=%v", accepted.Required, accepted.Ingested, err)
	}
	after := read()
	if bytes.Equal(before, after) {
		t.Fatal("successful host result did not change independent authority")
	}
	var result map[string]any
	if json.Unmarshal(accepted.Result, &result) != nil || result["kind"] != "aios.rex-capability-result.v1" || result["outcome"] != "blocked" {
		t.Fatal("incomplete requirements were promoted to ready")
	}
	replayed, replayErr := adapter.Ingest(context.Background(), view.Command, "AIOS_REX_EVIDENCE="+string(envelope), 0)
	if replayErr == nil || replayed.Ingested || !bytes.Equal(after, read()) {
		t.Fatal("consumed evidence replay accepted or mutated authority")
	}
	t.Logf("ACTUAL_ISOLATED_REX root=%s beforeSHA256=%s afterSHA256=%s resultSHA256=%s ingestionSHA256=%s replayRejected=true readiness=blocked liveRootMutated=false", root, hash(before), hash(after), hash(accepted.Result), hash(accepted.Ingestion))
}
