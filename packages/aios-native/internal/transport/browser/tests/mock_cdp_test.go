package browser_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/coder/websocket"
)

// tinyPNG is a valid 1x1 transparent PNG.
var tinyPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

type mockTab struct {
	targetID  string
	sessionID string
	url       string
	title     string
	text      string
	authSel   []string
	chalSel   []string
}

type mockCDPServer struct {
	srv              *httptest.Server
	mu               sync.Mutex
	tabs             []*mockTab
	tabsBySession    map[string]*mockTab
	nextID           int
	mouseEvents      []map[string]any
	insertedTexts    []string
	uploadedFiles    []string
	browserClosed    bool
	screenshotParams []map[string]any
}

func newMockCDPServer(t *testing.T) *mockCDPServer {
	t.Helper()
	m := &mockCDPServer{
		tabsBySession: map[string]*mockTab{},
		nextID:        1,
	}
	initial := &mockTab{
		targetID: "target-1",
		url:      "about:blank",
		title:    "New Tab",
		text:     "Welcome to the workspace",
	}
	m.tabs = []*mockTab{initial}

	mux := http.NewServeMux()
	mux.HandleFunc("/json/version", func(w http.ResponseWriter, r *http.Request) {
		wsURL := "ws://" + r.Host + "/devtools/browser/mock"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"Browser":              "MockChrome/130.0",
			"webSocketDebuggerUrl": wsURL,
		})
	})
	mux.HandleFunc("/json/list", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		items := make([]map[string]string, 0, len(m.tabs))
		for _, tab := range m.tabs {
			items = append(items, map[string]string{
				"id": tab.targetID, "type": "page", "title": tab.title, "url": tab.url,
			})
		}
		m.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(items)
	})
	mux.HandleFunc("/devtools/browser/mock", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		m.serveWS(r.Context(), conn)
	})

	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockCDPServer) serveWS(ctx context.Context, conn *websocket.Conn) {
	for {
		_, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var req struct {
			ID      uint64          `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
			Session string          `json:"sessionId"`
		}
		if json.Unmarshal(data, &req) != nil {
			continue
		}
		result, rpcErr := m.handle(req.Session, req.Method, req.Params)
		resp := map[string]any{"id": req.ID}
		if req.Session != "" {
			resp["sessionId"] = req.Session
		}
		if rpcErr != nil {
			resp["error"] = map[string]any{"code": -32000, "message": rpcErr.Error()}
		} else {
			if result == nil {
				result = map[string]any{}
			}
			resp["result"] = result
		}
		out, _ := json.Marshal(resp)
		if err := conn.Write(ctx, websocket.MessageText, out); err != nil {
			return
		}
	}
}

func (m *mockCDPServer) handle(session, method string, rawParams json.RawMessage) (any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var params map[string]any
	_ = json.Unmarshal(rawParams, &params)

	switch method {
	case "Target.getTargets":
		infos := make([]map[string]any, 0, len(m.tabs))
		for _, tab := range m.tabs {
			infos = append(infos, map[string]any{
				"targetId": tab.targetID, "type": "page", "title": tab.title, "url": tab.url,
			})
		}
		return map[string]any{"targetInfos": infos}, nil

	case "Target.createTarget":
		m.nextID++
		u, _ := params["url"].(string)
		tab := &mockTab{targetID: fmt.Sprintf("target-%d", m.nextID), url: u, title: "New Tab"}
		m.tabs = append(m.tabs, tab)
		return map[string]any{"targetId": tab.targetID}, nil

	case "Target.attachToTarget":
		tid, _ := params["targetId"].(string)
		for _, tab := range m.tabs {
			if tab.targetID == tid {
				if tab.sessionID == "" {
					tab.sessionID = "sess-" + tid
				}
				m.tabsBySession[tab.sessionID] = tab
				return map[string]any{"sessionId": tab.sessionID}, nil
			}
		}
		return nil, fmt.Errorf("unknown target %s", tid)

	case "Target.activateTarget", "Target.detachFromTarget", "Page.enable", "Runtime.enable", "DOM.enable", "Accessibility.enable":
		return map[string]any{}, nil

	case "Target.closeTarget":
		return map[string]any{"success": true}, nil

	case "Browser.close":
		m.browserClosed = true
		return map[string]any{}, nil

	case "Page.navigate":
		tab := m.tabsBySession[session]
		if tab == nil {
			return nil, fmt.Errorf("unknown session %s", session)
		}
		u, _ := params["url"].(string)
		tab.url = u
		tab.authSel, tab.chalSel = nil, nil
		switch {
		case strings.Contains(u, "/login"):
			tab.title = "Sign In"
			tab.text = "Please enter your password to login to your account"
			tab.authSel = []string{`input[type="password"]`}
		case strings.Contains(u, "/cdn-cgi/challenge-platform"):
			tab.title = "Just a moment..."
			tab.text = "Checking your browser before accessing example.com"
			tab.chalSel = []string{".cf-turnstile"}
		default:
			tab.title = "Example App"
			tab.text = "Dashboard ready with Submit button and search input."
		}
		return map[string]any{"frameId": "frame-1"}, nil

	case "Runtime.evaluate":
		tab := m.tabsBySession[session]
		expr, _ := params["expression"].(string)
		return map[string]any{"result": map[string]any{"type": "object", "value": evalMockExpr(tab, expr)}}, nil

	case "Accessibility.getFullAXTree":
		tab := m.tabsBySession[session]
		return map[string]any{
			"nodes": []map[string]any{
				{"nodeId": "1", "role": map[string]string{"value": "RootWebArea"}, "name": map[string]string{"value": tab.title}, "childIds": []string{"2", "3", "4"}},
				{"nodeId": "2", "backendDOMNodeId": 10, "role": map[string]string{"value": "heading"}, "name": map[string]string{"value": "Dashboard"}, "properties": []map[string]any{{"name": "level", "value": map[string]any{"value": 1}}}},
				{"nodeId": "3", "backendDOMNodeId": 11, "role": map[string]string{"value": "button"}, "name": map[string]string{"value": "Submit"}},
				{"nodeId": "4", "backendDOMNodeId": 12, "role": map[string]string{"value": "textbox"}, "name": map[string]string{"value": "Search"}},
			},
		}, nil

	case "Input.dispatchMouseEvent":
		m.mouseEvents = append(m.mouseEvents, params)
		return map[string]any{}, nil

	case "Input.insertText":
		txt, _ := params["text"].(string)
		m.insertedTexts = append(m.insertedTexts, txt)
		return map[string]any{}, nil

	case "DOM.getDocument":
		return map[string]any{"root": map[string]any{"nodeId": 1}}, nil

	case "DOM.querySelector":
		return map[string]any{"nodeId": 42}, nil

	case "DOM.setFileInputFiles":
		if rawFiles, ok := params["files"].([]any); ok {
			for _, f := range rawFiles {
				if s, ok := f.(string); ok {
					m.uploadedFiles = append(m.uploadedFiles, s)
				}
			}
		}
		return map[string]any{}, nil

	case "Page.captureScreenshot":
		m.screenshotParams = append(m.screenshotParams, params)
		return map[string]any{"data": base64.StdEncoding.EncodeToString(tinyPNG)}, nil

	default:
		return map[string]any{}, nil
	}
}

func evalMockExpr(tab *mockTab, expr string) any {
	switch {
	case expr == "document.readyState":
		return "complete"
	case strings.Contains(expr, "window.location.href") && strings.Contains(expr, "authSelectors"):
		return map[string]any{
			"url": tab.url, "title": tab.title, "textSample": tab.text,
			"authSelectors": tab.authSel, "challengeSelectors": tab.chalSel,
		}
	case strings.Contains(expr, "window.location.href") && strings.Contains(expr, "document.title") && !strings.Contains(expr, "pageSummary"):
		return map[string]any{"url": tab.url, "title": tab.title}
	case strings.Contains(expr, "document.documentElement.outerHTML"):
		return "<html><body><h1>" + tab.title + "</h1><button id=\"submit\">Submit</button></body></html>"
	case strings.Contains(expr, "pageSummary"):
		return map[string]any{
			"pageSummary": map[string]any{
				"title": tab.title, "url": tab.url, "pageType": "content",
				"viewport":   map[string]int{"width": 1280, "height": 720},
				"stats":      map[string]int{"imageCount": 0, "canvasCount": 0, "modalCount": 0, "textNodeCount": 1, "interactiveCount": 1},
				"textSample": tab.text,
			},
			"regions":     []map[string]any{{"name": "main", "bbox": map[string]int{"x": 0, "y": 0, "width": 1280, "height": 720}, "itemCount": 1, "sampleText": []string{tab.text}}},
			"elements":    []map[string]any{{"role": "button", "tag": "button", "text": "Submit", "selectorHint": "#submit", "clickable": true, "x": 100, "y": 200, "width": 80, "height": 32, "region": "main"}},
			"textBlocks":  []map[string]any{{"text": tab.text, "x": 20, "y": 40, "width": 400, "height": 30, "region": "main"}},
			"visualHints": map[string]any{"hasModal": false, "hasCanvas": false, "hasLargeMedia": false, "needsVisualFallback": false, "reason": "layout-data-sufficient"},
		}
	case strings.Contains(expr, "nodesRedacted"):
		return map[string]any{"nodesRedacted": 2, "elementsBlurred": 1}
	case strings.Contains(expr, "el.focus()"):
		return map[string]any{"found": true}
	case strings.Contains(expr, "getBoundingClientRect"):
		return map[string]any{"found": true, "x": 140.0, "y": 216.0, "width": 80.0, "height": 32.0}
	default:
		return map[string]any{}
	}
}
