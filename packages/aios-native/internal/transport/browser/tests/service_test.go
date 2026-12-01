package browser_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/browser"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

type mcpHarness struct {
	t       *testing.T
	inW     *io.PipeWriter
	outR    *bufio.Reader
	done    chan error
	cleanup func()
	nextID  int
}

func startMCPHarness(t *testing.T, ctx context.Context, cfg browser.Config) *mcpHarness {
	t.Helper()
	svc, cleanup, err := browser.NewService(cfg)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		defer outW.Close()
		done <- mcp.ServeService(ctx, inR, outW, svc)
	}()
	h := &mcpHarness{t: t, inW: inW, outR: bufio.NewReader(outR), done: done, cleanup: cleanup}
	t.Cleanup(func() {
		_ = inW.Close()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		cleanup()
	})
	return h
}

func (h *mcpHarness) request(method string, params any) map[string]any {
	h.t.Helper()
	h.nextID++
	msg := map[string]any{"jsonrpc": "2.0", "id": h.nextID, "method": method}
	if params != nil {
		msg["params"] = params
	}
	raw, _ := json.Marshal(msg)
	if _, err := h.inW.Write(append(raw, '\n')); err != nil {
		h.t.Fatalf("write %s: %v", method, err)
	}
	line, err := h.outR.ReadBytes('\n')
	if err != nil {
		h.t.Fatalf("read response for %s: %v", method, err)
	}
	var resp map[string]any
	if err := json.Unmarshal(line, &resp); err != nil {
		h.t.Fatalf("decode response for %s: %v", method, err)
	}
	if resp["error"] != nil {
		h.t.Fatalf("unexpected RPC error for %s: %v", method, resp["error"])
	}
	res, _ := resp["result"].(map[string]any)
	return res
}

func (h *mcpHarness) callTool(name string, args map[string]any) (map[string]any, bool) {
	h.t.Helper()
	res := h.request("tools/call", map[string]any{"name": name, "arguments": args})
	isErr, _ := res["isError"].(bool)
	content, _ := res["content"].([]any)
	if len(content) == 0 {
		h.t.Fatalf("tool %s returned empty content", name)
	}
	first, _ := content[0].(map[string]any)
	text, _ := first["text"].(string)
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		h.t.Fatalf("tool %s text not JSON (%q): %v", name, text, err)
	}
	return payload, isErr
}

func writeProfileConfig(t *testing.T, dir, cdpURL string) string {
	t.Helper()
	cfgDir := filepath.Join(dir, "config")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "browser-profiles.json")
	doc := map[string]any{
		"profiles": map[string]any{
			"default": map[string]any{
				"name":        "default",
				"userDataDir": ".browser-profiles/default",
				"cdpUrl":      cdpURL,
				"requireCdp":  true,
			},
		},
	}
	raw, _ := json.Marshal(doc)
	if err := os.WriteFile(cfgPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return cfgPath
}

