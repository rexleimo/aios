package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	wf "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// WorkflowHost is the existing Workflow owner's public surface. Execution never
// reads its ledger or implements evidence, receipt, replay or publication rules.
type WorkflowHost interface {
	EvaluateApply(context.Context, wf.AutoGateRequest) (wf.AutoGateView, error)
	PrepareAgentCommand(context.Context, wf.AgentPreparationRequest) (wf.PreparedAgent, error)
	IngestProviderOutput(context.Context, wf.ProviderOutput) (wf.ProviderOutcome, error)
	RecoverProjection(context.Context, wf.TransactionID) (wf.ProjectionResult, error)
}
type NativeWorkflow struct {
	Host                    WorkflowHost
	Workspace, Installation string
}

func (w NativeWorkflow) owner() (WorkflowHost, error) {
	if w.Host != nil {
		return w.Host, nil
	}
	return wf.Default(w.Workspace, w.Installation)
}
func (w NativeWorkflow) EvaluateApply(ctx context.Context, in turn.WorkflowRequest) (turn.WorkflowView, error) {
	host, e := w.owner()
	if e != nil {
		return turn.WorkflowView{}, e
	}
	options := map[string]any{"message": in.Options.Prompt, "client": in.Options.Agent, "sessionId": in.Options.Session}
	if in.ExplicitIntent != nil {
		options["explicitIntent"] = *in.ExplicitIntent
	}
	raw, e := text16.Marshal(options)
	if e != nil {
		return turn.WorkflowView{}, e
	}
	got, e := host.EvaluateApply(ctx, wf.AutoGateRequest{Turn: wf.ParseDeclaredTurn(raw), Source: wf.Text(in.Source), DryRun: in.DryRun})
	var metadata struct {
		Decision struct{ Action string }
		Plan     struct{ AbsolutePath string }
	}
	// Only structured fields from the actual owner response are projected.
	// The full result is retained even when no optional metadata is present.
	if text16.Unmarshal(got.Result, &metadata) != nil {
		metadata.Decision.Action, metadata.Plan.AbsolutePath = "", ""
	}
	return turn.WorkflowView{Disposition: string(got.Disposition), ExecutionHost: string(got.ExecutionHost), Directive: string(got.Directive), Command: got.Command, Result: got.Result, Action: metadata.Decision.Action, PlanPath: metadata.Plan.AbsolutePath}, e
}
func (w NativeWorkflow) PrepareAgent(ctx context.Context, command json.RawMessage, directive, user string) (turn.PreparedAgent, error) {
	host, e := w.owner()
	if e != nil {
		return turn.PreparedAgent{}, e
	}
	got, e := host.PrepareAgentCommand(ctx, wf.AgentPreparationRequest{Command: command, WorkflowDirective: wf.Text(directive), UserRequest: wf.Text(user), SourceRoot: w.Installation, EvidenceRoot: w.Workspace})
	return turn.PreparedAgent{Prompt: string(got.Prompt)}, e
}
func (w NativeWorkflow) Ingest(ctx context.Context, command json.RawMessage, output string, exit int) (turn.ProviderOutcome, error) {
	host, e := w.owner()
	if e != nil {
		return turn.ProviderOutcome{Required: true}, e
	}
	got, e := host.IngestProviderOutput(ctx, wf.ProviderOutput{Command: command, Output: wf.Text(output), ExitCode: exit})
	out := turn.ProviderOutcome{Required: got.Required, Ingested: got.Ingested, Reason: string(got.Reason), Result: got.Result, Ingestion: got.Ingestion}
	var metadata struct{ Action, PlanPath string }
	if text16.Unmarshal(got.Ingestion, &metadata) == nil {
		out.Action, out.PlanPath = metadata.Action, metadata.PlanPath
	}
	e = publicationFailure(e)
	var failure *turn.RecoveryError
	if errors.As(e, &failure) {
		out.RecoveryTransactionID = failure.TransactionID
	}
	return out, e
}
func (w NativeWorkflow) Recover(ctx context.Context, id string) (json.RawMessage, error) {
	host, e := w.owner()
	if e != nil {
		return nil, e
	}
	return host.RecoverProjection(ctx, wf.TransactionID(id))
}
