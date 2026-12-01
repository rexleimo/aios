package turn

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

var sdkTeamProviders = []string{"auto", "codex", "claude", "gemini", "opencode", "grok", "zcode", "pi", "qoder"}

type languageNeed struct{ slot string }

func (n languageNeed) Error() string { return n.slot }

type languageInput struct {
	values []j.Value
	at     int
}

func (in *languageInput) take(slot string, kind j.Kind) (j.Value, error) {
	if in.at == len(in.values) {
		return j.Value{}, languageNeed{slot}
	}
	v := in.values[in.at]
	in.at++
	if v.Kind != kind {
		return j.Value{}, fmt.Errorf("invalid ctx-agent-sdk language value for %s", slot)
	}
	return v, nil
}
func (in *languageInput) text(slot string) (string, error) {
	v, e := in.take(slot, j.String)
	return v.Text, e
}
func (in *languageInput) boolean(slot string) (bool, error) {
	v, e := in.take(slot, j.Boolean)
	return v.Truthy(), e
}

// Pure, bounded transcript. Host never sends functions or original object graphs.
// Go selects every next language effect and owns routing and classification.
func sdkLanguage(op string, params, language j.Value) ([]byte, error) {
	if len(params.Members) != 0 || language.Kind != j.Object || len(language.Members) != 1 || language.Members[0].Key != "values" || language.Get("values").Kind != j.Array || len(language.Get("values").Items) > 7 {
		return nil, fmt.Errorf("invalid ctx-agent-sdk language transcript")
	}
	in := languageInput{values: language.Get("values").Items}
	value, reference, present, err := languageResult(op, &in)
	out := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("present", j.Bool(present)))
	if need, ok := err.(languageNeed); ok {
		out.Set("present", j.Bool(false))
		out.Set("language", j.Obj(j.Field("request", j.Str(need.slot))))
	} else if err != nil {
		return nil, err
	} else if in.at != len(in.values) {
		return nil, fmt.Errorf("unused ctx-agent-sdk language values")
	} else if reference {
		out.Set("language", j.Obj(j.Field("return", j.Str("prompt"))))
	} else if present {
		out.Set("value", value)
	}
	return j.Stringify(out, 0)
}

func languageResult(op string, in *languageInput) (j.Value, bool, bool, error) {
	finish := func(v j.Value, e error) (j.Value, bool, bool, error) { return v, false, true, e }
	switch op {
	case "attachTurnRecall":
		recall, e := in.text("recall-string")
		if e != nil {
			return finish(j.Value{}, e)
		}
		if text16.TrimSpace(recall) == "" {
			return j.Value{}, true, true, nil
		}
		single, e := in.boolean("route-is-single")
		if e != nil {
			return finish(j.Value{}, e)
		}
		if !single {
			return j.Value{}, true, true, nil
		}
		prompt, e := in.text("prompt-template")
		if e != nil {
			return finish(j.Value{}, e)
		}
		return finish(j.Str(AttachRecall(prompt, recall, "single")), nil)
	case "classifyOneShotFailure":
		truthy, e := in.boolean("detail-truthy")
		if e != nil {
			return finish(j.Value{}, e)
		}
		if !truthy {
			return j.Value{}, false, false, nil
		}
		first, e := in.text("detail-first")
		if e != nil {
			return finish(j.Value{}, e)
		}
		first = text16.RootLower(first)
		if category := failureFirst(first); category != "" {
			return finish(j.Str(category), nil)
		}
		channel, e := in.text("detail-channel")
		if e != nil {
			return finish(j.Value{}, e)
		}
		return finish(j.Str(failureRest(first, text16.RootLower(channel))), nil)
	case "resolveTaskRouteDecision":
		prompt, e := in.text("route-prompt")
		if e != nil {
			return finish(j.Value{}, e)
		}
		mode, e := in.text("route-mode")
		if e != nil {
			return finish(j.Value{}, e)
		}
		route, e := ResolveRoute(prompt, mode)
		if e != nil {
			return finish(j.Value{}, e)
		}
		signal := j.Value{Kind: j.Null}
		if route.Signal != nil {
			signal = j.Obj(j.Field("recommendedRoute", j.Str("single")))
		}
		return finish(j.Obj(j.Field("routeMode", j.Str(route.RouteMode)), j.Field("taskPrompt", j.Str(route.TaskPrompt)), j.Field("explicitTrigger", j.Bool(route.ExplicitTrigger)), j.Field("reason", j.Str(route.Reason)), j.Field("signal", signal)), nil)
	case "resolveRoutedSubagentClient":
		for _, slot := range []string{"env-route", "env-subagent", "agent-string"} {
			candidate, e := in.text(slot)
			if e != nil {
				return finish(j.Value{}, e)
			}
			candidate = text16.RootLower(text16.TrimSpace(candidate))
			if Member(candidate, RuntimeIDs) {
				return finish(j.Str(candidate), nil)
			}
		}
		auto, e := in.boolean("provider-is-auto")
		if e != nil {
			return finish(j.Value{}, e)
		}
		if auto {
			agent, e := in.text("agent-again")
			if e != nil {
				return finish(j.Value{}, e)
			}
			agent = text16.RootLower(text16.TrimSpace(agent))
			for _, provider := range sdkTeamProviders[1:] {
				if Subagent("", provider, nil) == agent {
					return finish(j.Str(agent), nil)
				}
			}
			return finish(j.Str("codex-cli"), nil)
		}
		provider, e := in.text("provider-string")
		if e != nil {
			return finish(j.Value{}, e)
		}
		provider = text16.RootLower(text16.TrimSpace(provider))
		if !Member(provider, sdkTeamProviders) {
			return finish(j.Value{}, fmt.Errorf("--team-provider must be one of: %s", strings.Join(sdkTeamProviders, ", ")))
		}
		return finish(j.Str(Subagent("", provider, nil)), nil)
	}
	return finish(j.Value{}, fmt.Errorf("unsupported ctx-agent-sdk operation"))
}
