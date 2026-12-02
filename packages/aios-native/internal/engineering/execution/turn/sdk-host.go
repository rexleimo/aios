package turn

import (
	"fmt"
	"strings"
)

var sdkTeamProviders = []string{"auto", "codex", "claude", "gemini", "opencode", "grok", "zcode", "pi", "qoder"}

type languageNeed struct{ slot string }

func (n languageNeed) Error() string { return n.slot }

type languageInput struct {
	values []any
	at     int
}

func (in *languageInput) text(slot string) (string, error) {
	if in.at == len(in.values) {
		return "", languageNeed{slot}
	}
	v := in.values[in.at]
	in.at++
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("invalid ctx-agent-sdk language value for %s", slot)
	}
	return s, nil
}
func (in *languageInput) boolean(slot string) (bool, error) {
	if in.at == len(in.values) {
		return false, languageNeed{slot}
	}
	v := in.values[in.at]
	in.at++
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("invalid ctx-agent-sdk language value for %s", slot)
	}
	return b, nil
}

// Pure, bounded transcript. Host never sends functions or original object graphs.
// Go selects every next language effect and owns routing and classification.
func sdkLanguage(op string, params map[string]any, language any) ([]byte, error) {
	langObj, ok := language.(map[string]any)
	if len(params) != 0 || !ok || len(langObj) != 1 {
		return nil, fmt.Errorf("invalid ctx-agent-sdk language transcript")
	}
	rawValues, hasValues := langObj["values"]
	values, ok := rawValues.([]any)
	if !hasValues || !ok || len(values) > 7 {
		return nil, fmt.Errorf("invalid ctx-agent-sdk language transcript")
	}
	in := languageInput{values: values}
	value, reference, present, err := languageResult(op, &in)
	out := map[string]any{"schemaVersion": 1, "present": present}
	if need, ok := err.(languageNeed); ok {
		out["present"] = false
		out["language"] = map[string]any{"request": need.slot}
	} else if err != nil {
		return nil, err
	} else if in.at != len(in.values) {
		return nil, fmt.Errorf("unused ctx-agent-sdk language values")
	} else if reference {
		out["language"] = map[string]any{"return": "prompt"}
	} else if present {
		out["value"] = value
	}
	return marshalSDK(out)
}

func languageResult(op string, in *languageInput) (any, bool, bool, error) {
	finish := func(v any, e error) (any, bool, bool, error) { return v, false, true, e }
	switch op {
	case "attachTurnRecall":
		recall, e := in.text("recall-string")
		if e != nil {
			return finish(nil, e)
		}
		if trimSpace(recall) == "" {
			return nil, true, true, nil
		}
		single, e := in.boolean("route-is-single")
		if e != nil {
			return finish(nil, e)
		}
		if !single {
			return nil, true, true, nil
		}
		prompt, e := in.text("prompt-template")
		if e != nil {
			return finish(nil, e)
		}
		return finish(AttachRecall(prompt, recall, "single"), nil)
	case "classifyOneShotFailure":
		truthy, e := in.boolean("detail-truthy")
		if e != nil {
			return finish(nil, e)
		}
		if !truthy {
			return nil, false, false, nil
		}
		first, e := in.text("detail-first")
		if e != nil {
			return finish(nil, e)
		}
		first = strings.ToLower(first)
		if category := failureFirst(first); category != "" {
			return finish(category, nil)
		}
		channel, e := in.text("detail-channel")
		if e != nil {
			return finish(nil, e)
		}
		return finish(failureRest(first, strings.ToLower(channel)), nil)
	case "resolveTaskRouteDecision":
		prompt, e := in.text("route-prompt")
		if e != nil {
			return finish(nil, e)
		}
		mode, e := in.text("route-mode")
		if e != nil {
			return finish(nil, e)
		}
		route, e := ResolveRoute(prompt, mode)
		if e != nil {
			return finish(nil, e)
		}
		return finish(route, nil)
	case "resolveRoutedSubagentClient":
		for _, slot := range []string{"env-route", "env-subagent", "agent-string"} {
			candidate, e := in.text(slot)
			if e != nil {
				return finish(nil, e)
			}
			candidate = strings.ToLower(trimSpace(candidate))
			if Member(candidate, RuntimeIDs) {
				return finish(candidate, nil)
			}
		}
		auto, e := in.boolean("provider-is-auto")
		if e != nil {
			return finish(nil, e)
		}
		if auto {
			agent, e := in.text("agent-again")
			if e != nil {
				return finish(nil, e)
			}
			agent = strings.ToLower(trimSpace(agent))
			for _, provider := range sdkTeamProviders[1:] {
				if Subagent("", provider, nil) == agent {
					return finish(agent, nil)
				}
			}
			return finish("codex-cli", nil)
		}
		provider, e := in.text("provider-string")
		if e != nil {
			return finish(nil, e)
		}
		provider = strings.ToLower(trimSpace(provider))
		if !Member(provider, sdkTeamProviders) {
			return finish(nil, fmt.Errorf("--team-provider must be one of: %s", strings.Join(sdkTeamProviders, ", ")))
		}
		return finish(Subagent("", provider, nil), nil)
	}
	return finish(nil, fmt.Errorf("unsupported ctx-agent-sdk operation"))
}
