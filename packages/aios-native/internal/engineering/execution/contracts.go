// Package execution owns the complete managed one-shot application.
package execution

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
)

// Port is the single Execution consumer contract. Run owns the full managed
// lifecycle. Invoke and OpenSession are lower-level external-client boundaries;
// neither performs Workflow ingestion nor adds managed compression hooks.
type Port interface {
	Run(context.Context, TurnInput) (TurnResult, error)
	Invoke(context.Context, InvocationInput) (InvocationResult, error)
	OpenSession(context.Context, clients.Invocation) (*clients.Session, error)
	Close() error
}

type Options = turn.Options
type LaunchContext = turn.LaunchContext
type TurnInput = turn.TurnInput
type TurnResult = turn.TurnResult
type InvocationInput = clients.Input
type InvocationResult = clients.Result
type Dependencies struct {
	Workflow    turn.WorkflowPort
	Context     turn.ContextPort
	Memo        turn.MemoPort
	Tooling     turn.ToolingPort
	Compression turn.CompressionPort
	Process     clients.ProcessPort
	Judgment    turn.JudgmentPort
	Routes      turn.RoutePort
	Sinks       turn.Sinks
}
