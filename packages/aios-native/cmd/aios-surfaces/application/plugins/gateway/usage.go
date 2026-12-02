package gateway

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

var usageKeys = []string{"input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens"}

func EmptyUsageAggregate() map[string]any {
	tokens := map[string]any{}
	for _, key := range usageKeys {
		tokens[key] = float64(0)
	}
	return map[string]any{
		"calls":   float64(0),
		"errors":  float64(0),
		"tokens":  tokens,
		"byModel": map[string]any{},
	}
}

func asObject(v any) (map[string]any, bool) {
	if m, ok := v.(map[string]any); ok && m != nil {
		return m, true
	}
	return nil, false
}

func numeric(v any) float64 {
	switch x := v.(type) {
	case nil:
		return 0
	case float64:
		if math.IsNaN(x) || x == 0 {
			return 0
		}
		return x
	case float32:
		n := float64(x)
		if math.IsNaN(n) || n == 0 {
			return 0
		}
		return n
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		trimmed := strings.TrimSpace(x)
		if trimmed == "" {
			return 0
		}
		n, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(n) || n == 0 {
			return 0
		}
		return n
	default:
		return 0
	}
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	case string:
		return x != ""
	default:
		return true
	}
}

func coalesce(values ...any) any {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func nestedGet(m map[string]any, keys ...string) any {
	var cur any = m
	for _, key := range keys {
		obj, ok := asObject(cur)
		if !ok {
			return nil
		}
		cur = obj[key]
	}
	return cur
}

func AggregateUsageRow(aggregate map[string]any, row any) (map[string]any, error) {
	rowObj, ok := asObject(row)
	if !ok {
		return aggregate, nil
	}
	tokens := map[string]any{}
	if oldTokens, ok := asObject(aggregate["tokens"]); ok {
		for key, val := range oldTokens {
			tokens[key] = val
		}
	}
	for _, key := range usageKeys {
		tokens[key] = numeric(tokens[key])
	}
	usage, _ := asObject(rowObj["usage"])
	if usage == nil {
		usage = map[string]any{}
	}
	values := []any{
		coalesce(usage["input_tokens"], usage["prompt_tokens"]),
		coalesce(usage["output_tokens"], usage["completion_tokens"]),
		coalesce(usage["cached_tokens"], usage["cache_read_tokens"], nestedGet(usage, "prompt_tokens_details", "cached_tokens")),
		coalesce(usage["cache_write_tokens"], nestedGet(usage, "prompt_tokens_details", "cache_write_tokens")),
	}
	amounts := make([]float64, 4)
	for i, key := range usageKeys {
		n := numeric(values[i])
		amounts[i] = n
		tokens[key] = numeric(tokens[key]) + n
	}
	byModel := map[string]any{}
	if oldByModel, ok := asObject(aggregate["byModel"]); ok {
		for key, val := range oldByModel {
			byModel[key] = val
		}
	}
	model := rowObj["modelId"]
	name := "unknown"
	if truthy(model) {
		name = fmt.Sprint(model)
	}
	prevObj, _ := asObject(byModel[name])
	if prevObj == nil {
		prevObj = map[string]any{"calls": float64(0), "tokens": float64(0)}
	}
	if name != "__proto__" {
		byModel[name] = map[string]any{
			"calls":  numeric(prevObj["calls"]) + 1,
			"tokens": numeric(prevObj["tokens"]) + amounts[0] + amounts[1],
		}
	}
	calls := numeric(aggregate["calls"])
	errors := numeric(aggregate["errors"])
	status := numeric(rowObj["status"])
	if status >= 400 || truthy(rowObj["error"]) {
		errors++
	}
	return map[string]any{
		"calls":   calls + 1,
		"errors":  errors,
		"tokens":  tokens,
		"byModel": byModel,
	}, nil
}

func CacheHitRate(aggregate map[string]any) (float64, error) {
	read := numeric(nestedGet(aggregate, "tokens", "input_tokens"))
	cached := numeric(nestedGet(aggregate, "tokens", "cache_read_tokens"))
	if total := read + cached; total > 0 {
		return cached / total, nil
	}
	return 0, nil
}
