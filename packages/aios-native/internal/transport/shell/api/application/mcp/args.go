package mcp

import (
	"fmt"
	"regexp"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var revisionPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func writes(action string) bool { return action == "add" || action == "remove" || action == "adopt" }
func build(action string, body, landings j.Value) ([]string, error) {
	if !writes(action) && action != "doctor" {
		return nil, fmt.Errorf("unknown action")
	}
	client := body.Get("client").Text
	known := false
	for _, landing := range landings.Items {
		if landing.Get("clientId").Text == client {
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
	name := body.Get("name").Text
	if !namePattern.MatchString(name) {
		return nil, fmt.Errorf("invalid server name")
	}
	if client == "" || !known {
		return nil, fmt.Errorf("unknown client")
	}
	scope := body.Get("scope")
	if scope.Kind == j.Undefined {
		scope = j.Str("home")
	}
	scopeText := scope.JSString()
	if scopeText != "home" && scopeText != "project" {
		return nil, fmt.Errorf("invalid scope")
	}
	found := false
	for _, landing := range landings.Items {
		if landing.Get("clientId").Text == client && landing.Get("scope").Text == scopeText {
			found = true
			if value := landing.Get("writable"); value.Kind == j.Boolean && !value.Bool {
				return nil, fmt.Errorf("landing-not-writable")
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("unknown landing")
	}
	args := []string{"mcp", action, name, "--client", client, "--scope", scopeText}
	if action == "add" {
		entry := body.Get("entry")
		if entry.Kind != j.Object {
			return nil, fmt.Errorf("entry must be a JSON object")
		}
		raw, err := j.Stringify(entry, 0)
		if err != nil {
			return nil, err
		}
		if len(text16.Units(string(raw))) > 8192 {
			return nil, fmt.Errorf("entry exceeds 8192 bytes")
		}
		args = append(args, "--entry", string(raw))
	}
	for _, flag := range []struct{ key, arg string }{{"dryRun", "--dry-run"}, {"adopt", "--adopt"}, {"restore", "--restore"}, {"force", "--force"}} {
		if body.Get(flag.key).Bool {
			args = append(args, flag.arg)
		}
	}
	return append(args, "--json"), nil
}
