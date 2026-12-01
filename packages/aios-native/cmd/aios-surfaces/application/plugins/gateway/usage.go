package gateway

import (
	"math"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

var usageKeys = []string{"input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens"}

func EmptyUsageAggregate() j.Value {
	tokens := j.Obj()
	for _, key := range usageKeys {
		tokens.Set(key, j.Num(0))
	}
	return j.Obj(j.Field("calls", j.Num(0)), j.Field("errors", j.Num(0)), j.Field("tokens", tokens), j.Field("byModel", j.Obj()))
}
func numeric(v j.Value) (float64, error) {
	if err := v.CheckCoercion(); err != nil {
		return 0, err
	}
	n := v.JSNumber()
	if math.IsNaN(n) || n == 0 {
		return 0, nil
	}
	return n, nil
}
func AggregateUsageRow(aggregate, row j.Value) (j.Value, error) {
	if row.Kind != j.Object && row.Kind != j.Array {
		return aggregate, nil
	}
	tokens := j.Obj()
	oldTokens := aggregate.Get("tokens")
	for _, key := range oldTokens.Keys() {
		tokens.Set(key, oldTokens.Get(key))
	}
	for _, key := range usageKeys {
		n, err := numeric(tokens.Get(key))
		if err != nil {
			return j.Value{}, err
		}
		tokens.Set(key, j.Num(n))
	}
	usage := row.Get("usage")
	if usage.Kind != j.Object && usage.Kind != j.Array {
		usage = j.Obj()
	}
	values := []j.Value{
		j.Coalesce(usage.Get("input_tokens"), usage.Get("prompt_tokens")),
		j.Coalesce(usage.Get("output_tokens"), usage.Get("completion_tokens")),
		j.Coalesce(usage.Get("cached_tokens"), usage.Get("cache_read_tokens"), usage.Get("prompt_tokens_details").Get("cached_tokens")),
		j.Coalesce(usage.Get("cache_write_tokens"), usage.Get("prompt_tokens_details").Get("cache_write_tokens")),
	}
	amounts := make([]float64, 4)
	for i, key := range usageKeys {
		n, err := numeric(values[i])
		if err != nil {
			return j.Value{}, err
		}
		amounts[i] = n
		tokens.Set(key, j.Num(tokens.Get(key).Num+n))
	}
	byModel := j.Obj()
	for _, key := range aggregate.Get("byModel").Keys() {
		byModel.Set(key, aggregate.Get("byModel").Get(key))
	}
	model := j.First(row.Get("modelId"), j.Str("unknown"))
	if err := model.CheckCoercion(); err != nil {
		return j.Value{}, err
	}
	name := model.JSString()
	previous := byModel.Get(name)
	inherited := false
	for _, key := range []string{"constructor", "toString", "valueOf", "hasOwnProperty", "isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__", "__proto__"} {
		if name == key {
			inherited = true
		}
	}
	own := false
	for _, key := range byModel.Keys() {
		if key == name {
			own = true
		}
	}
	if !previous.Truthy() && (!inherited || own) {
		previous = j.Obj(j.Field("calls", j.Num(0)), j.Field("tokens", j.Num(0)))
	}
	// The source uses + directly for per-model counts; preserve JS string
	// concatenation if an explicitly supplied aggregate has nonnumeric fields.
	add := func(a j.Value, b float64) j.Value {
		if a.Kind == j.String || a.Kind == j.Object || a.Kind == j.Array {
			return j.Str(a.JSString() + j.NumberString(b))
		}
		return j.Num(a.JSNumber() + b)
	}
	if err := previous.Get("calls").CheckCoercion(); err != nil {
		return j.Value{}, err
	}
	if err := previous.Get("tokens").CheckCoercion(); err != nil {
		return j.Value{}, err
	}
	if name != "__proto__" || own {
		byModel.Set(name, j.Obj(j.Field("calls", add(previous.Get("calls"), 1)), j.Field("tokens", add(add(previous.Get("tokens"), amounts[0]), amounts[1]))))
	}
	calls, err := numeric(aggregate.Get("calls"))
	if err != nil {
		return j.Value{}, err
	}
	errors, err := numeric(aggregate.Get("errors"))
	if err != nil {
		return j.Value{}, err
	}
	status, err := numeric(row.Get("status"))
	if err != nil {
		return j.Value{}, err
	}
	if status >= 400 || row.Get("error").Truthy() {
		errors++
	}
	return j.Obj(j.Field("calls", j.Num(calls+1)), j.Field("errors", j.Num(errors)), j.Field("tokens", tokens), j.Field("byModel", byModel)), nil
}
func CacheHitRate(aggregate j.Value) (float64, error) {
	read, err := numeric(aggregate.Get("tokens").Get("input_tokens"))
	if err != nil {
		return 0, err
	}
	cached, err := numeric(aggregate.Get("tokens").Get("cache_read_tokens"))
	if err != nil {
		return 0, err
	}
	if total := read + cached; total > 0 {
		return cached / total, nil
	}
	return 0, nil
}
