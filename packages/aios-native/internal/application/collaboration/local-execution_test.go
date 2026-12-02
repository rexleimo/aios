package collaboration_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"

	teamcli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
)

func runFiniteCollaborationFixture() bool {
	if os.Getenv("TEAM_WATCHDOG_CHILD") == "1" {
		fmt.Fprintln(os.Stdout, os.Getpid())
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			fmt.Fprintln(os.Stdout, "watch:"+scanner.Text())
		}
		return true
	}
	if os.Getenv("TEAM_ROUTE_EXECUTABLE") != "1" {
		return false
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		io.WriteString(os.Stdout, "fixture 1.0.0\n")
		return true
	}
	stdin, _ := io.ReadAll(os.Stdin)
	raw, _ := json.Marshal(map[string]any{"args": os.Args[1:], "stdin": string(stdin), "pid": os.Getpid()})
	if err := os.WriteFile(os.Getenv("TEAM_ROUTE_OBSERVATION"), raw, 0600); err != nil {
		os.Exit(7)
	}
	if file := os.Getenv("TEAM_ROUTE_OBSERVATIONS"); file != "" {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			os.Exit(8)
		}
		_, writeErr := f.Write(append(raw, '\n'))
		if err := f.Close(); err != nil || writeErr != nil {
			os.Exit(9)
		}
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"schemaVersion": 1, "status": "completed", "fromRole": "fixture", "toRole": "complete", "taskTitle": "fixture", "contextSummary": "actual owned route executable", "findings": []string{"observed executable prompt"}, "filesTouched": []string{}, "openQuestions": []string{}, "recommendations": []string{}})
	return true
}

func TestDefaultGroupchatSpeakerUsesCanonicalProfilesAndOwnedInvocation(t *testing.T) {
	root := t.TempDir()
	install := syntheticInstall(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err = os.WriteFile(filepath.Join(root, name), body, 0700); err != nil {
		t.Fatal(err)
	}
	observed := filepath.Join(root, "groupchat-invocations.jsonl")
	env := []string{"PATH=" + root, "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + root, "TMP=" + root, "HOME=" + root, "USERPROFILE=" + root, "TEAM_ROUTE_EXECUTABLE=1", "TEAM_ROUTE_OBSERVATION=" + filepath.Join(root, "last.json"), "TEAM_ROUTE_OBSERVATIONS=" + observed, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY=1"}
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: env}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if app.Groupchat.Runtime == nil {
		t.Fatal("normal constructor left Groupchat runtime unbound")
	}
	plan := dag.Plan{Title: "Canonical finite Groupchat task", RuntimeClient: "claude-code", WorkItems: []dag.WorkItem{}, Phases: []dag.Phase{{ID: "plan", Role: "planner", Mode: "sequential"}, {ID: "implement", Role: "implementer", Mode: "sequential"}, {ID: "review", Role: "reviewer", Mode: "sequential"}}}
	dispatch, err := dag.LocalPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	runs, report, err := app.Groupchat.Runtime.ExecuteDispatch(context.Background(), plan, dispatch, 2)
	if err != nil || len(runs) != 3 || report["ok"] != true {
		t.Fatalf("default Groupchat failed: %+v %+v %v", runs, report, err)
	}
	for _, run := range runs {
		if run.Output.Payload == nil || run.Output.Payload.Context != "actual owned route executable" {
			t.Fatal("actual native handoff lost", run)
		}
	}
	raw, err := os.ReadFile(observed)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected three actual speaker invocations: %s", raw)
	}
	for i, line := range lines {
		var invocation struct {
			Args  []string
			Stdin string
			PID   int
		}
		if json.Unmarshal([]byte(line), &invocation) != nil {
			t.Fatal(line)
		}
		if invocation.PID <= 0 || invocation.Stdin != "" || len(invocation.Args) != 3 || invocation.Args[0] != "--dangerously-skip-permissions" || invocation.Args[1] != "--print" {
			t.Fatal("canonical groupchat profile changed", invocation)
		}
		if !strings.Contains(invocation.Args[2], "Canonical finite Groupchat task") || !strings.Contains(invocation.Args[2], "## Conversation History") || !strings.Contains(invocation.Args[2], "For the final reply, output ONLY the JSON handoff object.") {
			t.Fatal("prepared speaker instructions lost", i, invocation.Args)
		}
	}
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "aios-execution-capture-") {
			t.Fatal("Groupchat native capture retained", entry.Name())
		}
	}
	t.Log("normal factory Groupchat speaker: three canonical role/profile invocations with real native handoffs, exact argv/stdin contract and joined/removed captures")
}

