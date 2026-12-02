package bindings

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if os.Getenv("SOLO_BINDING_FIXTURE") == "1" {
		stdin, _ := io.ReadAll(os.Stdin)
		observed, _ := json.Marshal(map[string]any{"args": os.Args[1:], "stdin": string(stdin)})
		if err := os.WriteFile(os.Getenv("SOLO_BINDING_OBSERVATION"), observed, 0600); err != nil {
			os.Exit(7)
		}
		json.NewEncoder(os.Stdout).Encode(map[string]any{"outcome": "success", "summary": "actual disposable native managed Run", "shouldStop": true, "selfReport": map[string]any{"progressMade": true}})
		return
	}
	os.Exit(m.Run())
}

type fixtureProfile struct{}

func (fixtureProfile) HarnessOptions(context.Context, string) (execution.Options, error) {
	o := turn.Defaults()
	o.Agent = "codex-cli"
	return o, nil
}

type fixtureChecks struct{}

func (fixtureChecks) Profile(context.Context, string) (bool, error) { return true, nil }
func (fixtureChecks) DryRun(context.Context, harness.Options) (map[string]any, error) {
	return map[string]any{"verdict": "ready", "results": []any{map[string]any{"ok": true, "label": "explicit fixture readiness"}}, "nextActions": []string{}}, nil
}
func (fixtureChecks) Loop(context.Context, lifecycle.TurnInput) ([]string, error) { return nil, nil }

type fixtureTurns struct {
	count, closed int
	fail          bool
}

