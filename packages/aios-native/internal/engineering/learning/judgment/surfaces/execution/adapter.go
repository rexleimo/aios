// Package execution binds Learning's real gate to Execution's frozen DTO port.
// It uses Workflow's admitted provider codec and never submits evidence.
package execution

import (
	"context"
	"encoding/json"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment/application"
)

type Gate struct {
	Ask           d.AskInput
	Risk, OnError string
}

var _ turn.JudgmentPort = Gate{}

func (g Gate) Evaluate(ctx context.Context, raw json.RawMessage, output string) (turn.JudgmentResult, error) {
	value, err := application.Evaluate(ctx, application.Input{Ask: g.Ask, Risk: g.Risk, OnError: g.OnError}, raw, output)
	if err != nil {
		return turn.JudgmentResult{}, err
	}
	return turn.JudgmentResult{Decision: value.Decision, Gate: value.Gate, Reason: value.Reason}, nil
}
