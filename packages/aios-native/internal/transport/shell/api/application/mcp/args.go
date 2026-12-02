package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var revisionPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func writes(action string) bool { return action == "add" || action == "remove" || action == "adopt" }

func marshalCompact(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0 && !math.IsNaN(v)
	case int:
		return v != 0
	default:
		return true
	}
}

func boolField(obj map[string]any, key string) bool {
	v, _ := obj[key].(bool)
	return v
}

func stringifyValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		if math.Trunc(v) == v && math.Abs(v) < 1e15 {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func build(action string, body map[string]any, landings []any) ([]string, error) {
	if !writes(action) && action != "doctor" {
		return nil, fmt.Errorf("unknown action")
	}
	client, _ := body["client"].(string)
	known := false
	for _, raw := range landings {
		landing, _ := raw.(map[string]any)
		if id, _ := landing["clientId"].(string); id == client {
			known = true
		}
	}
	if action == "doctor" {
		if client != "" && !known {
			return nil, fmt.Errorf("unknown client")
		}
		args := []string{"mcp", "doctor"}
		if client != "" {
			args = append(args, "--client", client)
		}
		return append(args, "--json"), nil
	}
	name, _ := body["name"].(string)
	if !namePattern.MatchString(name) {
		return nil, fmt.Errorf("invalid server name")
	}
	if client == "" || !known {
		return nil, fmt.Errorf("unknown client")
	}
	scopeText := "home"
	if scopeVal, exists := body["scope"]; exists {
		if scopeVal == nil {
			scopeText = "null"
		} else {
			scopeText = stringifyValue(scopeVal)
		}
	}
	if scopeText != "home" && scopeText != "project" {
		return nil, fmt.Errorf("invalid scope")
	}
	found := false
	for _, raw := range landings {
		landing, _ := raw.(map[string]any)
		cid, _ := landing["clientId"].(string)
		sc, _ := landing["scope"].(string)
		if cid == client && sc == scopeText {
			found = true
			if writable, ok := landing["writable"].(bool); ok && !writable {
				return nil, fmt.Errorf("landing-not-writable")
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("unknown landing")
	}
	args := []string{"mcp", action, name, "--client", client, "--scope", scopeText}
	if action == "add" {
		entry, ok := body["entry"].(map[string]any)
		if !ok || entry == nil {
			return nil, fmt.Errorf("entry must be a JSON object")
		}
		raw, err := marshalCompact(entry)
		if err != nil {
			return nil, err
		}
		if len(raw) > 8192 {
			return nil, fmt.Errorf("entry exceeds 8192 bytes")
		}
		args = append(args, "--entry", string(raw))
	}
	for _, flag := range []struct{ key, arg string }{{"dryRun", "--dry-run"}, {"adopt", "--adopt"}, {"restore", "--restore"}, {"force", "--force"}} {
		if boolField(body, flag.key) {
			args = append(args, flag.arg)
		}
	}
	return append(args, "--json"), nil
}
