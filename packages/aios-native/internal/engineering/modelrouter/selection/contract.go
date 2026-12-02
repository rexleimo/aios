package selection

import (
	"context"
	"fmt"
	"math"
	"strings"

	r "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func nativeID(value, registry p.Value) (result string, err error) {
	if registry.Get("targetRefVersion").Kind == p.Missing {
		return id(value), nil
	}
	defer func() {
		if failure := recover(); failure != nil {
			if e, ok := failure.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", failure)
			}
		}
	}()
	target := r.Persisted(value, registry)
	if target == nil {
		return "", nil
	}
	if target.Kind != "model" {
		return "", fmt.Errorf("UNSUPPORTED_NATIVE_TARGET: Native model routing does not support %s targets; use the gateway or select a concrete model", target.Kind)
	}
	return id(p.Str(target.ID)), nil
}

func (s *Service) candidates(decision p.Value) ([]string, error) {
	registry := s.config.Registry
	fallback := decision.Get("rule").Get("fallback")
	concrete := fallback.Kind != p.ArrayKind
	if concrete {
		fallback = decision.Get("fallback")
	}
	out := []string{}
	add := func(key string) {
		if key != "" && !contains(out, key) {
			out = append(out, key)
		}
	}
	add(str(decision.Get("modelId")))
	for _, raw := range fallback.Items {
		key := str(raw)
		if !concrete {
			var err error
			key, err = nativeID(raw, registry)
			if err != nil {
				return nil, err
			}
		}
		add(key)
	}
	if !decision.Get("rule").Get("fallback").Truthy() && !decision.Get("fallback").Truthy() {
		general := rule(registry, "general")
		values := append([]p.Value{general.Get("primary")}, general.Get("fallback").Items...)
		for _, raw := range values {
			key, err := nativeID(raw, registry)
			if err != nil {
				return nil, err
			}
			add(key)
		}
	}
	active, err := nativeID(registry.Get("activeModel"), registry)
	if err != nil {
		return nil, err
	}
	add(active)
	return out, nil
}

func finiteNumber(value p.Value) float64 {
	number := value.Number()
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0
	}
	return number
}
func (s *Service) availability(key string, protocols []r.Protocol) (string, string) {
	models := s.config.Availability.Get("models")
	record := p.Value{}
	if len(protocols) > 0 {
		record = models.Get(key + "@" + string(protocols[0]))
	}
	if !record.Truthy() {
		record = models.Get(key)
	}
	if record.Kind != p.ObjectKind && record.Kind != p.ArrayKind {
		return "unknown", "no-evidence"
	}
	updated := finiteNumber(record.Get("updatedAt"))
	ttl, cooldown := 600000.0, 300000.0
	if value := s.config.AvailabilityLimits.Get("ttlMs"); value.Kind != p.Missing {
		ttl = value.Number()
	}
	if value := s.config.AvailabilityLimits.Get("cooldownMs"); value.Kind != p.Missing {
		cooldown = value.Number()
	}
	if updated == 0 || s.config.NowMS-updated > ttl {
		return "unknown", "stale"
	}
	state := r.StringOr(record.Get("state"), "")
	if !contains([]string{"ok", "degraded", "down"}, state) {
		state = "unknown"
	}
	last := record.Get("lastFailureAt")
	if !last.Truthy() {
		last = record.Get("updatedAt")
	}
	if state == "down" && s.config.NowMS-finiteNumber(last) > cooldown {
		return "unknown", "cooldown-expired"
	}
	return state, r.StringOr(record.Get("reason"), "")
}

// ApplyClientContract is the single model fallback policy for native workers.
// Explicit user selection remains authoritative, including incompatible models.
func (s *Service) ApplyClientContract(ctx context.Context, decision p.Value, client string) (p.Value, error) {
	out := r.Clone(decision)
	if out.Kind != p.ObjectKind && out.Kind != p.ArrayKind {
		return out, nil
	}
	if yes(out.Get("explicit")) {
		out.Set("contractMode", p.Str("explicit"))
		out.Set("requestedModelId", out.Get("modelId"))
		return out, nil
	}
	client = id(p.Str(client))
	if client == "" {
		return out, nil
	}
	facts, err := s.config.Clients.Facts(ctx, client)
	if err != nil {
		return p.Value{}, err
	}
	chain, err := s.candidates(out)
	if err != nil {
		return p.Value{}, err
	}
	skipped := p.Arr()
	reason := r.StringOr(out.Get("reason"), "")
	selected, degraded, availabilityReason := "", false, ""
	for _, key := range chain {
		if !facts.Relay {
			out.Set("ownDefaultModel", p.Bool(true))
			out.Set("skipped", skipped)
			out.Set("reason", p.Str(strings.TrimSpace(reason+" [client="+client+" uses own default model]")))
			return out, nil
		}
		protocols := r.Protocols(model(s.config.Registry, key))
		compatible := len(protocols) == 0
		ps := []string{}
		for _, proto := range protocols {
			ps = append(ps, string(proto))
			compatible = compatible || contains(facts.Protocols, string(proto))
		}
		why := ""
		if !compatible {
			why = "client-protocol-mismatch:" + strings.Join(ps, "|")
		} else if s.config.Availability.Truthy() {
			state, detail := s.availability(key, protocols)
			if state == "down" {
				if detail == "" {
					detail = "down"
				}
				why = "channel-unavailable:" + detail
			}
			if state == "degraded" {
				degraded = true
				availabilityReason = detail
				if detail == "" {
					availabilityReason = "degraded"
				}
			}
		}
		if why != "" {
			skipped.Items = append(skipped.Items, p.Obj(p.Field("modelId", p.Str(key)), p.Field("clientId", p.Str(client)), p.Field("reason", p.Str(why))))
			continue
		}
		selected = key
		break
	}
	out.Set("skipped", skipped)
	if selected == "" {
		parts := []string{}
		for _, row := range skipped.Items {
			why := str(row.Get("reason"))
			parts = append(parts, str(row.Get("modelId"))+"="+why)
			if strings.HasPrefix(why, "channel-unavailable") {
				out.Set("channelDown", p.Bool(true))
			}
		}
		if len(skipped.Items) > 0 && strings.HasPrefix(str(skipped.Items[0].Get("reason")), "client-protocol-mismatch") {
			out.Set("incompatible", skipped.Items[0])
		}
		if len(parts) == 0 {
			parts = append(parts, "unknown")
		}
		out.Set("reason", p.Str(strings.TrimSpace(reason+" [no client-compatible channel for "+client+": "+strings.Join(parts, ",")+"]")))
		return out, nil
	}
	if degraded {
		out.Set("degradedChannel", p.Bool(true))
		out.Set("availabilityReason", p.Str(availabilityReason))
	}
	if selected == str(out.Get("modelId")) {
		if degraded {
			out.Set("reason", p.Str(strings.TrimSpace(reason+" [channel degraded: "+availabilityReason+"]")))
		}
		return out, nil
	}
	out.Set("requestedModelId", out.Get("modelId"))
	out.Set("modelId", p.Str(selected))
	out.Set("model", model(s.config.Registry, selected))
	out.Set("reason", p.Str(strings.TrimSpace(reason+" [retarget "+str(out.Get("requestedModelId"))+"->"+selected+" for client="+client+"]")))
	return out, nil
}
