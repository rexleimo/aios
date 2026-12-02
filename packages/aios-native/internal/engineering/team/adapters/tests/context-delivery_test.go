package adapters_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
func value(t *testing.T, input any) j.Value {
	t.Helper()
	v, err := j.Parse(raw(t, input))
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func syntheticInstall(t *testing.T) string {
	t.Helper()
	install := t.TempDir()
	write(t, install, "agent-sources/manifest.json", `{"schemaVersion":1,"generatedTargets":["claude","codex","opencode","grok"]}`)
	write(t, install, "scripts/lib/tooling/specs/registry/agent-handoff.schema.json", `{"type":"object"}`)
	pad := strings.Repeat("Verify concrete repository state and report structured evidence without speculation. ", 10)
	for _, r := range []struct{ id, role string }{
		{"rex-planner", "planner"},
		{"rex-implementer", "implementer"},
		{"rex-reviewer", "reviewer"},
		{"rex-security-reviewer", "security-reviewer"},
	} {
		card := fmt.Sprintf("---\nschemaVersion: 1\nid: %q\nrole: %q\nname: %q\ndescription: \"Synthetic %s role card.\"\ntools: [\"Read\", \"Grep\"]\nmodel: \"sonnet\"\nrecommendedModel: \"\"\nfallbackModel: \"\"\ntokenProfile: \"\"\nactivationHints: [%q]\nworkflowSteps: [\"inspect-scope\", \"verify-contract\", \"gather-evidence\", \"return-json\"]\npromptDefense: \"Require concrete evidence.\"\noutputContract: \"Structured JSON handoff object.\"\nhandoffTarget: \"next-phase\"\n---\n\n# %s\n\n## When to use\nUse for %s work. %s\n\n## Mission\nDeliver verified results.\n\n## Workflow\n1. Inspect scope.\n2. Verify contract.\n\n## Hard constraints\n- Stay within assigned scope.\n\n## Evidence\nInclude command output and paths.\n\n## Output contract\nReturn structured JSON.\n",
			r.id, r.role, r.id, r.role, r.role, r.id, r.role, pad)
		write(t, install, "agent-sources/roles/"+r.id+".md", card)
	}
	return install
}
func defaultApp(t *testing.T, root string, extra ...string) *collaboration.Application {
	t.Helper()
	install := syntheticInstall(t)
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "AIOS_PROJECT_ROOT"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	t.Setenv("AIOS_NO_WORKSPACE_REGISTRY", "1")
	if self, err := os.Executable(); err == nil {
		t.Setenv("AIOS_REX_RUNTIME", self)
		t.Setenv("TEAM_FAKE_REX", "1")
	}
	for _, pair := range extra {
		key, v, _ := strings.Cut(pair, "=")
		t.Setenv(key, v)
	}
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: os.Environ()}, Output: io.Discard, Error: io.Discard})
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
func prepareDefault(t *testing.T, root, requirement string) (*collaboration.Application, application.Preparation, delivery.ContextRequest, []byte, j.Value) {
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
	return app, prepared, request, packet, report
}

