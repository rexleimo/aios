package routing_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	wf "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
)

// These are consumer-contract probes. They do not admit Team, Harness or Rex.
type contextPort struct{ turn.ContextPort }

func (contextPort) Init(context.Context, turn.Options) error { return nil }
func (contextPort) Session(context.Context, turn.Options) (string, error) {
	return "resolved-owner-session", nil
}
func (contextPort) WorkspaceIndex(context.Context, turn.Options) error { return nil }
func (contextPort) Event(context.Context, turn.Event) error            { return nil }

type memoPort struct{ turn.MemoPort }

func (memoPort) Recall(context.Context, turn.Options, turn.WorkflowView) (string, error) {
	return "", nil
}
func (memoPort) Record(context.Context, turn.MemoRequest) error { return nil }

type toolingPort struct{ turn.ToolingPort }

func (toolingPort) Startup(context.Context, turn.Options) error { return nil }

type compressionPort struct{ turn.CompressionPort }

func (compressionPort) Compress(_ context.Context, in turn.CompressionRequest) (turn.CompressionResult, error) {
	if in.Event == "post_receive" {
		return turn.CompressionResult{JSON: []byte("COMPACT_PRESENTATION"), HasRefs: true}, nil
	}
	return turn.CompressionResult{}, nil
}

type workflowHost struct {
	view    wf.AutoGateView
	outcome wf.ProviderOutcome
	err     error
	calls   int
	input   string
	recover string
}

func (h *workflowHost) EvaluateApply(context.Context, wf.AutoGateRequest) (wf.AutoGateView, error) {
	return h.view, nil
}
func (h *workflowHost) PrepareAgentCommand(context.Context, wf.AgentPreparationRequest) (wf.PreparedAgent, error) {
	panic("skill fixture must not prepare an Agent")
}
func (h *workflowHost) IngestProviderOutput(_ context.Context, in wf.ProviderOutput) (wf.ProviderOutcome, error) {
	h.calls++
	h.input = string(in.Output)
	return h.outcome, h.err
}
func (h *workflowHost) RecoverProjection(_ context.Context, id wf.TransactionID) (wf.ProjectionResult, error) {
	h.recover = string(id)
	return json.RawMessage(`{"recovered":true}`), nil
}

type routePort struct {
	input  turn.TurnInput
	prompt string
	err    error
}

func (r *routePort) Execute(_ context.Context, in turn.TurnInput, _ turn.RouteDecision, prompt string) (turn.RouteResult, error) {
	r.input, r.prompt = in, prompt
	return adapters.MapRouteResult("actual display", "RAW_ROUTE_PROTOCOL", 0,
		map[string]any{"result": map[string]any{"routeNested": true}, "action": "FORGED_REPORT_ACTION", "planPath": "FORGED_REPORT_PATH", "ingestion": "FORGED_REPORT_INGESTION"}, r.err)
}

func fixture(t *testing.T, h *workflowHost, r *routePort) (*execution.Executor, turn.TurnInput) {
	t.Helper()
	adapter := adapters.NativeWorkflow{Host: h}
	executor, err := execution.New(execution.Dependencies{Context: contextPort{}, Memo: memoPort{}, Tooling: toolingPort{}, Compression: compressionPort{}, Process: clients.NativeProcess{}, Workflow: adapter, Routes: r})
	if err != nil {
		t.Fatal(err)
	}
	o := turn.Defaults()
	o.Agent, o.Prompt, o.Workspace, o.Session = "codex-cli", "/team: task", t.TempDir(), "caller-session"
	o.Bootstrap, o.Checkpoint = false, false
	return executor, turn.TurnInput{Options: o, Caller: turn.LaunchContext{Env: []string{"CTXDB_WORKFLOW_PLAN_PATH=FORGED_ENV_PATH"}}, Workflow: turn.WorkflowView{Action: "FORGED_INPUT_ACTION", PlanPath: "FORGED_INPUT_PATH"}}
}

