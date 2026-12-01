// Package turn defines managed execution contracts without CLI or storage ownership.
package turn

import (
	"context"
	"encoding/json"
	"io"
	"time"
)

type Options struct {
	Agent, Workspace, Project, Goal, Session             string
	Prompt, CheckpointStatus, MaxLogChars                string
	Route, RouteExecute, TeamProvider, TeamWorkers       string
	HarnessProvider, HarnessMaxIterations, Blueprint     string
	SaveGuard, Bootstrap, Checkpoint, Continuity, DryRun bool
	ExtraArgs                                            []string
	Help                                                 bool
}

type LaunchContext struct {
	CWD, InstallRoot string
	// NodeExecutable is the original host runtime for external Node CLI shims.
	// It is not an AIOS business callback or an alternate execution backend.
	NodeExecutable string
	Env            []string
}
type TurnInput struct {
	Options Options
	Caller  LaunchContext
	// Workflow is overwritten by Executor after the canonical policy call.
	// Routes receive the persisted plan path here, never through caller env.
	Workflow WorkflowView
}
type ProviderOutcome struct {
	Required, Ingested    bool
	Reason                string
	Action, PlanPath      string
	Result                json.RawMessage
	Ingestion             json.RawMessage
	RecoveryTransactionID string
}
type WorkflowRequest struct {
	Options        Options
	Route          RouteDecision
	Source         string
	ExplicitIntent *string
	DryRun         bool
}
type WorkflowView struct {
	Disposition, ExecutionHost, Directive, Recall string
	Action, PlanPath                              string
	Command                                       json.RawMessage
	// Result is the complete canonical EvaluateApply result.
	Result json.RawMessage
}
type PreparedAgent struct{ Prompt string }
type WorkflowPort interface {
	EvaluateApply(context.Context, WorkflowRequest) (WorkflowView, error)
	PrepareAgent(context.Context, json.RawMessage, string, string) (PreparedAgent, error)
	Ingest(context.Context, json.RawMessage, string, int) (ProviderOutcome, error)
}
type CompressionRequest struct {
	Workspace, Session, Agent, Event, Text string
	// Empty preserves the managed-single L2 source default. Team/Harness outer
	// hooks declare L3 explicitly; agent names never select a host level.
	HostLevel string
	ExitCode  int
}
type CompressionResult struct {
	JSON    []byte
	HasRefs bool
}
type CompressionPort interface {
	Compress(context.Context, CompressionRequest) (CompressionResult, error)
	RecordUncontrolled(context.Context, CompressionRequest, error) error
}
type Event struct{ Session, Role, Kind, Text, TurnID, ParentID, Outcome string }
type Checkpoint struct {
	Session, Summary, Status, Next, Category string
	Elapsed                                  time.Duration
}
type Continuity struct {
	Session, Agent, Intent, Summary, Next, Prompt, Output string
	ExitCode                                              int
	Enabled                                               bool
}
type ContextPort interface {
	Init(context.Context, Options) error
	Session(context.Context, Options) (string, error)
	WorkspaceIndex(context.Context, Options) error
	Event(context.Context, Event) error
	Checkpoint(context.Context, Checkpoint) error
	Continuity(context.Context, Continuity) error
	Handoff(context.Context, Continuity) error
	Close() error
}
type MemoRequest struct {
	Options                              Options
	Output, ResponseTurnID, PromptTurnID string
	ExitCode                             int
}
type MemoPort interface {
	Recall(context.Context, Options, WorkflowView) (string, error)
	Record(context.Context, MemoRequest) error
}
type ToolingPort interface {
	Startup(context.Context, Options) error
	Bootstrap(context.Context, Options) (string, error)
}
type JudgmentResult struct{ Decision, Gate, Reason string }
type JudgmentPort interface {
	Evaluate(context.Context, json.RawMessage, string) (JudgmentResult, error)
}
type RoutePort interface {
	Execute(context.Context, TurnInput, RouteDecision, string) (RouteResult, error)
}
type Observer interface{ Observe(string, any) }
type TurnResult struct {
	ExitCode              int
	Presentation, Session string
	ProviderOutcome       ProviderOutcome
	RoutedResult          *RouteResult
	Workflow              WorkflowView
}
type Sinks struct {
	Output, Error io.Writer
	Observer      Observer
	Now           func() time.Time
	ID            func() string
}

// RecoveryError preserves canonical publication identity for the actual owner.
type RecoveryError struct {
	TransactionID string
	Cause         error
}

func (e *RecoveryError) Error() string { return e.Cause.Error() }
func (e *RecoveryError) Unwrap() error { return e.Cause }

type RouteResult struct {
	Output, ProtocolOutput string
	ExitCode               int
	// Result is the complete Team report or Harness public Result value.
	// Workflow ingestion and its nested capability Result have separate owners
	// on TurnResult.ProviderOutcome. Routes must not manufacture either.
	Result json.RawMessage
}
