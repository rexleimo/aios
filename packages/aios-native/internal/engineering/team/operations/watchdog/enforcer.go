package watchdog

import (
	"context"
	"fmt"
	"io"
	"time"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// EnforcerEffects binds real signal collection and canonical telemetry while
// retaining a cancellable owned timer. No nudge launches or signals a process.
type EnforcerEffects struct {
	Read           func(context.Context, j.Value) (j.Value, error)
	Output         io.Writer
	WriteTelemetry func(context.Context, j.Value) error
	WaitFn         func(context.Context, time.Duration) error
}

func (e EnforcerEffects) Signals(ctx context.Context, input j.Value) (j.Value, error) {
	return e.Read(ctx, input)
}
func (e EnforcerEffects) Log(_ context.Context, line string) error {
	if e.Output == nil {
		return nil
	}
	_, err := fmt.Fprintln(e.Output, line)
	return err
}
func (e EnforcerEffects) Telemetry(ctx context.Context, value j.Value) error {
	if e.WriteTelemetry == nil {
		return nil
	}
	return e.WriteTelemetry(ctx, value)
}
func (e EnforcerEffects) Wait(ctx context.Context, duration time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.WaitFn != nil {
		return e.WaitFn(ctx, duration)
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