func (f *fixtureTurns) Execute(context.Context, lifecycle.TurnInput) (lifecycle.Turn, error) {
	f.count++
	if f.fail {
		return lifecycle.Turn{}, errors.New("explicit fixture turn failed")
	}
	return lifecycle.Turn{Fields: map[string]any{"outcome": "success", "shouldStop": true, "summary": "synthetic native CommandPort", "selfReport": map[string]any{"progressMade": true}}}, nil
}
func (f *fixtureTurns) Close() error { f.closed++; return nil }
func fixtureHost(t *testing.T, turns lifecycle.TurnPort) *Host {
	t.Helper()
	installation, parent := os.Getenv("TEAM_COMPLETION_INSTALLATION"), os.Getenv("TEAM_COMPLETION_SANDBOX")
	if parent == "" {
		parent = t.TempDir()
	}
	if installation == "" {
		installation = filepath.Join(parent, "install")
		if err := os.MkdirAll(installation, 0700); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.MkdirTemp(parent, "harness-command-binding-")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	h, err := New(Config{Workspace: root, Installation: installation, Caller: execution.LaunchContext{CWD: root, Env: os.Environ()}, Profiles: fixtureProfile{}, Checks: fixtureChecks{}, Turns: turns, Temp: parent})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err = os.Stat(filepath.Join(root, ".aios")); !os.IsNotExist(err) {
		t.Fatal("default constructor eagerly mutated state", err)
	}
	t.Logf("owned native default command fixture=%s", root)
	return h
}

func TestDefaultReadinessAndFactoryTransportSelection(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	name := "pi"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err = os.WriteFile(filepath.Join(bin, name), raw, 0700); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios")}
	installation := os.Getenv("TEAM_COMPLETION_INSTALLATION")
	if installation == "" {
		installation = root
	}
	h, err := New(Config{Workspace: root, Installation: installation, Caller: execution.LaunchContext{CWD: root, Env: env}})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	ctx := context.Background()
	if ready, err := h.Readiness(ctx, harness.Options{Provider: "pi"}); err != nil || !ready {
		t.Fatal("default observed readiness", ready, err)
	}
	if ready, err := h.Readiness(ctx, harness.Options{Provider: "codex"}); err != nil || ready {
		t.Fatal("absent command accepted", ready, err)
	}
	for _, mode := range []string{"one-shot", "rpc"} {
		deps, err := h.Dependencies(ctx, harness.Options{Provider: "pi", Transport: mode})
		if err != nil {
			t.Fatal(err)
		}
		switch deps.Turns.(type) {
		case *lifecycle.PiTurns:
			if mode != "rpc" {
				t.Fatal("unexpected RPC")
			}
		case *lifecycle.ManagedTurns:
			if mode != "one-shot" {
				t.Fatal("RPC silently became one-shot")
			}
		default:
			t.Fatalf("unbound default %T", deps.Turns)
		}
		if err = deps.Turns.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = h.Dependencies(ctx, harness.Options{Provider: "codex", Transport: "rpc"}); err == nil {
		t.Fatal("unsupported RPC provider accepted")
	}
	result, err := h.Application().Command(ctx, harness.Options{Subcommand: "run", Session: "observed-dryrun", Provider: "pi", Objective: "Observe canonical readiness", DryRun: true, Transport: "rpc", JSON: true})
	if err != nil || result.ExitCode != 0 || result.Result["verdict"] != "warning" {
		t.Fatalf("default dry-run must preserve warnings: %+v %v", result, err)
	}
	checks, ok := result.Result["checks"].([]any)
	if !ok || len(checks) != 9 {
		t.Fatal("original nine prerequisite observations missing", result.Result)
	}
	if _, err = os.Stat(filepath.Join(h.Store("observed-dryrun").Dir(), "owner.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run launched loop owner", err)
	}
	t.Log("default Profile observed fixture PATH; missing codex rejected; default dry-run returned nine real checks; RPC/one-shot selected distinct typed turns without launching clients")
}
func TestCanonicalDefaultHarnessRunStopAndReadonlyResume(t *testing.T) {
	turns := &fixtureTurns{}
	h := fixtureHost(t, turns)
	ctx := context.Background()
	app := h.Application()
	result, err := app.Command(ctx, harness.Options{Subcommand: "run", Session: "synthetic", Objective: "synthetic default CommandPort", Provider: "codex", Workspace: h.config.Workspace, MaxIterations: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Status == nil || turns.count != 1 || turns.closed != 1 {
		t.Fatal(result, turns)
	}
	meta, err := h.Context.Data.GetSessionMeta(ctx, "synthetic")
	if err != nil || meta["agent"] != "codex-cli" {
		t.Fatal(meta, err)
	}
	checkpoints, err := h.Context.Data.ReadSessionCheckpoints(ctx, "synthetic")
	if err != nil || len(checkpoints) != 1 {
		t.Fatal(checkpoints, err)
	}
	inspection, err := h.Workflow.Host.Inspect(ctx)
	if err != nil || inspection.State != workflow.PlanMissing {
		t.Fatal("loop scaffolded second plan", inspection, err)
	}
	if _, err = app.Command(ctx, harness.Options{Subcommand: "stop", Session: "synthetic"}); err != nil {
		t.Fatal(err)
	}
	store := h.Store("synthetic")
	before, err := os.ReadFile(filepath.Join(store.Dir(), "control.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.Command(ctx, harness.Options{Subcommand: "resume", Session: "synthetic", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(store.Dir(), "control.json"))
	if err != nil || string(before) != string(after) || turns.count != 1 {
		t.Fatal("direct resume dry-run cleared stop or launched provider", err, turns)
	}
	if _, err = os.Stat(filepath.Join(store.Dir(), "owner.json")); !os.IsNotExist(err) {
		t.Fatal("heartbeat owner survived actual Stop join", err)
	}
}
func TestDefaultCommandUnavailableProfilesCannotLaunchFallback(t *testing.T) {
	h := fixtureHost(t, nil)
	h.config.Profiles = nil
	_, err := h.Application().Command(context.Background(), harness.Options{Subcommand: "run", Objective: "synthetic", Provider: "codex"})
	if err == nil {
		t.Fatal("missing canonical profile binding accepted")
	}
	if _, err = os.Stat(filepath.Join(h.config.Workspace, ".aios")); !os.IsNotExist(err) {
		t.Fatal("unavailable profile launched or wrote session", err)
	}
}

func TestRuntimeTaskBookkeepingUsesCanonicalWorkflowWithoutActivation(t *testing.T) {
	h := fixtureHost(t, &fixtureTurns{})
	ctx := context.Background()
	if _, err := h.Workflow.Host.Plan(ctx, workflow.PlanOperation{Kind: "start", Parameters: []byte(`{"title":"Synthetic source runtime bookkeeping","client":"fixture"}`)}); err != nil {
		t.Fatal(err)
	}
	in := lifecycle.TurnInput{Session: "synthetic", Iteration: 1, Summary: map[string]any{}}
	if err := h.config.PlanRuntime.Prepare(ctx, in); err != nil {
		t.Fatal(err)
	}
	inspection, err := h.Workflow.Host.Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, err := p.Parse(inspection.LegacyView.Value)
	if err != nil {
		t.Fatal(err)
	}
	task := ""
	for _, v := range before.Get("tasks").Items {
		if v.Get("status").Text == "in_progress" {
			task = v.Get("id").Text
			break
		}
	}
	if task == "" {
		t.Fatal("real canonical task not marked in progress", before)
	}
	outcome, err := scheduling.Normalize(map[string]any{"sessionId": "synthetic", "outcome": "success", "summary": "explicit synthetic task completion", "evidence": []string{"synthetic result"}}, h.config.Clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = h.config.PlanRuntime.Complete(ctx, in, outcome); err != nil {
		t.Fatal(err)
	}
	inspection, err = h.Workflow.Host.Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	after, err := p.Parse(inspection.LegacyView.Value)
	if err != nil {
		t.Fatal(err)
	}
	done := false
	for _, v := range after.Get("tasks").Items {
		if v.Get("id").Text == task {
			done = v.Get("status").Text == "done"
		}
	}
	if !done || len(after.Get("evidence").Items) < 2 || in.Summary["planTaskId"] != task {
		t.Fatal(after, in.Summary)
	}
	if _, err = h.Workflow.Host.Plan(ctx, workflow.PlanOperation{Kind: "set-status", Parameters: []byte(`{"status":"blocked"}`)}); err != nil {
		t.Fatal(err)
	}
	terminal, err := h.Workflow.Host.Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.config.PlanRuntime.Prepare(ctx, in); err != nil {
		t.Fatal(err)
	}
	unchanged, err := h.Workflow.Host.Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if terminal.RawSHA256 != unchanged.RawSHA256 {
		t.Fatal("runtime mutated terminal plan or scaffolded another plan")
	}
}

func TestDefaultManagedTurnActuallyReachesNativeExecutionRun(t *testing.T) {
	h := fixtureHost(t, nil)
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "codex"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	target := filepath.Join(h.config.Workspace, name)
	input, err := os.Open(binary)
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
	observation := filepath.Join(h.config.Workspace, "actual-managed-invocation.json")
	fixtureEnv := []string{}
	for _, pair := range h.config.Caller.Env {
		key, _, _ := strings.Cut(pair, "=")
		if !strings.EqualFold(key, "PATH") {
			fixtureEnv = append(fixtureEnv, pair)
		}
	}
	h.config.Caller.Env = append(fixtureEnv, "PATH="+h.config.Workspace, "SOLO_BINDING_FIXTURE=1", "SOLO_BINDING_OBSERVATION="+observation)
	resolved, err := clients.Lookup("codex", h.config.Caller.Env)
	if err != nil || resolved != target {
		t.Fatal("private fixture executable binding failed", resolved, err)
	}
	result, err := h.Application().Command(context.Background(), harness.Options{Subcommand: "run", Session: "managed-synthetic", Provider: "codex", Objective: "Read-only disposable fixture observation", Workspace: h.config.Workspace, MaxIterations: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Status == nil {
		t.Fatal(result)
	}
	raw, err := os.ReadFile(observation)
	if err != nil {
		t.Fatal("default managed executor never reached private executable", err)
	}
	var observed map[string]any
	if err = json.Unmarshal(raw, &observed); err != nil {
		t.Fatal(err)
	}
	args := observed["args"].([]any)
	if len(args) == 0 || args[0] != "exec" {
		t.Fatal(observed)
	}
	events, err := h.Context.Data.ReadSessionEvents(context.Background(), "managed-synthetic")
	if err != nil || len(events) < 2 {
		t.Fatal("canonical managed Run prompt/response events absent", events, err)
	}
	summary, err := h.Store("managed-synthetic").Summary()
	if err != nil || summary["lastIteration"] != float64(1) {
		t.Fatal(summary, err)
	}
	audit, err := os.ReadFile(filepath.Join(h.Store("managed-synthetic").Dir(), "hook-events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	details := map[string]string{}
	endFailed := false
	for _, line := range strings.Split(strings.TrimSpace(string(audit)), "\n") {
		var event map[string]any
		if err = json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatal(err)
		}
		name, _ := event["hook"].(string)
		if event["verdict"] == "ok" {
			details[name], _ = event["detail"].(string)
		}
		if name == "onSessionEnd" {
			if event["verdict"] == "ok" {
				t.Fatal("missing canonical finalizer claimed candidate completion", event)
			}
			endFailed = endFailed || event["verdict"] == "failed"
		}
	}
	if details["onTurnStart"] != "iteration 1 started" || details["onTurnComplete"] != "outcome=success failureClass=none" || details["onBeforeContinuityCommit"] != "checkpointStatus=done" || !endFailed {
		t.Fatal("default source hook texts or explicit session-finalizer blocker lost", details, string(audit))
	}
}
