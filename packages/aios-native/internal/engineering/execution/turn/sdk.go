package turn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// SDK is a closed pure value adapter. It cannot name a function, path or executable.
func SDK(raw []byte) ([]byte, error) {
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, err
	}
	in, ok := decoded.(map[string]any)
	if !ok || in == nil {
		return nil, fmt.Errorf("unsupported ctx-agent-sdk schemaVersion")
	}
	if sv, ok := in["schemaVersion"].(float64); !ok || sv != 1 {
		return nil, fmt.Errorf("unsupported ctx-agent-sdk schemaVersion")
	}
	for key := range in {
		if !Member(key, []string{"schemaVersion", "op", "params", "language"}) {
			return nil, fmt.Errorf("unknown ctx-agent-sdk field: %s", key)
		}
	}
	p := map[string]any{}
	if rawParams, has := in["params"]; has {
		obj, ok := rawParams.(map[string]any)
		if !ok || obj == nil {
			return nil, fmt.Errorf("ctx-agent-sdk params must be an object")
		}
		p = obj
	}
	allowed := map[string][]string{"attachTurnRecall": {"prompt", "recall", "routeMode"}, "classifyOneShotFailure": {"detail"}, "resolveTaskRouteDecision": {"prompt", "routeMode"}, "resolveRoutedSubagentClient": {"agent", "teamProvider", "env"}}
	op, _ := in["op"].(string)
	fields, known := allowed[op]
	if !known {
		return nil, fmt.Errorf("unsupported ctx-agent-sdk operation")
	}
	if language, has := in["language"]; has {
		return sdkLanguage(op, p, language)
	}
	for key := range p {
		if !Member(key, fields) {
			return nil, fmt.Errorf("unknown ctx-agent-sdk parameter: %s", key)
		}
	}
	var value any
	present := true
	str := func(key, defaultValue string) (string, error) {
		v, has := p[key]
		if !has {
			return defaultValue, nil
		}
		if err := checkCoercion(v); err != nil {
			return "", err
		}
		if !isTruthy(v) {
			return "", nil
		}
		return toJSString(v)
	}
	switch op {
	case "attachTurnRecall":
		prompt, hasPrompt := p["prompt"]
		if !hasPrompt {
			prompt = ""
		}
		route, hasRoute := p["routeMode"]
		if !hasRoute {
			route = "single"
		}
		value = prompt
		recallVal, _ := p["recall"]
		if err := checkCoercion(recallVal); err != nil {
			return nil, err
		}
		recall, err := str("recall", "")
		if err != nil {
			return nil, err
		}
		routeStr, isRouteStr := route.(string)
		if trimSpace(recall) != "" && isRouteStr && routeStr == "single" {
			promptText, err := toJSString(prompt)
			if err != nil {
				return nil, err
			}
			value = AttachRecall(promptText, recall, "single")
		}
	case "classifyOneShotFailure":
		detail, err := str("detail", "")
		if err != nil {
			return nil, err
		}
		category := Failure(detail)
		if category == "" {
			present = false
		} else {
			value = category
		}
	case "resolveTaskRouteDecision":
		promptText, err := str("prompt", "")
		if err != nil {
			return nil, err
		}
		routeMode, err := str("routeMode", "auto")
		if err != nil {
			return nil, err
		}
		route, err := ResolveRoute(promptText, routeMode)
		if err != nil {
			return nil, err
		}
		value = route
	case "resolveRoutedSubagentClient":
		env := map[string]string{}
		if envObj, ok := p["env"].(map[string]any); ok {
			for _, key := range []string{"CTXDB_ROUTE_SUBAGENT_CLIENT", "AIOS_SUBAGENT_CLIENT"} {
				v, has := envObj[key]
				if !has {
					continue
				}
				if err := checkCoercion(v); err != nil {
					return nil, err
				}
				if isTruthy(v) {
					s, err := toJSString(v)
					if err != nil {
						return nil, err
					}
					env[key] = s
				}
			}
		}
		envKnown := Member(strings.ToLower(trimSpace(env["CTXDB_ROUTE_SUBAGENT_CLIENT"])), RuntimeIDs) || Member(strings.ToLower(trimSpace(env["AIOS_SUBAGENT_CLIENT"])), RuntimeIDs)
		if !envKnown {
			if err := checkCoercion(p["agent"]); err != nil {
				return nil, err
			}
		}
		rawProvider, err := str("teamProvider", "auto")
		if err != nil {
			return nil, err
		}
		provider := strings.ToLower(trimSpace(rawProvider))
		if provider == "" {
			provider = "auto"
		}
		agent := "codex-cli"
		if agentVal, has := p["agent"]; has {
			if isTruthy(agentVal) {
				if s, err := toJSString(agentVal); err == nil {
					agent = s
				} else if !envKnown {
					return nil, err
				}
			} else {
				agent = ""
			}
		}
		if !envKnown && !Member(strings.ToLower(trimSpace(agent)), RuntimeIDs) && !Member(provider, sdkTeamProviders) {
			return nil, fmt.Errorf("--team-provider must be one of: %s", strings.Join(sdkTeamProviders, ", "))
		}
		value = Subagent(agent, provider, env)
	default:
		return nil, fmt.Errorf("unsupported ctx-agent-sdk operation")
	}
	out := map[string]any{"schemaVersion": 1, "present": present}
	if present {
		out["value"] = value
	}
	return marshalSDK(out)
}

func isTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	default:
		return true
	}
}

func checkCoercion(v any) error {
	switch x := v.(type) {
	case map[string]any:
		if _, has := x["toString"]; has {
			return fmt.Errorf("Cannot convert object to primitive value")
		}
	case []any:
		for _, item := range x {
			if item != nil {
				if err := checkCoercion(item); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func toJSString(v any) (string, error) {
	if err := checkCoercion(v); err != nil {
		return "", err
	}
	switch x := v.(type) {
	case nil:
		return "null", nil
	case string:
		return x, nil
	case bool:
		if x {
			return "true", nil
		}
		return "false", nil
	case float64:
		if x == 0 {
			return "0", nil
		}
		return strconv.FormatFloat(x, 'g', -1, 64), nil
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			if item != nil {
				s, err := toJSString(item)
				if err != nil {
					return "", err
				}
				parts[i] = s
			}
		}
		return strings.Join(parts, ","), nil
	case map[string]any:
		return "[object Object]", nil
	default:
		return "", nil
	}
}

func marshalSDK(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}
