package auth_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/browser"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

func fixtureConfig(file string, server *httptest.Server) auth.Config {
	return auth.Config{Credentials: fixtureStore(file), CDP: cdp.Config{URL: server.URL, HTTPClient: server.Client()}, Env: func(string) string { return "" }}
}

func assertClean(t *testing.T, f *browserFixture) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	require(t, len(f.targets) == 1 && f.targets["external"] && len(f.sessions) == 0 && !f.bad, "owned target/session scope or cleanup violated")
}

func TestCheckBothSitesNoWebsitePageAndEmptyCookieValue(t *testing.T) {
	f := newBrowserFixture()
	server := f.start()
	defer server.Close()
	defer f.cancel()
	file := filepath.Join(t.TempDir(), "store.json")
	writeState(t, file, fixtureData{Entries: map[string]string{}})
	service, _ := auth.NewService(fixtureConfig(file, server))
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		inner, _ := callTool(t, service, "browser_check_auth", `{"site":"`+site+`"}`)
		require(t, inner["auth_state_class"] == "authenticated", "default-profile empty-value auth cookie not found without site page")
		assertClean(t, f)
	}
	f.mu.Lock()
	f.cookie = false
	f.mu.Unlock()
	inner, _ := callTool(t, service, "browser_check_auth", `{"site":"jimeng"}`)
	require(t, inner["auth_state_class"] == "login_required", "missing-cookie state incorrect")
	f.mu.Lock()
	f.cookie = true
	f.scenario = "wrong-cookie"
	f.mu.Unlock()
	inner, _ = callTool(t, service, "browser_check_auth", `{"site":"jimeng"}`)
	require(t, inner["auth_state_class"] == "login_required", "wrong-name cookie authenticated")
	f.mu.Lock()
	methods := strings.Join(f.methods, ",")
	f.mu.Unlock()
	require(t, !strings.Contains(methods, "Page.navigate") && !strings.Contains(methods, "Storage.") && !strings.Contains(methods, "getTargets"), "check required or mutated website page")
	assertClean(t, f)
}

func TestLoginBothSitesAndOwnedCleanup(t *testing.T) {
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		t.Run(site, func(t *testing.T) {
			f := newBrowserFixture()
			f.username = "user-中'"
			f.password = "synthetic-\\\"\n<>&"
			server := f.start()
			defer server.Close()
			defer f.cancel()
			file := filepath.Join(t.TempDir(), "store.json")
			writeState(t, file, fixtureData{Entries: map[string]string{entry(site, "default", "password"): "synthetic-\\\"\n<>&", entry(site, "default", "username"): "user-中'"}})
			service, _ := auth.NewService(fixtureConfig(file, server))
			inner, text := callTool(t, service, "browser_login", `{"site":"`+site+`"}`)
			require(t, inner["status"] == "authenticated" && !strings.Contains(text, "synthetic-"), "login did not authenticate safely")
			f.mu.Lock()
			injection := f.injectionOK
			f.mu.Unlock()
			require(t, injection, "source DOM credential heuristics missing")
			assertClean(t, f)
		})
	}
}

func TestLoginStopsAfterNavigationOrEvaluationFailure(t *testing.T) {
	for _, scenario := range []string{"navigation-errorText", "navigation-error", "Page.navigate", "exception", "Runtime.evaluate"} {
		t.Run(scenario, func(t *testing.T) {
			f := newBrowserFixture()
			f.scenario = scenario
			server := f.start()
			defer server.Close()
			defer f.cancel()
			file := filepath.Join(t.TempDir(), "store.json")
			writeState(t, file, fixtureData{Entries: map[string]string{entry("jimeng", "default", "password"): "fixture-private-payload", entry("jimeng", "default", "username"): "u"}})
			service, _ := auth.NewService(fixtureConfig(file, server))
			inner, text := callTool(t, service, "browser_login", `{"site":"jimeng"}`)
			expected := "Navigation failed."
			if scenario == "exception" || scenario == "Runtime.evaluate" {
				expected = "Credential injection failed."
			}
			require(t, inner["status"] == "error" && inner["message"] == expected && !strings.Contains(text, "fixture-private-payload"), "failure reflected data or continued authentication")
			f.mu.Lock()
			methods := strings.Join(f.methods, ",")
			f.mu.Unlock()
			require(t, !strings.Contains(methods, "Network.getCookies"), "queried cookie after failed injection/navigation")
			assertClean(t, f)
		})
	}
}

