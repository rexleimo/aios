package scenario

import (
	"context"
	"path/filepath"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/fixtures"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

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
