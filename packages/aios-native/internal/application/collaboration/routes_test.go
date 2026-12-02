package collaboration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/application/collaboration"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	harnessbindings "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	teamadapters "github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application/phase"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/groupchat"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if runFakeRexAPI() {
		return
	}
	if runFiniteCollaborationFixture() {
		return
	}
	os.Exit(m.Run())
}

type sourcePreparation struct {
	plan     dag.Plan
	report   map[string]any
	readOnly bool
	fail     error
}

func (s sourcePreparation) Prepare(_ context.Context, o application.Options, _ workflow.PlanInspection) (application.Preparation, error) {
	if s.fail != nil {
		return application.Preparation{}, s.fail
	}
	p := s.plan
	p.Title = o.Task
	if s.readOnly {
		p.Phases = nil
		for _, candidate := range s.plan.Phases {
			if candidate.Role == "reviewer" {
				p.Phases = []dag.Phase{candidate}
				break
			}
		}
	}
	projection := map[string]any{}
	for _, key := range []string{"learnEvalOverlay", "dispatchPolicy", "dispatchPreflight", "effectiveDispatchPolicy", "readiness"} {
		projection[key] = s.report[key]
	}
	readiness := ""
	if v, ok := s.report["readiness"].(map[string]any); ok {
		readiness, _ = v["verdict"].(string)
	}
	return application.Preparation{Options: o, Plan: p, Readiness: readiness, Context: s.report["contextLifecycle"], Projection: projection}, nil
}
func (s sourcePreparation) Finalize(_ context.Context, p application.Preparation, _ []dag.Run, _ error) (any, error) {
	return p.Context, nil
}

type fixtureMaterials struct {
	briefs map[string]struct{ Output string }
}

func (f fixtureMaterials) AgentPrompt(context.Context, string, string) (string, error) {
	return "", nil
}
func (f fixtureMaterials) RoutingSection(context.Context, []byte) (string, error) {
	return "", errors.New("fixture requests no model routing")
}
func (f fixtureMaterials) DispatchBrief(_ context.Context, r phase.BriefRequest) (string, error) {
	v, ok := f.briefs[r.WorkItem]
	if !ok {
		return "", errors.New("actual source brief missing")
	}
	return v.Output, nil
}

type fixtureProfiles struct{ input execution.InvocationInput }

func (f fixtureProfiles) Invocation(_ context.Context, _ string, p phase.Prepared, _ dag.Job) (execution.InvocationInput, error) {
	v := f.input
	v.Prompt = p.System + "\n\n" + p.User
	return v, nil
}
func (fixtureProfiles) HarnessOptions(context.Context, string) (execution.Options, error) {
	o := turn.Defaults()
	o.Agent = "claude-code"
	return o, nil
}

type fixtureChecks struct{}

func (fixtureChecks) Profile(context.Context, string) (bool, error) { return true, nil }
func (fixtureChecks) DryRun(context.Context, harness.Options) (map[string]any, error) {
	return map[string]any{"verdict": "ready", "results": []any{}, "nextActions": []string{}}, nil
}
func (fixtureChecks) Loop(context.Context, lifecycle.TurnInput) ([]string, error) { return nil, nil }

func syntheticRoutePrep(readOnly bool, fail error) (sourcePreparation, fixtureMaterials) {
	plan := dag.Plan{
		Title:         "Synthetic route plan",
		Blueprint:     "feature",
		RuntimeClient: "claude-code",
		WorkItems:     []dag.WorkItem{},
		Phases: []dag.Phase{
			{ID: "plan", Label: "Plan", Role: "planner", Mode: "sequential", Responsibility: "Plan scope"},
			{ID: "implement", Label: "Implement", Role: "implementer", Mode: "sequential", Responsibility: "Implement change", Editable: true, Prefixes: []string{"src/"}},
			{ID: "review", Label: "Review", Role: "reviewer", Mode: "sequential", Responsibility: "Review change"},
		},
	}
	report := map[string]any{
		"readiness":               map[string]any{"verdict": "ready"},
		"learnEvalOverlay":        map[string]any{"applied": false},
		"dispatchPolicy":          map[string]any{"mode": "none"},
		"dispatchPreflight":       map[string]any{"mode": "none"},
		"effectiveDispatchPolicy": map[string]any{"mode": "none"},
		"contextLifecycle":        map[string]any{"status": "skipped"},
	}
	briefs := map[string]struct{ Output string }{
		"phase.plan":      {Output: "## Dispatch Brief\nPlan scope."},
		"phase.implement": {Output: "## Dispatch Brief\nImplement change."},
		"phase.review":    {Output: "## Dispatch Brief\nReview change."},
	}
	return sourcePreparation{plan: plan, report: report, readOnly: readOnly, fail: fail}, fixtureMaterials{briefs: briefs}
}

