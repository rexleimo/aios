package dag

import (
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

func (o Output) MarshalJSON() ([]byte, error) {
	v := j.Obj(j.Field("outputType", j.Str(o.Type)))
	if o.Payload != nil {
		raw, err := o.Payload.MarshalJSON()
		if err != nil {
			return nil, err
		}
		payload, err := j.Parse(raw)
		if err != nil {
			return nil, err
		}
		v.Set("payload", payload)
	}
	if o.Error != "" {
		v.Set("error", j.Str(o.Error))
	}
	if o.RawPresent || o.Raw != "" {
		v.Set("rawOutput", j.Str(o.Raw))
	}
	if o.MergeResult != nil {
		raw, err := text16.Marshal(o.MergeResult)
		if err != nil {
			return nil, err
		}
		value, err := j.Parse(raw)
		if err != nil {
			return nil, err
		}
		ordered := j.Obj()
		for _, key := range []string{"ok", "blockedCount", "conflictCount", "touchedFiles"} {
			if field := value.Get(key); field.Kind != j.Undefined {
				ordered.Set(key, field)
			}
		}
		for _, key := range value.Keys() {
			if ordered.Get(key).Kind == j.Undefined {
				ordered.Set(key, value.Get(key))
			}
		}
		v.Set("mergeResult", ordered)
	}
	return j.Stringify(v, 0)
}

// NormalizeSeed preserves the source's closed replay projection. Runtime-only
// cost/attempt/timing facts are not reconstructed from a historical seed record.
func NormalizeSeed(r Run) *Run {
	r.ID = text16.TrimSpace(r.ID)
	if r.ID == "" {
		return nil
	}
	r.Status = strings.ToLower(text16.TrimSpace(r.Status))
	if r.Status == "blocked" || r.Status == "needs-input" {
		return nil
	}
	if r.Status == "" {
		r.Status = "completed"
	}
	r.Type = text16.TrimSpace(r.Type)
	if r.Type == "" {
		r.Type = "phase"
	}
	r.Role = text16.TrimSpace(r.Role)
	if r.Role == "" {
		r.Role = "seed"
	}
	r.Executor = text16.TrimSpace(r.Executor)
	if r.Executor == "" {
		r.Executor = "seed"
	}
	r.Label = text16.TrimSpace(r.Label)
	if r.Label == "" {
		r.Label = r.Executor
	}
	deps := []string{}
	for _, id := range r.Depends {
		if id = text16.TrimSpace(id); id != "" {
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
