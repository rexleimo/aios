package browser

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

var (
	devToolsListeningRe = regexp.MustCompile(`DevTools listening on (wss?://\S+)`)
	lockErrorRe         = regexp.MustCompile(`(?i)existing browser session|profile appears to be in use|user data directory is already in use|already in use by another|processsingleton|singletonlock|正在现有的浏览器会话中打开`)
)

// LaunchOptions and LaunchResult mirror browser_launch request/response shapes.
type LaunchOptions struct {
	Profile, URL      string
	Headless, Visible *bool
}

type LaunchResult struct {
	Success          bool   `json:"success"`
	Profile          string `json:"profile"`
	EffectiveProfile string `json:"effectiveProfile"`
	Headless         bool   `json:"headless"`
	Visible          bool   `json:"visible"`
	LaunchMode       string `json:"launchMode"`
	ConnectedOverCDP bool   `json:"connectedOverCdp"`
}

type wsTransport struct {
	conn *websocket.Conn
	mu   sync.Mutex
	id   uint64
}

func dialDirectWS(ctx context.Context, rawURL string, httpClient *http.Client) (*wsTransport, error) {
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(dialCtx, rawURL, &websocket.DialOptions{HTTPClient: httpClient, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, fmt.Errorf("dial CDP websocket: %w", err)
	}
	conn.SetReadLimit(cdp.MessageLimit)
	return &wsTransport{conn: conn}, nil
}

func (w *wsTransport) Command(parent context.Context, session, method string, params any) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	w.id++
	if params == nil {
		params = map[string]any{}
	}
	payload, err := json.Marshal(map[string]any{"id": w.id, "method": method, "params": params, "sessionId": session})
	if err != nil || w.conn.Write(ctx, websocket.MessageText, payload) != nil {
		return nil, fmt.Errorf("write CDP %s: %w", method, err)
	}
	for {
		kind, data, err := w.conn.Read(ctx)
		if err != nil {
			return nil, err
		}
		if kind != websocket.MessageText {
			return nil, errors.New("unexpected non-text CDP frame")
		}
		var rawFrame map[string]json.RawMessage
		var id uint64
		var frameSession string
		if json.Unmarshal(data, &rawFrame) != nil || len(rawFrame["id"]) == 0 || json.Unmarshal(rawFrame["id"], &id) != nil || id != w.id {
			continue
		}
		_ = json.Unmarshal(rawFrame["sessionId"], &frameSession)
		if frameSession != session {
			continue
		}
		if errRaw := rawFrame["error"]; len(errRaw) != 0 && string(errRaw) != "null" {
			return nil, fmt.Errorf("CDP error: %s", string(errRaw))
		}
		if res := rawFrame["result"]; len(res) != 0 {
			return res, nil
		}
		return json.RawMessage("{}"), nil
	}
}

func (w *wsTransport) Close() {
	if w.conn != nil {
		_ = w.conn.CloseNow()
	}
}

