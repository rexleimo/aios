package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type harnessInput struct {
	Unattended          *bool  `json:"unattended"`
	SafeBypass          *bool  `json:"safeBypass"`
	FirstOutcome        string `json:"firstOutcome"`
	NextOutcome         string `json:"nextOutcome"`
	Resume              bool   `json:"resume"`
	PreviousBypassUsed  bool   `json:"previousSafeBypassUsed"`
	MaxIterationsAtCeil bool   `json:"maxIterationsReached"`
	Subcommand          string `json:"subcommand"`
	Objective           string `json:"objective"`
	MaxIterations       int    `json:"maxIterations"`
	DryRun              bool   `json:"dryRun"`
	StopRequested       bool   `json:"stopRequested"`
	ExecuteTurnThrows   bool   `json:"executeTurnThrows"`
	Provider            string `json:"provider"`
	Transport           string `json:"transport"`
	NativeFeatureMissng bool   `json:"nativeFeatureMissing"`
}

type harnessResult struct {
	Turns           []harnessTurn  `json:"turns"`
	TurnCount       int            `json:"turnCount"`
	BypassTurns     int            `json:"bypassTurns"`
	FinalOutcome    string         `json:"finalOutcome"`
	FinalIteration  int            `json:"finalIteration"`
	MaxIterations   int            `json:"maxIterations"`
	StopCleared     bool           `json:"stopCleared"`
	Providers       int            `json:"providersLaunched"`
	RunError        string         `json:"runError"`
	CloseCalled     bool           `json:"closeCalled"`
	ReleaseCalled   bool           `json:"releaseCalled"`
	CloseError      string         `json:"closeError"`
	NestedRoute     string         `json:"nestedRoute"`
	NestedMaxLog    string         `json:"nestedMaxLogChars"`
	NestedError     string         `json:"nestedError"`
	NativeAvail     bool           `json:"nativeAvailable"`
	DryRunReport    map[string]any `json:"dryRunReport,omitempty"`
	MaxIterationsOK bool           `json:"maxIterationsInvoked"`
}

type harnessTurn struct {
	Iteration int    `json:"iteration"`
	Bypass    bool   `json:"bypass"`
	Outcome   string `json:"outcome"`
	Material  bool   `json:"claimedMaterial"`
}

type fixtureClock struct{ now time.Time }

func (c *fixtureClock) Now() time.Time { return c.now }
func (c *fixtureClock) Sleep(ctx context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return ctx.Err()
}

type harnessEffects struct {
	trace          *[]string
	executeThrows  bool
	releaseMissing bool
}

func (e *harnessEffects) Checkpoint(context.Context, map[string]any, scheduling.Iteration) (any, error) {
	return map[string]any{"persisted": true}, nil
}
func (e *harnessEffects) Continuity(context.Context, string, scheduling.Iteration) error { return nil }
func (e *harnessEffects) Claim(context.Context, string) (func() error, error) {
	return func() error { *e.trace = append(*e.trace, "release"); return nil }, nil
}
func (e *harnessEffects) Readiness(context.Context, lifecycle.TurnInput) ([]string, error) {
	return nil, nil
}
func (e *harnessEffects) Prepare(context.Context, lifecycle.TurnInput) error { return nil }
func (e *harnessEffects) Complete(context.Context, lifecycle.TurnInput, scheduling.Iteration) error {
	return nil
}
func (e *harnessEffects) Offload(context.Context, lifecycle.TurnInput, lifecycle.Turn, scheduling.Iteration) error {
	return nil
}
func (e *harnessEffects) Hook(context.Context, string, lifecycle.TurnInput, *scheduling.Iteration) (string, error) {
	return "ok", nil
}

type harnessTurns struct {
	effects      *harnessEffects
	outcomes     []string
	failureClass string
	state        harnessResult
}

