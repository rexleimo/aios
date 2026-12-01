package auth_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

func callTool(t *testing.T, service mcp.Service, name string, args string) (map[string]any, string) {
	t.Helper()
	result, err := service.Call(context.Background(), name, json.RawMessage(args))
	require(t, err == nil, "unexpected tool protocol failure")
	outer, ok := result.(map[string]any)
	require(t, ok, "result content missing")
	items := outer["content"].([]map[string]any)
	text := string(items[0]["text"].(text16.String))
	var inner map[string]any
	if outer["isError"] != true {
		require(t, json.Unmarshal([]byte(text), &inner) == nil, "inner result JSON invalid")
	}
	return inner, text
}

func TestAuthCredentialStatesAndExactGuidance(t *testing.T) {
	file := filepath.Join(t.TempDir(), "store.json")
	state := fixtureData{Entries: map[string]string{}}
	writeState(t, file, state)
	config := auth.Config{Credentials: fixtureStore(file), Env: func(string) string { return "" }}
	service, _ := auth.NewService(config)
	inner, text := callTool(t, service, "browser_login", `{"site":"xiaohongshu"}`)
	require(t, inner["status"] == "reauth_required" && inner["has_username"] == false && inner["username"] == nil, "missing credentials shape differs")
	expected := `{"status": "reauth_required", "auth_state_class": "login_required", "requireHumanReauth": true, "message": "No credentials for xiaohongshu/default. Use browser_configure_credentials or log in manually.", "has_username": false, "username": null}`
	require(t, text == expected, "missing-credential exact text differs")
	state.Entries[entry("xiaohongshu", "default", "username")] = ""
	writeState(t, file, state)
	inner, _ = callTool(t, service, "browser_login", `{"site":"xiaohongshu"}`)
	require(t, inner["has_username"] == true && inner["username"] == "", "present-empty username lost")
	state.Entries[entry("xiaohongshu", "default", "password")] = "password-canary"
	writeState(t, file, state)
	inner, _ = callTool(t, service, "browser_login", `{"site":"xiaohongshu"}`)
	_, exists := inner["has_username"]
	require(t, !exists && inner["status"] == "reauth_required" && strings.HasPrefix(inner["message"].(string), "Missing username"), "unresolved credential fields differ")
	state.Entries[entry("xiaohongshu", "default", "password")] = ""
	state.Entries[entry("xiaohongshu", "default", "username")] = "u"
	writeState(t, file, state)
	inner, _ = callTool(t, service, "browser_login", `{"site":"xiaohongshu"}`)
	require(t, inner["status"] == "reauth_required" && strings.HasPrefix(inner["message"].(string), "Missing username or password"), "present-empty password falsely authenticated")
	inner, _ = callTool(t, service, "browser_configure_credentials", `{"site":"jimeng","account":""}`)
	require(t, inner["account"] == "" && strings.Contains(inner["message"].(string), `use "" for an empty label`) && strings.Contains(inner["message"].(string), "AIOS_CRED_JIMENG_USERNAME"), "nondefault guidance incorrect")
	_, text = callTool(t, service, "browser_configure_credentials", `{"site":"jimeng"}`)
	require(t, strings.Contains(text, `1. Run: node scripts/aios-cred.mjs set-username jimeng <your-username>\n2. Run: node scripts/aios-cred.mjs set jimeng default <your-password>`), "default guidance changed")
}

