// Package plugins owns extension admission and contribution policy. External
// interpreters execute user code; they never implement AIOS registry policy.
package plugins

import (
	"fmt"
	"regexp"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

var contributionKinds = []string{"panels", "integrations", "providers", "actions", "middleware", "clients", "onUsage"}
var pluginID = regexp.MustCompile(`^[a-z][a-z0-9._-]*$`)
var pluginVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(?:[-+][A-Za-z0-9._-]+)?$`)

type ManifestError struct{ Message string }

func (e *ManifestError) Error() string { return e.Message }
func manifestError(format string, args ...any) error {
	return &ManifestError{Message: fmt.Sprintf("plugin manifest: "+format, args...)}
}

func NormalizeManifest(raw *v.Value) (*v.Value, error) {
	if raw == nil || raw.Kind != v.Object {
		return nil, manifestError("root must be an object")
	}
	if version := raw.Get("schemaVersion"); version == nil || version.Kind != v.Number || version.Numeric != 1 {
		return nil, manifestError("unsupported schemaVersion %s (expected 1)", jsonString(raw.Get("schemaVersion")))
	}
	id, version := nullishText(raw.Get("id")), nullishText(raw.Get("version"))
	if id == "" {
		return nil, manifestError("id is required")
	}
	if !pluginID.MatchString(id) {
		return nil, manifestError("id must match /^[a-z][a-z0-9._-]*$/u (got %s)", id)
	}
	if version == "" {
		return nil, manifestError("version is required")
	}
	if !pluginVersion.MatchString(version) {
		return nil, manifestError("version must be semver-like (got %s)", version)
	}
	contributions := v.NewObject()
	if c := raw.Get("contributes"); c != nil && c.Kind != v.Undefined && c.Kind != v.Null {
		if c.Kind != v.Object {
			return nil, manifestError("contributes must be an object")
		}
		for _, key := range c.Keys() {
			known := false
			for _, kind := range contributionKinds {
				known = known || key == kind
			}
			if !known {
				return nil, manifestError("contributes has unknown key %s", key)
			}
		}
		for _, key := range contributionKinds {
			value := c.Get(key)
			if value == nil || value.Kind == v.Undefined {
				continue
			}
			if value.Kind != v.Array {
				return nil, manifestError("contributes.%s must be an array", key)
			}
			contributions.Set(key, value.Clone())
		}
	}
	out := v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("id", v.NewString(id)), v.Field("version", v.NewString(version)), v.Field("contributes", contributions))
	for _, key := range []string{"permissions", "lifecycle", "evidence"} {
		if value := raw.Get(key); value != nil && value.Kind != v.Undefined {
			out.Set(key, value.Clone())
		}
	}
	return out, nil
}

func nullishText(value *v.Value) string {
	if value == nil || value.Kind == v.Null || value.Kind == v.Undefined {
		return ""
	}
	return strings.TrimSpace(value.CoerceString())
}
func truthyText(value *v.Value) string {
	if !value.Truthy() {
		return ""
	}
	return strings.TrimSpace(value.CoerceString())
}
func jsonString(value *v.Value) string {
	if value == nil || value.Kind == v.Undefined {
		return "undefined"
	}
	bytes, _ := value.Encode("", false)
	return string(bytes)
}
