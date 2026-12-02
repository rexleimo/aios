package manage

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

var identifier = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9._-]{0,127}$`)
var revision = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Handler struct{ Capability capability.Port }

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

func build(body, inventory map[string]any) ([]string, bool, error) {
	resource, _ := body["resource"].(string)
	action, _ := body["action"].(string)
	if resource == "agents" {
		if action == "doctor" {
			return []string{"agents", "doctor", "--json"}, false, nil
		}
		return nil, false, fmt.Errorf("unsupported agent action")
	}
	if resource != "skills" && resource != "integrations" {
		return nil, false, fmt.Errorf("unknown management resource or action")
	}
	clients := []string{}
	seen := map[string]bool{}
	rawClients, _ := body["clients"].([]any)
	invClients, _ := inventory["clients"].([]any)
	for _, rawClient := range rawClients {
		client, ok := rawClient.(string)
		if !ok {
			return nil, false, fmt.Errorf("choose known clients")
		}
		known := false
		for _, candidate := range invClients {
			candMap, _ := candidate.(map[string]any)
			if candID, _ := candMap["id"].(string); candID == client {
				known = true
			}
		}
		if !known {
			return nil, false, fmt.Errorf("choose known clients")
		}
		if !seen[client] {
			seen[client] = true
			clients = append(clients, client)
		}
	}
	if len(clients) == 0 {
		return nil, false, fmt.Errorf("choose known clients")
	}
	name, nameOK := body["name"].(string)
	validName := nameOK && identifier.MatchString(name) && name != ".."
	dry, _ := body["dryRun"].(bool)
	if resource == "skills" {
		if action != "install" && action != "sync" && action != "remove" {
			return nil, false, fmt.Errorf("unknown skill action")
		}
		if !validName {
			return nil, false, fmt.Errorf("invalid skill name")
		}
		kind, _ := body["kind"].(string)
		scope, _ := body["scope"].(string)
		if kind != "builtin" && kind != "external" {
			return nil, false, fmt.Errorf("invalid source kind")
		}
		if scope != "global" && scope != "project" {
			return nil, false, fmt.Errorf("invalid scope")
		}
		sourceStr := ""
		if sourceVal, hasSource := body["source"]; hasSource {
			var ok bool
			sourceStr, ok = sourceVal.(string)
			if !ok || utf8.RuneCountInString(sourceStr) > 2048 || strings.HasPrefix(sourceStr, "-") {
				return nil, false, fmt.Errorf("invalid source")
			}
		}
		args := []string{"skill", action, name, "--client", strings.Join(clients, ","), "--scope", scope, "--kind", kind, "--json"}
		if sourceStr != "" {
			args = append(args, "--source", sourceStr)
		}
		if dry {
			args = append(args, "--dry-run")
		}
		if revVal, hasRev := body["expectedRevision"]; hasRev {
			revStr, ok := revVal.(string)
			if !ok || !revision.MatchString(revStr) {
				return nil, false, fmt.Errorf("invalid preview revision")
			}
			args = append(args, "--expected-revision", revStr)
		}
		return args, !dry, nil
	}
	if (action != "add" && action != "remove" && action != "doctor") || !validName {
		return nil, false, fmt.Errorf("invalid integration action")
	}
	args := []string{"integration", action, name, "--client", strings.Join(clients, ","), "--json"}
	if dry && action != "doctor" {
		args = append(args, "--dry-run")
	}
	return args, action != "doctor" && !dry, nil
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The source uses Response.json, whose default type omits charset.
	w.Header().Set("content-type", "application/json")
	if r.Method == "GET" {
		resource := r.URL.Query().Get("resource")
		if resource == "" {
			resource = "skills"
		}
		commands := map[string]string{"skills": "skill", "agents": "agents", "integrations": "integration"}
		command, ok := commands[resource]
		if !ok {
			wire.JSON(w, 400, map[string]any{"error": "unknown resource"}, true)
			return
		}
		result := capability.JSON(r.Context(), h.Capability, []string{command, "list", "--json"})
		status := 502
		if ok, _ := result["ok"].(bool); ok {
			status = 200
		}
		wire.JSON(w, status, result, true)
		return
	}
	body, err := wire.ReadObject(r, 0)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"error": "expected a JSON object"}, true)
		return
	}
	inventory := map[string]any{}
	resource, _ := body["resource"].(string)
	if resource == "skills" || resource == "integrations" {
		listed := capability.JSON(r.Context(), h.Capability, []string{"skill", "list", "--json"})
		listedOK, _ := listed["ok"].(bool)
		inv, invIsMap := listed["data"].(map[string]any)
		invOK, _ := inv["ok"].(bool)
		_, clientsIsArr := inv["clients"].([]any)
		if !listedOK || !invIsMap || !invOK || !clientsIsArr {
			if listedOK {
				failure := inv["error"]
				if !truthy(failure) {
					failure = "invalid skill inventory"
				}
				listed = map[string]any{"ok": false, "error": failure}
			}
			wire.JSON(w, 502, listed, true)
			return
		}
		inventory = inv
	}
	args, writes, err := build(body, inventory)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"error": err.Error()}, true)
		return
	}
	if confirm, _ := body["confirm"].(bool); writes && !confirm {
		wire.JSON(w, 409, map[string]any{"error": "confirmation-required"}, true)
		return
	}
	if writes && resource == "skills" && !truthy(body["expectedRevision"]) {
		wire.JSON(w, 409, map[string]any{"error": "preview-required"}, true)
		return
	}
	result := capability.JSON(r.Context(), h.Capability, args)
	status := 502
	if ok, _ := result["ok"].(bool); ok {
		status = 200
	}
	wire.JSON(w, status, result, true)
}
