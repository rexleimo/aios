package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/turn"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// RexPublic is the existing independent-product Go transport, not a host state machine.
type RexPublic interface {
	Call(context.Context, string, any) (json.RawMessage, error)
}
type Workflow struct {
	Rex              RexPublic
	Policy           func(context.Context, turn.WorkflowRequest) (turn.WorkflowView, error)
	AgentPreparation func(context.Context, json.RawMessage, string, string) (turn.PreparedAgent, error)
	AgentEvidence    func(context.Context, json.RawMessage, map[string]json.RawMessage) (json.RawMessage, error)
}

func (w Workflow) EvaluateApply(ctx context.Context, in turn.WorkflowRequest) (turn.WorkflowView, error) {
	if w.Policy == nil {
		return turn.WorkflowView{}, errors.New("native workflow policy owner unavailable")
	}
	return w.Policy(ctx, in)
}
func (w Workflow) PrepareAgent(ctx context.Context, command json.RawMessage, directive, user string) (turn.PreparedAgent, error) {
	if w.AgentPreparation == nil {
		return turn.PreparedAgent{}, errors.New("canonical Agent role/catalogue owner unavailable")
	}
	return w.AgentPreparation(ctx, command, directive, user)
}
func (w Workflow) Ingest(ctx context.Context, rawCommand json.RawMessage, output string, exit int) (turn.ProviderOutcome, error) {
	outcome := turn.ProviderOutcome{Required: true}
	if exit != 0 {
		outcome.Reason = "provider-exit-nonzero"
		return outcome, nil
	}
	if w.Rex == nil {
		return outcome, errors.New("independent Rex authority unavailable")
	}
	var command turn.Command
	if err := text16.Unmarshal(rawCommand, &command); err != nil {
		return outcome, err
	}
	// Read the authoritative public state, never private .rex-harness/.aios paths.
	stored, err := w.Rex.Call(ctx, "workflow.find", map[string]any{"activationId": command.ActivationID})
	if err != nil {
		return outcome, err
	}
	var found map[string]json.RawMessage
	if text16.Unmarshal(stored, &found) != nil || len(found) == 0 {
		return outcome, errors.New("Provider command does not match stored activation command")
	}
	current := found["command"]
	if current == nil {
		var workflow map[string]json.RawMessage
		_ = text16.Unmarshal(found["workflow"], &workflow)
		current = workflow["command"]
	}
	var expected, actual any
	_ = text16.Unmarshal(current, &expected)
	_ = text16.Unmarshal(rawCommand, &actual)
	if current == nil || !reflect.DeepEqual(expected, actual) {
		return outcome, errors.New("Provider command does not match stored activation command")
	}
	var envelope map[string]json.RawMessage
	if command.Provider.Kind == "agent" {
		handoff, parseErr := turn.ParseAgent(output, command)
		if parseErr != nil {
			return outcome, parseErr
		}
		if string(handoff["status"]) != "\"pass\"" {
			outcome.Reason = "agent-handoff-not-pass"
			return outcome, nil
		}
		if w.AgentEvidence == nil {
			return outcome, errors.New("canonical Agent artifact owner unavailable")
		}
		evidence, recordErr := w.AgentEvidence(ctx, rawCommand, handoff)
		if recordErr != nil {
			return outcome, recordErr
		}
		envelope = map[string]json.RawMessage{"evidence": evidence}
	} else {
		envelope, err = turn.ParseSkill(output, command)
		if err != nil {
			return outcome, err
		}
		if envelope == nil {
			outcome.Reason = "missing-envelope"
			return outcome, nil
		}
	}
	for key, kind := range map[string]string{"requirementsDecision": "requirements", "testabilityDecision": "testability", "wayfinderArtifact": "wayfinder", "planningArtifact": "planning"} {
		if value := envelope[key]; value != nil {
			normalized, err := w.Rex.Call(ctx, "artifact.normalize", map[string]any{"artifactType": kind, "artifact": value})
			if err != nil {
				return outcome, err
			}
			envelope[key] = normalized
		}
	}
	if _, err = w.Rex.Call(ctx, "evidence.validate", map[string]any{"command": rawCommand, "evidence": envelope["evidence"]}); err != nil {
		return outcome, err
	}
	params := map[string]any{"activationId": command.ActivationID, "commandToken": command.ExecutionToken, "evidence": envelope["evidence"]}
	for _, key := range []string{"testabilityDecision", "requirementsDecision"} {
		if value := envelope[key]; value != nil {
			params[key] = value
		}
	}
	result, err := w.Rex.Call(ctx, "workflow.submit", params)
	if err != nil {
		return outcome, err
	}
	outcome.Ingested = true
	outcome.Result = result
	return outcome, nil
}
