package auth_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

func gapBrowser(t *testing.T) *browserFixture {
	t.Helper()
	f := newBrowserFixture()
	server := f.start()
	t.Cleanup(func() { f.cancel(); server.Close(); f.gapWG.Wait() })
	return f
}

func TestGapLoginExactAccountMatrix(t *testing.T) {
	for si, site := range []string{"xiaohongshu", "jimeng"} {
		for ai, account := range []string{"default", "", " spaced ", "custom", "用户😀"} {
			t.Run(fmt.Sprintf("site%d-account%d", si, ai), func(t *testing.T) {
				t.Parallel()
				f := gapBrowser(t)
				file := filepath.Join(t.TempDir(), "state.json")
				f.username = "public-user"
				f.password = "private-gap-password"
				state := fixtureData{Entries: map[string]string{entry(site, account, "username"): f.username, entry(site, account, "password"): f.password}}
				// Wrong labels carry decoys. Login may succeed only after exact-account injection.
				if account != "default" {
					state.Entries[entry(site, "default", "username")] = "decoy"
					state.Entries[entry(site, "default", "password")] = "wrong"
				}
				writeState(t, file, state)
				service, _ := auth.NewService(auth.Config{Credentials: fixtureStore(file), CDP: cdp.Config{URL: f.url}, Env: func(string) string { return "" }})
				args, _ := json.Marshal(map[string]any{"site": site, "account": account})
				_, text := callTool(t, service, "browser_login", string(args))
				require(t, text == `{"status": "authenticated", "auth_state_class": "authenticated"}`, "exact-label login outcome differs")
				f.mu.Lock()
				injected := f.injectionOK
				f.mu.Unlock()
				require(t, injected, "exact-label credentials not injected")
				assertClean(t, f)
				// Check always resolves default, including a nonstring ignored extra account.
				state.Entries[entry(site, "default", "username")] = "default-user"
				delete(state.Entries, entry(site, "default", "password"))
				writeState(t, file, state)
				for _, ignored := range []string{`"custom"`, `" spaced "`, `""`, `null`, `42`} {
					inner, _ := callTool(t, service, "browser_check_auth", `{"site":"`+site+`","account":`+ignored+`}`)
					require(t, inner["username"] == "default-user" && inner["has_credentials_configured"] == false && inner["auth_state_class"] == "authenticated", "check did not ignore account / use default")
					assertClean(t, f)
				}
			})
		}
	}
}

func TestGapAuthCookieMessageLimit(t *testing.T) {
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		for _, name := range []string{"browser_login", "browser_check_auth"} {
			for _, extra := range []int{0, 1} {
				t.Run(fmt.Sprintf("%s-%s-plus%d", site, name, extra), func(t *testing.T) {
					t.Parallel()
					f := gapBrowser(t)
					f.gapSize = cdp.MessageLimit + extra
					file := filepath.Join(t.TempDir(), "state.json")
					writeState(t, file, fixtureData{Entries: map[string]string{entry(site, "default", "username"): "u", entry(site, "default", "password"): "private-gap-password"}})
					service, _ := auth.NewService(auth.Config{Credentials: fixtureStore(file), CDP: cdp.Config{URL: f.url}, Env: func(string) string { return "" }})
					inner, text := callTool(t, service, name, `{"site":"`+site+`"}`)
					if extra == 0 {
						require(t, inner["auth_state_class"] == "authenticated", "exact16MiB Auth response rejected")
					} else if name == "browser_check_auth" {
						require(t, inner["auth_state_class"] == "unknown", "oversized check partially authenticated")
					} else {
						require(t, text == `{"status": "error", "message": "Authentication cleanup failed."}` || text == `{"status": "error", "message": "CDP login failed."}`, "oversized login did not return fixed safe error")
					}
					assertClean(t, f)
					f.mu.Lock()
					connections := f.gapConnections
					f.gapSize = 0
					f.mu.Unlock()
					if extra == 1 {
						require(t, connections >= 2, "oversize did not reconnect for known-target cleanup")
					}
					t.Logf("site=%s tool=%s bytes=%d auth_state=%v safe_message=%v connections=%d owned_clean=true external_preserved=true", site, name, cdp.MessageLimit+extra, inner["auth_state_class"], inner["message"], connections)
					later, _ := callTool(t, service, "browser_check_auth", `{"site":"`+site+`"}`)
					require(t, later["auth_state_class"] == "authenticated", "oversize poisoned later connection")
					assertClean(t, f)
				})
			}
		}
	}
}

func TestGapCheckExactPythonSummary(t *testing.T) {
	for i, g := range gapCheckGoldens {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := gapBrowser(t)
			file := filepath.Join(t.TempDir(), "state.json")
			entries := map[string]string{}
			if g.present {
				var user string
				require(t, json.Unmarshal([]byte(g.userJSON), &user) == nil, "username golden invalid")
				entries[entry(g.site, "default", "username")] = user
			}
			writeState(t, file, fixtureData{Entries: entries})
			call := gapWire(t, auth.Config{Credentials: fixtureStore(file), CDP: cdp.Config{URL: f.url}, Env: func(string) string { return "" }})
			gapExact(t, call("browser_check_auth", json.RawMessage(`{"site":"`+g.site+`"}`)), g.want, false)
			assertClean(t, f)
		})
	}
	t.Log("check_full_python_goldens=6 both_sites=true absent_empty_unicode_username=true")
}
