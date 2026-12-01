// Package lifecycle coordinates solo turns and ordered persistence.
package lifecycle

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/journal"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/scheduling"
	"time"
)

type TurnInput struct {
	Session   string         `json:"sessionId"`
	Objective string         `json:"objective"`
	Provider  string         `json:"provider"`
	Client    string         `json:"clientId"`
	Profile   string         `json:"profile"`
	Iteration int            `json:"iteration"`
	Summary   map[string]any `json:"summary"`
	Bypass    bool           `json:"bypass"`
	Resume    bool           `json:"resume"`
}
type Turn struct {
	Fields      map[string]any
	Prompt, Raw string
	Logs        []any
}
type TurnPort interface {
	Execute(context.Context, TurnInput) (Turn, error)
	Close() error
}
type ContextPort interface {
	Checkpoint(context.Context, map[string]any, scheduling.Iteration) (any, error)
	Continuity(context.Context, string, scheduling.Iteration) error
}
type HookPort interface {
	Hook(context.Context, string, TurnInput, *scheduling.Iteration) (string, error)
}
type HostPort interface {
	Claim(context.Context, string) (func() error, error)
	Readiness(context.Context, TurnInput) ([]string, error)
	Prepare(context.Context, TurnInput) error
	Complete(context.Context, TurnInput, scheduling.Iteration) error
	Offload(context.Context, TurnInput, Turn, scheduling.Iteration) error
}
type Clock interface {
	Now() time.Time
	Sleep(context.Context, time.Duration) error
}
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }
func (RealClock) Sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(max(0, d))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type Pacing struct {
	Quota      scheduling.QuotaConfig   `json:"quota"`
	Cadence    scheduling.CadenceConfig `json:"cadence"`
	Quiet      *float64                 `json:"quietThreshold"`
	SafeBypass bool                     `json:"safeBypass"`
}
type Options struct {
	Resume        bool    `json:"resume"`
	Session       string  `json:"sessionId"`
	Objective     string  `json:"objective"`
	Provider      string  `json:"provider"`
	Client        string  `json:"clientId"`
	Profile       string  `json:"profile"`
	MaxIterations int     `json:"maxIterations"`
	Pacing        *Pacing `json:"pacing"`
}
type Dependencies struct {
	Store   journal.Store
	Turns   TurnPort
	Context ContextPort
	Hooks   HookPort
	Host    HostPort
	Clock   Clock
}
type Result struct {
	Summary  map[string]any       `json:"summary"`
	Stopped  bool                 `json:"stoppedByControl"`
	Decision *scheduling.Decision `json:"pacingDecision,omitempty"`
}