func TestDefaultWatchdogSDKObservesActualGitAndOwnedChildren(t *testing.T) {
	root := t.TempDir()
	install := syntheticInstall(t)
	env := []string{"PATH=" + os.Getenv("PATH"), "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + root, "TMP=" + root, "HOME=" + root, "USERPROFILE=" + root, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid", "GIT_AUTHOR_DATE=2000-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2000-01-01T00:00:00Z", "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY=1"}
	caller := execution.LaunchContext{CWD: root, Env: env}
	for _, args := range [][]string{{"init", "--quiet"}, {"-c", "commit.gpgsign=false", "commit", "--allow-empty", "--quiet", "-m", "owned watchdog fixture"}} {
		result, err := (clients.NativeProcess{}).Capture(context.Background(), clients.Invocation{Command: "git", Args: args, Caller: caller})
		if err != nil || result.ExitCode != 0 || result.Capture == nil {
			t.Fatal("finite Git fixture failed", result, err)
		}
		if err = result.Capture.Close(); err != nil {
			t.Fatal(err)
		}
	}
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: install, Caller: caller})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err = app.Context.Open(); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Context.Data.CreateSession(context.Background(), contextdb.Record{"sessionId": "watchdog-default", "agent": "fixture", "project": "owned", "goal": "observe real liveness"}); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	start := func() (*clients.Session, int, *bufio.Reader) {
		c := caller
		c.Env = append(append([]string{}, env...), "TEAM_WATCHDOG_CHILD=1")
		session, err := (clients.NativeProcess{}).OpenSession(context.Background(), clients.Invocation{Command: self, Caller: c})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { session.Close() })
		reader := bufio.NewReader(session)
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil || pid <= 0 {
			t.Fatal(line, err)
		}
		return session, pid, reader
	}
	child, pid, reader := start()
	foreign, foreignPID, foreignReader := start()
	pidFile := filepath.Join(app.Context.Data.SessionPaths("watchdog-default").Dir, "worker.pid")
	if err = os.WriteFile(pidFile, []byte(strconv.Itoa(pid)), 0600); err != nil {
		t.Fatal(err)
	}
	type watchdogSignal struct {
		CommitAgeMinutes float64   `json:"commitAgeMinutes"`
		CPUState         string    `json:"cpuState"`
		WorkerPIDs       []float64 `json:"workerPids"`
	}
	observe := func() watchdogSignal {
		request := `{"schemaVersion":1,"op":"team-watchdog-signals","inputs":{"sessionId":"watchdog-default","nowMs":946692180000}}`
		var output bytes.Buffer
		if err := teamcli.SDK(context.Background(), strings.NewReader(request), &output, app.Team); err != nil {
			t.Fatal(err)
		}
		var actual watchdogSignal
		if err := json.Unmarshal(output.Bytes(), &actual); err != nil {
			t.Fatal(err)
		}
		return actual
	}
	active := observe()
	if active.CommitAgeMinutes != 123 || active.CPUState != "active" || len(active.WorkerPIDs) != 1 || active.WorkerPIDs[0] != float64(pid) {
		t.Fatalf("default SDK lost original Git/liveness observations: %+v", active)
	}
	if err = child.CloseInput(); err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(io.Discard, reader); err != nil {
		t.Fatal(err)
	}
	if err = child.Cleanup(); err != nil {
		t.Fatal(err)
	}
	dead := observe()
	if dead.CPUState != "dead" {
		t.Fatal("joined owned child still reported alive", dead)
	}
	if _, err = foreign.Write([]byte("alive-after-observation\n")); err != nil {
		t.Fatal(err)
	}
	line, err := foreignReader.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "watch:alive-after-observation" {
		t.Fatal("foreign sentinel changed", line, err)
	}
	foreign.CloseInput()
	io.Copy(io.Discard, foreignReader)
	if err = foreign.Cleanup(); err != nil {
		t.Fatal(err)
	}
	t.Logf("default public SDK: Git age123, actual pid%d active then dead; foreign pid%d answered", pid, foreignPID)
}

