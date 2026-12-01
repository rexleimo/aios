package integrations

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type EndpointFingerprint string

func NormalizeEndpoint(entry *v.Value) *v.Value {
	if entry == nil || (entry.Kind != v.Object && entry.Kind != v.Array) {
		return &v.Value{Kind: v.Null}
	}
	normalized := v.NewObject()
	for _, key := range []string{"url", "type", "command"} {
		if text := optional(entry.Get(key)); text != "" {
			normalized.Set(key, v.NewString(text))
		}
	}
	if args := entry.Get("args"); args != nil && args.Kind == v.Array {
		array := v.NewArray()
		for _, item := range args.Items {
			array.Items = append(array.Items, v.NewString(item.CoerceString()))
		}
		normalized.Set("args", array)
	}
	if env := entry.Get("env"); object(env) {
		keys := env.Keys()
		compare := collate.New(language.Und)
		sort.SliceStable(keys, func(i, j int) bool { return compare.CompareString(keys[i], keys[j]) < 0 })
		values := v.NewObject()
		for _, key := range keys {
			values.Set(key, v.NewString(env.Get(key).CoerceString()))
		}
		normalized.Set("env", values)
	}
	return normalized
}
func Fingerprint(entry *v.Value) EndpointFingerprint {
	raw, _ := NormalizeEndpoint(entry).Encode("", false)
	sum := sha256.Sum256(raw)
	return EndpointFingerprint(hex.EncodeToString(sum[:]))
}
func Classify(actual, desired, record *v.Value) *v.Value {
	actualFingerprint, desiredFingerprint := "", ""
	if actual.Truthy() {
		actualFingerprint = string(Fingerprint(actual))
	}
	if desired.Truthy() {
		desiredFingerprint = string(Fingerprint(desired))
	}
	status := "owned"
	if !actual.Truthy() {
		status = "absent"
	} else if desiredFingerprint != "" && actualFingerprint != desiredFingerprint {
		status = "conflict"
	} else if record == nil || record.Get("fingerprint").CoerceString() != actualFingerprint {
		status = "external"
	}
	return v.NewObject(v.Field("status", v.NewString(status)), v.Field("actualFingerprint", v.NewString(actualFingerprint)), v.Field("desiredFingerprint", v.NewString(desiredFingerprint)))
}
func EmptyLedger(vendor string) *v.Value {
	return v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("vendor", v.NewString(vendor)), v.Field("entries", v.NewObject()), v.Field("skill", &v.Value{Kind: v.Null}))
}
func DecodeLedger(vendor string, raw []byte) *v.Value {
	result := EmptyLedger(vendor)
	parsed, err := v.Parse([]byte(strings.TrimPrefix(text16.DecodeUTF8(raw), "\ufeff")))
	if err != nil {
		return result
	}
	schema, entries := parsed.Get("schemaVersion"), parsed.Get("entries")
	if schema == nil || schema.Kind != v.Number || schema.Numeric != 1 || !entries.Truthy() || (entries.Kind != v.Object && entries.Kind != v.Array) {
		return result
	}
	for _, key := range parsed.Keys() {
		result.Set(key, parsed.Get(key).Clone())
	}
	result.Set("vendor", v.NewString(vendor))
	return result
}
