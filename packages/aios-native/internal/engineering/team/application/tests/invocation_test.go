package team_test

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	phaseapp "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/hooks"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Invoke does not enter managed Run. These dependencies deliberately fail if a
// wrapper accidentally selects Run and tries workflow/context/model semantics.
type unusedServices struct{}

func (unusedServices) Init(context.Context, turn.Options) error {
	return errors.New("unexpected managed Run")
}
func (unusedServices) Session(context.Context, turn.Options) (string, error) {
	return "", errors.New("unexpected managed session")
}
func (unusedServices) WorkspaceIndex(context.Context, turn.Options) error {
	return errors.New("unexpected managed workspace")
}
func (unusedServices) Event(context.Context, turn.Event) error {
	return errors.New("unexpected managed event")
}
func (unusedServices) Checkpoint(context.Context, turn.Checkpoint) error {
	return errors.New("unexpected managed checkpoint")
}
func (unusedServices) Continuity(context.Context, turn.Continuity) error {
	return errors.New("unexpected managed continuity")
}
func (unusedServices) Handoff(context.Context, turn.Continuity) error {
	return errors.New("unexpected managed handoff")
}
func (unusedServices) Close() error { return nil }
func (unusedServices) EvaluateApply(context.Context, turn.WorkflowRequest) (turn.WorkflowView, error) {
	return turn.WorkflowView{}, errors.New("unexpected workflow")
}
func (unusedServices) PrepareAgent(context.Context, json.RawMessage, string, string) (turn.PreparedAgent, error) {
	return turn.PreparedAgent{}, errors.New("unexpected prepare")
}
func (unusedServices) Ingest(context.Context, json.RawMessage, string, int) (turn.ProviderOutcome, error) {
	return turn.ProviderOutcome{}, errors.New("unexpected Rex ingest")
}
func (unusedServices) Recall(context.Context, turn.Options, turn.WorkflowView) (string, error) {
	return "", errors.New("unexpected recall")
}
func (unusedServices) Record(context.Context, turn.MemoRequest) error {
	return errors.New("unexpected memo")
}
func (unusedServices) Startup(context.Context, turn.Options) error {
	return errors.New("unexpected startup")
}
func (unusedServices) Bootstrap(context.Context, turn.Options) (string, error) {
	return "", errors.New("unexpected bootstrap")
}

type observedCompression struct {
	inner    turn.CompressionPort
	requests []turn.CompressionRequest
	fail     string
}

func (c *observedCompression) Compress(ctx context.Context, r turn.CompressionRequest) (turn.CompressionResult, error) {
	c.requests = append(c.requests, r)
	if r.Event == c.fail {
		return turn.CompressionResult{}, errors.New("required hook fixture failure")
	}
	return c.inner.Compress(ctx, r)
}
func (c *observedCompression) RecordUncontrolled(ctx context.Context, r turn.CompressionRequest, e error) error {
	return c.inner.RecordUncontrolled(ctx, r, e)
}
func invokeFixture(t *testing.T) (*execution.Executor, execution.InvocationInput, string) {
	t.Helper()
	root := t.TempDir()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(root, name)
	input, err := os.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(output, input); err != nil {
		t.Fatal(err)
	}
	if err = output.Close(); err != nil {
		t.Fatal(err)
	}
	observation := filepath.Join(root, "observed.json")
	env := []string{"PATH=" + root, "TEAM_INVOKE_FIXTURE=1", "TEAM_INVOKE_OBSERVATION=" + observation, "TEMP=" + root, "TMP=" + root, "TMPDIR=" + root, "HOME=" + root, "USERPROFILE=" + root, "APPDATA=" + root, "LOCALAPPDATA=" + root}
	if system := os.Getenv("SystemRoot"); system != "" {
		env = append(env, "SystemRoot="+system)
	}
	deps := unusedServices{}
	executor, err := execution.New(execution.Dependencies{Workflow: deps, Context: deps, Memo: deps, Tooling: deps, Compression: adapters.Compression{}, Process: clients.NativeProcess{}})
	if err != nil {
		t.Fatal(err)
	}
	return executor, execution.InvocationInput{Client: "claude-code", Caller: execution.LaunchContext{CWD: root, InstallRoot: root, Env: env}}, observation
}
func TestGroupchatInvokeOriginalPromptSingleOuterHooks(t *testing.T) {
	executor, input, observation := invokeFixture(t)
	compression := &observedCompression{inner: adapters.Compression{}}
	speaker := groupchat.InvocationSpeaker{Execution: executor, Input: input, Compression: compression, System: groupchat.SystemInput{AgentRole: "planner"}, Delivered: "PRIVATE-CONTEXT", RedactText: func(s string) string { return strings.ReplaceAll(s, "PRIVATE-CONTEXT", "[context ref]") }}
	response, err := speaker.Speak(context.Background(), groupchat.Request{Role: "planner", Speaker: "planner", Task: "EXECUTABLE-TASK", Root: input.Caller.CWD, Session: "synthetic", History: &groupchat.History{}})
	if err != nil {
		t.Fatal(err)
	}
	if response.Handoff == nil || response.Handoff.Status != "completed" || response.Handoff.Context != "Go fixture observed executable prompt" {
		t.Fatal(response)
	}
	if len(compression.requests) != 2 || compression.requests[0].Event != "pre_send" || compression.requests[1].Event != "post_receive" {
		t.Fatal(compression.requests)
	}
	if strings.Contains(compression.requests[0].Text, "PRIVATE-CONTEXT") {
		t.Fatal("unredacted hook input")
	}
	raw, err := os.ReadFile(observation)
	if err != nil {
		t.Fatal(err)
	}
	var observed struct {
		Args []string `json:"args"`
	}
	if err = json.Unmarshal(raw, &observed); err != nil {
		t.Fatal(err)
	}
	prompt := strings.Join(observed.Args, " ")
	if !strings.Contains(prompt, "EXECUTABLE-TASK") || !strings.Contains(prompt, "PRIVATE-CONTEXT") {
		t.Fatal("executable task replaced by display packet", prompt)
	}
	if strings.Contains(response.Raw, "aios.compact_packet") && strings.Contains(response.Handoff.Context, "aios.compact_packet") {
		t.Fatal("packet substituted for normalized handoff")
	}
}
func TestGroupchatRequiredPostHookRejectsWithoutReplay(t *testing.T) {
	executor, input, _ := invokeFixture(t)
	compression := &observedCompression{inner: adapters.Compression{}, fail: "post_receive"}
	speaker := groupchat.InvocationSpeaker{Execution: executor, Input: input, Compression: compression}
	_, err := speaker.Speak(context.Background(), groupchat.Request{Role: "planner", Task: "synthetic", Root: input.Caller.CWD, Session: "synthetic"})
	if err == nil || len(compression.requests) != 2 {
		t.Fatal("required hook failure swallowed or replayed", err, len(compression.requests))
	}
}