func TestCanonicalDefaultPromptMaterialsMatchOriginalSource(t *testing.T) {
	root := t.TempDir()
	install := syntheticInstall(t)
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: install, Caller: execution.LaunchContext{CWD: root, Env: []string{"AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios")}}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	runner, ok := app.Team.Phases.(*phase.Runner)
	if !ok {
		t.Fatalf("default phase runner missing: %T", app.Team.Phases)
	}
	plan := dag.Plan{Title: "Verify canonical default prompts"}
	job := dag.Job{ID: "phase.review", Role: "reviewer", Launch: dag.Launch{Agent: "rex-reviewer", Target: "merge-gate"}}
	ph := dag.Phase{ID: "review", Label: "Review", Role: "reviewer", Responsibility: "Review synthetic change", Ownership: "docs/", Editable: false}
	prepared, err := runner.Prompts.Build(context.Background(), plan, job, ph, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantBrief, err := phase.RenderDispatchBrief(phase.BriefRequest{WorkItem: "phase.review", Objective: "Review synthetic change", Role: "reviewer", Prefixes: []string{}, Upstream: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	wantSystem := strings.Join([]string{groupchat.StripOutputContract(syntheticRoleBody("rex-reviewer", "reviewer")), "", groupchat.HandoffContract("reviewer", "merge-gate"), "", "Runtime Notes", "- jobId=phase.review", "- taskTitle=Verify canonical default prompts", ""}, "\n")
	if prepared.System != wantSystem {
		t.Fatalf("default system prompt mismatch\nactual=%q\nwant  =%q", prepared.System, wantSystem)
	}
	if !strings.Contains(prepared.User, "# Orchestration Phase\njobId: phase.review\nrole: reviewer\ntaskTitle: Verify canonical default prompts") || !strings.Contains(prepared.User, wantBrief) {
		t.Fatalf("default user prompt mismatch\nactual=%q", prepared.User)
	}
	job.Launch.Agent = "does-not-exist"
	if _, err = runner.Prompts.Build(context.Background(), plan, job, ph, nil, nil); err == nil || !strings.Contains(err.Error(), "unknown canonical Team agent") {
		t.Fatal("missing explicit role card accepted", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = runner.Prompts.Build(ctx, plan, job, ph, nil, nil); err != context.Canceled {
		t.Fatal("cancellation replaced", err)
	}
}

func TestPublicLocalExecutorMatchesOriginalNodeFullJobsAndManifest(t *testing.T) {
	plan := dag.Plan{
		Title:         "Pure Go dry-run verification",
		Blueprint:     "feature",
		RuntimeClient: "claude-code",
		WorkItems:     []dag.WorkItem{},
		Phases: []dag.Phase{
			{ID: "plan", Label: "Plan", Role: "planner", Mode: "sequential", Responsibility: "Plan work"},
			{ID: "implement", Label: "Implement", Role: "implementer", Mode: "sequential", Responsibility: "Implement work", Editable: true, Prefixes: []string{"src/"}},
			{ID: "review", Label: "Review", Role: "reviewer", Mode: "sequential", Responsibility: "Review work"},
		},
	}
	dispatch, err := dag.LocalPlan(plan)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := application.LocalDryRun(plan, dispatch)
	if err != nil {
		t.Fatal(err)
	}
	ids, details, err := application.ExecutorMetadata(dispatch.Jobs)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := application.RuntimeView("local-dry-run", "dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[0].ID != "phase.plan" || runs[1].ID != "phase.implement" || runs[2].ID != "phase.review" {
		t.Fatalf("unexpected local dry-run jobs: %+v", runs)
	}
	if !reflect.DeepEqual(runs[0].Depends, []string{}) || !reflect.DeepEqual(runs[1].Depends, []string{"phase.plan"}) || !reflect.DeepEqual(runs[2].Depends, []string{"phase.implement"}) {
		t.Fatalf("unexpected job dependency chain: %+v", runs)
	}
	for _, r := range runs {
		if r.Status != "simulated" || r.Executor != "local-phase" || r.Output.Payload == nil {
			t.Fatalf("unexpected simulated run for %s: %+v", r.ID, r)
		}
	}
	if !reflect.DeepEqual(ids, []string{"local-phase"}) || len(details) != 1 {
		t.Fatalf("unexpected executor metadata: ids=%v details=%d", ids, len(details))
	}
	wantRuntime := map[string]any{
		"id":            "local-dry-run",
		"label":         "Local Dry Run Runtime",
		"description":   "Executes a dispatch plan locally without invoking any model runtime.",
		"requiresModel": false,
		"executionMode": "dry-run",
	}
	for k, wantV := range wantRuntime {
		if !reflect.DeepEqual(rt[k], wantV) {
			encoded, _ := json.Marshal(rt)
			t.Fatalf("runtime[%q]=%v want %v (full=%s)", k, rt[k], wantV, encoded)
		}
	}
}

func TestNormalFactoryRoutesUseRealHarnessReadinessAndTeamRefusal(t *testing.T) {
	app, _, _, _, invocation, _ := assembly(t, true, nil)
	root, caller := invocation.Caller.CWD, invocation.Caller
	command := filepath.Join(root, "claude.exe")
	if runtime.GOOS != "windows" {
		command = filepath.Join(root, "claude")
	}
	if app.Routes == nil {
		t.Fatal("normal factory left routes unbound")
	}
	o := turn.Defaults()
	o.Agent, o.Workspace, o.RouteExecute = "claude-code", root, "dry-run"
	o.Session = "default-route-ready"
	input := turn.TurnInput{Options: o, Caller: caller}
	port := collaboration.NewRoutePort(collaboration.Config{Workspace: root, Installation: caller.InstallRoot, Caller: caller, Output: io.Discard, Error: io.Discard})
	response, err := port.Execute(context.Background(), input, turn.RouteDecision{RouteMode: "harness"}, "owned routed objective")
	if err != nil || response.ExitCode != 0 {
		t.Fatal(response, err)
	}
	var report map[string]any
	if json.Unmarshal([]byte(response.ProtocolOutput), &report) != nil || report["verdict"] != "warning" {
		t.Fatal(response.ProtocolOutput)
	}
	checks, ok := report["checks"].([]any)
	if !ok || len(checks) != 9 || checks[0].(map[string]any)["label"] != "Provider CLI (claude)" || checks[0].(map[string]any)["ok"] != true {
		t.Fatal(report)
	}
	if err = app.Context.Open(); err != nil {
		t.Fatal(err)
	}
	meta, err := app.Context.Data.GetSessionMeta(context.Background(), o.Session)
	if err != nil || meta["goal"] != "owned routed objective" || meta["agent"] != "claude-code" {
		t.Fatal(meta, err)
	}
	if err = os.Remove(command); err != nil {
		t.Fatal(err)
	}
	input.Options.Session = "default-route-blocked"
	response, err = app.Routes.Execute(context.Background(), input, turn.RouteDecision{RouteMode: "harness"}, "real missing provider")
	if err != nil || response.ExitCode != 1 || !strings.Contains(response.ProtocolOutput, `"verdict": "blocked"`) {
		t.Fatal(response, err)
	}
	input.Options.RouteExecute = "live"
	for _, mode := range []string{"team", "subagent"} {
		response, err = app.Routes.Execute(context.Background(), input, turn.RouteDecision{RouteMode: mode}, "no policy plan")
		if err != nil || response.ExitCode != 1 || response.Output != "[workflow] live routed execution requires a persisted policy plan." {
			t.Fatal(mode, response, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = port.Execute(ctx, input, turn.RouteDecision{RouteMode: "harness"}, "cancelled"); err != context.Canceled {
		t.Fatal(err)
	}
	t.Log("normal route constructor: actual nine-check Harness readiness and persisted ContextDB objective/provider; missing executable blocked; Team/subagent refuse absent plan; cancellation preserved")
}
