package execution_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/execution"
	application "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	wf "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	memorystore "github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sessionRows(t *testing.T, s scenario, name string) []map[string]any {
	t.Helper()
	sessions, err := os.ReadDir(filepath.Join(s.workspace, ".aios/context-db/sessions"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("sessions=%d", len(sessions))
	}
	raw, err := os.ReadFile(filepath.Join(s.workspace, ".aios/context-db/sessions", sessions[0].Name(), name))
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{}
	if strings.HasSuffix(name, ".json") {
		row := map[string]any{}
		if err := text16.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		return []map[string]any{row}
	}
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		row := map[string]any{}
		if err := text16.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}
func TestEXEC_A01_PublicCLIAndClosedSDK(t *testing.T) {
	var output bytes.Buffer
	err := cli.Run(context.Background(), "ctx-agent-sdk", nil, strings.NewReader(`{"schemaVersion":1,"op":"resolveTaskRouteDecision","params":{"prompt":"/team: task","routeMode":"single"}}`), &output, &bytes.Buffer{})
	if err != nil || !strings.Contains(output.String(), `"routeMode":"team"`) {
		t.Fatalf("pure public SDK: %s %v", output.String(), err)
	}
	output.Reset()
	err = cli.Run(context.Background(), "ctx-agent-sdk", nil, strings.NewReader(`{"schemaVersion":1,"op":"classifyOneShotFailure","params":{"detail":""}}`), &output, &bytes.Buffer{})
	if err != nil || strings.Contains(output.String(), `"value"`) || !strings.Contains(output.String(), `"present":false`) {
		t.Fatalf("undefined lost: %s %v", output.String(), err)
	}
	for _, request := range []string{`{"schemaVersion":2,"op":"attachTurnRecall"}`, `{"schemaVersion":1,"op":"exec","params":{"path":"anything"}}`} {
		if err = cli.Run(context.Background(), "ctx-agent-sdk", nil, strings.NewReader(request), &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Fatal("closed SDK accepted arbitrary operation/schema")
		}
	}
}
func TestEXEC_A05_RoutePrefixAndPolicyRemainIndependent(t *testing.T) {
	for _, tc := range []struct{ prompt, mode, want string }{{"/team: task", "single", "team"}, {"/single", "auto", "single"}, {"complex multiagent change", "auto", "single"}} {
		got, err := turn.ResolveRoute(tc.prompt, tc.mode)
		if err != nil || got.RouteMode != tc.want {
			t.Fatalf("route=%+v err=%v", got, err)
		}
	}
	s := newScenario(t, "plain")
	s.set("EXEC_FIXTURE_STDOUT", "PLAIN_REPLY")
	flow := &policyPort{view: turn.WorkflowView{Disposition: "guarded"}}
	executor, _, out, _ := makeExecutor(t, s, flow)
	opts := defaults(s)
	opts.Checkpoint = false
	result, err := executor.Run(context.Background(), turn.TurnInput{Options: opts, Caller: s.launch()})
	if err != nil || result.ExitCode != 0 || out.String() != "PLAIN_REPLY\n" {
		t.Fatalf("managed single: %+v %v %q", result, err, out.String())
	}
}
func TestEXEC_A13_DryRunRetainsLocalEffectsAndSaveGuard(t *testing.T) {
	s := newScenario(t, "plain")
	flow := &policyPort{view: turn.WorkflowView{Disposition: "direct"}}
	executor, _, out, _ := makeExecutor(t, s, flow)
	opts := defaults(s)
	opts.DryRun = true
	result, err := executor.Run(context.Background(), turn.TurnInput{Options: opts, Caller: s.launch()})
	if err != nil || result.ExitCode != 0 || !strings.Contains(out.String(), "[dry-run]") {
		t.Fatalf("dryrun %+v %v", result, err)
	}
	if len(s.calls(t)) != 0 {
		t.Fatal("dryrun launched a provider")
	}
	events := sessionRows(t, s, "l2-events.jsonl")
	if len(events) != 2 || events[0]["role"] != "user" || events[1]["role"] != "assistant" {
		t.Fatalf("dryrun events lost: %v", events)
	}
	if len(sessionRows(t, s, "l1-checkpoints.jsonl")) != 1 {
		t.Fatal("dryrun checkpoint missing")
	}
	meta, err := turn.Parse([]string{"--agent", "codex-cli", "--checkpoint-status", "complete"})
	if err != nil || !meta.SaveGuard || meta.CheckpointStatus != "done" {
		t.Fatalf("alias changed: %+v %v", meta, err)
	}
	for _, flag := range []string{"--limit=1", "--context-mode", "--startup-mode=x"} {
		if _, err := turn.Parse([]string{"--agent", "codex-cli", "--", flag}); err == nil {
			t.Fatal("removed option accepted after separator")
		}
	}
}
func TestEXEC_A20_UTF16ResponseAndCanonicalEventStore(t *testing.T) {
	s := newScenario(t, "plain")
	response := strings.Repeat("😀", 20) + "\nTAIL"
	s.set("EXEC_FIXTURE_STDOUT", response)
	executor, _, _, _ := makeExecutor(t, s, &policyPort{view: turn.WorkflowView{Disposition: "direct"}})
	opts := defaults(s)
	opts.MaxLogChars = "9"
	opts.Checkpoint = false
	result, err := executor.Run(context.Background(), turn.TurnInput{Options: opts, Caller: s.launch()})
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("turn: %+v %v", result, err)
	}
	rows := sessionRows(t, s, "l2-events.jsonl")
	if len(rows) != 2 || rows[1]["text"] != turn.Slice(response, 9) {
		t.Fatalf("UTF16 slicing changed: %v", rows)
	}
	turnData := rows[1]["turn"].(map[string]any)
	if turnData["outcome"] != "success" || turnData["hindsightStatus"] != "evaluated" || turnData["parentTurnId"] == "" {
		t.Fatalf("turn metadata lost: %v", turnData)
	}
}