func host() *workflowHost {
	return &workflowHost{
		view:    wf.AutoGateView{Disposition: "planned", ExecutionHost: "team", Directive: "OWNER_DIRECTIVE", Command: json.RawMessage(`{"provider":{"kind":"skill"}}`), Result: json.RawMessage(`{"decision":{"action":"continue"},"plan":{"absolutePath":"owner/plan.json"},"fullApply":{"kept":true}}`)},
		outcome: wf.ProviderOutcome{Required: true, Ingested: true, Result: json.RawMessage(`{"capabilityNested":{"kept":true}}`), Ingestion: json.RawMessage(`{"ingested":true,"action":"next","planPath":"owner/next.json","result":{"capabilityNested":{"kept":true}},"fullEnvelope":{"kept":true}}`)},
	}
}

func TestRouteABISeparatesBusinessResultFromWorkflowAuthority(t *testing.T) {
	h, r := host(), &routePort{}
	executor, input := fixture(t, h, r)
	got, err := executor.Run(context.Background(), input)
	if err != nil || got.ExitCode != 0 {
		t.Fatalf("run=%+v error=%v", got, err)
	}
	if r.input.Options.Session != "resolved-owner-session" || r.input.Workflow.PlanPath != "owner/plan.json" || r.input.Workflow.Action != "continue" || r.prompt != "OWNER_DIRECTIVE\n## User request\n\ntask\n" {
		t.Fatalf("canonical route inputs lost: %+v prompt=%q", r.input, r.prompt)
	}
	if !bytes.Equal(got.Workflow.Result, h.view.Result) || !bytes.Equal(got.ProviderOutcome.Result, h.outcome.Result) || !bytes.Equal(got.ProviderOutcome.Ingestion, h.outcome.Ingestion) {
		t.Fatal("full apply, nested capability result or full ingestion was substituted")
	}
	if got.ProviderOutcome.Action != "next" || got.ProviderOutcome.PlanPath != "owner/next.json" || h.calls != 1 || h.input != "RAW_ROUTE_PROTOCOL" || got.Presentation != "COMPACT_PRESENTATION" {
		t.Fatalf("authority/protocol ordering lost: %+v calls=%d input=%q", got, h.calls, h.input)
	}
	var report map[string]any
	if got.RoutedResult == nil || json.Unmarshal(got.RoutedResult.Result, &report) != nil || report["action"] != "FORGED_REPORT_ACTION" || report["result"].(map[string]any)["routeNested"] != true {
		t.Fatal("complete inward report lost")
	}
	if reflect.TypeOf(turn.RouteResult{}).NumField() != 4 {
		t.Fatal("route transport ABI acquired authority-owned fields")
	}
}

func TestRoutePublicationFailurePreservesOriginalErrorAndTransaction(t *testing.T) {
	h := host()
	original := &wf.PublicationError{TransactionID: "route-original-tx", Cause: errors.New("publication failed")}
	r := &routePort{err: original}
	executor, input := fixture(t, h, r)
	got, err := executor.Run(context.Background(), input)
	var public *wf.PublicationError
	var recovery *turn.RecoveryError
	if !errors.Is(err, original) || !errors.As(err, &public) || !errors.As(err, &recovery) || recovery.TransactionID != original.TransactionID || got.ProviderOutcome.RecoveryTransactionID != original.TransactionID || h.calls != 0 {
		t.Fatalf("route failure identity lost: %+v error=%v calls=%d", got, err, h.calls)
	}
	if got.ProviderOutcome.Ingested || len(got.ProviderOutcome.Ingestion) != 0 {
		t.Fatal("failed route manufactured ingestion")
	}
	adapter := adapters.NativeWorkflow{Host: h}
	if _, err = adapter.Recover(context.Background(), recovery.TransactionID); err != nil || h.recover != original.TransactionID {
		t.Fatal("canonical recovery identity changed")
	}
}

func TestIngestionPublicationFailureKeepsBothFullValues(t *testing.T) {
	h := host()
	original := &wf.PublicationError{TransactionID: "ingest-original-tx", Cause: errors.New("ingestion publication failed")}
	h.err = original
	adapter := adapters.NativeWorkflow{Host: h}
	got, err := adapter.Ingest(context.Background(), h.view.Command, "RAW", 0)
	if !errors.Is(err, original) || got.RecoveryTransactionID != original.TransactionID || !bytes.Equal(got.Result, h.outcome.Result) || !bytes.Equal(got.Ingestion, h.outcome.Ingestion) {
		t.Fatalf("ingestion failure lost partial canonical values: %+v %v", got, err)
	}
}
