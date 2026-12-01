package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

type gapReject struct{ calls atomic.Int32 }

func (s *gapReject) Exists(context.Context, credentials.Key) (bool, error) {
	s.calls.Add(1)
	return false, errors.New("rejected")
}
func (s *gapReject) Read(context.Context, credentials.Key) (credentials.Value, error) {
	s.calls.Add(1)
	return credentials.Value{}, errors.New("rejected")
}
func (s *gapReject) Replace(context.Context, credentials.Key, string) error {
	s.calls.Add(1)
	return errors.New("rejected")
}
func (s *gapReject) Delete(context.Context, credentials.Key) (bool, error) {
	s.calls.Add(1)
	return false, errors.New("rejected")
}
func (s *gapReject) RoundTrip(*http.Request) (*http.Response, error) {
	s.calls.Add(1)
	return nil, errors.New("rejected")
}

func gapWire(t *testing.T, config auth.Config) func(string, json.RawMessage) map[string]any {
	t.Helper()
	service, err := auth.NewService(config)
	require(t, err == nil, "service construction failed")
	client, server := net.Pipe()
	done := make(chan error, 1)
	go func() { defer server.Close(); done <- mcp.ServeService(context.Background(), server, server, service) }()
	t.Cleanup(func() {
		client.Close()
		select {
		case err := <-done:
			require(t, err == nil, "wire shutdown failed")
		case <-time.After(3 * time.Second):
			t.Error("wire child not joined")
		}
	})
	encoder, decoder := json.NewEncoder(client), json.NewDecoder(client)
	id := 0
	return func(name string, args json.RawMessage) map[string]any {
		t.Helper()
		id++
		client.SetDeadline(time.Now().Add(40 * time.Second))
		method := "tools/call"
		var params any = map[string]any{"name": name, "arguments": args}
		if name == "tools/list" {
			method = name
			params = map[string]any{}
		}
		require(t, encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}) == nil, "wire request failed")
		var frame map[string]any
		require(t, decoder.Decode(&frame) == nil, "wire response failed")
		require(t, frame["id"] == float64(id) && frame["jsonrpc"] == "2.0" && frame["error"] == nil, "wire response correlation failed")
		return frame["result"].(map[string]any)
	}
}

func gapExact(t *testing.T, outer map[string]any, want string, isError bool) {
	t.Helper()
	expected := map[string]any{"content": []any{map[string]any{"type": "text", "text": want}}}
	if isError {
		expected["isError"] = true
	}
	require(t, reflect.DeepEqual(outer, expected), "complete parsed outer / exact inner golden differs")
}

func TestGapExactGuidanceAndUnsupported(t *testing.T) {
	reject := &gapReject{}
	call := gapWire(t, auth.Config{Credentials: reject, Env: func(string) string { return "" }, CDP: cdp.Config{URL: "http://127.0.0.1:1", HTTPClient: &http.Client{Transport: reject}}})
	before := call("tools/list", nil)
	for i, g := range gapGuidance {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			gapExact(t, call("browser_configure_credentials", json.RawMessage(g.args)), g.want, false)
			var args map[string]any
			json.Unmarshal([]byte(g.args), &args)
			if args["account"] == "default" {
				delete(args, "account")
				raw, _ := json.Marshal(args)
				gapExact(t, call("browser_configure_credentials", raw), g.want, false)
			}
		})
	}
	for _, site := range []string{"other", "", "中😀<>&"} {
		for _, name := range []string{"browser_login", "browser_check_auth", "browser_configure_credentials"} {
			args, _ := json.Marshal(map[string]any{"site": site})
			want := "Unsupported site: " + site
			if name == "browser_login" {
				want += ". Supported: xiaohongshu, jimeng"
			}
			gapExact(t, call(name, args), want, true)
			require(t, reflect.DeepEqual(call("tools/list", nil), before), "error poisoned continued tools/list")
		}
	}
	require(t, reject.calls.Load() == 0, "nonoperational tool contacted credential/CDP dependency")
	t.Log("full_python_guidance_goldens=8 omitted_default=2 unsupported_tool_site_cases=9 dependency_contacts=0 continued_lists=9")
}