func TestBrowserMCPEndToEndAllTools(t *testing.T) {
	mock := newMockCDPServer(t)
	tmp := t.TempDir()
	profileRoot := filepath.Join(tmp, "external-profiles")
	writeProfileConfig(t, tmp, mock.srv.URL)

	ctx := context.Background()
	h := startMCPHarness(t, ctx, browser.Config{
		WorkspaceRoot: tmp,
		ProfileRoot:   profileRoot,
		HTTPClient:    mock.srv.Client(),
	})

	// 1. initialize
	initRes := h.request("initialize", map[string]any{"protocolVersion": "2024-11-05"})
	serverInfo, _ := initRes["serverInfo"].(map[string]any)
	if serverInfo["name"] != "aios-browser-mcp" {
		t.Fatalf("unexpected serverInfo: %v", serverInfo)
	}

	// 2. tools/list
	listRes := h.request("tools/list", nil)
	rawTools, _ := listRes["tools"].([]any)
	wantTools := []string{
		"browser_health", "browser_launch", "browser_navigate", "browser_click",
		"browser_type", "browser_set_input_files", "browser_snapshot",
		"browser_auth_check", "browser_challenge_check", "browser_screenshot",
		"browser_close", "browser_list_tabs",
	}
	found := map[string]bool{}
	for _, item := range rawTools {
		m, _ := item.(map[string]any)
		if name, ok := m["name"].(string); ok {
			found[name] = true
		}
	}
	for _, want := range wantTools {
		if !found[want] {
			t.Fatalf("tools/list missing required tool %q (got %v)", want, found)
		}
	}

	// 3. browser_health (before launch)
	health, isErr := h.callTool("browser_health", map[string]any{})
	if isErr || health["ok"] != true || health["browserReady"] != false {
		t.Fatalf("unexpected initial browser_health: err=%v payload=%v", isErr, health)
	}

	// 4. browser_launch (attach mock CDP)
	launched, isErr := h.callTool("browser_launch", map[string]any{"profile": "default"})
	if isErr || launched["success"] != true || launched["connectedOverCdp"] != true || launched["launchMode"] != "cdp" {
		t.Fatalf("unexpected browser_launch: err=%v payload=%v", isErr, launched)
	}

	// 5. browser_navigate
	nav, isErr := h.callTool("browser_navigate", map[string]any{"url": "https://example.com/app", "profile": "default"})
	if isErr || nav["success"] != true || nav["title"] != "Example App" || nav["requiresHumanAction"] != false {
		t.Fatalf("unexpected browser_navigate: err=%v payload=%v", isErr, nav)
	}

	// 6. browser_snapshot (hybrid + includeAx + includeHtml)
	snap, isErr := h.callTool("browser_snapshot", map[string]any{"profile": "default", "mode": "hybrid", "includeAx": true, "includeHtml": true})
	if isErr || snap["success"] != true || snap["layoutMode"] != "hybrid-v1" {
		t.Fatalf("unexpected hybrid browser_snapshot: err=%v payload=%v", isErr, snap)
	}
	axSnap, _ := snap["axSnapshot"].(map[string]any)
	if !strings.Contains(axSnap["text"].(string), `button "Submit"`) {
		t.Fatalf("expected AX snapshot to include Submit button, got %v", axSnap["text"])
	}
	if !strings.Contains(snap["html"].(string), "<h1>Example App</h1>") {
		t.Fatalf("expected HTML preview in snapshot, got %v", snap["html"])
	}

	// 6b. browser_snapshot (ax mode)
	axOnly, isErr := h.callTool("browser_snapshot", map[string]any{"profile": "default", "mode": "ax"})
	if isErr || axOnly["layoutMode"] != "ax-v1" {
		t.Fatalf("unexpected ax-only snapshot: err=%v payload=%v", isErr, axOnly)
	}

	// 7. browser_click (double click)
	clk, isErr := h.callTool("browser_click", map[string]any{"selector": "#submit", "double": true})
	if isErr || clk["success"] != true || clk["action"] != "double-click" {
		t.Fatalf("unexpected browser_click: err=%v payload=%v", isErr, clk)
	}
	mock.mu.Lock()
	mouseCount := len(mock.mouseEvents)
	mock.mu.Unlock()
	if mouseCount < 5 { // mouseMoved + 2*(mousePressed+mouseReleased)
		t.Fatalf("expected >=5 mouse events for double click, got %d", mouseCount)
	}

	// 8. browser_type
	typed, isErr := h.callTool("browser_type", map[string]any{"selector": "#search", "text": "hello world"})
	if isErr || typed["success"] != true || typed["textLength"] != float64(11) {
		t.Fatalf("unexpected browser_type: err=%v payload=%v", isErr, typed)
	}
	mock.mu.Lock()
	if len(mock.insertedTexts) != 1 || mock.insertedTexts[0] != "hello world" {
		t.Fatalf("expected Input.insertText 'hello world', got %v", mock.insertedTexts)
	}
	mock.mu.Unlock()

	// 9. browser_set_input_files
	uploadFile := filepath.Join(tmp, "sample.txt")
	_ = os.WriteFile(uploadFile, []byte("payload"), 0o644)
	upload, isErr := h.callTool("browser_set_input_files", map[string]any{
		"selector": `input[type="file"]`, "files": []string{uploadFile},
	})
	if isErr || upload["success"] != true || upload["fileCount"] != float64(1) {
		t.Fatalf("unexpected browser_set_input_files: err=%v payload=%v", isErr, upload)
	}
	mock.mu.Lock()
	if len(mock.uploadedFiles) != 1 || mock.uploadedFiles[0] != uploadFile {
		t.Fatalf("expected uploaded file %q, got %v", uploadFile, mock.uploadedFiles)
	}
	mock.mu.Unlock()

	// 10. browser_screenshot (with PII redaction + filePath)
	shotPath := filepath.Join(tmp, "shots", "page.png")
	shot, isErr := h.callTool("browser_screenshot", map[string]any{"fullPage": true, "filePath": shotPath})
	if isErr || shot["success"] != true || shot["savedTo"] != shotPath {
		t.Fatalf("unexpected browser_screenshot: err=%v payload=%v", isErr, shot)
	}
	privacy, _ := shot["privacy"].(map[string]any)
	if privacy["applied"] != true || privacy["nodesRedacted"] != float64(2) {
		t.Fatalf("expected PII overlay applied, got %v", privacy)
	}
	writtenPNG, err := os.ReadFile(shotPath)
	if err != nil || !bytes.Equal(writtenPNG, tinyPNG) {
		t.Fatalf("screenshot PNG mismatch: err=%v len=%d", err, len(writtenPNG))
	}

	// 11. browser_list_tabs (open second tab via newTab=true)
	_, isErr = h.callTool("browser_navigate", map[string]any{"url": "https://example.com/login", "newTab": true})
	if isErr {
		t.Fatalf("second tab navigate failed")
	}
	tabsRes, isErr := h.callTool("browser_list_tabs", map[string]any{"profile": "default"})
	tabs, _ := tabsRes["tabs"].([]any)
	if isErr || len(tabs) != 2 {
		t.Fatalf("expected 2 tabs, got err=%v tabs=%v", isErr, tabsRes)
	}

	// 12. browser_auth_check (on /login page)
	authRes, isErr := h.callTool("browser_auth_check", map[string]any{"profile": "default"})
	if isErr || authRes["rlAuthState"] != "login_required" || authRes["requiresHumanAction"] != true {
		t.Fatalf("expected login_required on /login, got err=%v payload=%v", isErr, authRes)
	}

	// 13. browser_challenge_check (on Cloudflare challenge page)
	_, isErr = h.callTool("browser_navigate", map[string]any{"url": "https://example.com/cdn-cgi/challenge-platform"})
	if isErr {
		t.Fatalf("challenge page navigate failed")
	}
	chalRes, isErr := h.callTool("browser_challenge_check", map[string]any{"profile": "default"})
	chal, _ := chalRes["challenge"].(map[string]any)
	if isErr || chal["challengeDetected"] != true || chal["challengeType"] != "cloudflare" || chal["recommendedPath"] != "manual-handoff" {
		t.Fatalf("expected cloudflare challenge detection, got err=%v payload=%v", isErr, chalRes)
	}

	// 14. browser_close (must NOT kill external CDP browser via Browser.close)
	closed, isErr := h.callTool("browser_close", map[string]any{"profile": "default"})
	if isErr || closed["success"] != true {
		t.Fatalf("unexpected browser_close: err=%v payload=%v", isErr, closed)
	}
	mock.mu.Lock()
	if mock.browserClosed {
		t.Fatalf("browser_close must NOT invoke Browser.close on externally attached CDP browser")
	}
	mock.mu.Unlock()
}

func TestShutdownOnEOFAndCancel(t *testing.T) {
	// Clean EOF shutdown
	svc, cleanup, err := browser.NewService(browser.Config{WorkspaceRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	inR, inW := io.Pipe()
	var out bytes.Buffer
	_ = inW.Close()
	if err := mcp.ServeService(context.Background(), inR, &out, svc); err != nil {
		t.Fatalf("expected nil on EOF, got %v", err)
	}

	// Clean context cancellation shutdown
	ctx, cancel := context.WithCancel(context.Background())
	inR2, inW2 := io.Pipe()
	defer inW2.Close()
	done := make(chan error, 1)
	go func() {
		done <- mcp.ServeService(ctx, inR2, &bytes.Buffer{}, svc)
	}()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected nil on ctx cancel, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ServeService did not exit after context cancellation")
	}
}