func (t *harnessTurns) Execute(ctx context.Context, in lifecycle.TurnInput) (lifecycle.Turn, error) {
	if err := ctx.Err(); err != nil {
		return lifecycle.Turn{}, err
	}
	t.state.TurnCount++
	if in.Bypass {
		t.state.BypassTurns++
	}
	record := harnessTurn{Iteration: in.Iteration, Bypass: in.Bypass}
	outcome := "success"
	if len(t.outcomes) > 0 {
		outcome = t.outcomes[(in.Iteration-1)%len(t.outcomes)]
	}
	record.Outcome = outcome
	fields := map[string]any{"outcome": outcome, "summary": "finite harness turn", "stage": "development"}
	if t.failureClass != "" && outcome != "success" {
		fields["failureClass"] = t.failureClass
	}
	if in.Bypass {
		fields["selfReport"] = map[string]any{"progressMade": true}
		fields["outcome"] = "success"
		record.Material = true
	}
	if outcome == "success" && !in.Bypass {
		fields["selfReport"] = map[string]any{"progressMade": true}
		fields["shouldStop"] = true
		record.Material = true
	}
	t.state.Turns = append(t.state.Turns, record)
	if t.effects.executeThrows {
		return lifecycle.Turn{}, errors.New("synthetic host exception")
	}
	return lifecycle.Turn{Fields: fields}, nil
}
func (t *harnessTurns) Close() error {
	t.state.CloseCalled = true
	*t.effects.trace = append(*t.effects.trace, "turn-close")
	if t.effects.releaseMissing {
		t.state.CloseError = "owned cleanup unproved"
		return errors.New(t.state.CloseError)
	}
	return nil
}

func runHarnessLoop(workspace string, in harnessInput, outcomes []string, pacing *lifecycle.Pacing) (harnessResult, error) {
	clock := &fixtureClock{now: time.UnixMilli(1700000000000)}
	trace := []string{}
	effects := &harnessEffects{trace: &trace}
	turns := &harnessTurns{effects: effects, outcomes: outcomes}
	store := journal.Store{SessionDir: filepath.Join(workspace, ".aios", "synthetic-harness"), Session: "synthetic", WorkspaceRoot: workspace, Now: clock.Now}
	deps := lifecycle.Dependencies{Store: store, Turns: turns, Context: effects, Host: effects, Hooks: effects, Clock: clock}
	max := in.MaxIterations
	if max < 1 {
		max = 2
	}
	result, runErr := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", Objective: in.Objective, MaxIterations: max, Pacing: pacing, Resume: in.Resume}, deps)
	turns.state.MaxIterations = max
	turns.state.MaxIterationsOK = true
	if runErr != nil {
		turns.state.RunError = runErr.Error()
	}
	if summary := result.Summary; summary != nil {
		turns.state.FinalOutcome = scheduling.Text(summary["lastOutcome"])
		turns.state.FinalIteration = harnessNumber(summary["lastIteration"])
	}
	turns.state.ReleaseCalled = false
	for _, name := range trace {
		if name == "release" {
			turns.state.ReleaseCalled = true
		}
	}
	return turns.state, nil
}

func runHarnessBypass(workspace string, in harnessInput) (harnessResult, error) {
	pacing := (*lifecycle.Pacing)(nil)
	if in.Unattended != nil && *in.Unattended {
		quota := scheduling.DefaultQuota()
		quota.Enabled = true
		cadence := scheduling.DefaultCadence()
		cadence.Enabled = true
		safe := true
		if in.SafeBypass != nil {
			safe = *in.SafeBypass
		}
		quiet := 3.0
		pacing = &lifecycle.Pacing{Quota: quota, Cadence: cadence, Quiet: &quiet, SafeBypass: safe}
	}
	first := in.FirstOutcome
	if first == "" {
		first = "human-gate"
	}
	next := in.NextOutcome
	if next == "" {
		next = "success"
	}
	return runHarnessLoop(workspace, in, []string{first, next}, pacing)
}

