package phase

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/hooks"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/operations"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/state"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"os"
	"strings"
	"time"
)

type Prepared struct{ System, User string }
type PromptPort interface {
	Build(context.Context, dag.Plan, dag.Job, dag.Phase, []dag.Run, *operations.Binding) (Prepared, error)
}
type ProfilePort interface {
	Invocation(context.Context, string, Prepared, dag.Job) (execution.InvocationInput, error)
}
type ProfileResources interface {
	ReleaseInvocation(execution.InvocationInput) error
}
type ModelArgumentsPort interface {
	Arguments(context.Context, string, dag.Job) ([]string, error)
}
type RoutingPort interface {
	Client(context.Context, string, dag.Job) (string, error)
}
type InvokePort interface {
	Invoke(context.Context, execution.InvocationInput) (execution.InvocationResult, error)
}
type EffectPort interface {
	Record(context.Context, dag.Plan, dag.Job, dag.Run) error
}
type Runner struct {
	Execution                   InvokePort
	Prompts                     PromptPort
	Profiles                    ProfilePort
	Routing                     RoutingPort
	Authority                   operations.PhaseAuthorityPort
	Compression                 turn.CompressionPort
	Effects                     EffectPort
	Root, Client, ExecutorLabel string
	Timeout                     time.Duration
	Now                         func() time.Time
}

