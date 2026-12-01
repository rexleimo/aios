package execution

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment/application"
)

type ApplicationGate struct{ application *application.Application }

var _ turn.JudgmentPort = ApplicationGate{}

func New(options application.Options) ApplicationGate {
	return ApplicationGate{application: application.New(options)}
}

func Bind(owner *application.Application) (ApplicationGate, error) {
	if owner == nil {
		return ApplicationGate{}, fmt.Errorf("Learning Judgment application is required")
	}
	return ApplicationGate{application: owner}, nil
}

func (g ApplicationGate) Evaluate(ctx context.Context, raw json.RawMessage, output string) (turn.JudgmentResult, error) {
	if g.application == nil {
		return turn.JudgmentResult{}, fmt.Errorf("Learning Judgment application is required")
	}
	value, err := g.application.Evaluate(ctx, raw, output)
	if err != nil {
		return turn.JudgmentResult{}, err
	}
	return turn.JudgmentResult{Decision: value.Decision, Gate: value.Gate, Reason: value.Reason}, nil
}
