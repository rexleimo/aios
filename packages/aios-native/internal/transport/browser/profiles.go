// Package browser implements a pure-Go CDP Browser MCP service.
package browser

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const (
	ProfileRootEnv        = "AIOS_BROWSER_PROFILE_ROOT"
	LegacyProfileDirName  = ".browser-profiles"
	DefaultProfileDirName = "browser-profiles"
	DefaultProfileName    = "default"
	ServerName            = "aios-browser-mcp"
	ServerVersion         = "1.0.0"
)

// BrowserProfile matches the schema of config/browser-profiles.json.
type BrowserProfile struct {
	Name           string `json:"name,omitempty"`
	CDPPort        int    `json:"cdpPort,omitempty"`
	CDPURL         string `json:"cdpUrl,omitempty"`
	Color          string `json:"color,omitempty"`
	ExecutablePath string `json:"executablePath,omitempty"`
	UserDataDir    string `json:"userDataDir,omitempty"`
	Headless       *bool  `json:"headless,omitempty"`
	RequireCDP     *bool  `json:"requireCdp,omitempty"`
	IsolateOnLock  *bool  `json:"isolateOnLock,omitempty"`
}

// Config configures the Go browser MCP manager and service.
type Config struct {
	WorkspaceRoot string
	ProfileRoot   string
	ConfigPath    string
	HTTPClient    *http.Client
	Env           func(string) string
}

func (c Config) getenv(key string) string {
	if c.Env != nil {
		return c.Env(key)
	}
	return os.Getenv(key)
}

// ResolveProfileRootDir resolves the external browser profile root directory.
// Profiles must live outside the install tree: AIOS_BROWSER_PROFILE_ROOT (abs)
// -> REXCIL_HOME/browser-profiles -> ~/.rexcil/browser-profiles.
func ResolveProfileRootDir(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if raw := strings.TrimSpace(getenv(ProfileRootEnv)); raw != "" && filepath.IsAbs(raw) {
		return filepath.Clean(raw)
	}
	if rexcil := strings.TrimSpace(getenv("REXCIL_HOME")); rexcil != "" && filepath.IsAbs(rexcil) {
		return filepath.Join(filepath.Clean(rexcil), DefaultProfileDirName)
	}
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(os.TempDir(), ".rexcil", DefaultProfileDirName)
	}
	return filepath.Join(home, ".rexcil", DefaultProfileDirName)
}

// ResolveProfileRelativePath resolves a configured profile userDataDir path.
// Absolute paths are respected; ".browser-profiles/<name>" is folded into
// profileRoot so legacy config never writes inside the install tree.
func ResolveProfileRelativePath(raw, profileRoot, workspaceRoot string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	posix := strings.ReplaceAll(value, "\\", "/")
	if posix == LegacyProfileDirName || strings.HasPrefix(posix, LegacyProfileDirName+"/") {
		rest := strings.TrimPrefix(posix, LegacyProfileDirName)
		rest = strings.TrimPrefix(rest, "/")
		if rest == "" {
			return filepath.Clean(profileRoot)
		}
		parts := append([]string{filepath.Clean(profileRoot)}, strings.Split(rest, "/")...)
		return filepath.Join(parts...)
	}
	if workspaceRoot == "" {
		return filepath.Clean(value)
	}
	return filepath.Join(workspaceRoot, filepath.FromSlash(posix))
}

// ResolveWorkspaceRoot finds the workspace root containing config/browser-profiles.json.
func ResolveWorkspaceRoot(start string) string {
	exe, _ := os.Executable()
	return ResolveWorkspaceRootFrom(start, exe)
}

// ResolveWorkspaceRootFrom resolves the root containing config/browser-profiles.json
// starting from start/cwd and walking up from executablePath (covering flat
// dist/native/aios-native and targeted dist/native/<platform>-<arch>/aios-native).
func ResolveWorkspaceRootFrom(start, executablePath string) string {
	cwd := strings.TrimSpace(start)
	if cwd == "" {
		if wd, err := os.Getwd(); err == nil {
			cwd = wd
		}
	}
	candidates := []string{cwd}
	if cwd != "" {
		candidates = append(candidates, filepath.Dir(cwd))
	}
	if exe := strings.TrimSpace(executablePath); exe != "" {
		dir := filepath.Dir(exe)
		for i := 0; i < 4 && dir != ""; i++ {
			candidates = append(candidates, dir)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, root := range candidates {
		if root == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, "config", "browser-profiles.json")); err == nil {
			return filepath.Clean(root)
		}
	}
	return filepath.Clean(cwd)
}