func TestToolValidationAndSourceErrors(t *testing.T) {
	service, _ := auth.NewService(auth.Config{})
	for _, args := range []string{`null`, `[]`, `true`, `{"site":null}`, `{"site":3}`, `{"site":"jimeng","account":null}`, `{"site":"jimeng","account":[]}`} {
		_, problem := service.Call(context.Background(), "browser_login", json.RawMessage(args))
		require(t, problem != nil && problem.Code == -32602 && problem.Message == "Invalid tool arguments", "malformed arguments did not return fixed error")
	}
	for _, name := range []string{"browser_login", "browser_check_auth", "browser_configure_credentials", "other", ""} {
		result, err := service.Call(context.Background(), name, json.RawMessage(`{"site":"other"}`))
		require(t, err == nil, "source tool error replaced by protocol error")
		outer := result.(map[string]any)
		require(t, outer["isError"] == true, "missing source isError")
	}
	// Check ignores extra account, including nonstring, before OS operations.
	_, problem := service.Call(context.Background(), "browser_check_auth", json.RawMessage(`{"site":"other","account":null}`))
	require(t, problem == nil, "check validated ignored account")
	_, problem = service.Call(context.Background(), "browser_configure_credentials", nil)
	require(t, problem == nil, "omitted arguments should use empty object")
}

func TestUsernamePrecedenceFreshReadAndCheckDefaultAccount(t *testing.T) {
	f := newBrowserFixture()
	server := f.start()
	defer server.Close()
	defer f.cancel()
	file := filepath.Join(t.TempDir(), "store.json")
	state := fixtureData{Entries: map[string]string{entry("jimeng", "default", "username"): "store-user", entry("jimeng", "custom", "username"): "other", entry("jimeng", "custom", "password"): "custom-password"}}
	writeState(t, file, state)
	env := "\u001c\u0085 env-user \u001f"
	config := fixtureConfig(file, server)
	config.Env = func(string) string { return env }
	service, _ := auth.NewService(config)
	inner, _ := callTool(t, service, "browser_check_auth", `{"site":"jimeng","account":"custom"}`)
	require(t, inner["username"] == "env-user" && inner["has_credentials_configured"] == false && inner["auth_state_class"] == "authenticated", "env/default-account resolution differs")
	env = "\u0085\u001c"
	state.Entries[entry("jimeng", "default", "username")] = "changed"
	writeState(t, file, state)
	inner, _ = callTool(t, service, "browser_check_auth", `{"site":"jimeng"}`)
	require(t, inner["username"] == "changed", "username cached or blank env did not fall back")
	env = "\ufeff"
	inner, _ = callTool(t, service, "browser_check_auth", `{"site":"jimeng"}`)
	require(t, inner["username"] == "\ufeff", "BOM incorrectly stripped from environment")
}

func TestCredentialErrorsDoNotBecomeReauthOrCDP(t *testing.T) {
	file := filepath.Join(t.TempDir(), "store.json")
	writeState(t, file, fixtureData{Entries: map[string]string{}, Fail: "denied"})
	service, _ := auth.NewService(auth.Config{Credentials: fixtureStore(file)})
	for _, name := range []string{"browser_login", "browser_check_auth"} {
		inner, text := callTool(t, service, name, `{"site":"jimeng"}`)
		require(t, inner["status"] == "error" && inner["message"] == credentials.ErrDenied.Error() && !strings.Contains(text, "fixture-private-payload"), "credential error mislabeled or reflected")
	}
	inner, _ := callTool(t, service, "browser_configure_credentials", `{"site":"jimeng"}`)
	require(t, inner["status"] == "human_action_required", "configure touched credentials")
}

func TestConstructorPreservesInheritedConfiguredCDPAuthority(t *testing.T) {
	f := newBrowserFixture()
	server := f.start()
	defer server.Close()
	defer f.cancel()
	file := filepath.Join(t.TempDir(), "store.json")
	writeState(t, file, fixtureData{Entries: map[string]string{}})
	config := fixtureConfig(file, server)
	config.CDP.URL = ""
	config.Env = func(name string) string {
		if name == "BROWSER_USE_CDP_URL" {
			return server.URL
		}
		return ""
	}
	service, _ := auth.NewService(config)
	inner, _ := callTool(t, service, "browser_check_auth", `{"site":"jimeng"}`)
	require(t, inner["auth_state_class"] == "authenticated", "constructor ignored inherited configured CDP destination")
	assertClean(t, f)
}