type invocationFunction func(context.Context, execution.InvocationInput) (execution.InvocationResult, error)

func (f invocationFunction) Invoke(ctx context.Context, in execution.InvocationInput) (execution.InvocationResult, error) {
	return f(ctx, in)
}
func TestGroupchatMissingOwnedCaptureCannotPublishHandoff(t *testing.T) {
	compression := &observedCompression{inner: adapters.Compression{}}
	speaker := groupchat.InvocationSpeaker{Execution: invocationFunction(func(context.Context, execution.InvocationInput) (execution.InvocationResult, error) {
		return execution.InvocationResult{ExitCode: 0, ProtocolOutput: `{"status":"completed","contextSummary":"not proof"}`}, nil
	}), Compression: compression}
	result, err := speaker.Speak(context.Background(), groupchat.Request{Role: "planner", Task: "synthetic", Root: t.TempDir(), Session: "synthetic"})
	if err == nil || result.Handoff != nil {
		t.Fatal("missing owned process proof promoted from parsed handoff", result, err)
	}
	if len(compression.requests) != 1 || compression.requests[0].Event != "pre_send" {
		t.Fatal("response published before owned proof", compression.requests)
	}
}

func TestCleanReplayRequiresActualExecutionInvocationAndSealedJoin(t *testing.T) {
	executor, input, observation := invokeFixture(t)
	ledger, err := state.NewInvocationLedger(executor)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const artifact = "synthetic-dispatch.json"
	if state.GuardReplay(ctx, ledger, artifact) == nil {
		t.Fatal("unstarted batch admitted")
	}
	if _, err = ledger.Seal(ctx, artifact); err == nil {
		t.Fatal("zero launches sealed as clean")
	}
	input.Prompt = "synthetic actual Execution Invoke"
	result, err := ledger.Invoke(ctx, artifact, input)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Capture == nil || !result.Capture.Proof.OwnedTreeGone {
		t.Fatal(result)
	}
	if _, err = os.Stat(observation); err != nil {
		t.Fatal("actual fixture was not invoked", err)
	}
	if state.GuardReplay(ctx, ledger, artifact) == nil {
		t.Fatal("unsealed batch admitted")
	}
	if _, err = ledger.Seal(ctx, artifact); err != nil {
		t.Fatal(err)
	}
	if err = state.GuardReplay(ctx, ledger, artifact); err != nil {
		t.Fatal("actual joined batch rejected", err)
	}
	if state.GuardReplay(ctx, ledger, "other-artifact") == nil {
		t.Fatal("join permit crossed artifact identity")
	}
	if _, err = ledger.Invoke(ctx, artifact, input); err == nil {
		t.Fatal("sealed batch reopened after replay admission")
	}
	empty, err := state.NewInvocationLedger(executor)
	if err != nil {
		t.Fatal(err)
	}
	if state.GuardReplay(ctx, empty, artifact) == nil {
		t.Fatal("artifact text restored lost process-local authority")
	}
}

