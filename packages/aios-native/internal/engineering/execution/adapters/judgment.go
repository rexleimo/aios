package adapters

import (
	"context"
	"encoding/json"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Judgment is a narrowing host port; learning owns configuration and model transport.
type Judgment struct {
	Enabled bool
	OnError string
	Ask     func(context.Context, json.RawMessage, map[string]json.RawMessage) (bool, error)
}

func (j Judgment) Evaluate(ctx context.Context, raw json.RawMessage, output string) (turn.JudgmentResult, error) {
	if !j.Enabled {
		return turn.JudgmentResult{Decision: "advance", Gate: "disabled"}, nil
	}
	var command turn.Command
	if err := text16.Unmarshal(raw, &command); err != nil {
		return turn.JudgmentResult{Decision: "advance", Gate: "unavailable", Reason: err.Error()}, nil
	}
	envelope, err := turn.ParseSkill(output, command)
	if err != nil {
		return turn.JudgmentResult{Decision: "advance", Gate: "unavailable", Reason: err.Error()}, nil
	}
	if envelope == nil {
		return turn.JudgmentResult{Decision: "advance", Gate: "no-envelope"}, nil
	}
	if j.Ask == nil {
		decision := "hold"
		if j.OnError == "allow" {
			decision = "advance"
		}
		return turn.JudgmentResult{Decision: decision, Gate: "judgment-unavailable", Reason: "judgment transport unavailable"}, nil
	}
	allowed, err := j.Ask(ctx, raw, envelope)
	if err != nil {
		decision := "hold"
		if j.OnError == "allow" {
			decision = "advance"
		}
		return turn.JudgmentResult{Decision: decision, Gate: "judgment-unavailable", Reason: err.Error()}, nil
	}
	decision := "hold"
	if allowed {
		decision = "advance"
	}
	return turn.JudgmentResult{Decision: decision, Gate: "judgment"}, nil
}
