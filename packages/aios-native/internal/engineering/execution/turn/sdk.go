package turn

import (
	"fmt"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// SDK is a closed pure value adapter. It cannot name a function, path or executable.
func SDK(raw []byte) ([]byte, error) {
	in, err := j.Parse(raw)
	if err != nil {
		return nil, err
	}
	if in.Kind != j.Object || in.Get("schemaVersion").Kind != j.Number || in.Get("schemaVersion").Num != 1 {
		return nil, fmt.Errorf("unsupported ctx-agent-sdk schemaVersion")
	}
	for _, field := range in.Members {
		if !Member(field.Key, []string{"schemaVersion", "op", "params", "language"}) {
			return nil, fmt.Errorf("unknown ctx-agent-sdk field: %s", field.Key)
		}
	}
	p := in.Get("params")
	if p.Kind == j.Undefined {
		p = j.Obj()
	}
	if p.Kind != j.Object {
		return nil, fmt.Errorf("ctx-agent-sdk params must be an object")
	}
	allowed := map[string][]string{"attachTurnRecall": {"prompt", "recall", "routeMode"}, "classifyOneShotFailure": {"detail"}, "resolveTaskRouteDecision": {"prompt", "routeMode"}, "resolveRoutedSubagentClient": {"agent", "teamProvider", "env"}}
	op := in.Get("op").JSString()
	fields, known := allowed[op]
	if !known {
		return nil, fmt.Errorf("unsupported ctx-agent-sdk operation")
	}
	if language := in.Get("language"); language.Kind != j.Undefined {
		return sdkLanguage(op, p, language)
	}
	for _, field := range p.Members {
		if !Member(field.Key, fields) {
			return nil, fmt.Errorf("unknown ctx-agent-sdk parameter: %s", field.Key)
		}
	}
	value := j.Value{}
	present := true
	str := func(key, defaultValue string) string {
		v := p.Get(key)
		if v.Kind == j.Undefined {
			return defaultValue
		}
		if !v.Truthy() {
			return ""
		}
		return v.JSString()
	}
	switch in.Get("op").JSString() {
	case "attachTurnRecall":
		prompt := p.Get("prompt")
		if prompt.Kind == j.Undefined {
			prompt = j.Str("")
		}
		route := p.Get("routeMode")
		if route.Kind == j.Undefined {
			route = j.Str("single")
		}
		value = prompt
		if err := p.Get("recall").CheckCoercion(); err != nil {
			return nil, err
		}
		if recall := str("recall", ""); text16.TrimSpace(recall) != "" && route.Kind == j.String && route.Text == "single" {
			if err := prompt.CheckCoercion(); err != nil {
				return nil, err
			}
			value = j.Str(AttachRecall(prompt.JSString(), recall, "single"))
		}
	case "classifyOneShotFailure":
		if err := p.Get("detail").CheckCoercion(); err != nil {
			return nil, err
		}
		category := Failure(str("detail", ""))
		if category == "" {
			present = false
		} else {
			value = j.Str(category)
		}
	case "resolveTaskRouteDecision":
		for _, key := range []string{"prompt", "routeMode"} {
			if err := p.Get(key).CheckCoercion(); err != nil {
				return nil, err
			}
		}
		route, err := ResolveRoute(str("prompt", ""), str("routeMode", "auto"))
		if err != nil {
			return nil, err
		}
		signal := j.Value{Kind: j.Null}
		if route.Signal != nil {
			signal = j.Obj(j.Field("recommendedRoute", j.Str("single")))
		}
		value = j.Obj(j.Field("routeMode", j.Str(route.RouteMode)), j.Field("taskPrompt", j.Str(route.TaskPrompt)), j.Field("explicitTrigger", j.Bool(route.ExplicitTrigger)), j.Field("reason", j.Str(route.Reason)), j.Field("signal", signal))
	case "resolveRoutedSubagentClient":
		env := map[string]string{}
		for _, key := range []string{"CTXDB_ROUTE_SUBAGENT_CLIENT", "AIOS_SUBAGENT_CLIENT"} {
			v := p.Get("env").Get(key)
			if err := v.CheckCoercion(); err != nil {
				return nil, err
			}
			if v.Truthy() {
				env[key] = v.JSString()
			}
		}
		if !Member(strings.ToLower(text16.TrimSpace(env["CTXDB_ROUTE_SUBAGENT_CLIENT"])), RuntimeIDs) && !Member(strings.ToLower(text16.TrimSpace(env["AIOS_SUBAGENT_CLIENT"])), RuntimeIDs) {
			if err := p.Get("agent").CheckCoercion(); err != nil {
				return nil, err
			}
		}
		provider := text16.RootLower(text16.TrimSpace(str("teamProvider", "auto")))
		if provider == "" {
			provider = "auto"
		}
		agent := str("agent", "codex-cli")
		if !Member(strings.ToLower(text16.TrimSpace(env["CTXDB_ROUTE_SUBAGENT_CLIENT"])), RuntimeIDs) && !Member(strings.ToLower(text16.TrimSpace(env["AIOS_SUBAGENT_CLIENT"])), RuntimeIDs) && !Member(strings.ToLower(text16.TrimSpace(agent)), RuntimeIDs) && !Member(provider, sdkTeamProviders) {
			return nil, fmt.Errorf("--team-provider must be one of: %s", strings.Join(sdkTeamProviders, ", "))
		}
		value = j.Str(Subagent(agent, provider, env))
	default:
		return nil, fmt.Errorf("unsupported ctx-agent-sdk operation")
	}
	out := j.Obj(j.Field("schemaVersion", j.Num(1)), j.Field("present", j.Bool(present)))
	if present {
		out.Set("value", value)
	}
	return j.Stringify(out, 0)
}