func createIsolatedUserDataDir(baseUserDataDir, profileName string) (string, error) {
	sanitized := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			return r
		}
		return '_'
	}, strings.ToLower(profileName))
	if sanitized == "" {
		sanitized = "profile"
	}
	isolatedRoot := filepath.Join(filepath.Dir(baseUserDataDir), ".isolated")
	if err := os.MkdirAll(isolatedRoot, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(isolatedRoot, fmt.Sprintf("%s-%d-", sanitized, os.Getpid()))
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	if b.buf.Len() < 64*1024 {
		b.buf.Write(p)
	}
	b.mu.Unlock()
	return len(p), nil
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func readDevToolsActivePort(userDataDir string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(userDataDir, "DevToolsActivePort"))
	if err != nil {
		return "", false
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	port, err := strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || port <= 0 || port > 65535 {
		return "", false
	}
	if len(lines) >= 2 && strings.TrimSpace(lines[1]) != "" {
		return fmt.Sprintf("ws://127.0.0.1:%d%s", port, strings.TrimSpace(lines[1])), true
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), true
}

func buildLaunchArgs(userDataDir string, headless bool) []string {
	args := []string{
		"--remote-debugging-port=0", "--user-data-dir=" + userDataDir,
		"--no-first-run", "--no-default-browser-check", "--disable-blink-features=AutomationControlled",
		"--disable-infobars", "--disable-extensions", "--disable-default-apps",
		"--disable-background-networking", "--disable-sync", "--mute-audio",
		"--disable-crash-reporter", "--disable-breakpad", "--window-size=1280,720",
	}
	if headless {
		args = append(args, "--headless=new")
	}
	return append(args, "about:blank")
}

func launchLocalChromium(ctx context.Context, execPath, userDataDir string, headless bool, httpClient *http.Client) (cdpTransport, string, process.OwnedRun, error) {
	if execPath == "" {
		return nil, "", nil, errors.New("no local Chrome/Edge/Chromium executable found; set executablePath, BROWSER_EXECUTABLE_PATH, or cdpUrl/cdpPort")
	}
	if err := os.MkdirAll(userDataDir, 0o755); err != nil {
		return nil, "", nil, fmt.Errorf("create userDataDir: %w", err)
	}
	_ = os.Remove(filepath.Join(userDataDir, "DevToolsActivePort"))

	stderrBuf := &syncBuffer{}
	// Pin Cwd to userDataDir (outside install tree) so upgrades never hit EBUSY/EPERM.
	run, err := process.StartOwned(context.Background(), process.Spec{
		Path: execPath, Args: buildLaunchArgs(userDataDir, headless), Cwd: userDataDir,
	}, nil, nil, stderrBuf)
	if err != nil {
		return nil, "", nil, fmt.Errorf("start browser executable: %w", err)
	}
	exited := make(chan error, 1)
	go func() { _, wErr := run.Wait(); exited <- wErr }()

	waitCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()
	var discovered string
	for discovered == "" {
		if ep, ok := readDevToolsActivePort(userDataDir); ok {
			discovered = ep
			break
		}
		if m := devToolsListeningRe.FindStringSubmatch(stderrBuf.String()); len(m) == 2 {
			discovered = m[1]
			break
		}
		select {
		case wErr := <-exited:
			_ = run.Close()
			return nil, "", nil, fmt.Errorf("browser exited before DevTools ready (%v): %s", wErr, strings.TrimSpace(stderrBuf.String()))
		case <-waitCtx.Done():
			_ = run.Close()
			return nil, "", nil, fmt.Errorf("timed out waiting for browser DevTools endpoint: %s", strings.TrimSpace(stderrBuf.String()))
		case <-ticker.C:
		}
	}
	transport, baseURL, err := openCDPTransport(ctx, discovered, httpClient)
	if err != nil {
		_ = run.Close()
		return nil, "", nil, err
	}
	return transport, baseURL, run, nil
}

// Manager coordinates profile configurations and active browser sessions.
type Manager struct {
	mu       sync.Mutex
	cfg      Config
	store    *ProfileStore
	sessions map[string]*Session
}

// NewManager creates a Manager without launching any browser processes.
func NewManager(cfg Config) *Manager {
	return &Manager{cfg: cfg, store: NewProfileStore(cfg), sessions: map[string]*Session{}}
}

func (m *Manager) Store() *ProfileStore { return m.store }

func (m *Manager) GetSession(profile string) *Session {
	profile = defaultProfile(profile)
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[profile]
	if !ok || !sess.IsConnected() {
		return nil
	}
	sess.mu.Lock()
	sess.lastUsedAt = time.Now()
	sess.mu.Unlock()
	return sess
}

func (m *Manager) resolveProfileDir(name string, prof BrowserProfile) string {
	if strings.TrimSpace(prof.UserDataDir) != "" {
		return m.store.ResolvePath(prof.UserDataDir)
	}
	return m.store.ProfileDir(name)
}

// Launch attaches to a configured CDP endpoint or launches a local browser for profile.
func (m *Manager) Launch(ctx context.Context, opts LaunchOptions) (*Session, error) {
	profileName := defaultProfile(opts.Profile)
	if existing := m.GetSession(profileName); existing != nil {
		if strings.TrimSpace(opts.URL) != "" {
			if _, err := existing.Navigate(ctx, opts.URL, false); err != nil {
				return nil, err
			}
		}
		return existing, nil
	}
	profile, exists := m.store.Get(profileName)
	if !exists {
		profile = BrowserProfile{Name: profileName}
	}
	baseDir := m.resolveProfileDir(profileName, profile)
	headless, visible, _ := ResolveLaunchHeadless(opts.Headless, opts.Visible, profile, m.cfg.getenv("BROWSER_HEADLESS"))
	requireCDP := ResolveRequireCDP(profile, m.cfg.getenv("BROWSER_REQUIRE_CDP"))
	isolateOnLock := ResolveIsolateOnLock(profile, m.cfg.getenv("BROWSER_ISOLATE_ON_LOCK"))
	cdpEndpoint := ResolveCDPEndpoint(profile)
	if requireCDP && cdpEndpoint == "" {
		return nil, fmt.Errorf("profile %q requires CDP connection, but no cdpUrl/cdpPort is configured", profileName)
	}

	type launchState struct {
		transport                 cdpTransport
		cdpBaseURL, effectiveProf string
		ownedRun                  process.OwnedRun
		connectedOverCDP          bool
		launchMode, userDataDir   string
		isolated                  bool
	}
	st := launchState{effectiveProf: profileName, launchMode: "persistent-local", userDataDir: baseDir}
	var err error
	if cdpEndpoint != "" {
		st.transport, st.cdpBaseURL, err = openCDPTransport(ctx, cdpEndpoint, m.cfg.HTTPClient)
		if err == nil {
			st.connectedOverCDP, st.launchMode = true, "cdp"
		} else if requireCDP || profileName != DefaultProfileName {
			return nil, fmt.Errorf("browser launch failed (profile=%s, cdp=%s): %w", profileName, cdpEndpoint, err)
		} else {
			fb, _ := m.store.Get("local")
			st.transport, st.cdpBaseURL, st.ownedRun, st.userDataDir, st.isolated, err = m.launchLocalWithIsolation(ctx, "local", ResolveExecutablePath(fb, m.cfg.getenv), m.resolveProfileDir("local", fb), headless, isolateOnLock)
			if err != nil {
				return nil, fmt.Errorf("browser launch fallback failed (profile=%s): %w", profileName, err)
			}
			st.effectiveProf, st.launchMode = "local", modeWithIsolation("persistent-local-fallback", st.isolated)
		}
	} else {
		st.transport, st.cdpBaseURL, st.ownedRun, st.userDataDir, st.isolated, err = m.launchLocalWithIsolation(ctx, profileName, ResolveExecutablePath(profile, m.cfg.getenv), baseDir, headless, isolateOnLock)
		if err != nil {
			return nil, fmt.Errorf("browser launch failed (profile=%s): %w", profileName, err)
		}
		st.launchMode = modeWithIsolation("persistent-local", st.isolated)
	}

	sess := &Session{
		transport: st.transport, cdpBaseURL: st.cdpBaseURL, httpClient: m.cfg.HTTPClient,
		ownedRun: st.ownedRun, tabs: map[int]*tabEntry{}, connectedOverCDP: st.connectedOverCDP,
		headless: headless, visible: visible, launchMode: st.launchMode,
		requestedProfile: profileName, effectiveProfile: st.effectiveProf,
		userDataDir: st.userDataDir, baseUserDataDir: baseDir, isolated: st.isolated, lastUsedAt: time.Now(),
	}
	m.mu.Lock()
	m.sessions[profileName] = sess
	m.mu.Unlock()
	if strings.TrimSpace(opts.URL) != "" {
		if _, err := sess.Navigate(ctx, opts.URL, false); err != nil {
			_ = m.Close(ctx, profileName)
			return nil, err
		}
	}
	return sess, nil
}

func modeWithIsolation(base string, isolated bool) string {
	if isolated {
		return base + "-isolated"
	}
	return base
}

func (m *Manager) launchLocalWithIsolation(ctx context.Context, profileName, execPath, baseDir string, headless, isolateOnLock bool) (cdpTransport, string, process.OwnedRun, string, bool, error) {
	transport, baseURL, run, err := launchLocalChromium(ctx, execPath, baseDir, headless, m.cfg.HTTPClient)
	// On Windows Chrome can exit cleanly when an existing browser master owns
	// the profile, without writing the lock text to stderr. Treat that exact
	// "exited before DevTools" symptom as profile occupancy too, so the
	// configured isolate-on-lock policy actually gets a chance to recover.
	occupied := err != nil && (lockErrorRe.MatchString(err.Error()) || strings.Contains(err.Error(), "browser exited before DevTools ready"))
	if err == nil || !isolateOnLock || !occupied {
		return transport, baseURL, run, baseDir, false, err
	}
	isolatedDir, isoErr := createIsolatedUserDataDir(baseDir, profileName)
	if isoErr != nil {
		return nil, "", nil, baseDir, false, err
	}
	transport, baseURL, run, retryErr := launchLocalChromium(ctx, execPath, isolatedDir, headless, m.cfg.HTTPClient)
	if retryErr != nil {
		_ = os.RemoveAll(isolatedDir)
		return nil, "", nil, isolatedDir, true, retryErr
	}
	return transport, baseURL, run, isolatedDir, true, nil
}

// Close closes and removes one profile session.
func (m *Manager) Close(ctx context.Context, profile string) error {
	m.mu.Lock()
	sess := m.sessions[defaultProfile(profile)]
	delete(m.sessions, defaultProfile(profile))
	m.mu.Unlock()
	if sess == nil {
		return nil
	}
	return sess.Close(ctx)
}

// CloseAll closes all active browser sessions and returns their profile names.
func (m *Manager) CloseAll(ctx context.Context) []string {
	m.mu.Lock()
	names, sessions := make([]string, 0, len(m.sessions)), make([]*Session, 0, len(m.sessions))
	for name, sess := range m.sessions {
		names, sessions = append(names, name), append(sessions, sess)
		delete(m.sessions, name)
	}
	m.mu.Unlock()
	for _, sess := range sessions {
		_ = sess.Close(ctx)
	}
	return names
}