func (r Runner) hook(ctx context.Context, port turn.CompressionPort, client, session, event, text string) (turn.CompressionResult, error) {
	input := turn.CompressionRequest{Workspace: r.Root, Session: session, Agent: client, Event: event, Text: text}
	packet, err := port.Compress(ctx, input)
	if err != nil {
		recordErr := port.RecordUncontrolled(ctx, input, err)
		return packet, errors.Join(fmt.Errorf("required %s failed for %s: %w", event, client, err), recordErr)
	}
	return packet, nil
}
func injectAgent(env []string, agent string) []string {
	if agent == "" {
		return env
	}
	out := []string{}
	for _, pair := range env {
		key, _, _ := strings.Cut(pair, "=")
		if key != "AIOS_AGENT_ID" {
			out = append(out, pair)
		}
	}
	return append(out, "AIOS_AGENT_ID="+agent)
}
func (r Runner) ExecutePhase(ctx context.Context, plan dag.Plan, job dag.Job, phase dag.Phase, deps []dag.Run) (out dag.Run, err error) {
	if r.Execution == nil || r.Prompts == nil || r.Profiles == nil {
		return dag.Run{}, errors.New("phase requires canonical Execution, prompt and Team profile bindings")
	}
	gate, bindErr := operations.EvaluateLaunchGateWithError(ctx, r.Root, plan, job, phase, r.Authority)
	if bindErr != nil {
		return dag.Run{}, bindErr
	}
	base := Input{Plan: plan, Job: job, Phase: phase, Dependencies: deps, ExecutorLabel: r.ExecutorLabel, Client: r.Client}
	if !gate.OK {
		return blocked(base, gate.Reason, ""), nil
	}
	prompts, err := r.Prompts.Build(ctx, plan, job, phase, deps, gate.Binding)
	if err != nil {
		return dag.Run{}, err
	}
	client := r.Client
	if plan.RuntimeClient != "" {
		client = plan.RuntimeClient
	}
	if client == "" {
		client = "codex-cli"
	}
	configuredClient := client
	if len(job.Launch.ModelRouting) > 0 && string(job.Launch.ModelRouting) != "null" {
		if r.Routing == nil {
			return dag.Run{}, errors.New("canonical model/client routing binding unavailable")
		}
		client, err = r.Routing.Client(ctx, client, job)
		if err != nil {
			return dag.Run{}, err
		}
	}
	namespace := text16.TrimSpace(job.Launch.Agent)
	port := r.Compression
	if port == nil {
		port = hooks.Native{Level: "L2", AgentID: namespace, CWD: r.Root}
	}
	executionContext := j.Value{}
	if len(plan.ExecutionContext) > 0 {
		executionContext, err = j.Parse(plan.ExecutionContext)
		if err != nil {
			return dag.Run{}, err
		}
	}
	session := text16.TrimSpace(job.ID)
	if session == "" {
		session = "subagent-turn"
	}
	pre, err := r.hook(ctx, port, client, session, "pre_send", state.RedactText(prompts.System+"\n\n"+prompts.User, executionContext))
	if err != nil {
		return dag.Run{}, err
	}
	if pre.HasRefs {
		prompts.User = "<AIOS_PRE_SEND_COMPRESSION>\nThe transport layer recorded a compact packet for this turn. The executable task instructions remain below; do not replace them with the packet summary.\nIf you need the raw packet evidence, use the ref recall commands from this packet:\n" + string(pre.JSON) + "\n</AIOS_PRE_SEND_COMPRESSION>\n\n" + prompts.User
	}
	invocation, err := r.Profiles.Invocation(ctx, client, prompts, job)
	if err != nil {
		return dag.Run{}, err
	}
	if resources, ok := r.Profiles.(ProfileResources); ok {
		defer func() { err = errors.Join(err, resources.ReleaseInvocation(invocation)) }()
	}
	invocation.Caller.Env = injectAgent(invocation.Caller.Env, namespace)
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	now := r.Now
	if now == nil {
		now = time.Now
	}
	start := now()
	result, invokeErr := r.Execution.Invoke(callCtx, invocation)
	elapsed := now().Sub(start).Milliseconds()
	if result.Capture == nil {
		return dag.Run{}, errors.Join(invokeErr, errors.New("actual phase invocation capture unavailable"))
	}
	proof := result.Capture.Proof
	clean := proof.State == "exited-clean" || proof.State == "cancelled-clean" || proof.State == "timed-out-clean"
	if !clean || proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.ReadersJoined || !proof.InputJoined {
		return dag.Run{}, errors.Join(invokeErr, proof.CleanupError, errors.New("actual phase invocation resources not joined"))
	}
	if err = result.Capture.Close(); err != nil {
		return dag.Run{}, errors.Join(invokeErr, err)
	}
	raw := text16.TrimSpace(result.ProtocolOutput + "\n" + result.Diagnostics)
	output := raw
	if structured := text16.TrimSpace(string(result.Structured)); structured != "" {
		output = structured
	}
	// Source prefers nonempty Codex last-message; missing/empty files keep the
	// exact stdout/stderr fallback. Resource release belongs to its profile.
	if invocation.Profile != nil && invocation.Profile.CodexOutput.LastMessagePath != "" {
		if raw, readErr := os.ReadFile(invocation.Profile.CodexOutput.LastMessagePath); readErr == nil {
			if last := text16.TrimSpace(string(raw)); last != "" {
				output = last
			}
		}
	}
	output = state.RedactText(output, executionContext)
	raw = state.RedactText(raw, executionContext)
	postText := output
	if postText == "" {
		postText = raw
	}
	post, err := r.hook(context.WithoutCancel(ctx), port, client, session, "post_receive", postText)
	if err != nil {
		return dag.Run{}, err
	}
	rawJSON := ExtractJSON(output)
	if rawJSON != nil {
		redacted := state.RedactValue(*rawJSON, executionContext)
		rawJSON = &redacted
	}
	base.ExecutionClient = client
	base.Client = configuredClient
	base.ExitCode = result.ExitCode
	base.ElapsedMS = elapsed
	base.RawCommandOutput = raw
	base.OutputText = output
	base.RawJSON = rawJSON
	if invokeErr != nil {
		base.Error = invokeErr.Error()
		if errors.Is(invokeErr, context.DeadlineExceeded) {
			base.Error = "timed out"
		}
		if base.ExitCode == 0 {
			base.ExitCode = 1
		}
	}
	if post.HasRefs {
		compact := string(post.JSON)
		base.CompactOutputText = &compact
		base.CompactRawCommandOutput = &compact
	}
	run := Finalize(base)
	if r.Effects != nil {
		_ = r.Effects.Record(ctx, plan, job, run)
	}
	return run, nil
}