func assembly(t *testing.T, readOnly bool, fail error) (*collaboration.Application, *harnessbindings.Host, sourcePreparation, fixtureMaterials, execution.InvocationInput, string) {
	t.Helper()
	root := t.TempDir()
	install := syntheticInstall(t)
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, root)
	}
	t.Setenv("AIOS_PROJECT_STATE_DIR", filepath.Join(root, ".aios"))
	prep, materials := syntheticRoutePrep(readOnly, fail)
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(filepath.Join(root, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(out, in)
	if err = errors.Join(copyErr, out.Close()); err != nil {
		t.Fatal(err)
	}
	observation := filepath.Join(root, "invocation.json")
	env := []string{"PATH=" + root, "TEAM_ROUTE_EXECUTABLE=1", "TEAM_ROUTE_OBSERVATION=" + observation, "HOME=" + root, "USERPROFILE=" + root, "APPDATA=" + root, "LOCALAPPDATA=" + root, "TEMP=" + root, "TMP=" + root, "TMPDIR=" + root, "AIOS_PROJECT_STATE_DIR=" + filepath.Join(root, ".aios"), "AIOS_NO_WORKSPACE_REGISTRY=1"}
	if v := os.Getenv("SystemRoot"); v != "" {
		env = append(env, "SystemRoot="+v)
	}
	caller := execution.LaunchContext{CWD: root, InstallRoot: install, Env: env}
	app, err := collaboration.New(collaboration.Config{Workspace: root, Installation: install, Caller: caller, Preparation: prep, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	})
	host, err := harnessbindings.New(harnessbindings.Config{Workspace: root, Installation: install, Caller: caller, Profiles: fixtureProfiles{}, Checks: fixtureChecks{}, Output: io.Discard, Error: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Error(err)
		}
	})
	if err = app.Context.Open(); err != nil {
		t.Fatal(err)
	}
	_, err = app.Context.Data.CreateSession(context.Background(), contextdb.Record{"sessionId": "route-source-session", "agent": "fixture", "project": "synthetic", "goal": "ROUTE-EXECUTABLE-PROVIDER-PROMPT", "tags": []string{}})
	if err != nil {
		t.Fatal(err)
	}
	return app, host, prep, materials, execution.InvocationInput{Client: "claude-code", Caller: caller}, observation
}

