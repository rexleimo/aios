// Package application owns collaboration planning, dispatch and public projections.
package application

import (
	"context"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Options struct {
	Task              string         `json:"taskTitle"`
	Context           string         `json:"contextSummary"`
	Blueprint         string         `json:"blueprint"`
	Session           string         `json:"sessionId"`
	Resume            string         `json:"resumeSessionId"`
	Client            string         `json:"clientId"`
	Concurrency       int            `json:"concurrency"`
	Limit             int            `json:"limit"`
	Serial            bool           `json:"serial"`
	DryRun            bool           `json:"dryRun"`
	JSON              bool           `json:"json"`
	Force             bool           `json:"force"`
	Retry             bool           `json:"retryBlocked"`
	PlanPath          string         `json:"planPath"`
	Recommendation    string         `json:"recommendationId"`
	ContextTask       string         `json:"contextTaskId"`
	ContextBudget     int            `json:"contextBudgetUnits"`
	PhaseExecutor     string         `json:"phaseExecutor"`
	BlueprintExplicit bool           `json:"-"`
	TaskExplicit      bool           `json:"-"`
	WorkCommand       bool           `json:"-"`
	Format            string         `json:"format"`
	Mode              string         `json:"executionMode"`
	Dispatch          string         `json:"dispatchMode"`
	Preflight         string         `json:"preflightMode"`
	WorkItems         []dag.WorkItem `json:"workItems"`
}
type Preparation struct {
	Options        Options
	Plan           dag.Plan
	Readiness      string
	ReleaseBlocked bool
	Context        any
	Projection     map[string]any
	Dispatch       *dag.Dispatch
	Details        any
	Guard          *Result
	RuntimeError   string
	Simulated      bool
}

// HostPort is the AIOS workflow/context owner boundary. Handoffs never advance Rex.
type HostPort interface {
	Prepare(context.Context, Options) (Preparation, error)
	Authorize(context.Context, Preparation) error
	Finalize(context.Context, Preparation, []dag.Run, error) (any, error)
}
type EvidencePort interface {
	Persist(context.Context, Options, map[string]any) error
}
type ObservationPort interface {
	BeginExecution(context.Context, Preparation) error
}
type ReportPort interface {
	ProjectReport(context.Context, Preparation, map[string]any) error
}
type WarningPort interface {
	Warn(context.Context, string) error
}
type RuntimePort interface {
	ExecuteDispatch(context.Context, dag.Plan, dag.Dispatch, int) ([]dag.Run, map[string]any, error)
}
type Application struct {
	Host       HostPort
	Phases     dag.PhasePort
	Snapshots  dag.SnapshotPort
	Evidence   EvidencePort
	Runtime    RuntimePort
	Operations OperationsPort
}
type OperationResult struct {
	ExitCode int
	Result   p.Value
	Output   string
}
type OperationsPort interface {
	Candidates(context.Context, string, p.Value) (OperationResult, error)
}
type HistoryPort interface {
	History(context.Context, p.Value) (OperationResult, error)
}
type HUDPort interface {
	HUD(context.Context, p.Value) (p.Value, error)
}
type StatusPort interface {
	Status(context.Context, p.Value) (OperationResult, error)
}
type WatchdogPort interface {
	WatchdogSignals(context.Context, p.Value) (p.Value, error)
	WatchdogState(context.Context, p.Value) (p.Value, error)
	WatchdogRun(context.Context, p.Value) (OperationResult, error)
}
type EnforcerPort interface {
	Enforce(context.Context, p.Value) (p.Value, error)
}
type Result struct {
	ExitCode int            `json:"exitCode"`
	Report   map[string]any `json:"report"`
}