type phasePromptsFunc func(context.Context, dag.Plan, dag.Job, dag.Phase, []dag.Run, *operations.Binding) (phaseapp.Prepared, error)

func (f phasePromptsFunc) Build(c context.Context, p dag.Plan, j dag.Job, ph dag.Phase, deps []dag.Run, b *operations.Binding) (phaseapp.Prepared, error) {
	return f(c, p, j, ph, deps, b)
}

type phaseProfileFunc func(context.Context, string, phaseapp.Prepared, dag.Job) (execution.InvocationInput, error)

func (f phaseProfileFunc) Invocation(c context.Context, client string, p phaseapp.Prepared, j dag.Job) (execution.InvocationInput, error) {
	return f(c, client, p, j)
}
func TestActualPhaseInvokeKeepsExecutablePromptAndRequiredHooksSeparate(t *testing.T) {
	for _, failPost := range []bool{false, true} {
		t.Run(map[bool]string{false: "joined", true: "required-post-rejection"}[failPost], func(t *testing.T) {
			executor, input, observation := invokeFixture(t)
			calls := 0
			job := dag.Job{ID: "phase.synthetic", Type: "phase", Role: "planner", Launch: dag.Launch{Executor: "fixture", Agent: "rex-planner", Target: "complete", OutputType: "handoff"}}
			compression := &observedCompression{inner: hooks.Native{Level: "L2", AgentID: "rex-planner"}}
			if failPost {
				compression.fail = "post_receive"
			}
			runner := phaseapp.Runner{Root: input.Caller.CWD, Client: input.Client, ExecutorLabel: "synthetic", Compression: compression,
				Execution: invocationFunction(func(ctx context.Context, in execution.InvocationInput) (execution.InvocationResult, error) {
					calls++
					return executor.Invoke(ctx, in)
				}),
				Prompts: phasePromptsFunc(func(context.Context, dag.Plan, dag.Job, dag.Phase, []dag.Run, *operations.Binding) (phaseapp.Prepared, error) {
					return phaseapp.Prepared{System: "Synthetic source prompt port", User: "PRIMARY-EXECUTABLE-TASK PRIVATE-CONTEXT " + strings.Repeat("source executable instructions ", 400)}, nil
				}),
				Profiles: phaseProfileFunc(func(_ context.Context, client string, p phaseapp.Prepared, _ dag.Job) (execution.InvocationInput, error) {
					copy := input
					copy.Client = client
					copy.Prompt = p.System + "\n\n" + p.User
					return copy, nil
				}),
			}
			plan := dag.Plan{Title: "synthetic", ExecutionContext: json.RawMessage(`{"text":"PRIVATE-CONTEXT","redactionTexts":["PRIVATE-CONTEXT"]}`)}
			result, err := runner.ExecutePhase(context.Background(), plan, job, dag.Phase{Role: "planner"}, nil)
			if calls != 1 || len(compression.requests) != 2 {
				t.Fatal("wrong owner invocation or duplicate hooks", calls, compression.requests)
			}
			if strings.Contains(compression.requests[0].Text, "PRIVATE-CONTEXT") {
				t.Fatal("private context leaked to hook")
			}
			if failPost {
				if err == nil {
					t.Fatal("required post hook failure swallowed", result)
				}
				return
			}
			if err != nil || result.Output.Payload == nil || result.Status != "completed" || result.Output.Payload.Context != "Go fixture observed executable prompt" {
				t.Fatal(result, err)
			}
			raw, err := os.ReadFile(observation)
			if err != nil {
				t.Fatal(err)
			}
			var observed struct {
				Args []string `json:"args"`
			}
			if err = json.Unmarshal(raw, &observed); err != nil {
				t.Fatal(err)
			}
			prompt := strings.Join(observed.Args, " ")
			if !strings.Contains(prompt, "PRIMARY-EXECUTABLE-TASK") || !strings.Contains(prompt, "PRIVATE-CONTEXT") {
				t.Fatal("executable prompt replaced by display packet")
			}
			metrics, err := os.ReadFile(filepath.Join(input.Caller.CWD, ".aios/interception/metrics/phase.synthetic.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(strings.TrimSpace(string(metrics)), "\n") {
				var event map[string]any
				if err = json.Unmarshal([]byte(line), &event); err != nil {
					t.Fatal(err)
				}
				if event["host_level"] != "L2" || event["agent_id"] != "rex-planner" {
					t.Fatal("source phase hook metadata", event)
				}
			}
		})
	}
}