func TestEnabledTeamAndHarnessRoutesUseActualApplicationsStoresAndExecutable(t *testing.T) {
	app, host, _, materials, input, observation := assembly(t, true, nil)
	teamApp := app.Team
	teamApp.Phases = phase.Runner{Execution: app.Execution, Prompts: phase.Prompts{Materials: materials}, Profiles: fixtureProfiles{input: input}, Authority: app.Authority, Client: input.Client, Root: input.Caller.CWD, Compression: adapters.Compression{}}
	groupApp := app.Team
	groupApp.Runtime = collaboration.GroupchatRuntime{Root: input.Caller.CWD, Speaker: groupchat.InvocationSpeaker{Execution: app.Execution, Compression: adapters.Compression{}, Input: input, System: groupchat.SystemInput{AgentRole: "reviewer"}}}
	routes, err := collaboration.NewRoutes(collaboration.RouteConfig{Enabled: true, Team: team.RouteConfig{Subagent: teamApp, Groupchat: &groupApp}, Harness: host.Application()})
	if err != nil {
		t.Fatal(err)
	}
	o := turn.Defaults()
	o.Agent = "claude-code"
	o.Workspace = input.Caller.CWD
	o.Session = "route-source-session"
	o.RouteExecute = "live"
	o.HarnessProvider = "claude"
	input.Caller.Env = append(input.Caller.Env, "CTXDB_WORKFLOW_PLAN_PATH=FORGED-ENV-PLAN")
	for _, mode := range []string{"subagent", "team"} {
		response, err := routes.Execute(context.Background(), turn.TurnInput{Options: o, Caller: input.Caller, Workflow: turn.WorkflowView{PlanPath: "plan.md"}}, turn.RouteDecision{RouteMode: mode, TaskPrompt: "TRIGGER-TEXT-MUST-NOT-REPLACE-PREPARED-PROMPT"}, "ROUTE-EXECUTABLE-PROVIDER-PROMPT")
		output, protocol, code := response.Output, response.ProtocolOutput, response.ExitCode
		if err != nil || code != 0 || output != protocol {
			t.Fatal(mode, code, err)
		}
		var report struct {
			Title string `json:"taskTitle"`
			Run   struct {
				OK   bool
				Jobs []dag.Run `json:"jobRuns"`
			} `json:"dispatchRun"`
		}
		if err = json.Unmarshal([]byte(protocol), &report); err != nil {
			t.Fatal(err)
		}
		var actualReport map[string]any
		if err = json.Unmarshal([]byte(protocol), &actualReport); err != nil {
			t.Fatal(err)
		}
		var fullResult map[string]any
		if json.Unmarshal(response.Result, &fullResult) != nil || fullResult["taskTitle"] != actualReport["taskTitle"] || fullResult["dispatchRun"] == nil {
			t.Fatal("typed route lost complete actual Team report", string(response.Result))
		}
		if evidence, ok := actualReport["dispatchEvidence"].(map[string]any); !ok || evidence["persisted"] != true {
			t.Fatal("route source persistence failed", mode, actualReport["dispatchEvidence"])
		}
		if report.Title != "ROUTE-EXECUTABLE-PROVIDER-PROMPT" || !report.Run.OK || len(report.Run.Jobs) != 1 || report.Run.Jobs[0].Output.Payload == nil || report.Run.Jobs[0].Output.Payload.Context != "actual owned route executable" {
			t.Fatal(mode, report)
		}
		observed, err := os.ReadFile(observation)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(observed), "ROUTE-EXECUTABLE-PROVIDER-PROMPT") {
			t.Fatal("prepared executable prompt lost")
		}
	}
	checkpoints, err := app.Context.Data.ReadSessionCheckpoints(context.Background(), o.Session)
	if err != nil || len(checkpoints) != 2 {
		t.Fatal("actual dispatch persistence", len(checkpoints), err)
	}
	o.RouteExecute = "dry-run"
	response, err := routes.Execute(context.Background(), turn.TurnInput{Options: o, Caller: input.Caller}, turn.RouteDecision{RouteMode: "harness"}, "HARNESS-PREPARED-OBJECTIVE")
	output, code := response.Output, response.ExitCode
	if err != nil || code != 0 || !strings.Contains(output, "HARNESS-PREPARED-OBJECTIVE") {
		t.Fatal(code, err, output)
	}
	var harnessResult harness.Result
	if json.Unmarshal(response.Result, &harnessResult) != nil || harnessResult.ExitCode != code || harnessResult.Result == nil {
		t.Fatal("typed route lost complete public Harness result", string(response.Result))
	}
	summary, err := host.Store(o.Session).Summary()
	if err != nil || summary["objective"] != "HARNESS-PREPARED-OBJECTIVE" {
		t.Fatal(summary, err)
	}
	if _, err := os.Stat(filepath.Join(host.Store(o.Session).Dir(), "owner.json")); !os.IsNotExist(err) {
		t.Fatal("dry-run created a live heartbeat owner", err)
	}
	inspection, err := app.Workflow.Host.Inspect(context.Background())
	if err != nil || inspection.State != workflow.PlanMissing {
		t.Fatal("route granted a new workflow authority", inspection, err)
	}
}

func TestEnabledRoutePreservesTypedPublicationFailureAndNeverRetries(t *testing.T) {
	failure := &workflow.PublicationError{TransactionID: "source-transaction", Cause: errors.New("explicit fixture publication failure")}
	app, host, _, _, input, observation := assembly(t, false, failure)
	routes, err := collaboration.NewRoutes(collaboration.RouteConfig{Enabled: true, Team: team.RouteConfig{Subagent: app.Team}, Harness: host.Application()})
	if err != nil {
		t.Fatal(err)
	}
	o := turn.Defaults()
	o.RouteExecute = "dry-run"
	o.Agent = "claude-code"
	o.Session = "route-source-session"
	_, err = routes.Execute(context.Background(), turn.TurnInput{Options: o, Caller: input.Caller}, turn.RouteDecision{RouteMode: "subagent"}, "prepared")
	var publication *workflow.PublicationError
	if !errors.As(err, &publication) || publication != failure || publication.TransactionID != "source-transaction" {
		t.Fatal("owner error flattened", err)
	}
	if _, err = os.Stat(observation); !os.IsNotExist(err) {
		t.Fatal("publication failure launched or replayed a client", err)
	}
}

