// Package routing owns Team model selection; Execution supplies read-only client
// presentation and remains the sole owner of profiles, flags and invocations.
package routing

import (
	"context"
	_ "embed"
	"fmt"
	"regexp"
	"sort"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

//go:embed native-model-templates.json
var templateBytes []byte

type ClientView struct {
	Client      string
	Unattended  []string
	InsertAfter string
}
type ClientRegistry interface {
	Presentation(context.Context, string, string) (ClientView, error)
}

func str(v p.Value) string                       { return strings.TrimSpace(p.Coalesce(v, p.Str("")).String()) }
func id(v p.Value) string                        { return strings.ToLower(str(v)) }
func model(registry p.Value, key string) p.Value { return registry.Get("models").Get(key) }
func rule(registry p.Value, kind string) p.Value {
	for _, row := range registry.Get("routingRules").Items {
		if id(row.Get("taskType")) == kind {
			return row
		}
	}
	return p.Value{}
}
func fallback(registry, r p.Value) []string {
	keys := []string{}
	for _, raw := range r.Get("fallback").Items {
		key := id(raw)
		if !model(registry, key).Nullish() {
			keys = append(keys, key)
		}
	}
	costs := map[string]int{"lowest": 0, "low": 1, "medium": 2, "high": 3, "highest": 4}
	rank := func(key string) int {
		if n, ok := costs[id(model(registry, key).Get("cost"))]; ok {
			return n
		}
		return -1
	}
	sort.SliceStable(keys, func(a, b int) bool { return rank(keys[a]) < rank(keys[b]) })
	return keys
}

func Role(ctx context.Context, role, description string, env map[string]string, clients ClientRegistry) (p.Value, error) {
	registry, err := p.Parse(templateBytes)
	if err != nil {
		return p.Value{}, err
	}
	role = id(p.Str(role))
	defaults := registry.Get("roleDefaults").Get(role)
	kind := id(defaults.Get("taskType"))
	if kind == "" {
		kind = role
	}
	if kind == "" {
		kind = "general"
	}
	r := rule(registry, kind)
	key, reason := "", ""
	explicit := false
	envKey := "AIOS_MODEL_" + regexp.MustCompile(`[^A-Z0-9]+`).ReplaceAllString(strings.ToUpper(role), "_")
	if override := id(p.Str(env[envKey])); override != "" && !model(registry, override).Nullish() {
		key, reason, explicit = override, "env override "+envKey+" for role=\""+role+"\"", true
	}
	if key == "" {
		if preferred := id(defaults.Get("preferredModel")); preferred != "" && !model(registry, preferred).Nullish() {
			key, reason = preferred, "discipline agent preferred model for role=\""+role+"\""
		}
	}
	if key == "" && defaults.Nullish() {
		key = id(registry.Get("activeModel"))
		if key == "" {
			key = "claude-sonnet"
		}
		kind, reason = "general", "no role default, using active model"
		r = rule(registry, kind)
	}
	if key == "" {
		if r.Nullish() {
			key = id(registry.Get("activeModel"))
			if key == "" {
				key = "claude-sonnet"
			}
			reason = "no routing rule for taskType=\"" + kind + "\", using active model"
		} else {
			override := env["AIOS_MODEL_"+strings.ReplaceAll(strings.ToUpper(kind), "-", "_")]
			key = id(p.Str(override))
			if key == "" {
				key = id(r.Get("primary"))
			}
			if !model(registry, key).Nullish() {
				reason = "primary match for taskType=\"" + kind + "\""
				if override != "" {
					reason = "env override AIOS_MODEL_* for taskType=\"" + kind + "\""
				}
			} else {
				key = ""
				for _, raw := range r.Get("fallback").Items {
					candidate := id(raw)
					if !model(registry, candidate).Nullish() {
						key = candidate
						reason = "fallback for taskType=\"" + kind + "\" (primary unavailable)"
						break
					}
				}
				if key == "" {
					key = id(registry.Get("activeModel"))
					if key == "" {
						key = "claude-sonnet"
					}
					reason = "all fallbacks unavailable, using active model"
				}
			}
		}
	}
	m := model(registry, key)
	provider := id(m.Get("provider"))
	if clients == nil {
		return p.Value{}, fmt.Errorf("canonical Execution model/client registry view unavailable")
	}
	view, err := clients.Presentation(ctx, provider, str(m.Get("cli").Get("command")))
	if err != nil {
		return p.Value{}, err
	}
	label := str(m.Get("label"))
	if label == "" {
		label = key
	}
	cost, speed := id(m.Get("cost")), id(m.Get("speed"))
	if cost == "" {
		cost = "unknown"
	}
	if speed == "" {
		speed = "unknown"
	}
	protocols := p.Arr()
	for _, raw := range m.Get("protocols").Items {
		if value := id(raw); value != "" {
			protocols.Items = append(protocols.Items, p.Str(value))
		}
	}
	if len(protocols.Items) == 0 {
		if value := id(m.Get("protocol")); value != "" {
			protocols.Items = append(protocols.Items, p.Str(value))
		}
	}
	fallbacks := p.Arr()
	for _, value := range fallback(registry, r) {
		fallbacks.Items = append(fallbacks.Items, p.Str(value))
	}
	contract := ""
	if explicit {
		contract = "explicit"
	}
	if description == "" {
		description = role
	}
	if description == "" {
		description = kind
	}
	out := p.Obj(
		p.Field("role", p.Str(role)), p.Field("taskType", p.Str(kind)), p.Field("modelId", p.Str(key)), p.Field("modelLabel", p.Str(label)),
		p.Field("provider", p.Str(provider)), p.Field("clientId", p.Str(view.Client)), p.Field("explicit", p.Bool(explicit)), p.Field("contractMode", p.Str(contract)),
		p.Field("modelProtocols", protocols), p.Field("requestedModelId", p.Str(key)), p.Field("executionClientId", p.Str(view.Client)), p.Field("skipped", p.Arr()),
		p.Field("ownDefaultModel", p.Bool(false)), p.Field("degradedChannel", p.Bool(false)), p.Field("channelDown", p.Bool(false)), p.Field("incompatible", p.Null()),
		p.Field("reason", p.Str(reason)), p.Field("cost", p.Str(cost)), p.Field("speed", p.Str(speed)), p.Field("contextWindow", p.Str(str(m.Get("contextWindow")))),
		p.Field("cliCommand", p.Str(command(m, kind, description, view))), p.Field("fallback", fallbacks), p.Field("profile", p.Str("")), p.Field("confidence", p.Null()),
		p.Field("matchedSignals", p.Arr()), p.Field("why", p.Arr()), p.Field("recommendedPhases", p.Arr()), p.Field("intentGate", p.Null()),
	)
	return out, nil
}
