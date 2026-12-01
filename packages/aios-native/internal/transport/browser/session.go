package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

type cdpTransport interface {
	Command(ctx context.Context, session, method string, params any) (json.RawMessage, error)
	Close()
}

func openCDPTransport(ctx context.Context, endpoint string, httpClient *http.Client) (cdpTransport, string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, "", fmt.Errorf("invalid CDP endpoint: %q", endpoint)
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		client, err := cdp.Open(ctx, cdp.Config{URL: trimmed, HTTPClient: httpClient})
		if err != nil {
			return nil, "", fmt.Errorf("connect CDP %s: %w", trimmed, err)
		}
		return client, trimmed, nil
	}
	if u.Scheme == "ws" || u.Scheme == "wss" {
		base := strings.Replace(u.Scheme, "ws", "http", 1) + "://" + u.Host
		if client, err := cdp.Open(ctx, cdp.Config{URL: base, HTTPClient: httpClient}); err == nil {
			return client, base, nil
		}
		ws, err := dialDirectWS(ctx, trimmed, httpClient)
		return ws, base, err
	}
	return nil, "", fmt.Errorf("unsupported CDP scheme: %s", u.Scheme)
}

// TabInfo is the JSON shape returned by browser_list_tabs.
type TabInfo struct {
	ID    int    `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

type targetInfo struct {
	TargetID string `json:"targetId"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	URL      string `json:"url"`
}

type tabEntry struct {
	id                              int
	targetID, sessionID, url, title string
}

// Session manages one profile's CDP connection, tabs, and optional local browser process.
type Session struct {
	mu                                             sync.Mutex
	transport                                      cdpTransport
	cdpBaseURL                                     string
	httpClient                                     *http.Client
	ownedRun                                       process.OwnedRun
	tabs                                           map[int]*tabEntry
	tabOrder                                       []int
	activeTabID, nextTabID                         int
	closed, connectedOverCDP, headless, visible    bool
	isolated                                       bool
	launchMode, requestedProfile, effectiveProfile string
	userDataDir, baseUserDataDir                   string
	lastUsedAt                                     time.Time
}

func (s *Session) IsConnected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.transport != nil
}

func (s *Session) Command(ctx context.Context, sessionID, method string, params any) (json.RawMessage, error) {
	s.mu.Lock()
	transport, closed := s.transport, s.closed
	s.lastUsedAt = time.Now()
	s.mu.Unlock()
	if closed || transport == nil {
		return nil, errors.New("browser session is closed")
	}
	res, err := transport.Command(ctx, sessionID, method, params)
	if err != nil {
		return nil, fmt.Errorf("CDP %s: %w", method, err)
	}
	return res, nil
}