func TestExactAdmittedPhasePortUsesCanonicalHostWithoutPlanScaffolding(t *testing.T) {
	app, _, _, _, input, _ := assembly(t, true, nil)
	ctx := context.Background()
	job := dag.Job{ID: "phase-fixture", Label: "exact source label", Launch: dag.Launch{Editable: true, WorkRefs: []string{" ", " first-source-ref ", "later"}, Prefixes: []string{"owned/"}}}
	plan := dag.Plan{Title: "Synthetic exact phase API integration"}
	ph := dag.Phase{Responsibility: "Verify canonical phase binding", Editable: true}
	first, err := app.Authority.BindPhase(ctx, input.Caller.CWD, plan, job, ph)
	if err != nil {
		t.Fatal(err)
	}
	again, err := app.Authority.BindPhase(ctx, input.Caller.CWD, plan, job, ph)
	if err != nil {
		t.Fatal(err)
	}
	if !first.OK || first.WorkItem != "work:first-source-ref" || first.Activation == "" || first.Capability == "" || first.Activation != again.Activation {
		t.Fatal(first, again)
	}
	inspection, err := app.Workflow.Host.Inspect(ctx)
	if err != nil || inspection.State != workflow.PlanMissing {
		t.Fatal("phase adapter scaffolded active plan", inspection, err)
	}
}

func TestPhaseRunnerKeepsOriginalTypedOwnerErrorBeforeExecutableLaunch(t *testing.T) {
	app, _, _, materials, input, observation := assembly(t, true, nil)
	failure := &workflow.PublicationError{TransactionID: "phase-publication-recovery", Cause: errors.New("explicit fixture publication failure")}
	authority := teamadapters.PhaseAuthority{ResolveHost: func(context.Context, string) (*workflow.Host, error) { return nil, failure }}
	runner := phase.Runner{Execution: app.Execution, Prompts: phase.Prompts{Materials: materials}, Profiles: fixtureProfiles{input: input}, Authority: authority, Root: input.Caller.CWD}
	_, err := runner.ExecutePhase(context.Background(), dag.Plan{Title: "synthetic"}, dag.Job{ID: "phase-error", Launch: dag.Launch{Editable: true, Prefixes: []string{"owned/"}, WorkRefs: []string{"source"}}}, dag.Phase{Editable: true}, nil)
	var publication *workflow.PublicationError
	if !errors.As(err, &publication) || publication != failure {
		t.Fatal("phase error identity lost", err)
	}
	if _, err = os.Stat(observation); !os.IsNotExist(err) {
		t.Fatal("phase publication failure launched or replayed", err)
	}
}

func TestOuterBindActuallyRoutesManagedRunThroughRealWorkflowAndStores(t *testing.T) {
	app, host, _, _, input, _ := assembly(t, false, nil)
	dependencies, _ := adapters.Dependencies(input.Caller.CWD, input.Caller, io.Discard, io.Discard, app.Workflow)
	dependencies.Context = app.Context
	bound, err := collaboration.Bind(dependencies, collaboration.RouteConfig{Enabled: true, Team: team.RouteConfig{Subagent: app.Team}, Harness: host.Application()})
	if err != nil {
		t.Fatal(err)
	}
	o := turn.Defaults()
	o.Agent = "claude-code"
	o.Workspace = input.Caller.CWD
	o.Session = "route-source-session"
	o.Prompt = "/subagent ROUTE-EXECUTABLE-PROVIDER-PROMPT"
	o.RouteExecute = "dry-run"
	o.Bootstrap = false
	result, err := bound.Run(context.Background(), turn.TurnInput{Options: o, Caller: input.Caller})
	if err != nil || result.ExitCode != 0 || result.Session != o.Session {
		t.Fatal(result, err)
	}
	rows, err := app.Context.Data.ReadSessionEvents(context.Background(), o.Session)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row["kind"] == "orchestration.dispatch-run" {
			found = true
		}
	}
	if !found {
		t.Fatal("actual managed Run did not reach routed application evidence", rows)
	}
}