// ParseBoolEnv parses truthy/falsy environment strings.
func ParseBoolEnv(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

// ResolveLaunchHeadless resolves headless/visible precedence matching launcher.ts.
func ResolveLaunchHeadless(headless, visible *bool, profile BrowserProfile, envVal string) (bool, bool, string) {
	if visible != nil {
		return !*visible, *visible, "arg-visible"
	}
	if headless != nil {
		return *headless, !*headless, "arg-headless"
	}
	if profile.Headless != nil {
		return *profile.Headless, !*profile.Headless, "profile-headless"
	}
	if parsed, ok := ParseBoolEnv(envVal); ok {
		return parsed, !parsed, "env-headless"
	}
	return false, true, "default-visible"
}

// ResolveRequireCDP determines whether a profile forbids falling back from CDP.
func ResolveRequireCDP(profile BrowserProfile, envVal string) bool {
	if profile.RequireCDP != nil {
		return *profile.RequireCDP
	}
	if parsed, ok := ParseBoolEnv(envVal); ok {
		return parsed
	}
	return false
}

// ResolveIsolateOnLock determines whether a locked userDataDir retries with an isolated dir.
func ResolveIsolateOnLock(profile BrowserProfile, envVal string) bool {
	if profile.IsolateOnLock != nil {
		return *profile.IsolateOnLock
	}
	if parsed, ok := ParseBoolEnv(envVal); ok {
		return parsed
	}
	return true
}

// ResolveCDPEndpoint returns the configured CDP HTTP/WS endpoint for a profile, if any.
func ResolveCDPEndpoint(profile BrowserProfile) string {
	if endpoint := strings.TrimSpace(profile.CDPURL); endpoint != "" {
		return endpoint
	}
	if profile.CDPPort > 0 {
		return "http://127.0.0.1:" + strconv.Itoa(profile.CDPPort)
	}
	return ""
}

// ProfileStore manages loaded browser profiles and path resolution.
type ProfileStore struct {
	workspaceRoot string
	profileRoot   string
	configPath    string
	profiles      map[string]BrowserProfile
}

// NewProfileStore constructs and loads profiles from config/browser-profiles.json.
func NewProfileStore(cfg Config) *ProfileStore {
	workspace := strings.TrimSpace(cfg.WorkspaceRoot)
	if workspace == "" {
		workspace = ResolveWorkspaceRoot("")
	}
	profileRoot := strings.TrimSpace(cfg.ProfileRoot)
	if profileRoot == "" {
		profileRoot = ResolveProfileRootDir(cfg.getenv)
	}
	configPath := strings.TrimSpace(cfg.ConfigPath)
	if configPath == "" {
		configPath = filepath.Join(workspace, "config", "browser-profiles.json")
	}
	store := &ProfileStore{
		workspaceRoot: workspace,
		profileRoot:   filepath.Clean(profileRoot),
		configPath:    configPath,
		profiles:      map[string]BrowserProfile{},
	}
	store.Load()
	return store
}

// Load reads config/browser-profiles.json if it exists.
func (s *ProfileStore) Load() {
	raw, err := os.ReadFile(s.configPath)
	if err != nil {
		return
	}
	var doc struct {
		Profiles map[string]BrowserProfile `json:"profiles"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Profiles == nil {
		return
	}
	for name, prof := range doc.Profiles {
		if prof.Name == "" {
			prof.Name = name
		}
		s.profiles[name] = prof
	}
}

func (s *ProfileStore) Get(name string) (BrowserProfile, bool) {
	p, ok := s.profiles[name]
	return p, ok
}

func (s *ProfileStore) Names() []string {
	names := make([]string, 0, len(s.profiles))
	for name := range s.profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *ProfileStore) ProfileDir(name string) string {
	return filepath.Join(s.profileRoot, name)
}

func (s *ProfileStore) ResolvePath(target string) string {
	return ResolveProfileRelativePath(target, s.profileRoot, s.workspaceRoot)
}

func (s *ProfileStore) WorkspaceRoot() string { return s.workspaceRoot }
func (s *ProfileStore) ProfileRoot() string   { return s.profileRoot }

// ResolveExecutablePath locates a local Chrome/Edge/Chromium binary.
func ResolveExecutablePath(profile BrowserProfile, getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if p := strings.TrimSpace(profile.ExecutablePath); p != "" {
		return p
	}
	if p := strings.TrimSpace(getenv("BROWSER_EXECUTABLE_PATH")); p != "" {
		return p
	}
	for _, candidate := range osBrowserCandidates(getenv) {
		if candidate != "" {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate
			}
		}
	}
	for _, bin := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge", "chrome", "msedge"} {
		if found, err := exec.LookPath(bin); err == nil {
			return found
		}
	}
	return ""
}

func osBrowserCandidates(getenv func(string) string) []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Arc.app/Contents/MacOS/Arc",
			"/opt/homebrew/bin/chromium", "/usr/local/bin/chromium",
		}
	case "windows":
		pf, pf86 := getenv("PROGRAMFILES"), getenv("ProgramFiles(x86)")
		if pf == "" {
			pf = `C:\Program Files`
		}
		if pf86 == "" {
			pf86 = `C:\Program Files (x86)`
		}
		list := []string{
			filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
		}
		if localApp := getenv("LOCALAPPDATA"); localApp != "" {
			list = append(list,
				filepath.Join(localApp, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(localApp, `Google\Chrome SxS\Application\chrome.exe`),
				filepath.Join(localApp, `Chromium\Application\chrome.exe`),
				filepath.Join(localApp, `BraveSoftware\Brave-Browser\Application\brave.exe`),
			)
		}
		return list
	default:
		return []string{
			"/usr/bin/google-chrome", "/usr/bin/google-chrome-stable",
			"/usr/bin/chromium", "/usr/bin/chromium-browser",
			"/usr/bin/microsoft-edge", "/usr/bin/brave-browser",
			"/usr/bin/vivaldi", "/usr/bin/vivaldi-stable",
			"/snap/bin/chromium",
			"/var/lib/flatpak/exports/bin/com.google.Chrome",
			"/var/lib/flatpak/exports/bin/org.chromium.Chromium",
			"/var/lib/flatpak/exports/bin/com.brave.Browser",
		}
	}
}
