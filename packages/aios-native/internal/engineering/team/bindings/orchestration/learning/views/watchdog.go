package views

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/application"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations/watchdog"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func (o *Operations) WatchdogSignals(ctx context.Context, raw p.Value) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	if o.Context == nil {
		return p.Value{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	// Resolving paths does not open the SQLite index or write observation files.
	data, err := store.Open(store.Config{Workspace: o.Context.Workspace, Env: o.Context.Env})
	if err != nil {
		return p.Value{}, err
	}
	defer data.Close()
	now := time.Now()
	if o.Now != nil {
		now = o.Now()
	}
	nowMS := float64(now.UnixMilli())
	if value := raw.Get("nowMs"); value.Kind != p.Missing {
		number := value.Number()
		if !math.IsNaN(number) && !math.IsInf(number, 0) {
			nowMS = number
		}
	}
	session := text(p.First(raw.Get("sessionId"), raw.Get("resumeSessionId")))
	directory := ""
	if session != "" {
		directory = data.SessionPaths(session).Dir
	}
	return watchdog.Collect(ctx, watchdog.Input{Root: data.WorkspaceRoot, SessionDir: directory, Options: raw, NowMS: nowMS, Observe: o.WatchdogObservations})
}
func (o *Operations) WatchdogState(ctx context.Context, raw p.Value) (p.Value, error) {
	signals, err := o.WatchdogSignals(ctx, raw)
	if err != nil {
		return p.Value{}, err
	}
	return watchdog.State(signals), nil
}
func (o *Operations) WatchdogRun(ctx context.Context, raw p.Value) (application.OperationResult, error) {
	state, err := o.WatchdogState(ctx, raw)
	if err != nil {
		return application.OperationResult{}, err
	}
	exit := 0
	if !state.Get("sessionId").Truthy() {
		exit = 1
	}
	output := watchdog.Render(state)
	if strictTrue(raw.Get("json")) {
		encoded, err := p.Stringify(state, 2)
		if err != nil {
			return application.OperationResult{}, err
		}
		output = string(encoded)
	}
	return application.OperationResult{ExitCode: exit, Result: state, Output: output + "\n"}, nil
}
func (o *Operations) Enforce(ctx context.Context, raw p.Value) (p.Value, error) {
	if err := ctx.Err(); err != nil {
		return p.Value{}, err
	}
	if o.Context == nil {
		return p.Value{}, errors.New("canonical ContextDB operations path owner unavailable")
	}
	telemetry := o.EnforcerTelemetry
	if telemetry == nil {
		telemetry = func(ctx context.Context, event p.Value) error {
			if err := o.Context.Open(); err != nil {
				return err
			}
			text, err := p.Stringify(event.Get("text"), 0)
			if err != nil {
				return err
			}
			return o.Context.Event(ctx, turn.Event{Session: event.Get("sessionId").Text, Role: event.Get("role").Text, Kind: event.Get("kind").Text, Text: string(text), TurnID: event.Get("turnId").Text})
		}
	}
	return operations.RunEnforcer(ctx, operations.EnforcerInput{Root: o.Context.Workspace, Options: raw, Now: o.Now}, watchdog.EnforcerEffects{Read: o.WatchdogSignals, Output: o.EnforcerOutput, WriteTelemetry: telemetry, WaitFn: o.EnforcerWait})
}
