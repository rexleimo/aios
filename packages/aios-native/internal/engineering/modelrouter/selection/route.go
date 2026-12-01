package selection

import (
	"context"
	r "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type Task struct{ Type, Description, Profile, Worker string }
type DisplayCommand func(j.Value, string, string) string

// RouteTask preserves the original deterministic declaration/default contract.
// Description is used only in the display command, never to guess task intent.
func (s *Service) RouteTask(ctx context.Context, task Task, command DisplayCommand) (j.Value, error) {
	kind := id(j.Str(task.Type))
	explicit := kind != ""
	if kind == "" {
		kind = "general"
	}
	profile := id(j.First(j.Str(task.Profile), j.Str(s.config.Env["AIOS_MODEL_ROUTER_PROFILE"]), s.config.Registry.Get("defaultProfile"), j.Str("balanced")))
	allowed := s.config.Registry.Get("routingProfiles").Keys()
	if len(allowed) == 0 {
		allowed = []string{"balanced", "premium", "budget"}
	}
	valid := false
	for _, p := range allowed {
		valid = valid || id(j.Str(p)) == profile
	}
	if !valid {
		profile = "balanced"
	}
	d, err := s.ResolveTask(ctx, kind, task.Worker)
	if err != nil {
		return j.Value{}, err
	}
	m := d.Get("model")
	if !m.Truthy() {
		m = model(s.config.Registry, str(d.Get("modelId")))
	}
	provider := id(m.Get("provider"))
	client, err := s.config.Clients.ProviderClient(ctx, provider)
	if err != nil {
		return j.Value{}, err
	}
	if !yes(d.Get("explicit")) && task.Worker != "" {
		client = id(j.Str(task.Worker))
	}
	if client == "" {
		client = id(j.Str(task.Worker))
	}
	ps := j.Arr()
	for _, p := range r.Protocols(m) {
		ps.Items = append(ps.Items, j.Str(string(p)))
	}
	fallback, err := s.Fallback(kind)
	if err != nil {
		return j.Value{}, err
	}
	confidence := 0.0
	why := array([]string{"Routed by explicit declaration or deterministic default: " + kind + " (no keyword guessing)", profile + " profile selected " + kind})
	if explicit {
		confidence = 1
		why = array([]string{"Explicit task type selected: " + kind})
	}
	label := j.First(m.Get("label"), d.Get("modelId"))
	display := ""
	if command != nil {
		description := task.Description
		if description == "" {
			description = kind
		}
		display = command(m, kind, description)
	}
	out := j.Obj(j.Field("role", j.Str("")), j.Field("taskType", j.Str(kind)), j.Field("modelId", d.Get("modelId")), j.Field("modelLabel", label), j.Field("provider", j.Str(provider)), j.Field("clientId", j.Str(client)), j.Field("explicit", j.Bool(yes(d.Get("explicit")))), j.Field("contractMode", j.Str(str(d.Get("contractMode")))), j.Field("modelProtocols", ps), j.Field("requestedModelId", j.First(d.Get("requestedModelId"), d.Get("modelId"))), j.Field("executionClientId", j.Str(client)), j.Field("skipped", j.Coalesce(d.Get("skipped"), j.Arr())), j.Field("ownDefaultModel", j.Bool(yes(d.Get("ownDefaultModel")))), j.Field("degradedChannel", j.Bool(yes(d.Get("degradedChannel")))), j.Field("channelDown", j.Bool(yes(d.Get("channelDown")))), j.Field("incompatible", j.Coalesce(d.Get("incompatible"), j.Value{Kind: j.Null})), j.Field("reason", d.Get("reason")), j.Field("cost", j.First(m.Get("cost"), j.Str("unknown"))), j.Field("speed", j.First(m.Get("speed"), j.Str("unknown"))), j.Field("contextWindow", j.First(m.Get("contextWindow"), j.Str(""))), j.Field("cliCommand", j.Str(display)), j.Field("fallback", array(fallback)), j.Field("profile", j.Str(profile)), j.Field("confidence", j.Num(confidence)), j.Field("matchedSignals", j.Arr()), j.Field("why", why), j.Field("recommendedPhases", j.Arr()))
	return out, nil
}