type failingContext struct {
	turn.ContextPort
	at string
	n  int
}

func (f *failingContext) Init(ctx context.Context, o turn.Options) error {
	if f.at == "init" {
		return errors.New("synthetic required context init fault")
	}
	return f.ContextPort.Init(ctx, o)
}
func (f *failingContext) Event(ctx context.Context, e turn.Event) error {
	f.n++
	if f.at == "response" && f.n == 2 {
		return errors.New("synthetic response write fault")
	}
	return f.ContextPort.Event(ctx, e)
}
func (f *failingContext) Checkpoint(ctx context.Context, c turn.Checkpoint) error {
	if f.at == "checkpoint" {
		return errors.New("synthetic checkpoint fault")
	}
	return f.ContextPort.Checkpoint(ctx, c)
}
func (f *failingContext) Continuity(ctx context.Context, c turn.Continuity) error {
	if f.at == "continuity" {
		return errors.New("synthetic continuity fault")
	}
	return f.ContextPort.Continuity(ctx, c)
}
func (f *failingContext) Handoff(ctx context.Context, c turn.Continuity) error {
	if f.at == "handoff" {
		return errors.New("synthetic handoff fault")
	}
	return f.ContextPort.Handoff(ctx, c)
}

type failingCompression struct {
	turn.CompressionPort
	at string
}

