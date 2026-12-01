package auth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/presentation"
)

// The fixture stores no real browser state. Transcripts deliberately omit
// Runtime expressions and all cookie/password values, even on failure.
type browserFixture struct {
	mu             sync.Mutex
	ctx            context.Context
	cancel         context.CancelFunc
	targets        map[string]bool
	sessions       map[string]string
	next           int
	methods        []string
	cookie         bool
	scenario       string
	hold           bool
	held           chan struct{}
	release        chan struct{}
	bad            bool
	injectionOK    bool
	username       string
	password       string
	gapHook        func(string)
	gapSize        int
	gapConnections int
	gapWG          sync.WaitGroup
	url            string
}

func newBrowserFixture() *browserFixture {
	ctx, cancel := context.WithCancel(context.Background())
	return &browserFixture{ctx: ctx, cancel: cancel, targets: map[string]bool{"external": true}, sessions: map[string]string{}, cookie: true, held: make(chan struct{}, 32), release: make(chan struct{}, 32)}
}

func (f *browserFixture) handler(w http.ResponseWriter, r *http.Request) {
	f.gapWG.Add(1)
	defer f.gapWG.Done()
	switch r.URL.Path {
	case "/wait-held":
		select {
		case <-f.held:
			fmt.Fprint(w, `{}`)
		case <-r.Context().Done():
		case <-f.ctx.Done():
		}
	case "/json/version":
		f.mu.Lock()
		scenario := f.scenario
		f.mu.Unlock()
		if scenario == "missing-ws" {
			fmt.Fprint(w, `{}`)
			return
		}
		if scenario == "invalid-ws" {
			fmt.Fprint(w, `{"webSocketDebuggerUrl":"file:///private"}`)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "ws" + strings.TrimPrefix(f.url, "http") + "/socket?announced=preserved"})
	case "/state":
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"targets": len(f.targets), "external": f.targets["external"], "sessions": len(f.sessions), "methods": append([]string{}, f.methods...), "bad": f.bad, "injectionOK": f.injectionOK})
	case "/control":
		var value struct {
			Scenario string `json:"scenario"`
			Hold     bool   `json:"hold"`
			Cookie   *bool  `json:"cookie"`
			Release  bool   `json:"release"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if json.NewDecoder(r.Body).Decode(&value) != nil {
			w.WriteHeader(400)
			return
		}
		f.mu.Lock()
		f.scenario = value.Scenario
		f.hold = value.Hold
		if value.Cookie != nil {
			f.cookie = *value.Cookie
		}
		f.mu.Unlock()
		if value.Username != "" || value.Password != "" {
			f.mu.Lock()
			f.username = value.Username
			f.password = value.Password
			f.mu.Unlock()
		}
		if value.Release {
			select {
			case f.release <- struct{}{}:
			default:
			}
		}
		fmt.Fprint(w, `{}`)
	case "/socket":
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer conn.CloseNow()
		f.mu.Lock()
		f.gapConnections++
		f.mu.Unlock()
		for {
			_, data, err := conn.Read(f.ctx)
			if err != nil {
				return
			}
			var message struct {
				ID      uint64         `json:"id"`
				Method  string         `json:"method"`
				Params  map[string]any `json:"params"`
				Session string         `json:"sessionId"`
			}
			if json.Unmarshal(data, &message) != nil {
				return
			}
			result, problem, hold := f.command(message.Method, message.Params, message.Session)
			if f.gapHook != nil {
				f.gapHook(message.Method)
			}
			if hold {
				select {
				case f.held <- struct{}{}:
				default:
				}
				select {
				case <-f.release:
				case <-f.ctx.Done():
					return
				}
			}
			response := map[string]any{"id": message.ID, "result": result}
			if message.Session != "" {
				response["sessionId"] = message.Session
			}
			if problem {
				delete(response, "result")
				response["error"] = map[string]any{"code": -1, "message": "fixture-private-payload"}
			}
			encoded, _ := json.Marshal(response)
			f.mu.Lock()
			size := f.gapSize
			f.mu.Unlock()
			if message.Method == "Network.getCookies" && size > 0 {
				response["padding"] = ""
				encoded, _ = json.Marshal(response)
				response["padding"] = strings.Repeat("x", size-len(encoded))
				encoded, _ = json.Marshal(response)
			}
			if conn.Write(f.ctx, websocket.MessageText, encoded) != nil {
				return
			}
		}
	default:
		w.WriteHeader(404)
	}
}

func (f *browserFixture) command(method string, params map[string]any, session string) (any, bool, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.methods = append(f.methods, method)
	result := map[string]any{}
	problem := f.scenario == method
	hold := f.hold && method == "Network.getCookies"
	switch method {
	case "Target.createTarget":
		if params["url"] != "about:blank" || params["background"] != true || params["browserContextId"] != nil {
			f.bad = true
		}
		f.next++
		target := fmt.Sprintf("owned-%d", f.next)
		f.targets[target] = true
		result["targetId"] = target
	case "Target.attachToTarget":
		target, _ := params["targetId"].(string)
		if target == "external" || !f.targets[target] || params["flatten"] != true {
			f.bad = true
		}
		sid := "session-" + target
		f.sessions[sid] = target
		result["sessionId"] = sid
	case "Target.detachFromTarget":
		sid, _ := params["sessionId"].(string)
		if f.sessions[sid] == "" {
			f.bad = true
		}
		delete(f.sessions, sid)
	case "Target.closeTarget":
		target, _ := params["targetId"].(string)
		if target == "external" || !f.targets[target] {
			f.bad = true
		}
		if !problem {
			delete(f.targets, target)
			for sid, t := range f.sessions {
				if t == target {
					delete(f.sessions, sid)
				}
			}
		}
		result["success"] = !problem
	case "Runtime.enable", "Page.enable", "Network.enable":
		if f.sessions[session] == "" {
			f.bad = true
		}
	case "Page.navigate":
		if f.scenario == "navigation-errorText" {
			result["errorText"] = "fixture-private-payload"
		}
		if f.scenario == "navigation-error" {
			result["error"] = "fixture-private-payload"
		}
	case "Runtime.evaluate":
		expression, _ := params["expression"].(string)
		f.injectionOK = strings.Contains(expression, "nativeSetter.call(inp,") && strings.Contains(expression, "dispatchEvent") && strings.Contains(expression, "sign in")
		if f.username != "" || f.password != "" {
			f.injectionOK = f.injectionOK && strings.Contains(expression, "nativeSetter.call(inp, "+presentation.Quote(f.username)+");") && strings.Contains(expression, "nativeSetter.call(inp, "+presentation.Quote(f.password)+");")
		}
		if f.scenario == "exception" {
			result["exceptionDetails"] = map[string]any{"text": "fixture-private-payload"}
		}
	case "Network.getCookies":
		urls, _ := params["urls"].([]any)
		if len(urls) != 1 || urls[0] != "https://www.xiaohongshu.com" && urls[0] != "https://jimeng.jianying.com" {
			f.bad = true
		}
		cookies := []any{}
		if f.cookie && len(urls) == 1 {
			name := "a1"
			if urls[0] == "https://jimeng.jianying.com" {
				name = "sessionid"
			}
			if f.scenario == "wrong-cookie" {
				name = "wrong"
			}
			cookies = append(cookies, map[string]any{"name": name, "value": ""})
		}
		result["cookies"] = cookies
	default:
		f.bad = true
		problem = true
	}
	return result, problem, hold
}

func (f *browserFixture) start() *httptest.Server {
	server := httptest.NewServer(http.HandlerFunc(f.handler))
	f.url = server.URL
	return server
}

func serveFixture() {
	f := newBrowserFixture()
	defer f.cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(3)
	}
	f.url = "http://" + listener.Addr().String()
	server := &http.Server{Handler: http.HandlerFunc(f.handler), ReadHeaderTimeout: time.Second}
	go server.Serve(listener)
	fmt.Println(f.url)
	_, _ = os.Stdin.Read(make([]byte, 1))
	f.cancel()
	_ = server.Close()
}