func TestGapMissingCredentialExactMatrix(t *testing.T) {
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		for _, account := range []string{"default", "", " spaced ", "中😀\"\\<>&"} {
			for pi, password := range []string{"", "", "private-gap-password"} {
				for ui, user := range []string{"", "", "public-user"} {
					file := filepath.Join(t.TempDir(), "state.json")
					entries := map[string]string{}
					if pi > 0 {
						entries[entry(site, account, "password")] = password
					}
					if ui > 0 {
						entries[entry(site, account, "username")] = user
					}
					writeState(t, file, fixtureData{Entries: entries})
					reject := &gapReject{}
					call := gapWire(t, auth.Config{Credentials: fixtureStore(file), Env: func(string) string { return "" }, CDP: cdp.Config{URL: "http://127.0.0.1:1", HTTPClient: &http.Client{Transport: reject}}})
					args, _ := json.Marshal(map[string]any{"site": site, "account": account})
					if pi == 2 && ui == 2 {
						continue
					} // Successful login belongs to the separate exact-label fixture.
					// JSON quoting for this ASCII/Unicode account matrix uses frozen Python vectors below.
					label := site + "/" + account
					message := "Missing username or password for " + label + ". Re-run aios cred set."
					suffix := ""
					if pi == 0 {
						message = "No credentials for " + label + ". Use browser_configure_credentials or log in manually."
						suffix = `, "has_username": false, "username": null`
						if ui > 0 {
							suffix = `, "has_username": true, "username": "` + user + `"`
						}
					}
					// The vector generator supplies the independent Python message quote.
					quote := gapMessageQuotes[message]
					require(t, quote != "", "independent Python missing-state vector absent")
					want := `{"status": "reauth_required", "auth_state_class": "login_required", "requireHumanReauth": true, "message": ` + quote + suffix + `}`
					outer := call("browser_login", args)
					gapExact(t, outer, want, false)
					require(t, reject.calls.Load() == 0, "unresolved credentials contacted CDP")
				}
			}
		}
	}
	t.Log("missing_credential_exact_cases=64 password_and_username_absent_empty_present=true cdp_contacts=0")
}

type gapDisappearingStore struct{ credentials.Store }

func (s gapDisappearingStore) Exists(ctx context.Context, key credentials.Key) (bool, error) {
	has, err := s.Store.Exists(ctx, key)
	if err == nil && has {
		_, err = s.Store.Delete(ctx, key)
	}
	return has, err
}
func TestGapCredentialDisappearsBetweenPresenceAndRead(t *testing.T) {
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		file := filepath.Join(t.TempDir(), "state.json")
		writeState(t, file, fixtureData{Entries: map[string]string{entry(site, "default", "password"): "private-gap-password", entry(site, "default", "username"): "public-user"}})
		reject := &gapReject{}
		call := gapWire(t, auth.Config{Credentials: gapDisappearingStore{fixtureStore(file)}, Env: func(string) string { return "" }, CDP: cdp.Config{URL: "http://127.0.0.1:1", HTTPClient: &http.Client{Transport: reject}}})
		want := `{"status": "reauth_required", "auth_state_class": "login_required", "requireHumanReauth": true, "message": ` + gapMessageQuotes["Missing username or password for "+site+"/default. Re-run aios cred set."] + `}`
		gapExact(t, call("browser_login", json.RawMessage(`{"site":"`+site+`"}`)), want, false)
		require(t, reject.calls.Load() == 0, "vanished password contacted CDP")
	}
	t.Log("password_present_at_exists_absent_at_read_cases=2 username_fields_omitted=true cdp_contacts=0")
}