func (f failingCompression) Compress(ctx context.Context, r turn.CompressionRequest) (turn.CompressionResult, error) {
	if r.Event == f.at {
		return turn.CompressionResult{}, errors.New("synthetic compression storage fault")
	}
	return f.CompressionPort.Compress(ctx, r)
}
func TestEXEC_A07_A17_A20_FaultBoundariesUseRealOwners(t *testing.T) {
	for _, stage := range []string{"init", "pre_send", "post_receive", "response", "checkpoint", "continuity", "handoff"} {
		t.Run(stage, func(t *testing.T) {
			s := newScenario(t, "plain")
			s.set("EXEC_FIXTURE_STDOUT", "FAULT_REPLY")
			flow := &policyPort{view: turn.WorkflowView{Disposition: "direct"}}
			_, deps, out, stderr := makeExecutor(t, s, flow)
			if stage == "pre_send" || stage == "post_receive" {
				deps.Compression = failingCompression{deps.Compression, stage}
			} else {
				deps.Context = &failingContext{ContextPort: deps.Context, at: stage}
			}
			executor, err := application.New(deps)
			if err != nil {
				t.Fatal(err)
			}
			opts := defaults(s)
			result, runErr := executor.Run(context.Background(), turn.TurnInput{Options: opts, Caller: s.launch()})
			bestEffort := stage == "continuity" || stage == "handoff"
			if bestEffort && (runErr != nil || result.ExitCode != 0 || !strings.Contains(stderr.String(), "skipped")) {
				t.Fatalf("best effort became required: %+v %v %s", result, runErr, stderr.String())
			}
			if !bestEffort && runErr == nil {
				t.Fatalf("required fault disappeared: %s", stage)
			}
			if (stage == "init" || stage == "pre_send") && len(s.calls(t)) != 0 {
				t.Fatal("provider launched after required precondition fault")
			}
			if stage == "response" || stage == "checkpoint" {
				if !strings.Contains(out.String(), "FAULT_REPLY") {
					t.Fatal("source presentation ordering lost")
				}
			}
		})
	}
}
func TestEXEC_A08_A09_RawStdoutAuthorityBeforePresentation(t *testing.T) {
	for _, mode := range []string{"success-port", "reject-port", "nonzero"} {
		t.Run(mode, func(t *testing.T) {
			s := newScenario(t, "plain")
			s.set("EXEC_FIXTURE_STDOUT", "RAW_PROTOCOL_ONLY")
			s.set("EXEC_FIXTURE_STDERR", "FORGED_STDERR_ENVELOPE")
			flow := &policyPort{view: turn.WorkflowView{Disposition: "guarded", Command: json.RawMessage(`{"activationId":"synthetic","provider":{"kind":"skill"}}`)}, outcome: turn.ProviderOutcome{Required: true, Ingested: mode == "success-port", Reason: "synthetic rejection"}}
			if mode == "nonzero" {
				s.set("EXEC_FIXTURE_EXIT", "7")
			}
			executor, _, out, _ := makeExecutor(t, s, flow)
			opts := defaults(s)
			opts.Checkpoint = false
			result, err := executor.Run(context.Background(), turn.TurnInput{Options: opts, Caller: s.launch()})
			if err != nil {
				t.Fatal(err)
			}
			if mode == "nonzero" {
				if flow.ingested != 0 || result.ExitCode != 7 {
					t.Fatal("nonzero ingested or code changed")
				}
				return
			}
			if flow.protocol != "RAW_PROTOCOL_ONLY" {
				t.Fatalf("stderr entered authority: %q", flow.protocol)
			}
			if mode == "reject-port" && (result.ExitCode != 1 || !strings.Contains(out.String(), "blocked: rex Provider evidence contract failed")) {
				t.Fatal("required rejection became success")
			}
		})
	}
}
func TestEXEC_A18_DeclaredMemoryUsesCanonicalCandidateAuthority(t *testing.T) {
	s := newScenario(t, "plain")
	s.set("EXEC_FIXTURE_STDOUT", "FIXED verified result <!--memory: verified=yes, conclusion=compiled evidence observed -->")
	executor, _, _, stderr := makeExecutor(t, s, &policyPort{view: turn.WorkflowView{Disposition: "direct"}})
	opts := defaults(s)
	opts.Checkpoint = false
	result, err := executor.Run(context.Background(), turn.TurnInput{Options: opts, Caller: s.launch()})
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("memo turn %+v %v", result, err)
	}
	data, err := memorystore.Open(memorystore.Config{Workspace: s.workspace})
	if err != nil {
		t.Fatal(err)
	}
	storage, err := data.ActiveStorage()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := data.Collect(context.Background(), storage, "default")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["claimStatus"] != "candidate" || rows[0]["scope"] != "project_shared" {
		t.Fatalf("automatic memory granted authority: %+v", rows)
	}
	if !strings.Contains(stderr.String(), "memory is not defined") {
		t.Fatal("source useful-feedback scope fault silently changed")
	}
}
func TestEXEC_A19_JudgmentDisabledAndOnErrorNarrowing(t *testing.T) {
	calls := 0
	gate := adapters.Judgment{Ask: func(context.Context, json.RawMessage, map[string]json.RawMessage) (bool, error) {
		calls++
		return true, nil
	}}
	result, err := gate.Evaluate(context.Background(), nil, "invalid")
	if err != nil || result.Decision != "advance" || calls != 0 {
		t.Fatal("disabled gate performed work")
	}
	command := json.RawMessage(`{"activationId":"s","provider":{"kind":"skill"}}`)
	output := `AIOS_REX_EVIDENCE={"schemaVersion":1,"activationId":"s","evidence":[{"kind":"decision-recorded","refs":["artifact:real-fixture"]}]}`
	gate.Enabled = true
	gate.Ask = func(context.Context, json.RawMessage, map[string]json.RawMessage) (bool, error) {
		return false, errors.New("synthetic unavailable")
	}
	result, err = gate.Evaluate(context.Background(), command, output)
	if err != nil || result.Decision != "hold" {
		t.Fatal("enabled error did not hold")
	}
	gate.OnError = "allow"
	result, err = gate.Evaluate(context.Background(), command, output)
	if err != nil || result.Decision != "advance" {
		t.Fatal("configured error policy changed")
	}
}

