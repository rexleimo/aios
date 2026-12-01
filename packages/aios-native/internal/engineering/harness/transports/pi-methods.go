package transports

import (
	"context"
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"time"
)

func (s *PiSession) Prompt(ctx context.Context, message string, options Record) (Record, error) {
	r := Record{"type": "prompt", "message": message}
	for k, v := range options {
		if k == "streamingBehavior" || k == "images" {
			raw, err := text16.Marshal(v)
			if err != nil {
				return nil, err
			}
			value, err := j.Parse(raw)
			if err != nil {
				return nil, err
			}
			if value.Truthy() {
				r[k] = v
			}
		}
	}
	return s.Send(ctx, r)
}
func (s *PiSession) Steer(ctx context.Context, message string) (Record, error) {
	return s.Send(ctx, Record{"type": "steer", "message": message})
}
func (s *PiSession) FollowUp(ctx context.Context, message string) (Record, error) {
	return s.Send(ctx, Record{"type": "follow_up", "message": message})
}
func (s *PiSession) Abort(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "abort"})
}
func (s *PiSession) GetState(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "get_state"})
}
func (s *PiSession) GetMessages(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "get_messages"})
}
func (s *PiSession) GetSessionStats(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "get_session_stats"})
}
func (s *PiSession) GetLastAssistantText(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "get_last_assistant_text"})
}
func (s *PiSession) GetCommands(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "get_commands"})
}
func (s *PiSession) Compact(ctx context.Context, instructions string) (Record, error) {
	r := Record{"type": "compact"}
	if instructions != "" {
		r["customInstructions"] = instructions
	}
	return s.Send(ctx, r)
}
func (s *PiSession) SetModel(ctx context.Context, provider, model string) (Record, error) {
	return s.Send(ctx, Record{"type": "set_model", "provider": provider, "modelId": model})
}
func (s *PiSession) NewSession(ctx context.Context) (Record, error) {
	return s.Send(ctx, Record{"type": "new_session"})
}

type PromptFlow struct {
	Accepted Record
	Text     any
	Response Record
}

func (s *PiSession) RunPromptFlow(ctx context.Context, message string, options Record, timeout time.Duration) (PromptFlow, error) {
	accepted, err := s.Prompt(ctx, message, options)
	if err != nil {
		return PromptFlow{}, err
	}
	if accepted["success"] != true {
		reason := accepted["error"]
		if reason == nil {
			reason = "unknown"
		}
		return PromptFlow{}, fmt.Errorf("pi RPC prompt rejected: %v", reason)
	}
	// Do not latch earlier events: source installs this waiter after acceptance.
	if err = s.WaitSettled(ctx, timeout); err != nil {
		return PromptFlow{}, err
	}
	last, err := s.GetLastAssistantText(ctx)
	if err != nil {
		return PromptFlow{}, err
	}
	var text any
	if data, ok := last["data"].(map[string]any); ok {
		text = data["text"]
	}
	return PromptFlow{accepted, text, last}, nil
}
