package groupchat

import (
	"context"
	"errors"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/dag"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
	"time"
)

// InvocationExecutionPort deliberately excludes Run: legacy groupchat invokes a
// process profile, so a managed Run here would duplicate inner compression.
type InvocationExecutionPort interface {
	Invoke(context.Context, execution.InvocationInput) (execution.InvocationResult, error)
}

var _ InvocationExecutionPort = (*execution.Executor)(nil)

type InvocationSpeaker struct {
	Execution   InvocationExecutionPort
	Compression turn.CompressionPort
	// Input is supplied by the Execution-owned profile resolver. This adapter
	// never constructs client flags, permissions, schema fallback or model args.
	Input         execution.InvocationInput
	System        SystemInput
	Items         []dag.WorkItem
	Delivered     string
	RedactText    func(string) string
	RedactHandoff func(dag.Handoff) dag.Handoff
	Now           func() time.Time
}

func (s InvocationSpeaker) compress(ctx context.Context, r Request, event, text string) (turn.CompressionResult, error) {
	return compressTurn(ctx, s.Compression, r, event, text)
}
func compressTurn(ctx context.Context, port turn.CompressionPort, r Request, event, text string) (turn.CompressionResult, error) {
	if port == nil {
		return turn.CompressionResult{}, errors.New("groupchat outer compression port required")
	}
	request := turn.CompressionRequest{Workspace: r.Root, Session: r.Session, Agent: "aios-groupchat", Event: event, Text: text}
	packet, err := port.Compress(ctx, request)
	if err != nil {
		if recordErr := port.RecordUncontrolled(ctx, request, err); recordErr != nil {
			return packet, recordErr
		}
		return packet, fmt.Errorf("required %s failed for aios-groupchat: %s", event, err)
	}
	return packet, nil
}
func (s InvocationSpeaker) Speak(ctx context.Context, r Request) (response Response, err error) {
	if s.Execution == nil || s.Compression == nil {
		return response, errors.New("groupchat invocation and outer compression ports are required")
	}
	now := s.Now
	if now == nil {
		now = time.Now
	}
	start := now()
	items := s.Items
	if r.Item != nil {
		items = []dag.WorkItem{*r.Item}
	}
	_, original := speakerPrompt(r, s.System, items, s.Delivered)
	observed := original
	if s.RedactText != nil {
		observed = s.RedactText(original)
	}
	if _, err = s.compress(ctx, r, "pre_send", observed); err != nil {
		return response, err
	}
	input := s.Input
	input.Prompt = original
	timeout := time.Duration(r.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result, invokeErr := s.Execution.Invoke(callCtx, input)
	if result.Capture == nil && invokeErr == nil && result.ExitCode == 0 {
		return response, errors.New("owned groupchat invocation proof unavailable")
	}
	if result.Capture != nil {
		// 中文注释：只消费共享 owner 的终态证明。空 capture、start-error 标签或
		// JSON 成功文本不能代替实际 join；缺少证明时保留 capture，不自动重放。
		proof := result.Capture.Proof
		cleanState := proof.State == "exited-clean" || proof.State == "cancelled-clean" || proof.State == "timed-out-clean"
		if !cleanState || proof.CleanupError != nil || !proof.OwnedTreeGone || !proof.InputJoined || !proof.ReadersJoined {
			return response, errors.Join(invokeErr, errors.New("owned groupchat invocation cleanup unproved"))
		}
		if closeErr := result.Capture.Close(); closeErr != nil {
			return response, errors.Join(invokeErr, closeErr)
		}
	}
	if invokeErr != nil {
		return response, invokeErr
	}
	streams := []string{}
	if result.ProtocolOutput != "" {
		streams = append(streams, result.ProtocolOutput)
	}
	if result.Diagnostics != "" {
		streams = append(streams, result.Diagnostics)
	}
	raw := text16.TrimSpace(strings.Join(streams, "\n"))
	if s.RedactText != nil {
		raw = s.RedactText(raw)
	}
	payload := extractHandoff(raw)
	var handoff dag.Handoff
	if payload != nil {
		handoff = dag.NormalizeHandoff(*payload)
		if s.RedactHandoff != nil {
			handoff = s.RedactHandoff(handoff)
		}
	} else {
		status := "completed"
		recommendation := "Task completed"
		if result.ExitCode != 0 {
			status = "blocked"
			recommendation = "Re-plan needed"
		}
		task := "GroupChat task"
		if r.Item != nil && r.Item.Title != "" {
			task = r.Item.Title
		}
		units := text16.Units(raw)
		if len(units) > 500 {
			units = units[:500]
		}
		handoff = dag.EmptyHandoff(status, r.Role, "planner", task, text16.FromUnits(units))
		handoff.Recommendations = []string{recommendation}
	}
	response = Response{ExitCode: result.ExitCode, Handoff: &handoff, Raw: raw, Elapsed: now().Sub(start).Milliseconds()}
	if raw != "" {
		packet, hookErr := s.compress(ctx, r, "post_receive", raw)
		if hookErr != nil {
			return Response{}, hookErr
		}
		if packet.HasRefs {
			response.Raw = string(packet.JSON)
		}
	}
	return response, nil
}