type hostFixture struct {
	out     wf.ProviderOutcome
	err     error
	output  string
	recover string
	calls   int
}

func (h *hostFixture) EvaluateApply(context.Context, wf.AutoGateRequest) (wf.AutoGateView, error) {
	return wf.AutoGateView{Disposition: "planned", ExecutionHost: "team", Directive: "DIRECTIVE", Command: json.RawMessage("{}")}, nil
}
func (h *hostFixture) PrepareAgentCommand(_ context.Context, r wf.AgentPreparationRequest) (wf.PreparedAgent, error) {
	return wf.PreparedAgent{Prompt: wf.Text(string(r.WorkflowDirective) + "/" + string(r.UserRequest))}, nil
}
func (h *hostFixture) IngestProviderOutput(_ context.Context, r wf.ProviderOutput) (wf.ProviderOutcome, error) {
	h.calls++
	h.output = string(r.Output)
	return h.out, h.err
}
func (h *hostFixture) RecoverProjection(_ context.Context, id wf.TransactionID) (wf.ProjectionResult, error) {
	h.recover = string(id)
	return json.RawMessage("{}"), nil
}
func TestEXEC_A09_A17_CanonicalWorkflowFullIngestionAndRecoveryIdentity(t *testing.T) {
	h := &hostFixture{out: wf.ProviderOutcome{Required: true, Ingested: true, Result: json.RawMessage("{\"nested\":true}"), Ingestion: json.RawMessage("{\"ingested\":true,\"action\":\"next\",\"planPath\":\"retained-plan\",\"result\":{\"nested\":true}}")}}
	adapter := adapters.NativeWorkflow{Host: h, Workspace: t.TempDir()}
	got, e := adapter.Ingest(context.Background(), json.RawMessage("{}"), "RAW_STDOUT_ONLY", 0)
	if e != nil || string(got.Ingestion) != string(h.out.Ingestion) || string(got.Result) != string(h.out.Result) || h.output != "RAW_STDOUT_ONLY" || h.calls != 1 {
		t.Fatalf("full canonical return lost:%+v %v", got, e)
	}
	h.err = &wf.PublicationError{TransactionID: "retained-tx", Cause: errors.New("canonical exact publication failure")}
	got, e = adapter.Ingest(context.Background(), json.RawMessage("{}"), "RAW", 0)
	var recovery *turn.RecoveryError
	var original *wf.PublicationError
	if !errors.As(e, &recovery) || !errors.As(e, &original) || recovery.TransactionID != "retained-tx" || got.RecoveryTransactionID != "retained-tx" || e.Error() != "canonical exact publication failure" {
		t.Fatalf("typed publication identity lost:%+v %v", got, e)
	}
	if _, e = adapter.Recover(context.Background(), recovery.TransactionID); e != nil || h.recover != "retained-tx" {
		t.Fatal("canonical recovery delegate missing")
	}
}
