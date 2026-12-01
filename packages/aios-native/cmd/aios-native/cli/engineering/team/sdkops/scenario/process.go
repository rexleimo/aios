package scenario

import (
	"context"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/harness/transports"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"time"
)

func (b Bindings) invoke(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (any, error) {
	if b.Application.Execution == nil {
		return nil, errors.New("canonical Execution invocation port unavailable")
	}
	if len(fixture.Invocations) == 0 {
		return nil, errors.New("finite canonical invocation fixture is absent")
	}
	results := make([]map[string]any, 0, len(fixture.Invocations))
	caller := fixture.Invocations[0].Caller
	dependencies, owner := (adapters.Factory{Routes: b.Application.Routes}).Dependencies(setup.Workspace, caller, io.Discard, io.Discard, b.Application.Workflow)
	defer owner.Close()
	dependencies.Process = &observedProcess{Process: dependencies.Process, Request: request, Setup: setup}
	executor, err := execution.New(dependencies)
	if err != nil {
		return nil, err
	}
	for _, input := range fixture.Invocations {
		if input.Profile == nil {
			input.Profile, err = adapters.TeamProfile(ctx, input.Client, input.Caller.Env)
			if err != nil {
				return nil, err
			}
		}
		_, supported, planErr := clients.PlanInvocation(input, 2)
		input.Profile.CodexOutput = fixture.CodexOutput
		input.Profile.TimeoutMS = fixture.InvocationTimeoutMS
		if planErr != nil {
			return nil, planErr
		}
		result, workErr := executor.Invoke(ctx, input)
		row := map[string]any{"client": input.Client, "output": result.Output, "protocolOutput": result.ProtocolOutput, "diagnostics": result.Diagnostics, "exitCode": result.ExitCode, "structured": result.Structured, "executedArgs": result.ExecutedArgs, "attempts": result.Attempts, "startFailure": result.StartFailure}
		row["strategySupported"] = supported
		if result.Capture != nil {
			proof := result.Capture.Proof
			closeErr := result.Capture.Close()
			row["termination"] = proof
			if closeErr != nil {
				return nil, errors.Join(workErr, closeErr)
			}
			if !proof.ReadersJoined || !proof.InputJoined || !proof.OwnedTreeGone || proof.CleanupError != nil {
				return nil, errors.Join(workErr, proof.CleanupError, errors.New("canonical invocation has no complete cleanup barrier"))
			}
		} else if result.StartFailure == nil && supported {
			return nil, errors.Join(workErr, errors.New("canonical invocation capture unavailable"))
		}
		if workErr != nil {
			row["error"] = workErr.Error()
		}
		results = append(results, row)
	}
	value := map[string]any{"invocations": results}
	if fixture.CaptureProbe != nil {
		probe, workErr := dependencies.Process.Capture(ctx, *fixture.CaptureProbe)
		if probe.Capture == nil {
			return nil, errors.Join(workErr, errors.New("actual buffer probe capture required"))
		}
		if closeErr := probe.Capture.Close(); closeErr != nil {
			return nil, errors.Join(workErr, closeErr)
		}
		value["bufferProbe"] = map[string]any{"exitCode": probe.ExitCode, "protocolOutput": probe.ProtocolOutput, "termination": probe.Capture.Proof}
		if workErr != nil {
			value["bufferProbeError"] = workErr.Error()
		}
	}
	if len(results) == 1 {
		for key, item := range results[0] {
			value[key] = item
		}
	}
	return value, nil
}

// The wrapper changes no invocation policy. Every original capture is read by
// the independent host before Runner or Team can release its owned files.
type observedProcess struct {
	Process clients.ProcessPort
	Request Request
	Setup   Setup
}

func (p *observedProcess) Capture(ctx context.Context, input clients.Invocation) (clients.Result, error) {
	result, workErr := p.Process.Capture(ctx, input)
	if result.Capture == nil {
		return result, workErr
	}
	readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := observerCall(readCtx, p.Setup, "/capture", map[string]any{"scenarioId": p.Request.ScenarioID, "op": p.Request.Op, "directory": result.Capture.Directory, "nonce": result.Capture.Nonce, "command": input.Command, "args": input.Args})
	return result, errors.Join(workErr, err)
}

func runPi(ctx context.Context, request Request, fixture PreparedCase, setup Setup) (out any, err error) {
	if fixture.PiInvocation.Command == "" {
		return nil, errors.New("finite canonical Pi invocation fixture is absent")
	}
	session := transports.NewPi(transports.PiOptions{})
	if err = session.StartInvocation(ctx, fixture.PiInvocation); err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, session.Dispose()) }()
	replies := make([]map[string]any, 0, len(fixture.PiMessages))
	for _, message := range fixture.PiMessages {
		reply, sendErr := piMethod(ctx, session, message)
		if sendErr != nil {
			return nil, sendErr
		}
		replies = append(replies, reply)
	}
	var pending chan error
	if fixture.PiPending != nil {
		pending = make(chan error, 1)
		go func() { _, sendErr := session.Send(ctx, fixture.PiPending); pending <- sendErr }()
	}
	if err = observerCall(ctx, setup, "/protocol", map[string]any{"scenarioId": request.ScenarioID, "op": request.Op}); err != nil {
		return nil, err
	}
	if err = session.Close(); err != nil {
		return nil, err
	}
	var pendingError string
	if pending != nil {
		select {
		case workErr := <-pending:
			if workErr != nil {
				pendingError = workErr.Error()
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	status := session.TransportStatus()
	if err = observerCall(ctx, setup, "/capture", map[string]any{"scenarioId": request.ScenarioID, "op": request.Op, "directory": status.Directory, "nonce": status.Nonce, "command": fixture.PiInvocation.Command, "args": fixture.PiInvocation.Args}); err != nil {
		return nil, err
	}
	proof := session.Termination()
	if !proof.ReadersJoined || !proof.InputJoined || !proof.OwnedTreeGone || proof.CleanupError != nil {
		return nil, errors.Join(proof.CleanupError, errors.New("actual Pi termination has incomplete joins"))
	}
	return struct {
		Replies      []map[string]any    `json:"replies"`
		Termination  process.Termination `json:"termination"`
		PendingError string              `json:"pendingError,omitempty"`
	}{replies, proof, pendingError}, nil
}

func piMethod(ctx context.Context, session *transports.PiSession, message map[string]any) (transports.Record, error) {
	text, _ := message["message"].(string)
	switch message["type"] {
	case "prompt":
		return session.Prompt(ctx, text, message)
	case "steer":
		return session.Steer(ctx, text)
	case "follow_up":
		return session.FollowUp(ctx, text)
	case "abort":
		return session.Abort(ctx)
	case "get_state":
		return session.GetState(ctx)
	case "get_messages":
		return session.GetMessages(ctx)
	case "get_session_stats":
		return session.GetSessionStats(ctx)
	case "get_last_assistant_text":
		return session.GetLastAssistantText(ctx)
	case "get_commands":
		return session.GetCommands(ctx)
	case "compact":
		instructions, _ := message["customInstructions"].(string)
		return session.Compact(ctx, instructions)
	case "set_model":
		provider, _ := message["provider"].(string)
		model, _ := message["modelId"].(string)
		return session.SetModel(ctx, provider, model)
	case "new_session":
		return session.NewSession(ctx)
	default:
		return nil, errors.New("unrecognized public Pi method fixture")
	}
}