func TestCheckActualCDPFailuresRemainUnknown(t *testing.T) {
	for _, scenario := range []string{"missing-ws", "invalid-ws", "Target.attachToTarget", "Network.enable", "Network.getCookies", "Target.detachFromTarget", "Target.closeTarget"} {
		t.Run(scenario, func(t *testing.T) {
			f := newBrowserFixture()
			f.scenario = scenario
			server := f.start()
			defer server.Close()
			defer f.cancel()
			file := filepath.Join(t.TempDir(), "store.json")
			writeState(t, file, fixtureData{Entries: map[string]string{}})
			service, _ := auth.NewService(fixtureConfig(file, server))
			inner, text := callTool(t, service, "browser_check_auth", `{"site":"jimeng"}`)
			require(t, inner["auth_state_class"] == "unknown" && inner["status"] == nil && !strings.Contains(text, "fixture-private-payload"), "check failure shape incorrect")
			if scenario != "Target.closeTarget" {
				assertClean(t, f)
			}
		})
	}
}

func TestCancellationReconnectionCleanupAndIsolation(t *testing.T) {
	f := newBrowserFixture()
	f.hold = true
	server := f.start()
	defer server.Close()
	defer f.cancel()
	policy, _ := browser.Site("jimeng")
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan string, 1)
	go func() { result <- browser.Check(ctx, cdp.Config{URL: server.URL, HTTPClient: server.Client()}, policy) }()
	select {
	case <-f.held:
	case <-time.After(3 * time.Second):
		t.Fatal("cookie operation never ready")
	}
	start := time.Now()
	cancel()
	select {
	case state := <-result:
		require(t, state == "unknown", "cancel returned false authentication")
	case <-time.After(3 * time.Second):
		t.Fatal("cancel cleanup exceeded bound")
	}
	require(t, time.Since(start) < 3*time.Second, "cleanup unbounded")
	f.mu.Lock()
	f.hold = false
	f.mu.Unlock()
	f.release <- struct{}{}
	require(t, browser.Check(context.Background(), cdp.Config{URL: server.URL, HTTPClient: server.Client()}, policy) == "authenticated", "cancel poisoned subsequent connection")
	assertClean(t, f)
}

func TestFreshPasswordExactAccountAndNoEnvironmentPasswordAuthority(t *testing.T) {
	f := newBrowserFixture()
	f.scenario = "exception"
	server := f.start()
	defer server.Close()
	defer f.cancel()
	file := filepath.Join(t.TempDir(), "store.json")
	state := fixtureData{Entries: map[string]string{entry("jimeng", "", "username"): "u"}}
	writeState(t, file, state)
	config := fixtureConfig(file, server)
	config.Env = func(name string) string {
		if strings.HasSuffix(name, "_PASSWORD") {
			return "wrong-environment-password"
		}
		return ""
	}
	service, _ := auth.NewService(config)
	inner, _ := callTool(t, service, "browser_login", `{"site":"jimeng","account":""}`)
	require(t, inner["status"] == "reauth_required", "environment password gained authority")
	for _, password := range []string{"first-\\\"", "second-<>&"} {
		state.Entries[entry("jimeng", "", "password")] = password
		writeState(t, file, state)
		f.mu.Lock()
		f.password = password
		f.username = "u"
		f.injectionOK = false
		f.mu.Unlock()
		inner, _ = callTool(t, service, "browser_login", `{"site":"jimeng","account":""}`)
		require(t, inner["message"] == "Credential injection failed.", "exact empty account failed before injected evaluation")
		f.mu.Lock()
		correct := f.injectionOK
		f.mu.Unlock()
		require(t, correct, "password cached, trimmed incorrectly or wrong account resolved")
		assertClean(t, f)
	}
}

func TestLostCreateAcknowledgementDoesNotGuessTargetOwnership(t *testing.T) {
	f := newBrowserFixture()
	f.scenario = "Target.createTarget"
	server := f.start()
	defer server.Close()
	defer f.cancel()
	policy, _ := browser.Site("jimeng")
	state := browser.Check(context.Background(), cdp.Config{URL: server.URL, HTTPClient: server.Client()}, policy)
	require(t, state == "unknown", "lost acknowledgement falsely authenticated")
	f.mu.Lock()
	defer f.mu.Unlock()
	require(t, len(f.targets) == 2 && f.targets["external"] && !f.bad, "lost-ID cleanup guessed external ownership")
	require(t, !strings.Contains(strings.Join(f.methods, ","), "Target.closeTarget"), "closed an unacknowledged/guessed target")
}

func TestCheckBothSitesWithZeroPreexistingTargets(t *testing.T) {
	f := newBrowserFixture()
	f.targets = map[string]bool{}
	server := f.start()
	defer server.Close()
	defer f.cancel()
	for _, site := range []string{"xiaohongshu", "jimeng"} {
		policy, _ := browser.Site(site)
		require(t, browser.Check(context.Background(), cdp.Config{URL: server.URL, HTTPClient: server.Client()}, policy) == "authenticated", "zero-target profile cookie query failed")
		f.mu.Lock()
		clean := len(f.targets) == 0 && len(f.sessions) == 0 && !f.bad
		f.mu.Unlock()
		require(t, clean, "owned blank target/session leaked")
	}
}
