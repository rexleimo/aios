package registry

import (
	"fmt"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// Migrate upgrades only declared assignment fields. Catalog/model/group IDs and
// unknown metadata remain literal, including identifiers named auto or group:x.
func Migrate(document j.Value) (out j.Value, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if e, ok := failure.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", failure)
			}
		}
	}()
	Persisted(j.Value{Kind: j.Null}, document)
	convert := func(v j.Value) j.Value {
		target := Persisted(v, document)
		if target == nil {
			return v
		}
		return j.Str(target.Ref)
	}
	var assignments func(j.Value) j.Value
	assignments = func(value j.Value) j.Value {
		if value.Kind == j.String {
			return convert(value)
		}
		out := Clone(value)
		if out.Kind == j.Array {
			for i, v := range out.Items {
				out.Items[i] = assignments(v)
			}
		} else if out.Kind == j.Object {
			for _, key := range out.Keys() {
				out.Set(key, assignments(out.Get(key)))
			}
		}
		return out
	}
	record := func(value j.Value, field string) j.Value {
		out := Clone(value)
		if out.Kind != j.Object {
			return out
		}
		if out.Get(field).Kind != j.Undefined {
			out.Set(field, convert(out.Get(field)))
		}
		fallback := out.Get("fallback")
		if fallback.Kind == j.Array {
			for i, v := range fallback.Items {
				fallback.Items[i] = convert(v)
			}
			out.Set("fallback", fallback)
		}
		return out
	}
	out = Clone(document)
	if out.Get("activeModel").Kind != j.Undefined {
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
	if rules := out.Get("routingRules"); rules.Kind == j.Array {
		for i, row := range rules.Items {
			rules.Items[i] = record(row, "primary")
		}
		out.Set("routingRules", rules)
	}
	if intents := out.Get("intentRouting"); intents.Get("intents").Kind == j.Array {
		rows := intents.Get("intents")
		for i, row := range rows.Items {
			rows.Items[i] = record(row, "modelId")
		}
		intents.Set("intents", rows)
		out.Set("intentRouting", intents)
	}
	out.Set("targetRefVersion", j.Num(1))
	return out, nil
}
