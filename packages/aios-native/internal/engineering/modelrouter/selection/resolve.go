package selection

import (
	"context"
	"sort"
	"strings"

	r "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// Fallback lists concrete registered native CLI models by the source cost order.
func (s *Service) Fallback(kind string) ([]string, error) {
	registry := s.config.Registry
	keys := []string{}
	for _, raw := range rule(registry, kind).Get("fallback").Items {
		key, err := nativeID(raw, registry)
		if err != nil {
			return nil, err
		}
		if model(registry, key).Truthy() {
			keys = append(keys, key)
		}
	}
	costs := []string{"lowest", "low", "medium", "high", "highest"}
	rank := func(key string) int {
		for i, cost := range costs {
			if cost == id(model(registry, key).Get("cost")) {
				return i
			}
		}
		return -1
	}
	sort.SliceStable(keys, func(a, b int) bool { return rank(keys[a]) < rank(keys[b]) })
	return keys, nil
}

func decision(key, reason string, registry, rule j.Value) j.Value {
	return j.Obj(j.Field("modelId", j.Str(key)), j.Field("model", model(registry, key)), j.Field("rule", rule), j.Field("reason", j.Str(reason)))
}
func (s *Service) active() (string, error) {
	key, err := nativeID(s.config.Registry.Get("activeModel"), s.config.Registry)
	if err == nil && key == "" {
		key = "claude-sonnet"
	}
	return key, err
}

// ResolveTask consumes a declared task type; it never guesses intent from text.
func (s *Service) ResolveTask(ctx context.Context, kind, worker string) (j.Value, error) {
	registry := s.config.Registry
	ruling := rule(registry, kind)
	if ruling.Nullish() {
		key, err := s.active()
		if err != nil {
			return j.Value{}, err
		}
		return s.ApplyClientContract(ctx, decision(key, `no routing rule for taskType="`+kind+`", using active model`, registry, j.Value{Kind: j.Null}), worker)
	}
	override := s.config.Env["AIOS_MODEL_"+strings.ReplaceAll(strings.ToUpper(kind), "-", "_")]
	key := id(j.Str(override))
	if key == "" {
		var err error
		key, err = nativeID(ruling.Get("primary"), registry)
		if err != nil {
			return j.Value{}, err
		}
	}
	if model(registry, key).Truthy() {
		reason := `primary match for taskType="` + kind + `"`
		if override != "" {
			reason = `env override AIOS_MODEL_* for taskType="` + kind + `"`
		}
		return s.ApplyClientContract(ctx, decision(key, reason, registry, ruling), worker)
	}
	if ruling.Get("fallback").Kind == j.Array {
		for _, raw := range ruling.Get("fallback").Items {
			candidate, err := nativeID(raw, registry)
			if err != nil {
				return j.Value{}, err
			}
			if model(registry, candidate).Truthy() {
				return s.ApplyClientContract(ctx, decision(candidate, `fallback for taskType="`+kind+`" (primary unavailable)`, registry, ruling), worker)
			}
		}
	}
	key, err := s.active()
	if err != nil {
		return j.Value{}, err
	}
	reason := "all fallbacks unavailable, using active model"
	if ruling.Get("fallback").Kind != j.Array {
		reason = "no fallback available, using active model"
	}
	return s.ApplyClientContract(ctx, decision(key, reason, registry, ruling), worker)
}

// ResolveRole shares the same registry and contract owner as task selection.
func (s *Service) ResolveRole(ctx context.Context, role, worker string) (j.Value, error) {
	role = id(j.Str(role))
	registry := s.config.Registry
	defaults := registry.Get("roleDefaults").Get(role)
	kind := id(defaults.Get("taskType"))
	if kind == "" {
		kind = role
	}
	if kind == "" {
		kind = "general"
	}
	ruling := rule(registry, kind)
	envKey := "AIOS_MODEL_" + r.EnvKey(role)
	if key := id(j.Str(s.config.Env[envKey])); key != "" && model(registry, key).Truthy() {
		out := decision(key, `env override `+envKey+` for role="`+role+`"`, registry, ruling)
		out.Set("taskType", j.Str(kind))
		out.Set("explicit", j.Bool(true))
		return s.ApplyClientContract(ctx, out, worker)
	}
	key, err := nativeID(defaults.Get("preferredModel"), registry)
	if err != nil {
		return j.Value{}, err
	}
	if key != "" && model(registry, key).Truthy() {
		out := decision(key, `discipline agent preferred model for role="`+role+`"`, registry, ruling)
		out.Set("taskType", j.Str(kind))
		return s.ApplyClientContract(ctx, out, worker)
	}
	if defaults.Truthy() {
		out, err := s.ResolveTask(ctx, kind, "")
		if err != nil {
			return j.Value{}, err
		}
		out.Set("taskType", j.Str(kind))
		return s.ApplyClientContract(ctx, out, worker)
	}
	key, err = s.active()
	if err != nil {
		return j.Value{}, err
	}
	out := decision(key, "no role default, using active model", registry, j.Value{Kind: j.Null})
	out.Set("taskType", j.Str("general"))
	return s.ApplyClientContract(ctx, out, worker)
}
