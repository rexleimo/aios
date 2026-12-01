package integrations

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func registryError(message string) error {
	return &v.Fault{Name: "IntegrationRegistryError", Message: message}
}
func object(value *v.Value) bool { return value != nil && value.Kind == v.Object }
func optional(value *v.Value) string {
	if !value.Truthy() {
		return ""
	}
	return text16.TrimSpace(value.CoerceString())
}
func required(value *v.Value, field string) (string, error) {
	text := ""
	if value != nil && value.Kind != v.Null && value.Kind != v.Undefined {
		text = text16.TrimSpace(value.CoerceString())
	}
	if text == "" {
		return "", registryError("integration registry: " + field + " is required")
	}
	return text, nil
}
func httpsURL(value *v.Value, field string) (string, error) {
	text, err := required(value, field)
	if err != nil {
		return "", err
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Scheme == "" || (parsed.Scheme == "http" || parsed.Scheme == "https") && strings.Trim(strings.TrimPrefix(text, parsed.Scheme+":"), "/") == "" {
		return "", registryError(fmt.Sprintf("integration registry: %s must be an absolute URL (got %s)", field, text))
	}
	if strings.ToLower(parsed.Scheme) != "https" {
		return "", registryError(fmt.Sprintf("integration registry: %s must be https (got %s)", field, text))
	}
	return text, nil
}
func list(value *v.Value) *v.Value {
	result := v.NewArray()
	if value != nil && value.Kind == v.Array {
		for _, item := range value.Items {
			if text := text16.TrimSpace(item.CoerceString()); text != "" {
				result.Items = append(result.Items, v.NewString(text))
			}
		}
	}
	return result
}
func normalizeSkill(raw *v.Value, field string) (*v.Value, error) {
	if !object(raw) {
		return nil, registryError("integration registry: " + field + " must define a pinned skill object")
	}
	result := v.NewObject()
	for _, key := range []string{"repo", "commit", "sha256"} {
		text, err := required(raw.Get(key), field+"."+key)
		if err != nil {
			return nil, err
		}
		pattern, message := `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`, "must look like owner/name"
		if key == "commit" {
			text = strings.ToLower(text)
			pattern, message = `^[0-9a-f]{40}$`, "must be a 40-char commit sha"
		}
		if key == "sha256" {
			text = strings.ToLower(text)
			pattern, message = `^[0-9a-f]{64}$`, "must be a sha256 hex digest"
		}
		if !regexp.MustCompile(pattern).MatchString(text) {
			return nil, registryError(fmt.Sprintf("integration registry: %s.%s %s (got %s)", field, key, message, text))
		}
		result.Set(key, v.NewString(text))
	}
	path, err := required(raw.Get("skillPath"), field+".skillPath")
	if err != nil {
		return nil, err
	}
	install, err := required(raw.Get("installName"), field+".installName")
	if err != nil {
		return nil, err
	}
	entry := optional(raw.Get("entryFile"))
	if entry == "" {
		entry = "SKILL.md"
	}
	return v.NewObject(v.Field("repo", result.Get("repo")), v.Field("commit", result.Get("commit")), v.Field("skillPath", v.NewString(strings.TrimRight(path, "/"))), v.Field("entryFile", v.NewString(entry)), v.Field("sha256", result.Get("sha256")), v.Field("installName", v.NewString(install)), v.Field("license", v.NewString(optional(raw.Get("license"))))), nil
}
func normalizeMCP(raw *v.Value, field string) (*v.Value, error) {
	if !object(raw) {
		return nil, registryError("integration registry: " + field + " must define an mcp object")
	}
	transport, err := required(raw.Get("transport"), field+".transport")
	if err != nil {
		return nil, err
	}
	if transport != "http" {
		return nil, registryError(fmt.Sprintf("integration registry: %s.transport must be \"http\" (got %s)", field, transport))
	}
	name, err := required(raw.Get("serverName"), field+".serverName")
	if err != nil {
		return nil, err
	}
	endpoint, err := httpsURL(raw.Get("url"), field+".url")
	if err != nil {
		return nil, err
	}
	return v.NewObject(v.Field("serverName", v.NewString(name)), v.Field("url", v.NewString(endpoint)), v.Field("transport", v.NewString(transport)), v.Field("tools", list(raw.Get("tools"))), v.Field("resources", list(raw.Get("resources"))), v.Field("purpose", v.NewString(optional(raw.Get("purpose"))))), nil
}
func normalizeEnv(raw *v.Value, field string) (*v.Value, error) {
	result := v.NewArray()
	if raw == nil || raw.Kind != v.Array {
		return result, nil
	}
	for index, entry := range raw.Items {
		entryField := fmt.Sprintf("%s.env[%d]", field, index)
		if !object(entry) {
			return nil, registryError("integration registry: " + entryField + " must be an object")
		}
		name, err := required(entry.Get("name"), entryField+".name")
		if err != nil {
			return nil, err
		}
		if !regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`).MatchString(name) {
			return nil, registryError(fmt.Sprintf("integration registry: %s.name must be an env var name (got %s)", entryField, name))
		}
		issue := ""
		if entry.Get("issueUrl").Truthy() {
			issue, err = httpsURL(entry.Get("issueUrl"), entryField+".issueUrl")
			if err != nil {
				return nil, err
			}
		}
		required := entry.Get("required")
		result.Items = append(result.Items, v.NewObject(v.Field("name", v.NewString(name)), v.Field("required", v.NewBool(required != nil && required.Kind == v.Boolean && required.Bool)), v.Field("purpose", v.NewString(optional(entry.Get("purpose")))), v.Field("issueUrl", v.NewString(issue))))
	}
	return result, nil
}
func NormalizeEntry(id string, raw *v.Value) (*v.Value, error) {
	field := "integrations." + id
	if !object(raw) {
		return nil, registryError("integration registry: " + field + " must be an object")
	}
	result := v.NewObject(v.Field("id", v.NewString(id)))
	for _, key := range []string{"displayName", "vendor"} {
		text, err := required(raw.Get(key), field+"."+key)
		if err != nil {
			return nil, err
		}
		result.Set(key, v.NewString(text))
	}
	homepage, err := httpsURL(raw.Get("homepage"), field+".homepage")
	if err != nil {
		return nil, err
	}
	result.Set("homepage", v.NewString(homepage))
	docs := ""
	if raw.Get("docsIndex").Truthy() {
		docs, err = httpsURL(raw.Get("docsIndex"), field+".docsIndex")
		if err != nil {
			return nil, err
		}
	}
	result.Set("docsIndex", v.NewString(docs))
	result.Set("summary", v.NewString(optional(raw.Get("summary"))))
	env, err := normalizeEnv(raw.Get("env"), field)
	if err != nil {
		return nil, err
	}
	result.Set("env", env)
	skill, err := normalizeSkill(raw.Get("skill"), field)
	if err != nil {
		return nil, err
	}
	result.Set("skill", skill)
	mcp, err := normalizeMCP(raw.Get("mcp"), field)
	if err != nil {
		return nil, err
	}
	result.Set("mcp", mcp)
	return result, nil
}
func NormalizeRegistry(raw *v.Value) (*v.Value, error) {
	if !object(raw) {
		return nil, registryError("integration registry: root must be an object")
	}
	version := raw.Get("schemaVersion")
	if version == nil || version.Kind != v.Number || version.Numeric != 1 {
		encoded := "undefined"
		if version != nil {
			bytes, err := version.Encode("", false)
			if err != nil {
				return nil, err
			}
			encoded = string(bytes)
		}
		return nil, registryError("integration registry: unsupported schemaVersion " + encoded + " (expected 1)")
	}
	source := raw.Get("integrations")
	if !object(source) {
		return nil, registryError("integration registry: integrations must be an object")
	}
	integrations := v.NewObject()
	names := map[string]bool{}
	for _, id := range source.Keys() {
		entry, err := NormalizeEntry(id, source.Get(id))
		if err != nil {
			return nil, err
		}
		name := entry.Get("mcp").Get("serverName").Text
		if names[name] {
			return nil, registryError("integration registry: duplicate mcp.serverName " + name)
		}
		names[name] = true
		integrations.Set(id, entry)
	}
	return v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("integrations", integrations)), nil
}
