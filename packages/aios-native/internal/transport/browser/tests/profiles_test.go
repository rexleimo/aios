package browser_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/browser"
)

func TestResolveProfileRootDir(t *testing.T) {
	absRoot := filepath.Join(t.TempDir(), "custom-profiles")
	got := browser.ResolveProfileRootDir(func(k string) string {
		if k == browser.ProfileRootEnv {
			return absRoot
		}
		return ""
	})
	if got != filepath.Clean(absRoot) {
		t.Fatalf("expected %q, got %q", absRoot, got)
	}

	// Relative AIOS_BROWSER_PROFILE_ROOT must be ignored in favor of REXCIL_HOME / home.
	absRexcil := filepath.Join(t.TempDir(), "rexcil-home")
	got = browser.ResolveProfileRootDir(func(k string) string {
		switch k {
		case browser.ProfileRootEnv:
			return "relative/should-ignore"
		case "REXCIL_HOME":
			return absRexcil
		default:
			return ""
		}
	})
	wantRexcil := filepath.Join(absRexcil, "browser-profiles")
	if got != wantRexcil {
		t.Fatalf("expected %q, got %q", wantRexcil, got)
	}

	// Default falls back to ~/.rexcil/browser-profiles.
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no user home dir")
	}
	got = browser.ResolveProfileRootDir(func(string) string { return "" })
	wantHome := filepath.Join(home, ".rexcil", "browser-profiles")
	if got != wantHome {
		t.Fatalf("expected %q, got %q", wantHome, got)
	}
}

func TestResolveProfileRelativePath(t *testing.T) {
	tmp := t.TempDir()
	profileRoot := filepath.Join(tmp, "external-profiles")
	installRoot := filepath.Join(tmp, "install-tree")

	// Legacy .browser-profiles/<name> MUST fold outside installRoot into profileRoot.
	got := browser.ResolveProfileRelativePath(".browser-profiles/default", profileRoot, installRoot)
	want := filepath.Join(profileRoot, "default")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	// Windows backslash form must resolve identically.
	gotWin := browser.ResolveProfileRelativePath(`.browser-profiles\local`, profileRoot, installRoot)
	wantWin := filepath.Join(profileRoot, "local")
	if gotWin != wantWin {
		t.Fatalf("expected %q, got %q", wantWin, gotWin)
	}

	// Explicit absolute path is preserved verbatim.
	explicit := filepath.Join(tmp, "explicit-dir")
	if gotAbs := browser.ResolveProfileRelativePath(explicit, profileRoot, installRoot); gotAbs != filepath.Clean(explicit) {
		t.Fatalf("expected %q, got %q", explicit, gotAbs)
	}
}

func TestResolveLaunchPreferences(t *testing.T) {
	boolPtr := func(v bool) *bool { return &v }

	// Default is visible (headful).
	h, v, src := browser.ResolveLaunchHeadless(nil, nil, browser.BrowserProfile{}, "")
	if h || !v || src != "default-visible" {
		t.Fatalf("expected default-visible, got headless=%v visible=%v src=%s", h, v, src)
	}
	// Explicit headless=true overrides env.
	h, v, src = browser.ResolveLaunchHeadless(boolPtr(true), nil, browser.BrowserProfile{}, "0")
	if !h || v || src != "arg-headless" {
		t.Fatalf("expected arg-headless, got headless=%v visible=%v src=%s", h, v, src)
	}
	// Explicit visible=true overrides headless=true.
	h, v, src = browser.ResolveLaunchHeadless(boolPtr(true), boolPtr(true), browser.BrowserProfile{}, "1")
	if h || !v || src != "arg-visible" {
		t.Fatalf("expected arg-visible, got headless=%v visible=%v src=%s", h, v, src)
	}
	// CDP endpoint prefers cdpUrl over cdpPort.
	if ep := browser.ResolveCDPEndpoint(browser.BrowserProfile{CDPPort: 9222}); ep != "http://127.0.0.1:9222" {
		t.Fatalf("expected port endpoint, got %q", ep)
	}
	if ep := browser.ResolveCDPEndpoint(browser.BrowserProfile{CDPPort: 9222, CDPURL: "http://127.0.0.1:9333"}); ep != "http://127.0.0.1:9333" {
		t.Fatalf("expected cdpUrl override, got %q", ep)
	}
}

func TestResolveWorkspaceRootFromTargetedBinaryLayout(t *testing.T) {
	tmp := t.TempDir()
	installRoot := filepath.Join(tmp, "aios-install")
	outsideCwd := filepath.Join(tmp, "user-project")
	cfgDir := filepath.Join(installRoot, "config")
	binDir := filepath.Join(installRoot, "dist", "native", "win32-x64")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideCwd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "browser-profiles.json"), []byte(`{"profiles":{"default":{"cdpPort":9222}}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got := browser.ResolveWorkspaceRootFrom(outsideCwd, filepath.Join(binDir, "aios-native.exe"))
	if got != filepath.Clean(installRoot) {
		t.Fatalf("expected %q for dist/native/<platform>-<arch>/aios-native.exe layout, got %q", installRoot, got)
	}
}

func TestResolveExecutablePathPrecedence(t *testing.T) {
	profPath := filepath.Join(t.TempDir(), "custom-chrome")
	envPath := filepath.Join(t.TempDir(), "env-chrome")
	envFn := func(key string) string {
		if key == "BROWSER_EXECUTABLE_PATH" {
			return envPath
		}
		return ""
	}
	if got := browser.ResolveExecutablePath(browser.BrowserProfile{ExecutablePath: profPath}, envFn); got != profPath {
		t.Fatalf("profile executablePath should take precedence, got %q", got)
	}
	if got := browser.ResolveExecutablePath(browser.BrowserProfile{}, envFn); got != envPath {
		t.Fatalf("BROWSER_EXECUTABLE_PATH should take precedence over system scan, got %q", got)
	}
}
