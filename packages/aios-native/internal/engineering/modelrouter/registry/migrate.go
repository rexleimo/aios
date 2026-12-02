package registry

import (
	"fmt"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

// Migrate upgrades only declared assignment fields. Catalog/model/group IDs and
// unknown metadata remain literal, including identifiers named auto or group:x.
func Migrate(document p.Value) (out p.Value, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if e, ok := failure.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", failure)
			}
		}
	}()
	Persisted(p.Null(), document)
	convert := func(v p.Value) p.Value {
		target := Persisted(v, document)
		if target == nil {
			return v
		}
		return p.Str(target.Ref)
	}
	var assignments func(p.Value) p.Value
	assignments = func(value p.Value) p.Value {
		if value.Kind == p.StringKind {
			return convert(value)
		}
		out := Clone(value)
		if out.Kind == p.ArrayKind {
			for i, v := range out.Items {
				out.Items[i] = assignments(v)
			}
		} else if out.Kind == p.ObjectKind {
			for _, key := range out.Keys() {
				out.Set(key, assignments(out.Get(key)))
			}
		}
		return out
	}
	record := func(value p.Value, field string) p.Value {
		out := Clone(value)
		if out.Kind != p.ObjectKind {
			return out
		}
		if out.Get(field).Kind != p.Missing {
			out.Set(field, convert(out.Get(field)))
		}
		fallback := out.Get("fallback")
		if fallback.Kind == p.ArrayKind {
			for i, v := range fallback.Items {
				fallback.Items[i] = convert(v)
			}
			out.Set("fallback", fallback)
		}
		return out
	}
	out = Clone(document)
	if out.Get("activeModel").Kind != p.Missing {
		out.Set("activeModel", convert(out.Get("activeModel")))
	}
	for _, field := range []string{"clientDefaults", "envModels"} {
		if v := out.Get(field); v.Truthy() {
			out.Set(field, assignments(v))
		}
	}
	if matrix := out.Get("clientRoleMatrix"); matrix.Truthy() {
		for _, field := range []string{"default", "clients"} {
			if v := matrix.Get(field); v.Truthy() {
				matrix.Set(field, assignments(v))
			}
		}
		out.Set("clientRoleMatrix", matrix)
	}
	if roles := out.Get("roleDefaults"); roles.Truthy() {
		for _, role := range roles.Keys() {
			roles.Set(role, record(roles.Get(role), "preferredModel"))
		}
		out.Set("roleDefaults", roles)
	}
	if rules := out.Get("routingRules"); rules.Kind == p.ArrayKind {
		for i, row := range rules.Items {
			rules.Items[i] = record(row, "primary")
		}
		out.Set("routingRules", rules)
	}
	if intents := out.Get("intentRouting"); intents.Get("intents").Kind == p.ArrayKind {
		rows := intents.Get("intents")
		for i, row := range rows.Items {
			rows.Items[i] = record(row, "modelId")
		}
		intents.Set("intents", rows)
		out.Set("intentRouting", intents)
	}
	out.Set("targetRefVersion", p.Num(1))
	return out, nil
}
