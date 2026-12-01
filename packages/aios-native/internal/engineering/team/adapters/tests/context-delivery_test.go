package adapters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/application/delivery"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func write(t *testing.T, root, name, content string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
func raw(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := text16.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func retainObservation(t *testing.T, label string, observation any) {
	t.Helper()
	root := filepath.Join(os.Getenv("TEAM_COMPLETION_SANDBOX"), "adapter-observations")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.MkdirTemp(root, label+"-")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(directory, "observation.json")
	if err := os.WriteFile(file, raw(t, observation), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("ADAPTER_OBSERVATION %s", file)
}
func value(t *testing.T, input any) j.Value {
	t.Helper()
	v, err := j.Parse(raw(t, input))
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func original(t *testing.T, script string, input any) json.RawMessage {
	t.Helper()
	command := exec.CommandContext(context.Background(), "node", script)
	root, err := filepath.Abs("../../../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	command.Env = append(os.Environ(), "AIOS_MEMO_ORACLE_ROOT="+root)
	command.Stdin = bytes.NewReader(raw(t, input))
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		t.Fatalf("original Node oracle: %v %s %s", err, output, stderr.String())
	}
	if !json.Valid(output) {
		t.Fatalf("original oracle JSON: %s", output)
	}
	return output
}
func defaultApp(t *testing.T, root string, extra ...string) *collaboration.Application {
	t.Helper()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	for _, pair := range extra {
		key, v, _ := strings.Cut(pair, "=")
		t.Setenv(key, v)
	}
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: os.Getenv("TEAM_COMPLETION_INSTALLATION"), Caller: execution.LaunchContext{CWD: root, Env: os.Environ()}, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	return app
}
func repository(t *testing.T, root string) {
	t.Helper()
	write(t, root, ".gitignore", ".aios/\nignored/\n")
	write(t, root, "tracked.txt", "before\n")
	for _, args := range [][]string{{"init", "--quiet"}, {"add", ".gitignore", "tracked.txt"}, {"-c", "user.name=Team fixture", "-c", "user.email=team@localhost", "commit", "--quiet", "-m", "fixture"}} {
		command := exec.Command("git", args...)
		command.Dir = root
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("fixture Git: %v %s", err, output)
		}
	}
}
func prepareDefault(t *testing.T, root, requirement string) (*collaboration.Application, application.Preparation, delivery.ContextRequest, []byte) {
	t.Helper()
	app := defaultApp(t, root)
	request := delivery.ContextRequest{Root: root, TaskID: "delivery-task", Budget: 20000, Mode: "observe", Persist: true}
	request.Plan = raw(t, map[string]any{"schemaVersion": 3, "relativePath": "docs/plans/context.md", "title": "Actual default delivery", "sessionId": "delivery-session", "tasks": []any{map[string]any{"id": "delivery-task", "status": "pending", "targets": []string{"tracked.txt"}, "allowedWrites": []string{"ignored/**"}, "contextRequirements": []string{requirement}}}})
	write(t, root, ".aios/planning/active.json", string(request.Plan))
	prepared, err := app.Host.Prepare(context.Background(), application.Options{Task: "Actual default delivery", Blueprint: "feature", ContextTask: request.TaskID, ContextBudget: request.Budget, Mode: "none", Dispatch: "none", Preflight: "none"})
	if err != nil {
		t.Fatal(err)
	}
	report := value(t, prepared.Context)
	if report.Get("status").Text != "observed" {
		t.Fatalf("default real delivery absent: %s", raw(t, prepared.Context))
	}
	ref := report.Get("packetRef").Text
	if !strings.HasPrefix(ref, "contextdb:") {
		t.Fatal(ref)
	}
	packet, err := os.ReadFile(filepath.Join(root, ".aios/context-db", strings.TrimPrefix(ref, "contextdb:")))
	if err != nil {
		t.Fatal(err)
	}
	return app, prepared, request, packet
}

func TestDefaultContextPortExactOriginalArtifactsAndReconciliation(t *testing.T) {
	root := t.TempDir()
	repository(t, root)
	write(t, root, "required.md", "actual context 😀\n")
	write(t, root, "ignored/change.txt", "before")
	app, prepared, request, packet := prepareDefault(t, root, "required.md")
	p, err := j.Parse(packet)
	if err != nil {
		t.Fatal(err)
	}
	expected := value(t, json.RawMessage(original(t, "delivery-oracle.mjs", map[string]any{"action": "prepare", "request": request, "env": app.Context.Env, "now": p.Get("generatedAt").Text})))
	if expected.Get("Error").Truthy() {
		t.Fatal(expected.Get("Error").Text)
	}
	if string(packet) != expected.Get("PacketFile").Text {
		t.Fatalf("exact original packet bytes differ\n%s\n%s", packet, expected.Get("PacketFile").Text)
	}
	receipt, err := os.ReadFile(expected.Get("ReceiptPath").Text)
	if err != nil || string(receipt) != expected.Get("ReceiptFile").Text {
		t.Fatalf("exact receipt: %v %s", err, receipt)
	}
	contextValue, err := j.Parse(prepared.Plan.ExecutionContext)
	if err != nil || contextValue.Get("text").Text != expected.Get("Text").Text || contextValue.Get("packetRef").Text != expected.Get("PacketRef").Text {
		t.Fatalf("actual default delivered text/refs: %s %v", prepared.Plan.ExecutionContext, err)
	}
	if err := app.Host.BeginExecution(context.Background(), prepared); err != nil {
		t.Fatal(err)
	}
	write(t, root, "tracked.txt", "after")
	write(t, root, "ignored/change.txt", "after ignored")
	write(t, root, "undeclared.txt", "actual unexpected mutation")
	final, err := app.Host.Finalize(context.Background(), prepared, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	result := value(t, final).Get("reconciliation")
	request.Session = "delivery-session"
	want := value(t, json.RawMessage(original(t, "delivery-oracle.mjs", map[string]any{"action": "finalize", "request": request, "env": app.Context.Env, "now": result.Get("generatedAt").Text, "packet": json.RawMessage(packet), "workspaceObservation": map[string]any{"available": true}})))
	actualWire, _ := j.Stringify(result, 0)
	expectedWire, _ := j.Stringify(want.Get("Result"), 0)
	if !bytes.Equal(actualWire, expectedWire) {
		t.Fatalf("real default reconciliation differs\nGo %s\nNode %s", actualWire, expectedWire)
	}
	ledger, err := os.ReadFile(filepath.Join(root, ".aios/sessions/delivery-session/changed-files.jsonl"))
	if err != nil || !bytes.Contains(ledger, []byte("ignored/change.txt")) {
		t.Fatalf("actual BeginExecution snapshot/ledger absent: %v %s", err, ledger)
	}
	if !result.Get("wouldBlock").Bool || !bytes.Contains(actualWire, []byte("undeclared.txt")) {
		t.Fatal(string(actualWire))
	}
	reconciled, err := os.ReadFile(result.Get("receiptPath").Text)
	if err != nil || string(reconciled) != want.Get("ReceiptFile").Text {
		t.Fatalf("actual persisted reconciliation: %v %s", err, reconciled)
	}
	retainObservation(t, "context-default", map[string]any{"packetFile": string(packet), "receiptFile": string(receipt), "deliveredContext": json.RawMessage(prepared.Plan.ExecutionContext), "originalPrepare": expected, "ledger": string(ledger), "reconciliation": result, "reconciliationFile": string(reconciled), "originalFinalize": want})
	t.Logf("real default packet=%s receipt=%s ledgerBytes=%d reconciliation=%s", expected.Get("PacketRef").Text, expected.Get("ReceiptRef").Text, len(ledger), result.Get("receiptPath").Text)
}

func TestDefaultContextPortMissingAndCorruptLedgerPreserveOriginalErrors(t *testing.T) {
	root := t.TempDir()
	repository(t, root)
	app, prepared, request, packet := prepareDefault(t, root, "missing-required.md")
	if len(prepared.Plan.ExecutionContext) != 0 {
		t.Fatal("missing source invented delivered text", string(prepared.Plan.ExecutionContext))
	}
	write(t, root, ".aios/sessions/delivery-session/changed-files.jsonl", "null\n")
	final, err := app.Host.Finalize(context.Background(), prepared, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	report := value(t, final).Get("reconciliation")
	want := value(t, json.RawMessage(original(t, "delivery-oracle.mjs", map[string]any{"action": "finalize", "request": request, "env": app.Context.Env, "now": "2026-11-30T12:00:00Z", "packet": json.RawMessage(packet)})))
	if want.Get("Error").Text == "" || report.Get("status").Text != "observation_error" || report.Get("reason").Text != "context_reconciliation_failed" || report.Get("error").Text != want.Get("Error").Text {
		t.Fatalf("default lost original ledger error: %s Node %s", raw(t, final), want.Get("Error").Text)
	}
	retainObservation(t, "context-ledger-error", map[string]any{"packetFile": string(packet), "nativeFinal": final, "originalFinalize": want})
}

func TestProductionContextAdapterPreservesCancellationAndRejectsForgedToken(t *testing.T) {
	root := t.TempDir()
	app := defaultApp(t, root)
	port := adapters.ContextDelivery{Service: delivery.Service{Env: app.Context.Env}}
	request := orchestration.ContextRequest{Root: root, Plan: []byte(`{"tasks":[{"id":"t"}]}`), TaskID: "t", Mode: "observe", Budget: 100, Persist: false}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := port.Prepare(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation changed", err)
	}
	observation, err := port.Prepare(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = port.Finalize(context.Background(), request, observation, []byte(`{"schemaVersion":1,"kind":"fake-success"}`)); err == nil {
		t.Fatal("forged mutation token accepted")
	}
}