func (s *Session) attachTarget(ctx context.Context, targetID, targetURL, title string) (*tabEntry, error) {
	raw, err := s.Command(ctx, "", "Target.attachToTarget", map[string]any{"targetId": targetID, "flatten": true})
	if err != nil {
		return nil, err
	}
	var resp struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal(raw, &resp) != nil || resp.SessionID == "" {
		return nil, errors.New("Target.attachToTarget returned empty sessionId")
	}
	for _, m := range []string{"Page.enable", "Runtime.enable", "DOM.enable"} {
		_, _ = s.Command(ctx, resp.SessionID, m, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.tabs {
		if existing.targetID == targetID {
			existing.sessionID = resp.SessionID
			if targetURL != "" {
				existing.url = targetURL
			}
			if title != "" {
				existing.title = title
			}
			s.activeTabID = existing.id
			return existing, nil
		}
	}
	s.nextTabID++
	entry := &tabEntry{id: s.nextTabID, targetID: targetID, sessionID: resp.SessionID, url: targetURL, title: title}
	s.tabs[entry.id] = entry
	s.tabOrder = append(s.tabOrder, entry.id)
	s.activeTabID = entry.id
	return entry, nil
}

func (s *Session) discoverPageTargets(ctx context.Context) []targetInfo {
	if raw, err := s.Command(ctx, "", "Target.getTargets", nil); err == nil {
		var resp struct {
			TargetInfos []targetInfo `json:"targetInfos"`
		}
		if json.Unmarshal(raw, &resp) == nil && len(resp.TargetInfos) > 0 {
			return resp.TargetInfos
		}
	}
	if s.cdpBaseURL == "" {
		return nil
	}
	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.cdpBaseURL+"/json/list", nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var list []targetInfo
	if json.NewDecoder(resp.Body).Decode(&list) != nil {
		return nil
	}
	for i := range list {
		if list[i].TargetID == "" {
			list[i].TargetID = list[i].ID
		}
	}
	return list
}

// CloseTarget closes one target in CDP and removes it from tracked tabs.
func (s *Session) CloseTarget(ctx context.Context, targetID string) error {
	_, err := s.Command(ctx, "", "Target.closeTarget", map[string]any{"targetId": targetID})
	return err
}

// ActiveTab returns the active tab, attaching to an existing page or creating one if needed.
func (s *Session) ActiveTab(ctx context.Context) (*tabEntry, error) {
	s.mu.Lock()
	if tab, ok := s.tabs[s.activeTabID]; ok && s.activeTabID != 0 && tab.sessionID != "" {
		s.lastUsedAt = time.Now()
		s.mu.Unlock()
		return tab, nil
	}
	s.mu.Unlock()
	for _, t := range s.discoverPageTargets(ctx) {
		if t.Type == "page" && t.TargetID != "" {
			return s.attachTarget(ctx, t.TargetID, t.URL, t.Title)
		}
	}
	return s.NewTab(ctx, "about:blank")
}

// RequireActiveTab returns the currently active tab without creating one.
func (s *Session) RequireActiveTab() (*tabEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.transport == nil || s.activeTabID == 0 {
		return nil, errors.New("No active page")
	}
	tab, ok := s.tabs[s.activeTabID]
	if !ok || tab.sessionID == "" {
		return nil, errors.New("Page not found")
	}
	s.lastUsedAt = time.Now()
	return tab, nil
}

// NewTab creates, attaches, and activates a new page target.
func (s *Session) NewTab(ctx context.Context, targetURL string) (*tabEntry, error) {
	if strings.TrimSpace(targetURL) == "" {
		targetURL = "about:blank"
	}
	raw, err := s.Command(ctx, "", "Target.createTarget", map[string]any{"url": targetURL})
	if err != nil {
		return nil, err
	}
	var resp struct {
		TargetID string `json:"targetId"`
	}
	if json.Unmarshal(raw, &resp) != nil || resp.TargetID == "" {
		return nil, errors.New("Target.createTarget returned empty targetId")
	}
	tab, err := s.attachTarget(ctx, resp.TargetID, targetURL, "")
	if err != nil {
		return nil, err
	}
	_, _ = s.Command(ctx, "", "Target.activateTarget", map[string]any{"targetId": resp.TargetID})
	return tab, nil
}

// Eval evaluates JS in sessionID with returnByValue and awaitPromise enabled.
func (s *Session) Eval(ctx context.Context, sessionID, expression string) (json.RawMessage, error) {
	raw, err := s.Command(ctx, sessionID, "Runtime.evaluate", map[string]any{
		"expression": expression, "returnByValue": true, "awaitPromise": true,
	})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("decode Runtime.evaluate: %w", err)
	}
	if resp.ExceptionDetails != nil {
		if msg := strings.TrimSpace(resp.ExceptionDetails.Text); msg != "" {
			return nil, errors.New(msg)
		}
		return nil, errors.New("JavaScript evaluation exception")
	}
	return resp.Result.Value, nil
}

// PageMeta reads current URL and title from the tab.
func (s *Session) PageMeta(ctx context.Context, tab *tabEntry) (string, string) {
	if val, err := s.Eval(ctx, tab.sessionID, `({url: String(window.location.href || ''), title: String(document.title || '')})`); err == nil && len(val) > 0 {
		var meta struct{ URL, Title string }
		if json.Unmarshal(val, &meta) == nil {
			s.mu.Lock()
			if meta.URL != "" {
				tab.url = meta.URL
			}
			tab.title = meta.Title
			s.mu.Unlock()
			return tab.url, tab.title
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return tab.url, tab.title
}

// Navigate loads targetURL in the active tab or a new tab and waits for readiness.
func (s *Session) Navigate(ctx context.Context, targetURL string, newTab bool) (*tabEntry, error) {
	var (
		tab *tabEntry
		err error
	)
	if newTab {
		tab, err = s.NewTab(ctx, "about:blank")
	} else {
		tab, err = s.ActiveTab(ctx)
	}
	if err != nil {
		return nil, err
	}
	raw, err := s.Command(ctx, tab.sessionID, "Page.navigate", map[string]any{"url": targetURL})
	if err != nil {
		return nil, err
	}
	var navResp struct {
		ErrorText string `json:"errorText"`
	}
	if json.Unmarshal(raw, &navResp) == nil && navResp.ErrorText != "" {
		return nil, fmt.Errorf("navigation failed: %s", navResp.ErrorText)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if val, evalErr := s.Eval(ctx, tab.sessionID, `document.readyState`); evalErr == nil {
			var state string
			if json.Unmarshal(val, &state) == nil && (state == "complete" || state == "interactive") {
				break
			}
		}
		select {
		case <-ctx.Done():
			deadline = time.Time{}
		case <-time.After(100 * time.Millisecond):
		}
	}
	s.mu.Lock()
	tab.url = targetURL
	s.mu.Unlock()
	s.PageMeta(ctx, tab)
	return tab, nil
}

// ListTabs returns URL and title for all tracked tabs.
func (s *Session) ListTabs(ctx context.Context) []TabInfo {
	s.mu.Lock()
	entries := make([]*tabEntry, 0, len(s.tabOrder))
	for _, id := range s.tabOrder {
		if entry, ok := s.tabs[id]; ok {
			entries = append(entries, entry)
		}
	}
	s.mu.Unlock()
	out := make([]TabInfo, 0, len(entries))
	for _, entry := range entries {
		u, title := s.PageMeta(ctx, entry)
		out = append(out, TabInfo{ID: entry.id, URL: u, Title: title})
	}
	return out
}

// Close tears down CDP and, for locally launched browsers, terminates the process tree.
func (s *Session) Close(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	transport, owned := s.transport, s.ownedRun
	s.transport, s.ownedRun = nil, nil
	connectedOverCDP, isolated, userDataDir := s.connectedOverCDP, s.isolated, s.userDataDir
	s.mu.Unlock()
	if transport != nil {
		if !connectedOverCDP {
			closeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, _ = transport.Command(closeCtx, "", "Browser.close", nil)
			cancel()
		}
		transport.Close()
	}
	if owned != nil {
		_ = owned.Close()
	}
	if isolated && strings.Contains(userDataDir, string(filepath.Separator)+".isolated"+string(filepath.Separator)) {
		return os.RemoveAll(userDataDir)
	}
	return nil
}