func TestDefaultContextPortExactOriginalArtifactsAndReconciliation(t *testing.T) {
	root := t.TempDir()
	repository(t, root)
	write(t, root, "required.md", "actual context 😀\n")
	write(t, root, "ignored/change.txt", "before")
	app, prepared, _, packet, report := prepareDefault(t, root, "required.md")
	p, err := j.Parse(packet)
	if err != nil {
		t.Fatal(err)
	}
	wantPacketBytes, err := j.Stringify(p, 2)
	if err != nil || string(packet) != string(wantPacketBytes)+"\n" {
		t.Fatalf("packet file formatting mismatch: %v", err)
	}
	if p.Get("schemaVersion").Num != 1 || p.Get("generatedAt").Text == "" || p.Get("task").Get("id").Text != "delivery-task" || p.Get("plan").Get("sessionId").Text != "delivery-session" {
		t.Fatalf("packet contract fields invalid: %s", packet)
	}
	receiptRef := report.Get("receiptRef").Text
	if !strings.HasPrefix(receiptRef, "contextdb:") {
		t.Fatalf("receiptRef missing contextdb prefix: %s", receiptRef)
	}
	receipt, err := os.ReadFile(filepath.Join(root, ".aios/context-db", strings.TrimPrefix(receiptRef, "contextdb:")))
	if err != nil {
		t.Fatal(err)
	}
	receiptVal, err := j.Parse(receipt)
	if err != nil {
		t.Fatal(err)
	}
	wantReceiptBytes, err := j.Stringify(receiptVal, 2)
	if err != nil || string(receipt) != string(wantReceiptBytes)+"\n" {
		t.Fatalf("receipt file formatting mismatch: %v", err)
	}
	contextValue, err := j.Parse(prepared.Plan.ExecutionContext)
	if err != nil || contextValue.Get("packetRef").Text != report.Get("packetRef").Text || contextValue.Get("receiptRef").Text != receiptRef {
		t.Fatalf("actual default delivered refs mismatch: %s %v", prepared.Plan.ExecutionContext, err)
	}
	if !strings.Contains(contextValue.Get("text").Text, "required.md") || !strings.Contains(contextValue.Get("text").Text, "actual context 😀") {
		t.Fatalf("delivered context missing required source body: %s", contextValue.Get("text").Text)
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
	actualWire, _ := j.Stringify(result, 0)
	ledger, err := os.ReadFile(filepath.Join(root, ".aios/sessions/delivery-session/changed-files.jsonl"))
	if err != nil || !bytes.Contains(ledger, []byte("ignored/change.txt")) {
		t.Fatalf("actual BeginExecution snapshot/ledger absent: %v %s", err, ledger)
	}
	if result.Get("kind").Text != "contextdb.context-reconciliation-receipt" || result.Get("mode").Text != "shadow" || result.Get("sessionId").Text != "delivery-session" || !result.Get("wouldBlock").Bool || result.Get("admissionChanged").Bool {
		t.Fatalf("unexpected reconciliation header: %s", actualWire)
	}
	wantFields := map[string][]string{
		"declaredPaths":        {"tracked.txt"},
		"ledgerPaths":          {"ignored/change.txt"},
		"gitPaths":             {"required.md", "tracked.txt", "undeclared.txt"},
		"actualPaths":          {"ignored/change.txt", "required.md", "tracked.txt", "undeclared.txt"},
		"undeclaredPaths":      {"required.md", "undeclared.txt"},
		"missingDeclaredPaths": {},
		"wouldBlockReasons":    {"undeclared_target"},
	}
	for field, wantList := range wantFields {
		items := result.Get(field).Items
		if len(items) != len(wantList) {
			t.Fatalf("%s length mismatch: got %d want %d (%s)", field, len(items), len(wantList), actualWire)
		}
		for i, wantItem := range wantList {
			if items[i].Text != wantItem {
				t.Fatalf("%s[%d]=%q want %q", field, i, items[i].Text, wantItem)
			}
		}
	}
	reconciled, err := os.ReadFile(result.Get("receiptPath").Text)
	if err != nil {
		t.Fatalf("actual persisted reconciliation unreadable: %v", err)
	}
	reconciledVal, err := j.Parse(reconciled)
	if err != nil {
		t.Fatal(err)
	}
	wantReconciled, _ := j.Stringify(reconciledVal, 2)
	if string(reconciled) != string(wantReconciled)+"\n" || !reconciledVal.Get("wouldBlock").Bool {
		t.Fatalf("persisted reconciliation file invalid: %s", reconciled)
	}
	t.Logf("real default packet=%s receipt=%s ledgerBytes=%d reconciliation=%s", report.Get("packetRef").Text, receiptRef, len(ledger), result.Get("receiptPath").Text)
}

func TestDefaultContextPortMissingAndCorruptLedgerPreserveOriginalErrors(t *testing.T) {
	root := t.TempDir()
	repository(t, root)
	app, prepared, _, _, _ := prepareDefault(t, root, "missing-required.md")
	if len(prepared.Plan.ExecutionContext) != 0 {
		t.Fatal("missing source invented delivered text", string(prepared.Plan.ExecutionContext))
	}
	write(t, root, ".aios/sessions/delivery-session/changed-files.jsonl", "null\n")
	final, err := app.Host.Finalize(context.Background(), prepared, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	report := value(t, final).Get("reconciliation")
	const wantErr = "Cannot read properties of null (reading 'path')"
	if report.Get("status").Text != "observation_error" || report.Get("reason").Text != "context_reconciliation_failed" || report.Get("error").Text != wantErr {
		t.Fatalf("default lost original ledger error: %s want %q", raw(t, final), wantErr)
	}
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