func runHarnessCeiling(workspace string, in harnessInput) (harnessResult, error) {
	clock := &fixtureClock{now: time.UnixMilli(1700000000000)}
	max := in.MaxIterations
	if max < 1 {
		max = 2
	}
	store := journal.Store{SessionDir: filepath.Join(workspace, ".aios", "synthetic-harness"), Session: "synthetic", WorkspaceRoot: workspace, Now: clock.Now}
	if _, err := store.Init(map[string]any{"objective": "synthetic ceiling", "provider": "codex"}); err != nil {
		return harnessResult{}, err
	}
	summary, err := store.WriteSummary(map[string]any{"sessionId": "synthetic", "objective": "synthetic ceiling", "provider": "codex", "lastIteration": max, "lastOutcome": "human-gate", "status": "blocked", "safeBypassUsed": in.PreviousBypassUsed})
	if err != nil {
		return harnessResult{}, err
	}
	out := harnessResult{MaxIterations: max}
	result, runErr := runHarnessLoop(workspace, harnessInput{MaxIterations: max, Resume: true}, []string{"success"}, nil)
	_ = summary
	if runErr != nil {
		out.RunError = runErr.Error()
	}
	out.TurnCount = result.TurnCount
	if result.FinalIteration == 0 {
		result.FinalIteration = max
	}
	out.FinalIteration = result.FinalIteration
	out.FinalOutcome = result.FinalOutcome
	out.MaxIterationsOK = result.TurnCount == 0
	return out, nil
}

type dryRunPort struct {
	store  journal.Store
	report map[string]any
}

func (p *dryRunPort) EnsureSession(context.Context, harness.Options) (string, string, error) {
	return "synthetic", "codex", nil
}
func (p *dryRunPort) Store(string) journal.Store { return p.store }
func (p *dryRunPort) DryRun(ctx context.Context, o harness.Options, summary map[string]any) (map[string]any, error) {
	p.report = map[string]any{"verdict": "ready", "checks": []any{}, "nextActions": []any{}, "stopRequested": summary["stopRequested"]}
	return p.report, nil
}
func (p *dryRunPort) Readiness(context.Context, harness.Options) (bool, error) { return true, nil }
func (p *dryRunPort) Worktree(context.Context, harness.Options, map[string]any) (map[string]any, error) {
	return nil, nil
}
func (p *dryRunPort) FinalizeWorktree(context.Context, harness.Options, map[string]any, string) (map[string]any, error) {
	return nil, nil
}
func (p *dryRunPort) Dependencies(context.Context, harness.Options) (lifecycle.Dependencies, error) {
	return lifecycle.Dependencies{}, nil
}
func (p *dryRunPort) Dashboard(context.Context) (map[string]any, error) { return map[string]any{}, nil }

func runHarnessResumeDryRun(workspace string, in harnessInput) (harnessResult, error) {
	clock := &fixtureClock{now: time.UnixMilli(1700000000000)}
	store := journal.Store{SessionDir: filepath.Join(workspace, ".aios", "synthetic-harness"), Session: "synthetic", WorkspaceRoot: workspace, Now: clock.Now}
	if _, err := store.Init(map[string]any{"objective": "synthetic resume", "provider": "codex"}); err != nil {
		return harnessResult{}, err
	}
	if in.StopRequested {
		if _, err := store.Control(true, "operator-request"); err != nil {
			return harnessResult{}, err
		}
	}
	port := &dryRunPort{store: store}
	app := harness.Application{Port: port}
	result, err := app.Command(context.Background(), harness.Options{Subcommand: "resume", Session: "synthetic", DryRun: true, MaxIterations: 2})
	if err != nil {
		return harnessResult{}, err
	}
	control, err := store.Read("control.json")
	if err != nil {
		return harnessResult{}, err
	}
	out := harnessResult{DryRunReport: port.report, StopCleared: control["stopRequested"] != true, Providers: 0}
	_ = result
	return out, nil
}

type fakeExecution struct {
	options execution.Options
	called  bool
}

