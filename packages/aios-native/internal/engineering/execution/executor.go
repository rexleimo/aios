package execution

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Executor struct {
	deps   Dependencies
	runner clients.Runner
}

var _ Port = (*Executor)(nil)

func (e *Executor) Close() error { return e.deps.Context.Close() }

func (e *Executor) OpenSession(ctx context.Context, in clients.Invocation) (*clients.Session, error) {
	owner, ok := e.deps.Process.(interface {
		OpenSession(context.Context, clients.Invocation) (*clients.Session, error)
	})
	if !ok {
		return nil, errors.New("Execution process owner does not provide managed duplex sessions")
	}
	return owner.OpenSession(ctx, in)
}

func New(deps Dependencies) (*Executor, error) {
	if deps.Context == nil || deps.Workflow == nil || deps.Memo == nil || deps.Tooling == nil || deps.Compression == nil || deps.Process == nil {
		return nil, errors.New("complete managed execution dependencies are required")
	}
	if deps.Sinks.Output == nil {
		deps.Sinks.Output = io.Discard
	}
	if deps.Sinks.Error == nil {
		deps.Sinks.Error = io.Discard
	}
	if deps.Sinks.Now == nil {
		deps.Sinks.Now = time.Now
	}
	if deps.Sinks.ID == nil {
		deps.Sinks.ID = func() string { raw := make([]byte, 8); _, _ = rand.Read(raw); return hex.EncodeToString(raw) }
	}
	return &Executor{deps: deps, runner: clients.Runner{Process: deps.Process, Generation: &clients.GenerationCache{}}}, nil
}
func (e *Executor) Invoke(ctx context.Context, in InvocationInput) (InvocationResult, error) {
	return e.runner.Invoke(ctx, in)
}
func (e *Executor) observe(kind string, value any) {
	if e.deps.Sinks.Observer != nil {
		e.deps.Sinks.Observer.Observe(kind, value)
	}
}
func (e *Executor) warn(label string, err error) {
	if err != nil {
		fmt.Fprintf(e.deps.Sinks.Error, "[warn] %s: %s\n", label, err)
	}
}
func (e *Executor) Run(ctx context.Context, in TurnInput) (result TurnResult, err error) {
	o := in.Options
	if err = turn.Validate(&o); err != nil {
		return result, err
	}
	if o.SaveGuard {
		if err = e.deps.Context.Init(ctx, o); err != nil {
			return result, err
		}
		o.Session, err = e.deps.Context.Session(ctx, o)
		if err != nil {
			return result, err
		}
		err = e.deps.Context.Checkpoint(ctx, turn.Checkpoint{Session: o.Session, Summary: "Auto checkpoint: " + o.Agent + " Stop hook completed", Status: o.CheckpointStatus, Next: "Continue next user request"})
		result.Session = o.Session
		return result, err
	}
	e.warn("codemap startup check skipped", e.deps.Tooling.Startup(ctx, o))
	if o.Prompt == "" {
		return result, errors.New("interactive execution must be provided by the interactive owner")
	}
	if o.Bootstrap {
		message, bootErr := e.deps.Tooling.Bootstrap(ctx, o)
		e.warn("bootstrap task initialization failed", bootErr)
		if message != "" {
			fmt.Fprintln(e.deps.Sinks.Output, message)
		}
	}
	if err = e.deps.Context.Init(ctx, o); err != nil {
		return result, err
	}
	o.Session, err = e.deps.Context.Session(ctx, o)
	if err != nil {
		return result, err
	}
	if o.Session == "" {
		return result, errors.New("Failed to resolve session id from contextdb output")
	}
	result.Session = o.Session
	e.warn("workspace bootstrap skipped", e.deps.Context.WorkspaceIndex(ctx, o))
	fmt.Fprintf(e.deps.Sinks.Error, "[aios] Session: %s\n[aios] Context: none (no prompt injection) | Route: %s\n", o.Session, o.Route)
	seed := e.deps.Sinks.ID()
	promptID := "oneshot:" + o.Session + ":" + seed + ":prompt"
	responseID := "oneshot:" + o.Session + ":" + seed + ":response"
	if err = e.deps.Context.Event(ctx, turn.Event{Session: o.Session, Role: "user", Kind: "prompt", Text: o.Prompt, TurnID: promptID}); err != nil {
		return result, err
	}
	started := e.deps.Sinks.Now()
	route, err := turn.ResolveRoute(o.Prompt, o.Route)
	if err != nil {
		return result, err
	}
	var explicit *string
	if route.ExplicitTrigger && route.RouteMode != "single" {
		value := route.RouteMode
		if value == "subagent" {
			value = "team"
		}
		explicit = &value
	}
	workflow, flowErr := e.deps.Workflow.EvaluateApply(ctx, turn.WorkflowRequest{Options: o, Route: route, Source: "ctx-agent", ExplicitIntent: explicit, DryRun: o.DryRun || o.RouteExecute == "dry-run"})
	if flowErr != nil {
		e.warn("workflow policy skipped", flowErr)
		workflow = turn.WorkflowView{Disposition: "direct"}
	}
	recall, recallErr := e.deps.Memo.Recall(ctx, o, workflow)
	e.warn("memory recall skipped", recallErr)
	workflow.Recall = recall
	result.Workflow = workflow
	if workflow.Disposition != "planned" {
		route.RouteMode = "single"
	} else if !route.ExplicitTrigger && (workflow.ExecutionHost == "team" || workflow.ExecutionHost == "harness") {
		route.RouteMode = workflow.ExecutionHost
	}
	routed := strings.TrimSpace(route.TaskPrompt)
	if routed == "" {
		routed = strings.TrimSpace(o.Prompt)
	}
	invoked := clients.Result{ExitCode: 0}
	if o.DryRun {
		if route.RouteMode != "single" {
			return result, errors.New("routed dry-run preview requires the routed owner")
		}
		preview := routed
		if workflow.Directive != "" {
			preview = workflow.Directive + "\n## User request\n\n" + routed + "\n"
		}
		preview = turn.AttachRecall(preview, recall, route.RouteMode)
		invoked.Output = "[dry-run] " + o.Agent + " would execute prompt without injected context.\nPrompt: " + preview
		invoked.ProtocolOutput = invoked.Output
	} else {
		outbound, compressionErr := e.compress(ctx, o, "pre_send", routed)
		if compressionErr != nil {
			return result, compressionErr
		}
		providerPrompt := outbound
		if workflow.Directive != "" {
			providerPrompt = workflow.Directive + "\n## User request\n\n" + outbound + "\n"
		}
		providerPrompt = turn.AttachRecall(providerPrompt, recall, route.RouteMode)
		var command struct {
			Provider struct {
				Kind string `json:"kind"`
			} `json:"provider"`
		}
		_ = json.Unmarshal(workflow.Command, &command)
		if command.Provider.Kind == "agent" {
			prepared, prepareErr := e.deps.Workflow.PrepareAgent(ctx, workflow.Command, workflow.Directive, outbound)
			if prepareErr != nil {
				return result, prepareErr
			}
			providerPrompt = prepared.Prompt
		}
		if route.RouteMode == "single" {
			invoked, err = e.Invoke(ctx, clients.Input{Client: o.Agent, Prompt: providerPrompt, ExtraArgs: o.ExtraArgs, Caller: in.Caller})
		} else if e.deps.Routes != nil {
			in.Options = o
			in.Workflow = workflow
			var routedResult turn.RouteResult
			routedResult, err = e.deps.Routes.Execute(ctx, in, route, providerPrompt)
			result.RoutedResult = &routedResult
			invoked.Output, invoked.ProtocolOutput, invoked.ExitCode = routedResult.Output, routedResult.ProtocolOutput, routedResult.ExitCode
		} else {
			err = errors.New("routed execution owner unavailable")
		}
		if invoked.Capture != nil {
			defer func() {
				closeErr := invoked.Capture.Close()
				if closeErr != nil && err == nil {
					err = closeErr
				}
			}()
		}
		if err != nil {
			var recovery *turn.RecoveryError
			if errors.As(err, &recovery) {
				result.ProviderOutcome = turn.ProviderOutcome{Required: true, Reason: err.Error(), RecoveryTransactionID: recovery.TransactionID}
			}
			return result, err
		}
	}
	result.ExitCode = invoked.ExitCode
	outcome := turn.ProviderOutcome{Ingested: true}
	if len(workflow.Command) > 0 && string(workflow.Command) != "null" {
		outcome = turn.ProviderOutcome{Required: true, Reason: "provider-exit-nonzero"}
		if invoked.ExitCode == 0 {
			if e.deps.Judgment != nil {
				gate, gateErr := e.deps.Judgment.Evaluate(ctx, workflow.Command, invoked.ProtocolOutput)
				if gateErr != nil {
					outcome.Reason = gateErr.Error()
				} else if gate.Decision == "hold" {
					outcome.Reason = "judgment-hold: " + gate.Reason
				} else {
					outcome, err = e.deps.Workflow.Ingest(ctx, workflow.Command, invoked.ProtocolOutput, 0)
				}
			} else {
				outcome, err = e.deps.Workflow.Ingest(ctx, workflow.Command, invoked.ProtocolOutput, 0)
			}
			if err != nil {
				outcome.Required = true
				outcome.Reason = err.Error()
				var recovery *turn.RecoveryError
				if errors.As(err, &recovery) {
					outcome.RecoveryTransactionID = recovery.TransactionID
				}
				e.warn("rex evidence rejected", err)
				err = nil
			}
		}
	}
	result.ProviderOutcome = outcome
	e.observe("provider-outcome", outcome)
	output := invoked.Output
	if invoked.ExitCode == 0 && outcome.Required && !outcome.Ingested {
		result.ExitCode = 1
		if !strings.HasSuffix(output, "\n") {
			output += "\n"
		}
		output += "[aios] blocked: rex Provider evidence contract failed (" + outcome.Reason + ").\n"
	}
	presentation, err := e.compress(ctx, o, "post_receive", output)
	if err != nil {
		return result, err
	}
	result.Presentation = presentation
	if !strings.HasSuffix(presentation, "\n") {
		presentation += "\n"
	}
	if _, err = io.WriteString(e.deps.Sinks.Output, presentation); err != nil {
		return result, err
	}
	max := len(text16.Units(result.Presentation))
	parsedMax := text16.ParseNumber(o.MaxLogChars)
	if parsedMax < float64(max) {
		max = int(parsedMax)
	}
	kind, outcomeLabel := "response", "success"
	if result.ExitCode != 0 {
		kind, outcomeLabel = "error", "retry-needed"
	}
	if err = e.deps.Context.Event(ctx, turn.Event{Session: o.Session, Role: "assistant", Kind: kind, Text: turn.Slice(result.Presentation, max), TurnID: responseID, ParentID: promptID, Outcome: outcomeLabel}); err != nil {
		return result, err
	}
	e.warn("automatic memory write skipped", e.deps.Memo.Record(ctx, turn.MemoRequest{Options: o, Output: invoked.Output, ResponseTurnID: responseID, PromptTurnID: promptID, ExitCode: result.ExitCode}))
	if result.ExitCode == 0 {
		fmt.Fprintln(e.deps.Sinks.Error, "[warn] memory useful feedback skipped: memory is not defined")
	}
	if o.Checkpoint {
		status := o.CheckpointStatus
		if result.ExitCode != 0 {
			status = "blocked"
		}
		summary := fmt.Sprintf("Auto checkpoint: %s one-shot run completed. prompt=\"%s\" response=\"%s\"", o.Agent, turn.Slice(strings.ReplaceAll(o.Prompt, "\n", " "), 200), turn.Slice(strings.ReplaceAll(result.Presentation, "\n", " "), 300))
		next := "Review response|Continue with next prompt"
		category := ""
		if status == "blocked" {
			next = "Inspect error output|Retry with adjusted prompt"
			category = turn.Failure(result.Presentation)
		}
		if err = e.deps.Context.Checkpoint(ctx, turn.Checkpoint{Session: o.Session, Summary: summary, Status: status, Next: next, Category: category, Elapsed: e.deps.Sinks.Now().Sub(started)}); err != nil {
			return result, err
		}
		continuity := turn.Continuity{Session: o.Session, Agent: o.Agent, Intent: routed, Summary: summary, Next: next, Prompt: o.Prompt, Output: result.Presentation, ExitCode: result.ExitCode, Enabled: o.Continuity}
		if o.Continuity {
			e.warn("continuity summary skipped", e.deps.Context.Continuity(ctx, continuity))
		}
		e.warn("handoff packet skipped", e.deps.Context.Handoff(ctx, continuity))
	}
	return result, nil
}
func (e *Executor) compress(ctx context.Context, o Options, event, text string) (string, error) {
	request := turn.CompressionRequest{Workspace: o.Workspace, Session: o.Session, Agent: o.Agent, Event: event, Text: text}
	packet, err := e.deps.Compression.Compress(ctx, request)
	if err != nil {
		if recordErr := e.deps.Compression.RecordUncontrolled(ctx, request, err); recordErr != nil {
			return "", recordErr
		}
		return "", fmt.Errorf("required %s failed for %s: %s", event, o.Agent, err)
	}
	e.observe(event, packet)
	if !packet.HasRefs {
		return text, nil
	}
	if event == "pre_send" {
		return "Use the AIOS compact packet below for this turn. Recall raw refs only if necessary.\n\n" + string(packet.JSON), nil
	}
	return string(packet.JSON), nil
}
