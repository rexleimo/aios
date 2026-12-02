package dag

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"strings"
)

func (o Output) MarshalJSON() ([]byte, error) {
	v := p.Obj(p.Field("outputType", p.Str(o.Type)))
	if o.Payload != nil {
		raw, err := o.Payload.MarshalJSON()
		if err != nil {
			return nil, err
		}
		payload, err := p.Parse(raw)
		if err != nil {
			return nil, err
		}
		v.Set("payload", payload)
	}
	if o.Error != "" {
		v.Set("error", p.Str(o.Error))
	}
	if o.RawPresent || o.Raw != "" {
		v.Set("rawOutput", p.Str(o.Raw))
	}
	if o.MergeResult != nil {
		raw, err := p.MarshalJSONValue(o.MergeResult)
		if err != nil {
			return nil, err
		}
		value, err := p.Parse(raw)
		if err != nil {
			return nil, err
		}
		ordered := p.Obj()
		for _, key := range []string{"ok", "blockedCount", "conflictCount", "touchedFiles"} {
			if field := value.Get(key); field.Kind != p.Missing {
				ordered.Set(key, field)
			}
		}
		for _, key := range value.Keys() {
			if ordered.Get(key).Kind == p.Missing {
				ordered.Set(key, value.Get(key))
			}
		}
		v.Set("mergeResult", ordered)
	}
	return p.Stringify(v, 0)
}

// NormalizeSeed preserves the source's closed replay projection. Runtime-only
// cost/attempt/timing facts are not reconstructed from a historical seed record.
func NormalizeSeed(r Run) *Run {
	r.ID = strings.TrimSpace(r.ID)
	if r.ID == "" {
		return nil
	}
	r.Status = strings.ToLower(strings.TrimSpace(r.Status))
	if r.Status == "blocked" || r.Status == "needs-input" {
		return nil
	}
	if r.Status == "" {
		r.Status = "completed"
	}
	r.Type = strings.TrimSpace(r.Type)
	if r.Type == "" {
		r.Type = "phase"
	}
	r.Role = strings.TrimSpace(r.Role)
	if r.Role == "" {
		r.Role = "seed"
	}
	r.Executor = strings.TrimSpace(r.Executor)
	if r.Executor == "" {
		r.Executor = "seed"
	}
	r.Label = strings.TrimSpace(r.Label)
	if r.Label == "" {
		r.Label = r.Executor
	}
	deps := []string{}
	for _, id := range r.Depends {
		if id = strings.TrimSpace(id); id != "" {
			deps = append(deps, id)
		}
	}
	r.Depends = deps
	if r.Input.Types == nil {
		r.Input.Types = []string{}
	}
	r.Elapsed = nil
	r.Cost = nil
	r.ModelRouting = nil
	r.RoutedClient = ""
	r.Attempts = nil
	return &r
}
