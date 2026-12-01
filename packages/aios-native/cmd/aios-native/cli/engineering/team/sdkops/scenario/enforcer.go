package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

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
