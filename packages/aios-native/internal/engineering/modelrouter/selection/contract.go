package selection

import (
	"context"
	"fmt"
	"math"
	"strings"

	r "github.com/rexleimo/aios/packages/aios-native/internal/engineering/modelrouter/registry"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func nativeID(value, registry j.Value) (result string, err error) {
	if registry.Get("targetRefVersion").Kind == j.Undefined {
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
	return id(j.Str(target.ID)), nil
}

func (s *Service) candidates(decision j.Value) ([]string, error) {
	registry := s.config.Registry
	fallback := decision.Get("rule").Get("fallback")
	concrete := fallback.Kind != j.Array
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
		values := append([]j.Value{general.Get("primary")}, general.Get("fallback").Items...)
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

func finiteNumber(value j.Value) float64 {
	number := value.JSNumber()
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return 0
	}
	return number
}
func (s *Service) availability(key string, protocols []r.Protocol) (string, string) {
	models := s.config.Availability.Get("models")
	record := j.Value{}
	if len(protocols) > 0 {
		record = models.Get(key + "@" + string(protocols[0]))
	}
	if !record.Truthy() {
		record = models.Get(key)
	}
	if record.Kind != j.Object && record.Kind != j.Array {
		return "unknown", "no-evidence"
	}
	updated := finiteNumber(record.Get("updatedAt"))
	ttl, cooldown := 600000.0, 300000.0
	if value := s.config.AvailabilityLimits.Get("ttlMs"); value.Kind != j.Undefined {
		ttl = value.JSNumber()
	}
	if value := s.config.AvailabilityLimits.Get("cooldownMs"); value.Kind != j.Undefined {
		cooldown = value.JSNumber()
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
func (s *Service) ApplyClientContract(ctx context.Context, decision j.Value, client string) (j.Value, error) {
	out := r.Clone(decision)
	if out.Kind != j.Object && out.Kind != j.Array {
		return out, nil
	}
	if yes(out.Get("explicit")) {
		out.Set("contractMode", j.Str("explicit"))
		out.Set("requestedModelId", out.Get("modelId"))
		return out, nil
	}
	client = id(j.Str(client))
	if client == "" {
		return out, nil
	}
	facts, err := s.config.Clients.Facts(ctx, client)
	if err != nil {
		return j.Value{}, err
	}
	chain, err := s.candidates(out)
	if err != nil {
		return j.Value{}, err
	}
	skipped := j.Arr()
	reason := r.StringOr(out.Get("reason"), "")
	selected, degraded, availabilityReason := "", false, ""
	for _, key := range chain {
		if !facts.Relay {
			out.Set("ownDefaultModel", j.Bool(true))
			out.Set("skipped", skipped)
			out.Set("reason", j.Str(text16.TrimSpace(reason+" [client="+client+" uses own default model]")))
			return out, nil
		}
		protocols := r.Protocols(model(s.config.Registry, key))
		compatible := len(protocols) == 0
		ps := []string{}
		for _, p := range protocols {
			ps = append(ps, string(p))
			compatible = compatible || contains(facts.Protocols, string(p))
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
			skipped.Items = append(skipped.Items, j.Obj(j.Field("modelId", j.Str(key)), j.Field("clientId", j.Str(client)), j.Field("reason", j.Str(why))))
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
				out.Set("channelDown", j.Bool(true))
			}
		}
		if len(skipped.Items) > 0 && strings.HasPrefix(str(skipped.Items[0].Get("reason")), "client-protocol-mismatch") {
			out.Set("incompatible", skipped.Items[0])
		}
		if len(parts) == 0 {
			parts = append(parts, "unknown")
		}
		out.Set("reason", j.Str(text16.TrimSpace(reason+" [no client-compatible channel for "+client+": "+strings.Join(parts, ",")+"]")))
		return out, nil
	}
	if degraded {
		out.Set("degradedChannel", j.Bool(true))
		out.Set("availabilityReason", j.Str(availabilityReason))
	}
	if selected == str(out.Get("modelId")) {
		if degraded {
			out.Set("reason", j.Str(text16.TrimSpace(reason+" [channel degraded: "+availabilityReason+"]")))
		}
		return out, nil
	}
	out.Set("requestedModelId", out.Get("modelId"))
	out.Set("modelId", j.Str(selected))
	out.Set("model", model(s.config.Registry, selected))
	out.Set("reason", j.Str(text16.TrimSpace(reason+" [retarget "+str(out.Get("requestedModelId"))+"->"+selected+" for client="+client+"]")))
	return out, nil
}