func (e *fakeExecution) Run(_ context.Context, in execution.TurnInput) (execution.TurnResult, error) {
	e.called = true
	e.options = in.Options
	return execution.TurnResult{Presentation: `{"outcome":"success","summary":"nested finite"}`}, nil
}

type passthroughCompression struct{}

func (passthroughCompression) Compress(_ context.Context, request turn.CompressionRequest) (turn.CompressionResult, error) {
	return turn.CompressionResult{JSON: []byte(request.Text), HasRefs: false}, nil
}
func (passthroughCompression) RecordUncontrolled(context.Context, turn.CompressionRequest, error) error {
	return nil
}

type fixedProfiles struct {
	err error
}

func (p fixedProfiles) HarnessOptions(_ context.Context, provider string) (execution.Options, error) {
	if p.err != nil {
		return execution.Options{}, p.err
	}
	return execution.Options{}, nil
}

func runHarnessNested(workspace string, in harnessInput) (harnessResult, error) {
	exec := &fakeExecution{}
	profiles := fixedProfiles{}
	if in.Provider == "hermes" {
		profiles.err = errors.New("hermes nested managed execution is unsupported")
	}
	turns := &lifecycle.ManagedTurns{Execution: exec, Profiles: profiles, Compression: passthroughCompression{}, Workspace: workspace}
	_, err := turns.Execute(context.Background(), lifecycle.TurnInput{Session: "synthetic", Provider: in.Provider, Objective: "synthetic nested", Iteration: 1, Summary: map[string]any{}})
	out := harnessResult{NestedRoute: exec.options.Route, NestedMaxLog: exec.options.MaxLogChars}
	if err != nil {
		out.NestedError = err.Error()
	}
	return out, nil
}

// HarnessCommand drives the canonical harness surfaces over finite ports. It
// never synthesizes provider argv or a Node fallback.
func HarnessCommand(workspace string, raw json.RawMessage) (harnessResult, error) {
	var in harnessInput
	if err := text16.Unmarshal(raw, &in); err != nil {
		return harnessResult{}, err
	}
	switch {
	case in.Provider != "" || in.NativeFeatureMissng:
		if in.NativeFeatureMissng {
			return harnessResult{NativeAvail: false}, nil
		}
		return runHarnessNested(workspace, in)
	case in.Subcommand != "":
		if in.DryRun {
			return runHarnessResumeDryRun(workspace, in)
		}
		if in.ExecuteTurnThrows {
			trace := []string{}
			effects := &harnessEffects{trace: &trace, executeThrows: true}
			turns := &harnessTurns{effects: effects, outcomes: []string{"success"}}
			clock := &fixtureClock{now: time.UnixMilli(1700000000000)}
			store := journal.Store{SessionDir: filepath.Join(workspace, ".aios", "synthetic-harness"), Session: "synthetic", WorkspaceRoot: workspace, Now: clock.Now}
			deps := lifecycle.Dependencies{Store: store, Turns: turns, Context: effects, Host: effects, Hooks: effects, Clock: clock}
			_, _ = store.Init(map[string]any{"objective": "synthetic throw", "provider": "codex"})
			max := in.MaxIterations
			if max < 1 {
				max = 1
			}
			_, runErr := lifecycle.Run(context.Background(), lifecycle.Options{Session: "synthetic", Objective: "synthetic throw", MaxIterations: max}, deps)
			out := turns.state
			out.MaxIterations = max
			out.ReleaseCalled = false
			for _, name := range trace {
				if name == "release" {
					out.ReleaseCalled = true
				}
			}
			if runErr != nil {
				out.RunError = runErr.Error()
			}
			return out, nil
		}
		return runHarnessLoop(workspace, in, []string{"success"}, nil)
	case in.MaxIterationsAtCeil || in.PreviousBypassUsed:
		return runHarnessCeiling(workspace, in)
	default:
		out, err := runHarnessBypass(workspace, in)
		if err != nil {
			return harnessResult{}, err
		}
		return out, nil
	}
}

func harnessNumber(value any) int {
	switch n := value.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}
