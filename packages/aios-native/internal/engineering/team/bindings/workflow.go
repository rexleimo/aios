// Package bindings composes canonical Go owners for collaboration callers.
package bindings

import (
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	executionadapters "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	executionlifecycle "github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/lifecycle"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"io"
)

type Workflow struct {
	Host                     *workflow.Host
	SourceRoot, EvidenceRoot string
}

var _ turn.WorkflowPort = Workflow{}

func (w Workflow) EvaluateApply(ctx context.Context, in turn.WorkflowRequest) (turn.WorkflowView, error) {
	request := workflow.DeclaredTurn{Message: workflow.Text(in.Options.Prompt), Client: workflow.Text(in.Options.Agent), SessionID: workflow.Text(in.Options.Session)}
	if in.ExplicitIntent != nil {
		raw, err := p.MarshalJSONValue(*in.ExplicitIntent)
		if err != nil {
			return turn.WorkflowView{}, err
		}
		request.ExplicitIntent = workflow.Optional[workflow.Value]{Present: true, Value: raw}
	}
	view, err := w.Host.EvaluateApply(ctx, workflow.AutoGateRequest{Turn: request, Source: workflow.Text(in.Source), DryRun: in.DryRun})
	if err != nil {
		return turn.WorkflowView{}, err
	}
	return turn.WorkflowView{Disposition: string(view.Disposition), ExecutionHost: string(view.ExecutionHost), Directive: string(view.Directive), Command: view.Command}, nil
}
func (w Workflow) PrepareAgent(ctx context.Context, command json.RawMessage, directive, user string) (turn.PreparedAgent, error) {
	prepared, err := w.Host.PrepareAgentCommand(ctx, workflow.AgentPreparationRequest{Command: command, WorkflowDirective: workflow.Text(directive), UserRequest: workflow.Text(user), SourceRoot: w.SourceRoot, EvidenceRoot: w.EvidenceRoot})
	return turn.PreparedAgent{Prompt: string(prepared.Prompt)}, err
}
func (w Workflow) Ingest(ctx context.Context, command json.RawMessage, raw string, exit int) (turn.ProviderOutcome, error) {
	outcome, err := w.IngestProviderOutput(ctx, workflow.ProviderOutput{Command: command, Output: workflow.Text(raw), ExitCode: exit})
	return turn.ProviderOutcome{Required: outcome.Required, Ingested: outcome.Ingested, Reason: string(outcome.Reason), Result: outcome.Result}, err
}

// IngestProviderOutput retains the canonical envelope for outer applications.
func (w Workflow) IngestProviderOutput(ctx context.Context, input workflow.ProviderOutput) (workflow.ProviderOutcome, error) {
	return w.Host.IngestProviderOutput(ctx, input)
}
func (w Workflow) RecoverProjection(ctx context.Context, id workflow.TransactionID) (json.RawMessage, error) {
	return w.Host.RecoverProjection(ctx, id)
}
func (w Workflow) Catalogue(ctx context.Context) (json.RawMessage, error) {
	return workflow.BuildAgentCatalogue(ctx, workflow.AgentCatalogueRequest{SourceRoot: w.SourceRoot, EvidenceRoot: w.EvidenceRoot})
}

// 中文注释：依赖工厂只连接真实内核，不初始化目录、不启动 client；执行权限、
// argv、子进程和生命周期继续由同一个 Execution owner 管理。
func NewExecution(workspace, installation string, caller execution.LaunchContext, output, stderr io.Writer) (*execution.Executor, *executionlifecycle.Context, *Workflow, error) {
	host, err := workflow.Default(workspace, installation)
	if err != nil {
		return nil, nil, nil, err
	}
	adapter := &Workflow{Host: host, SourceRoot: installation, EvidenceRoot: installation}
	dependencies, contextOwner := executionadapters.Dependencies(workspace, caller, output, stderr, adapter)
	executor, err := execution.New(dependencies)
	if err != nil {
		return nil, nil, nil, err
	}
	return executor, contextOwner, adapter, nil
}
