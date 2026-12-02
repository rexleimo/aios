package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strconv"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func obj(fields ...v.Member) *v.Value           { return v.NewObject(fields...) }
func str(s string) *v.Value                     { return v.NewString(s) }
func field(key string, value *v.Value) v.Member { return v.Field(key, value) }
func text(value *v.Value, key string) string {
	value = value.Get(key)
	if value == nil {
		return ""
	}
	return value.CoerceString()
}
func array(items []string) *v.Value {
	result := v.NewArray()
	for _, item := range items {
		result.Items = append(result.Items, str(item))
	}
	return result
}
func stringsOf(value *v.Value) []string {
	result := []string{}
	if value != nil {
		for _, item := range value.Items {
			result = append(result, item.CoerceString())
		}
	}
	return result
}
func Fingerprint(value *v.Value) string {
	if value == nil {
		value = &v.Value{Kind: v.Null}
	}
	raw, _ := value.Encode("", true)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func Classify(actual, desired, record *v.Value) *v.Value {
	a, d := "", ""
	if actual.Truthy() {
		a = Fingerprint(actual)
	}
	if desired.Truthy() {
		d = Fingerprint(desired)
	}
	status := "owned"
	if !actual.Truthy() {
		status = "absent"
	} else if record == nil {
		status = "external"
	} else if text(record, "fingerprint") != a {
		status = "kept-differs"
	} else if d != "" && d != a {
		status = "conflict"
	}
	result := obj(field("status", str(status)), field("actualFingerprint", str(a)), field("desiredFingerprint", str(d)))
	if status == "kept-differs" || status == "conflict" {
		result.Set("ledgerFingerprint", record.Get("fingerprint"))
	}
	if status == "kept-differs" {
		result.Set("reason", str("entry-changed-after-aios-registration"))
	}
	if status == "owned" || status == "kept-differs" {
		origin := text(record, "origin")
		if origin == "" {
			origin = "aios"
		}
		result.Set("origin", str(origin))
	}
	return result
}
func Normalize(client string, entry *v.Value) *v.Value {
	out := entry.Clone()
	renamed := v.NewArray()
	result := obj(field("ok", v.NewBool(true)), field("entry", out), field("renamed", renamed))
	target := ""
	scale := false
	switch client {
	case "gemini":
		target = "timeout"
		scale = true
	case "zcode":
		target = "timeoutMs"
		scale = true
	case "codex", "grok":
		target = "startup_timeout_sec"
	}
	if out == nil || out.Kind != v.Object || target == "" || out.Get("startupTimeoutSec") == nil {
		return result
	}
	value := out.Get("startupTimeoutSec")
	rule := "rename"
	if scale {
		numeric := numericValue(value)
		if math.IsNaN(numeric) || math.IsInf(numeric, 0) {
			result.Set("ok", v.NewBool(false))
			result.Set("reason", str("transform-not-numeric"))
			result.Set("field", str("startupTimeoutSec"))
			result.Set("value", str(value.CoerceString()))
			return result
		}
		value = v.NewNumber(math.Floor(numeric*1000 + 0.5))
		rule = "x1000"
	}
	if previous := out.Get(target); previous != nil && !v.Equal(previous, value) {
		result.Set("ok", v.NewBool(false))
		result.Set("reason", str("transform-target-conflict"))
		result.Set("field", str(target))
		result.Set("conflictFrom", str("startupTimeoutSec"))
		return result
	}
	out.Delete("startupTimeoutSec")
	out.Set(target, value)
	renamed.Items = append(renamed.Items, obj(field("from", str("startupTimeoutSec")), field("to", str(target)), field("rule", str(rule))))
	return result
}
func numericValue(value *v.Value) float64 {
	if value == nil {
		return math.NaN()
	}
	switch value.Kind {
	case v.Null:
		return 0
	case v.Number:
		return value.Numeric
	case v.Boolean:
		if value.Bool {
			return 1
		}
		return 0
	case v.String, v.Array:
		trimmed := strings.TrimSpace(value.CoerceString())
		if trimmed == "" {
			return 0
		}
		n, err := strconv.ParseFloat(trimmed, 64)
		if err != nil {
			return math.NaN()
		}
		return n
	default:
		return math.NaN()
	}
}
func EntryClass(client, name string, browser bool) *v.Value {
	kind := map[string]string{"code-review-graph": "crg", "mcp-browser-use": "browser", "aios-auth-tools": "auth", "aios-shell": "shell", "headroom": "headroom", "aios-memory": "memory", "aios-bridge": "bridge"}[strings.TrimSpace(name)]
	if kind == "" {
		kind = "user-defined"
	}
	result := obj(field("ok", v.NewBool(true)), field("entryClass", str(kind)), field("reason", str("ok")), field("policy", str("")), field("policyRef", str("")))
	if client == "pi" && (kind == "shell" || kind == "auth") {
		result.Set("ok", v.NewBool(false))
		result.Set("reason", str("class-denied:"+kind))
		result.Set("policy", str("Shell and auth stay out: a shell MCP tool would bypass the AIOS Pi safety gate, and auth stays niche."))
		result.Set("policyRef", str("scripts/lib/tooling/components/integrations/pi/mcp-adapter.mjs:21-22"))
	}
	if client == "pi" && kind == "browser" && !browser {
		result.Set("ok", v.NewBool(false))
		result.Set("reason", str("browser-runtime-not-installed"))
		result.Set("policy", str("The browser server joins them once the caller states the runtime is installed, so the Pi-global file never advertises a server that cannot start."))
		result.Set("policyRef", str("scripts/lib/tooling/components/integrations/pi/mcp-adapter.mjs:78-81"))
	}
	return result
}
