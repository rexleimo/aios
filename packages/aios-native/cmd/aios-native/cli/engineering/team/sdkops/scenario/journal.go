package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	contextstore "github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	harnessbindings "github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/bindings"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type journalCrashInput struct {
	FaultAfter   string `json:"faultAfter"`
	FaultBefore  string `json:"faultBefore"`
	StaleSummary bool   `json:"staleSummary"`
	Iteration    int    `json:"iteration"`
}

type recordingContext struct {
	inner        lifecycle.ContextPort
	continuity   string
	faultBefore  string
	reportEffect func(string, string) error
}

func (c recordingContext) Checkpoint(ctx context.Context, summary map[string]any, i scheduling.Iteration) (any, error) {
	value, err := c.inner.Checkpoint(ctx, summary, i)
	if err != nil {
		return value, err
	}
	if err = c.reportEffect("checkpoint", ""); err != nil {
		return nil, err
	}
	return value, nil
}

func (c recordingContext) Continuity(ctx context.Context, objective string, i scheduling.Iteration) error {
	if c.faultBefore == "continuity" {
		return errors.New("finite journal fault before continuity")
	}
	if err := c.inner.Continuity(ctx, objective, i); err != nil {
		return err
	}
	return c.reportEffect("continuity", c.continuity)
}

func journalKind(name, dir string) (string, string) {
	switch {
	case strings.HasSuffix(name, ".log.jsonl"):
		return "log", filepath.Join(dir, name)
	case name == "run-summary.json":
		return "summary", filepath.Join(dir, name)
	case strings.HasPrefix(name, "iteration-") && strings.HasSuffix(name, ".json"):
		return "iteration", filepath.Join(dir, name)
	}
	return "", ""
}

// journal drives the canonical ordered commit through lifecycle persistence.
// The fixture selects a fault point; it never reorders the commit itself.
func (b Bindings) journal(ctx context.Context, request Request, setup Setup) (any, error) {
	var in journalCrashInput
	if err := text16.Unmarshal(request.Inputs, &in); err != nil {
		return nil, err
	}
	crashFixture := in.Iteration > 0 || in.FaultAfter != "" || in.FaultBefore != "" || in.StaleSummary
	if !crashFixture {
		return fixtures.Journal(request.Inputs, setup.Workspace)
	}
	owner, err := contextstore.Open(contextstore.Config{Workspace: setup.Workspace})
	if err != nil {
		return nil, err
	}
	defer owner.Close()
	session := "synthetic-crash"
	store := journal.Store{WorkspaceRoot: setup.Workspace, Session: session, SessionDir: owner.SessionPaths(session).Dir, Now: time.Now}
	if err := os.MkdirAll(store.Dir(), 0755); err != nil {
		return nil, err
	}
	effect := func(kind, file string) error {
		fields := map[string]any{"kind": kind, "scenarioId": request.ScenarioID, "op": request.Op}
		if file != "" {
			fields["file"] = file
		}
		return observerCall(ctx, setup, "/effect", fields)
	}
	store.Before = func(name string) error {
		kind, file := journalKind(name, store.Dir())
		if kind == "" {
			return nil
		}
		if in.FaultAfter == "iteration" && kind == "log" {
			return errors.New("finite journal fault after iteration")
		}
		return effect(kind, file)
	}
	if in.StaleSummary {
		stale := map[string]any{"schemaVersion": 1, "lastIteration": 0, "updatedAt": "2026-01-01T00:00:00.000Z"}
		raw, err := text16.MarshalIndent(stale, "", "  ")
		if err != nil {
			return nil, err
		}
		if err = os.WriteFile(filepath.Join(store.Dir(), "run-summary.json"), append(raw, '\n'), 0644); err != nil {
			return nil, err
		}
	}
	record := map[string]any{"schemaVersion": 1, "sessionId": session, "outcome": "noop", "stage": "development", "summary": "finite journal crash record"}
	iteration, err := scheduling.Normalize(record, lifecycle.RealClock{}.Now())
	if err != nil {
		return nil, err
	}
	iteration.SessionID = session
	iteration.Iteration = in.Iteration
	if iteration.Iteration < 1 {
		iteration.Iteration = 1
	}
	contextPort := recordingContext{inner: harnessbindings.IterationContext{Data: owner}, continuity: owner.SessionPaths(session).ContinuityJSON, faultBefore: in.FaultBefore, reportEffect: effect}
	deps := lifecycle.Dependencies{Store: store, Context: contextPort, Clock: lifecycle.RealClock{}}
	summary := map[string]any{"objective": "finite journal crash objective", "sessionId": session}
	_, persistErr := deps.PersistIterationState(ctx, summary, iteration, lifecycle.Turn{})
	latest, latestErr := store.Latest()
	if latestErr != nil {
		return nil, latestErr
	}
	result := fixtures.JournalResult{Latest: latest, Paths: store.Paths()}
	if persistErr != nil {
		result.Record = map[string]any{"persistError": persistErr.Error()}
	}
	return result, nil
}

