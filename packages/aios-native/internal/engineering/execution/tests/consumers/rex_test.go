package consumers_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
)

func hash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

// Every authority operation below targets a new t.TempDir. The live project
// supplies public Rex code only; no live activation, token or receipt is used.
func TestEXEC_A11_RealRexAcceptanceRefusalAndConsumedReplay(t *testing.T) {
	installation := os.Getenv("EXECUTION_AUTHORITY_INSTALLATION")
	runtime := os.Getenv("EXECUTION_AUTHORITY_NODE")
	if !filepath.IsAbs(installation) || !filepath.IsAbs(runtime) {
		t.Fatal("explicit public Rex installation/runtime required")
	}
	t.Setenv("AIOS_REX_RUNTIME", runtime)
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
	client, err := rex.NewClient(rex.Config{Executable: runtime, Args: []string{filepath.Join(installation, "rex-harness", "bin", "rex-harness.mjs")}, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	params, _ := json.Marshal(map[string]any{"activationId": command.ActivationID})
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
