package manage

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/capability"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell/api/wire"
)

var identifier = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9._-]{0,127}$`)
var revision = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Handler struct{ Capability capability.Port }

func build(body, inventory j.Value) ([]string, bool, error) {
	resource, action := body.Get("resource").Text, body.Get("action").Text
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
	for _, client := range body.Get("clients").Items {
		if client.Kind != j.String {
			return nil, false, fmt.Errorf("choose known clients")
		}
		known := false
		for _, candidate := range inventory.Get("clients").Items {
			if candidate.Get("id").Text == client.Text {
				known = true
			}
		}
		if !known {
			return nil, false, fmt.Errorf("choose known clients")
		}
		if !seen[client.Text] {
			seen[client.Text] = true
			clients = append(clients, client.Text)
		}
	}
	if len(clients) == 0 {
		return nil, false, fmt.Errorf("choose known clients")
	}
	name := body.Get("name")
	validName := name.Kind == j.String && identifier.MatchString(name.Text) && name.Text != ".."
	dry := body.Get("dryRun").Bool
	if resource == "skills" {
		if action != "install" && action != "sync" && action != "remove" {
			return nil, false, fmt.Errorf("unknown skill action")
		}
		if !validName {
			return nil, false, fmt.Errorf("invalid skill name")
		}
		kind, scope := body.Get("kind").Text, body.Get("scope").Text
		if kind != "builtin" && kind != "external" {
			return nil, false, fmt.Errorf("invalid source kind")
		}
		if scope != "global" && scope != "project" {
			return nil, false, fmt.Errorf("invalid scope")
		}
		source := body.Get("source")
		if source.Kind != j.Undefined && (source.Kind != j.String || len(text16.Units(source.Text)) > 2048 || strings.HasPrefix(source.Text, "-")) {
			return nil, false, fmt.Errorf("invalid source")
		}
		args := []string{"skill", action, name.Text, "--client", strings.Join(clients, ","), "--scope", scope, "--kind", kind, "--json"}
		if source.Truthy() {
			args = append(args, "--source", source.Text)
		}
		if dry {
			args = append(args, "--dry-run")
		}
		if value := body.Get("expectedRevision"); value.Kind != j.Undefined {
			if value.Kind != j.String || !revision.MatchString(value.Text) {
				return nil, false, fmt.Errorf("invalid preview revision")
			}
			args = append(args, "--expected-revision", value.Text)
		}
		return args, !dry, nil
	}
	if (action != "add" && action != "remove" && action != "doctor") || !validName {
		return nil, false, fmt.Errorf("invalid integration action")
	}
	args := []string{"integration", action, name.Text, "--client", strings.Join(clients, ","), "--json"}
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
		if result.Get("ok").Bool {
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
	inventory := j.Obj()
	if resource := body.Get("resource").Text; resource == "skills" || resource == "integrations" {
		listed := capability.JSON(r.Context(), h.Capability, []string{"skill", "list", "--json"})
		inventory = listed.Get("data")
		if !listed.Get("ok").Bool || !inventory.Get("ok").Bool || inventory.Get("clients").Kind != j.Array {
			if listed.Get("ok").Bool {
				failure := inventory.Get("error")
				if !failure.Truthy() {
					failure = j.Str("invalid skill inventory")
				}
				listed = j.Obj(j.Field("ok", j.Bool(false)), j.Field("error", failure))
			}
			wire.JSON(w, 502, listed, true)
			return
		}
	}
	args, writes, err := build(body, inventory)
	if err != nil {
		wire.JSON(w, 400, map[string]any{"error": err.Error()}, true)
		return
	}
	if writes && !body.Get("confirm").Bool {
		wire.JSON(w, 409, map[string]any{"error": "confirmation-required"}, true)
		return
	}
	if writes && body.Get("resource").Text == "skills" && !body.Get("expectedRevision").Truthy() {
		wire.JSON(w, 409, map[string]any{"error": "preview-required"}, true)
		return
	}
	result := capability.JSON(r.Context(), h.Capability, args)
	status := 502
	if result.Get("ok").Bool {
		status = 200
	}
	wire.JSON(w, status, result, true)
}
