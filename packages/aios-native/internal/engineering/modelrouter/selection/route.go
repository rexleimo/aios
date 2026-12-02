package selection

import (
	"context"

	r "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Task struct{ Type, Description, Profile, Worker string }
type DisplayCommand func(p.Value, string, string) string

// RouteTask preserves the original deterministic declaration/default contract.
// Description is used only in the display command, never to guess task intent.
func (s *Service) RouteTask(ctx context.Context, task Task, command DisplayCommand) (p.Value, error) {
	kind := id(p.Str(task.Type))
	explicit := kind != ""
	if kind == "" {
		kind = "general"
	}
	profile := id(p.First(p.Str(task.Profile), p.Str(s.config.Env["AIOS_MODEL_ROUTER_PROFILE"]), s.config.Registry.Get("defaultProfile"), p.Str("balanced")))
	allowed := s.config.Registry.Get("routingProfiles").Keys()
	if len(allowed) == 0 {
		allowed = []string{"balanced", "premium", "budget"}
	}
	valid := false
	for _, prof := range allowed {
		valid = valid || id(p.Str(prof)) == profile
	}
	if !valid {
		profile = "balanced"
	}
	d, err := s.ResolveTask(ctx, kind, task.Worker)
	if err != nil {
		return p.Value{}, err
	}
	m := d.Get("model")
	if !m.Truthy() {
		m = model(s.config.Registry, str(d.Get("modelId")))
	}
	provider := id(m.Get("provider"))
	client, err := s.config.Clients.ProviderClient(ctx, provider)
	if err != nil {
		return p.Value{}, err
	}
	if !yes(d.Get("explicit")) && task.Worker != "" {
		client = id(p.Str(task.Worker))
	}
	if client == "" {
		client = id(p.Str(task.Worker))
	}
	ps := p.Arr()
	for _, proto := range r.Protocols(m) {
		ps.Items = append(ps.Items, p.Str(string(proto)))
	}
	fallback, err := s.Fallback(kind)
	if err != nil {
		return p.Value{}, err
	}
	confidence := 0.0
	why := array([]string{"Routed by explicit declaration or deterministic default: " + kind + " (no keyword guessing)", profile + " profile selected " + kind})
	if explicit {
		confidence = 1
		why = array([]string{"Explicit task type selected: " + kind})
	}
	label := p.First(m.Get("label"), d.Get("modelId"))
	display := ""
	if command != nil {
		description := task.Description
		if description == "" {
			description = kind
		}
		display = command(m, kind, description)
	}
	out := p.Obj(p.Field("role", p.Str("")), p.Field("taskType", p.Str(kind)), p.Field("modelId", d.Get("modelId")), p.Field("modelLabel", label), p.Field("provider", p.Str(provider)), p.Field("clientId", p.Str(client)), p.Field("explicit", p.Bool(yes(d.Get("explicit")))), p.Field("contractMode", p.Str(str(d.Get("contractMode")))), p.Field("modelProtocols", ps), p.Field("requestedModelId", p.First(d.Get("requestedModelId"), d.Get("modelId"))), p.Field("executionClientId", p.Str(client)), p.Field("skipped", p.Coalesce(d.Get("skipped"), p.Arr())), p.Field("ownDefaultModel", p.Bool(yes(d.Get("ownDefaultModel")))), p.Field("degradedChannel", p.Bool(yes(d.Get("degradedChannel")))), p.Field("channelDown", p.Bool(yes(d.Get("channelDown")))), p.Field("incompatible", p.Coalesce(d.Get("incompatible"), p.Null())), p.Field("reason", d.Get("reason")), p.Field("cost", p.First(m.Get("cost"), p.Str("unknown"))), p.Field("speed", p.First(m.Get("speed"), p.Str("unknown"))), p.Field("contextWindow", p.First(m.Get("contextWindow"), p.Str(""))), p.Field("cliCommand", p.Str(display)), p.Field("fallback", array(fallback)), p.Field("profile", p.Str(profile)), p.Field("confidence", p.Num(confidence)), p.Field("matchedSignals", p.Arr()), p.Field("why", why), p.Field("recommendedPhases", p.Arr()))
	return out, nil
}
