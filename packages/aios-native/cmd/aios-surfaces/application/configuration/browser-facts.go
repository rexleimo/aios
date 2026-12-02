package configuration

import (
	"math"
	"path/filepath"
	"strconv"
	"strings"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

// Browser normalization is the original managed-entry allowlist operation. MCP
// console admission remains the separate strict Normalize policy in mcp.
func NormalizeBrowserEntry(client string, entry *v.Value) (*v.Value, error) {
	known := map[string]bool{"codex": true, "claude": true, "gemini": true, "opencode": true, "hermes": true, "grok": true, "workbuddy": true, "pi": true, "zcode": true, "qoder": true, "mcp-server": true}
	if !known[client] {
		return nil, Failure("INVALID_REQUEST", "unknown canonical clientId: "+client, 400)
	}
	if entry == nil {
		return nil, Failure("INVALID_REQUEST", "missing required field: entry", 400)
	}
	if entry.Kind != v.Object || (client != "gemini" && client != "zcode") {
		return entry.Clone(), nil
	}
	fields := []string{"type", "command", "args", "cwd", "env", "url", "headers", "trust", "timeout", "description", "includeTools", "excludeTools"}
	timeout := "timeout"
	if client == "zcode" {
		fields = []string{"type", "command", "args", "cwd", "env", "url", "headers", "enabled", "timeoutMs", "protocolVersion", "oauth"}
		timeout = "timeoutMs"
	}
	result := v.NewObject()
	for _, key := range fields {
		if value := entry.Get(key); value != nil && value.Kind != v.Undefined {
			result.Set(key, value.Clone())
		}
	}
	seconds := math.NaN()
	if value := entry.Get("startupTimeoutSec"); value != nil {
		switch value.Kind {
		case v.Null:
			seconds = 0
		case v.Boolean:
			if value.Bool {
				seconds = 1
			} else {
				seconds = 0
			}
		case v.Number:
			seconds = value.Numeric
		default:
			trimmed := strings.TrimSpace(value.CoerceString())
			if parsed, err := strconv.ParseFloat(trimmed, 64); err == nil {
				seconds = parsed
			} else if strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X") || strings.HasPrefix(trimmed, "0o") || strings.HasPrefix(trimmed, "0O") || strings.HasPrefix(trimmed, "0b") || strings.HasPrefix(trimmed, "0B") {
				if parsed, err := strconv.ParseUint(trimmed, 0, 64); err == nil {
					seconds = float64(parsed)
				}
			}
		}
	}
	if !math.IsNaN(seconds) && !math.IsInf(seconds, 0) && seconds > 0 && result.Get(timeout) == nil {
		result.Set(timeout, v.NewNumber(math.Floor(seconds*1000+0.5)))
	}
	return result, nil
}

func (catalog *DeclaredCatalog) BrowserTargets(root, project string, homes map[string]string, exists func(string) bool) (*v.Value, *v.Value, error) {
	targets, skipped := v.NewArray(), v.NewArray()
	seen := map[string]bool{}
	add := func(file, client, scope, format, namespace string, create bool, rootKeys []RootKey) {
		file = filepath.Clean(file)
		if seen[file] {
			return
		}
		seen[file] = true
		if !create && !exists(file) {
			skipped.Items = append(skipped.Items, v.NewObject(v.Field("path", v.NewString(file)), v.Field("clientId", v.NewString(client)), v.Field("scope", v.NewString(scope)), v.Field("reason", v.NewString("landing-file-missing"))))
			return
		}
		keys := v.NewArray()
		for _, key := range rootKeys {
			row := v.NewObject(v.Field("path", v.NewString(key.Path)))
			if key.CreateWith != nil {
				row.Set("createWith", key.CreateWith.Clone())
			}
			keys.Items = append(keys.Items, row)
		}
		targets.Items = append(targets.Items, v.NewObject(v.Field("path", v.NewString(file)), v.Field("clientId", v.NewString(client)), v.Field("scope", v.NewString(scope)), v.Field("format", v.NewString(format)), v.Field("entryPath", v.NewString(namespace)), v.Field("createIfMissing", v.NewBool(create)), v.Field("requiresRootKeys", keys)))
	}
	add(filepath.Join(root, "mcp-server", ".mcp.json"), "mcp-server", "project", "json", "mcpServers", true, nil)
	for _, client := range catalog.targets.Keys() {
		desc := catalog.targets.Get(client)
		for _, scope := range desc.Get("scopes").Items {
			kind := scope.Get("scope").Text
			base := project
			if kind == "home" {
				base = homes[client]
			}
			base = strings.TrimSpace(base)
			if base == "" {
				continue
			}
			format, namespace := scope.Get("format"), scope.Get("namespace")
			if !format.Truthy() {
				format = desc.Get("format")
			}
			if !namespace.Truthy() {
				namespace = desc.Get("namespace")
			}
			create := kind == "project"
			if explicit := scope.Get("createIfMissing"); explicit != nil && explicit.Kind != v.Null {
				create = explicit.Truthy()
			}
			landing, err := catalog.Resolve(client, kind, nil)
			if err != nil {
				return nil, nil, err
			}
			add(filepath.Join(base, scope.Get("file").Text), client, kind, format.Text, namespace.Text, create, landing.RequiresRootKeys)
		}
	}
	return targets, skipped, nil
}

func PathUnder(candidate, prefix string, windows bool) bool {
	normalize := func(value string) string {
		value = strings.ReplaceAll(value, "\\", "/")
		for strings.Contains(value, "//") {
			value = strings.ReplaceAll(value, "//", "/")
		}
		value = strings.TrimRight(value, "/")
		if windows {
			value = strings.ToLower(value)
		}
		return value
	}
	candidate, prefix = normalize(candidate), normalize(prefix)
	return prefix != "" && candidate != prefix && strings.HasPrefix(candidate, prefix+"/")
}
