// Package selection owns native CLI model selection. It performs no discovery,
// credential lookup, process launch, HTTP request, or user configuration write.
package selection

import (
	"context"
	"fmt"

	r "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// ClientFacts are facts from the canonical client registry, never model policy.
type ClientFacts struct {
	Relay     bool
	Protocols []string
	ModelFlag string
}
type Clients interface {
	Facts(context.Context, string) (ClientFacts, error)
	ProviderClient(context.Context, string) (string, error)
}
type Config struct {
	Registry, Templates j.Value
	Env                 map[string]string
	Clients             Clients
	Availability        j.Value
	AvailabilityLimits  j.Value
	NowMS               float64
}
type Service struct{ config Config }

func New(config Config) (*Service, error) {
	if config.Clients == nil {
		return nil, fmt.Errorf("canonical client model metadata required")
	}
	if config.Registry.Kind != j.Object {
		return nil, fmt.Errorf("model registry must be an object")
	}
	if config.Templates.Kind != j.Object {
		return nil, fmt.Errorf("native CLI model templates must be an object")
	}
	config.Registry = r.Clone(config.Registry)
	config.Templates = r.Clone(config.Templates)
	config.Availability = r.Clone(config.Availability)
	config.AvailabilityLimits = r.Clone(config.AvailabilityLimits)
	env := map[string]string{}
	for key, value := range config.Env {
		env[key] = value
	}
	config.Env = env
	return &Service{config: config}, nil
}
func id(value j.Value) string  { return r.Normalize(value) }
func str(value j.Value) string { return r.Trim(value) }
func yes(value j.Value) bool   { return value.Kind == j.Boolean && value.Truthy() }
func model(registry j.Value, key string) j.Value {
	key = id(j.Str(key))
	raw := registry.Get("models").Get(key)
	if key == "" || !raw.Truthy() {
		return j.Value{Kind: j.Null}
	}
	out := j.Obj(j.Field("id", j.Str(key)))
	for _, name := range raw.Keys() {
		out.Set(name, raw.Get(name))
	}
	return out
}
func rule(registry j.Value, kind string) j.Value {
	for _, value := range registry.Get("routingRules").Items {
		if id(value.Get("taskType")) == id(j.Str(kind)) {
			return value
		}
	}
	return j.Value{}
}
func stringsOf(value j.Value) []string {
	values := []string{}
	if value.Kind != j.Array {
		return values
	}
	for _, raw := range value.Items {
		if item := id(raw); item != "" {
			values = append(values, item)
		}
	}
	return values
}
func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
func array(values []string) j.Value {
	out := j.Arr()
	for _, value := range values {
		out.Items = append(out.Items, j.Str(value))
	}
	return out
}
func enabled(env map[string]string) bool {
	_, declared := env["AIOS_MODEL_ROUTER"]
	if !declared && env["AIOS_SUBAGENT_CLIENT"] != "" && env["AIOS_MODEL_ROUTER_FORCE"] == "" {
		return false
	}
	if contains([]string{"0", "false", "off", "no"}, id(j.Str(env["AIOS_MODEL_ROUTER"]))) {
		return false
	}
	return !contains([]string{"1", "true", "yes", "on"}, id(j.Str(env["AIOS_DISABLE_MODEL_ROUTER"])))
}

// Normalize retains the source's distinction between absent, false and truthy
// non-boolean flags. A malformed route is absent, not a new selection request.
func Normalize(raw j.Value) j.Value {
	if raw.Kind != j.Object && raw.Kind != j.Array {
		return j.Value{Kind: j.Null}
	}
	key, kind := id(raw.Get("modelId")), id(j.First(raw.Get("taskType"), raw.Get("resolvedType")))
	if key == "" || kind == "" {
		return j.Value{Kind: j.Null}
	}
	out := r.Clone(raw)
	out.Set("modelId", j.Str(key))
	out.Set("taskType", j.Str(kind))
	for _, name := range []string{"provider", "role", "requestedModelId", "executionClientId"} {
		out.Set(name, j.Str(id(raw.Get(name))))
	}
	for _, name := range []string{"explicit", "ownDefaultModel", "degradedChannel", "channelDown"} {
		out.Set(name, j.Bool(yes(raw.Get(name))))
	}
	out.Set("contractMode", j.Str(str(raw.Get("contractMode"))))
	out.Set("modelProtocols", array(stringsOf(raw.Get("modelProtocols"))))
	out.Set("fallback", array(stringsOf(raw.Get("fallback"))))
	if value := raw.Get("incompatible"); value.Kind != j.Object && value.Kind != j.Array {
		out.Set("incompatible", j.Value{Kind: j.Null})
	}
	return out
}

func (s *Service) normalized(ctx context.Context, raw j.Value) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	route := Normalize(raw)
	if route.Nullish() {
		return route, nil
	}
	client := str(raw.Get("clientId"))
	if client == "" {
		var err error
		client, err = s.config.Clients.ProviderClient(ctx, id(raw.Get("provider")))
		if err != nil {
			return j.Value{}, err
		}
	}
	route.Set("clientId", j.Str(client))
	return route, nil
}

// ExecutionClient preserves the worker-selection contract independently from
// the subsequent compatible-model fallback used for argv construction.
func (s *Service) ExecutionClient(ctx context.Context, worker string, raw j.Value) (string, error) {
	route, err := s.normalized(ctx, raw)
	if err != nil {
		return "", err
	}
	facts, err := s.config.Clients.Facts(ctx, worker)
	if err != nil {
		return "", err
	}
	protocols := stringsOf(route.Get("modelProtocols"))
	compatible := len(protocols) == 0
	for _, p := range protocols {
		compatible = compatible || contains(facts.Protocols, p)
	}
	if enabled(s.config.Env) && str(route.Get("clientId")) != "" && (yes(route.Get("explicit")) || facts.Relay && compatible) {
		return str(route.Get("clientId")), nil
	}
	return text16.TrimSpace(worker), nil
}

// Arguments returns only model argv. Displayed cliCommand is never parsed.
func (s *Service) Arguments(ctx context.Context, client string, raw j.Value) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !enabled(s.config.Env) {
		return []string{}, nil
	}
	route, err := s.normalized(ctx, raw)
	if err != nil {
		return nil, err
	}
	if route.Nullish() {
		return []string{}, nil
	}
	cliService := *s
	cliService.config.Registry = s.config.Templates
	route, err = cliService.ApplyClientContract(ctx, route, client)
	if err != nil {
		return nil, err
	}
	facts, err := s.config.Clients.Facts(ctx, client)
	if err != nil {
		return nil, err
	}
	explicit := yes(route.Get("explicit")) || str(route.Get("contractMode")) == "explicit"
	if !explicit {
		if yes(route.Get("ownDefaultModel")) || route.Get("incompatible").Truthy() || yes(route.Get("channelDown")) || !facts.Relay {
			return []string{}, nil
		}
		ps := stringsOf(route.Get("modelProtocols"))
		ok := len(ps) == 0
		for _, p := range ps {
			ok = ok || contains(facts.Protocols, p)
		}
		if !ok {
			return []string{}, nil
		}
	}
	value := model(s.config.Templates, id(route.Get("modelId"))).Get("cli").Get("modelValue")
	if !value.Truthy() {
		value = route.Get("modelId")
	}
	if facts.ModelFlag == "" || str(value) == "" {
		return []string{}, nil
	}
	return []string{facts.ModelFlag, text16.TrimSpace(value.JSString())}, nil
}