// Static Python 3.12 JSON goldens, accepted D5 template; no product serializer used.
var gapGuidance = []struct{ args, want string }{
	{`{"site": "xiaohongshu", "account": "default"}`, `{"status": "human_action_required", "message": "To configure credentials for xiaohongshu/default:\n1. Run: node scripts/aios-cred.mjs set-username xiaohongshu <your-username>\n2. Run: node scripts/aios-cred.mjs set xiaohongshu default <your-password>\n3. Or complete login manually at: https://www.xiaohongshu.com/login", "login_url": "https://www.xiaohongshu.com/login", "site": "xiaohongshu", "account": "default"}`},
	{`{"site": "xiaohongshu", "account": ""}`, `{"status": "human_action_required", "message": "To configure credentials for xiaohongshu/:\n1. Set AIOS_CRED_XIAOHONGSHU_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set xiaohongshu <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: https://www.xiaohongshu.com/login", "login_url": "https://www.xiaohongshu.com/login", "site": "xiaohongshu", "account": ""}`},
	{`{"site": "xiaohongshu", "account": " spaced "}`, `{"status": "human_action_required", "message": "To configure credentials for xiaohongshu/ spaced :\n1. Set AIOS_CRED_XIAOHONGSHU_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set xiaohongshu <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: https://www.xiaohongshu.com/login", "login_url": "https://www.xiaohongshu.com/login", "site": "xiaohongshu", "account": " spaced "}`},
	{`{"site": "xiaohongshu", "account": "\u4e2d\ud83d\ude00\ud800\u007f<>&\"\\\n"}`, `{"status": "human_action_required", "message": "To configure credentials for xiaohongshu/\u4e2d\ud83d\ude00\ud800\u007f<>&\"\\\n:\n1. Set AIOS_CRED_XIAOHONGSHU_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set xiaohongshu <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: https://www.xiaohongshu.com/login", "login_url": "https://www.xiaohongshu.com/login", "site": "xiaohongshu", "account": "\u4e2d\ud83d\ude00\ud800\u007f<>&\"\\\n"}`},
	{`{"site": "jimeng", "account": "default"}`, `{"status": "human_action_required", "message": "To configure credentials for jimeng/default:\n1. Run: node scripts/aios-cred.mjs set-username jimeng <your-username>\n2. Run: node scripts/aios-cred.mjs set jimeng default <your-password>\n3. Or complete login manually at: https://jimeng.jianying.com/ai-tool/user/login", "login_url": "https://jimeng.jianying.com/ai-tool/user/login", "site": "jimeng", "account": "default"}`},
	{`{"site": "jimeng", "account": ""}`, `{"status": "human_action_required", "message": "To configure credentials for jimeng/:\n1. Set AIOS_CRED_JIMENG_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set jimeng <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: https://jimeng.jianying.com/ai-tool/user/login", "login_url": "https://jimeng.jianying.com/ai-tool/user/login", "site": "jimeng", "account": ""}`},
	{`{"site": "jimeng", "account": " spaced "}`, `{"status": "human_action_required", "message": "To configure credentials for jimeng/ spaced :\n1. Set AIOS_CRED_JIMENG_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set jimeng <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: https://jimeng.jianying.com/ai-tool/user/login", "login_url": "https://jimeng.jianying.com/ai-tool/user/login", "site": "jimeng", "account": " spaced "}`},
	{`{"site": "jimeng", "account": "\u4e2d\ud83d\ude00\ud800\u007f<>&\"\\\n"}`, `{"status": "human_action_required", "message": "To configure credentials for jimeng/\u4e2d\ud83d\ude00\ud800\u007f<>&\"\\\n:\n1. Set AIOS_CRED_JIMENG_USERNAME in the Auth server environment to <your-username>.\n2. Run: node scripts/aios-cred.mjs set jimeng <account> <your-password> (use the exact account label from the account field; use \"\" for an empty label)\n3. Or complete login manually at: https://jimeng.jianying.com/ai-tool/user/login", "login_url": "https://jimeng.jianying.com/ai-tool/user/login", "site": "jimeng", "account": "\u4e2d\ud83d\ude00\ud800\u007f<>&\"\\\n"}`},
}

