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

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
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

func str(v j.Value) string                       { return text16.TrimSpace(j.Coalesce(v, j.Str("")).JSString()) }
func id(v j.Value) string                        { return text16.RootLower(str(v)) }
func model(registry j.Value, key string) j.Value { return registry.Get("models").Get(key) }
func rule(registry j.Value, kind string) j.Value {
	for _, row := range registry.Get("routingRules").Items {
		if id(row.Get("taskType")) == kind {
			return row
		}
	}
	return j.Value{}
}
func fallback(registry, r j.Value) []string {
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

func Role(ctx context.Context, role, description string, env map[string]string, clients ClientRegistry) (j.Value, error) {
	registry, err := j.Parse(templateBytes)
	if err != nil {
		return j.Value{}, err
	}
	role = id(j.Str(role))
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
	if override := id(j.Str(env[envKey])); override != "" && !model(registry, override).Nullish() {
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
			key = id(j.Str(override))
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
		return j.Value{}, fmt.Errorf("canonical Execution model/client registry view unavailable")
	}
	view, err := clients.Presentation(ctx, provider, str(m.Get("cli").Get("command")))
	if err != nil {
		return j.Value{}, err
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
	protocols := j.Arr()
	for _, raw := range m.Get("protocols").Items {
		if value := id(raw); value != "" {
			protocols.Items = append(protocols.Items, j.Str(value))
		}
	}
	if len(protocols.Items) == 0 {
		if value := id(m.Get("protocol")); value != "" {
			protocols.Items = append(protocols.Items, j.Str(value))
		}
	}
	fallbacks := j.Arr()
	for _, value := range fallback(registry, r) {
		fallbacks.Items = append(fallbacks.Items, j.Str(value))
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
	out := j.Obj(
		j.Field("role", j.Str(role)), j.Field("taskType", j.Str(kind)), j.Field("modelId", j.Str(key)), j.Field("modelLabel", j.Str(label)),
		j.Field("provider", j.Str(provider)), j.Field("clientId", j.Str(view.Client)), j.Field("explicit", j.Bool(explicit)), j.Field("contractMode", j.Str(contract)),
		j.Field("modelProtocols", protocols), j.Field("requestedModelId", j.Str(key)), j.Field("executionClientId", j.Str(view.Client)), j.Field("skipped", j.Arr()),
		j.Field("ownDefaultModel", j.Bool(false)), j.Field("degradedChannel", j.Bool(false)), j.Field("channelDown", j.Bool(false)), j.Field("incompatible", j.Value{Kind: j.Null}),
		j.Field("reason", j.Str(reason)), j.Field("cost", j.Str(cost)), j.Field("speed", j.Str(speed)), j.Field("contextWindow", j.Str(str(m.Get("contextWindow")))),
		j.Field("cliCommand", j.Str(command(m, kind, description, view))), j.Field("fallback", fallbacks), j.Field("profile", j.Str("")), j.Field("confidence", j.Value{Kind: j.Null}),
		j.Field("matchedSignals", j.Arr()), j.Field("why", j.Arr()), j.Field("recommendedPhases", j.Arr()), j.Field("intentGate", j.Value{Kind: j.Null}),
	)
	return out, nil
}
