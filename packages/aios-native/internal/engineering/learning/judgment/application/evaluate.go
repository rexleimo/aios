// Package application is Learning's inward Judgment application. Configuration,
// vendor calls and policy stay here; consumers narrow Result to their own DTO.
package application

import (
	"context"
	"encoding/json"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider"
)

type Result struct{ Decision, Gate, Reason string }

// Input retains the existing explicit owner-level Ask contract. Normal consumers
// use New, which resolves validated on-disk configuration for every evaluation.
type Input struct {
	Ask           d.AskInput
	Risk, OnError string
}

func Evaluate(ctx context.Context, in Input, raw json.RawMessage, output string) (Result, error) {
	command := c.Value{}
	value, err := EvaluateGate(ctx, GateInput{Ask: in.Ask, Risk: in.Risk, OnError: in.OnError,
		LoadCommand: func() (c.Value, error) {
			if len(raw) == 0 {
				command = c.V(nil)
				return command, nil
			}
			var err error
			command, err = c.Parse(raw)
			return command, err
		},
		ParseEnvelope: func() (c.Value, error) {
			return provider.Skill(output, optionalText(command.Get("activationId")), optionalText(command.Get("capabilityId")))
		},
	})
	if err != nil {
		return Result{}, err
	}
	return Result{Decision: value.Get("decision").JSString(), Gate: value.Get("gate").JSString(), Reason: value.Get("reason").JSString()}, nil
}

func optionalText(value c.Value) string {
	if value.Nullish() {
		return ""
	}
	return value.JSString()
}