var gapMessageQuotes = map[string]string{
	"No credentials for xiaohongshu/default. Use browser_configure_credentials or log in manually.":            `"No credentials for xiaohongshu/default. Use browser_configure_credentials or log in manually."`,
	"Missing username or password for xiaohongshu/default. Re-run aios cred set.":                              `"Missing username or password for xiaohongshu/default. Re-run aios cred set."`,
	"No credentials for xiaohongshu/. Use browser_configure_credentials or log in manually.":                   `"No credentials for xiaohongshu/. Use browser_configure_credentials or log in manually."`,
	"Missing username or password for xiaohongshu/. Re-run aios cred set.":                                     `"Missing username or password for xiaohongshu/. Re-run aios cred set."`,
	"No credentials for xiaohongshu/ spaced . Use browser_configure_credentials or log in manually.":           `"No credentials for xiaohongshu/ spaced . Use browser_configure_credentials or log in manually."`,
	"Missing username or password for xiaohongshu/ spaced . Re-run aios cred set.":                             `"Missing username or password for xiaohongshu/ spaced . Re-run aios cred set."`,
	"No credentials for xiaohongshu/中\U0001f600\"\\<>&. Use browser_configure_credentials or log in manually.": `"No credentials for xiaohongshu/\u4e2d\ud83d\ude00\"\\<>&. Use browser_configure_credentials or log in manually."`,
	"Missing username or password for xiaohongshu/中\U0001f600\"\\<>&. Re-run aios cred set.":                   `"Missing username or password for xiaohongshu/\u4e2d\ud83d\ude00\"\\<>&. Re-run aios cred set."`,
	"No credentials for jimeng/default. Use browser_configure_credentials or log in manually.":                 `"No credentials for jimeng/default. Use browser_configure_credentials or log in manually."`,
	"Missing username or password for jimeng/default. Re-run aios cred set.":                                   `"Missing username or password for jimeng/default. Re-run aios cred set."`,
	"No credentials for jimeng/. Use browser_configure_credentials or log in manually.":                        `"No credentials for jimeng/. Use browser_configure_credentials or log in manually."`,
	"Missing username or password for jimeng/. Re-run aios cred set.":                                          `"Missing username or password for jimeng/. Re-run aios cred set."`,
	"No credentials for jimeng/ spaced . Use browser_configure_credentials or log in manually.":                `"No credentials for jimeng/ spaced . Use browser_configure_credentials or log in manually."`,
	"Missing username or password for jimeng/ spaced . Re-run aios cred set.":                                  `"Missing username or password for jimeng/ spaced . Re-run aios cred set."`,
	"No credentials for jimeng/中\U0001f600\"\\<>&. Use browser_configure_credentials or log in manually.":      `"No credentials for jimeng/\u4e2d\ud83d\ude00\"\\<>&. Use browser_configure_credentials or log in manually."`,
	"Missing username or password for jimeng/中\U0001f600\"\\<>&. Re-run aios cred set.":                        `"Missing username or password for jimeng/\u4e2d\ud83d\ude00\"\\<>&. Re-run aios cred set."`,
}

var gapCheckGoldens = []struct {
	site, userJSON, want string
	present              bool
}{
	{"xiaohongshu", `""`, `{"site": "xiaohongshu", "auth_state_class": "authenticated", "has_credentials_configured": false, "username": null, "login_url": "https://www.xiaohongshu.com/login"}`, false},
	{"xiaohongshu", `""`, `{"site": "xiaohongshu", "auth_state_class": "authenticated", "has_credentials_configured": false, "username": "", "login_url": "https://www.xiaohongshu.com/login"}`, true},
	{"xiaohongshu", `"\u4e2d\ud83d\ude00\u007f<>&\"\\\n\tZ"`, `{"site": "xiaohongshu", "auth_state_class": "authenticated", "has_credentials_configured": false, "username": "\u4e2d\ud83d\ude00\u007f<>&\"\\\n\tZ", "login_url": "https://www.xiaohongshu.com/login"}`, true},
	{"jimeng", `""`, `{"site": "jimeng", "auth_state_class": "authenticated", "has_credentials_configured": false, "username": null, "login_url": "https://jimeng.jianying.com/ai-tool/user/login"}`, false},
	{"jimeng", `""`, `{"site": "jimeng", "auth_state_class": "authenticated", "has_credentials_configured": false, "username": "", "login_url": "https://jimeng.jianying.com/ai-tool/user/login"}`, true},
	{"jimeng", `"\u4e2d\ud83d\ude00\u007f<>&\"\\\n\tZ"`, `{"site": "jimeng", "auth_state_class": "authenticated", "has_credentials_configured": false, "username": "\u4e2d\ud83d\ude00\u007f<>&\"\\\n\tZ", "login_url": "https://jimeng.jianying.com/ai-tool/user/login"}`, true},
}