// cadenceAbortResult carries the actual journal directory and persisted
// summary of a finite lifecycle run; the observer re-reads that directory.
type cadenceAbortResult struct {
	SessionDir string         `json:"sessionDir"`
	Summary    map[string]any `json:"summary"`
	Turns      int            `json:"turns"`
	RunError   string         `json:"runError"`
}

// cadence drives the canonical scheduling surface for pure calculation inputs
// and the canonical lifecycle abort path once a retry history reaches the
// source abort threshold. It never invents an abort from scheduling alone.
func (b Bindings) cadence(ctx context.Context, request Request, setup Setup) (any, error) {
	var in fixtures.PacingInput
	if err := text16.Unmarshal(request.Inputs, &in); err != nil {
		return nil, err
	}
	if in.FailureCount < 5 {
		return fixtures.Cadence(request.Inputs)
	}
	clock := &fixtureClock{now: time.UnixMilli(1700000000000)}
	trace := []string{}
	effects := &harnessEffects{trace: &trace}
	turns := &harnessTurns{effects: effects, outcomes: []string{"infra-retry"}, failureClass: "runtime-error"}
	dir := filepath.Join(setup.Workspace, ".aios", "synthetic-cadence")
	store := journal.Store{SessionDir: dir, Session: "synthetic-cadence", WorkspaceRoot: setup.Workspace, Now: clock.Now}
	deps := lifecycle.Dependencies{Store: store, Turns: turns, Context: effects, Host: effects, Hooks: effects, Clock: clock}
	max := in.FailureCount
	if max < 6 {
		max = 6
	}
	_, runErr := lifecycle.Run(ctx, lifecycle.Options{Session: "synthetic-cadence", Objective: "finite cadence abort", MaxIterations: max}, deps)
	out := cadenceAbortResult{SessionDir: dir, Turns: turns.state.TurnCount}
	if runErr != nil {
		out.RunError = runErr.Error()
	}
	if summary, err := store.Summary(); err == nil {
		out.Summary = summary
	}
	return out, nil
}

type enforcerFixtureInput struct {
	Inputs struct {
		Root                 string          `json:"rootDir"`
		Options              json.RawMessage `json:"options"`
		TelemetryUnavailable bool            `json:"telemetryUnavailable"`
	} `json:"inputs"`
}

type finiteEnforcerEffects struct {
	output        *strings.Builder
	telemetryFail bool
}

func (e *finiteEnforcerEffects) Signals(context.Context, j.Value) (j.Value, error) {
	return j.Parse([]byte(`{"commitAgeMinutes":5,"fileActivityAgeMinutes":5,"logAgeMinutes":5,"cpuState":"idle"}`))
}

func (e *finiteEnforcerEffects) Log(_ context.Context, line string) error {
	if e.output != nil {
		e.output.WriteString(line)
		e.output.WriteString("\n")
	}
	return nil
}

func (e *finiteEnforcerEffects) Telemetry(context.Context, j.Value) error {
	if e.telemetryFail {
		return errors.New("telemetry unavailable")
	}
	return nil
}

func (e *finiteEnforcerEffects) Wait(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
}

// runFiniteEnforcer drives the canonical idle/nudge loop with finite signal,
// log, telemetry and wait effects. The effects surface has no launch method, so
// no model can be started from this path.
func runFiniteEnforcer(ctx context.Context, raw json.RawMessage, workspace string) (j.Value, error) {
	var in enforcerFixtureInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return j.Value{}, err
	}
	options, err := j.Parse(in.Inputs.Options)
	if err != nil {
		return j.Value{}, err
	}
	root := in.Inputs.Root
	if root == "" {
		root = workspace
	}
	audit := filepath.Join(workspace, ".aios", "synthetic-enforcer")
	if err = os.MkdirAll(audit, 0700); err != nil {
		return j.Value{}, err
	}
	output := &strings.Builder{}
	value, err := operations.RunEnforcer(ctx, operations.EnforcerInput{Root: root, Options: options, Now: func() time.Time { return time.UnixMilli(1700000000000) }}, &finiteEnforcerEffects{output: output, telemetryFail: in.Inputs.TelemetryUnavailable})
	if err != nil {
		return j.Value{}, err
	}
	if output.Len() > 0 {
		if err = os.WriteFile(filepath.Join(audit, "enforcer.log"), []byte(output.String()), 0600); err != nil {
			return j.Value{}, err
		}
	}
	return value, nil
}
