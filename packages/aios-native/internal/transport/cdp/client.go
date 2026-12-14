package cdp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type Client struct {
	conn           *websocket.Conn
	mu             sync.Mutex
	id             uint64
	commandTimeout time.Duration
}

func endpoint(raw string, websocketURL bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Fragment != "" {
		return nil, ErrEndpoint
	}
	valid := u.Scheme == "http" || u.Scheme == "https"
	if websocketURL {
		valid = u.Scheme == "ws" || u.Scheme == "wss"
	}
	if !valid {
		return nil, ErrEndpoint
	}
	return u, nil
}

// Open discovers the announced WS authority without rewriting it to match the
// discovery authority. Every failure is classified without reflecting URLs.
func Open(parent context.Context, config Config) (*Client, error) {
	ctx, cancel := commandContext(parent, config.CommandTimeout)
	defer cancel()
	base := config.URL
	if base == "" {
		base = "http://127.0.0.1:9222"
	}
	u, err := endpoint(base, false)
	if err != nil {
		return nil, err
	}
	u.Path += "/json/version"
	if u.RawPath != "" {
		u.RawPath += "/json/version"
	}
	client, closeIdle := httpClient(config.HTTPClient, false)
	defer closeIdle()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrEndpoint
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, safe(ctx, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, ErrCommand
	}
	var discovery struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	decoder := json.NewDecoder(response.Body)
	if decoder.Decode(&discovery) != nil || discovery.WebSocketDebuggerURL == "" {
		return nil, ErrCommand
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, ErrCommand
	}
	return dial(parent, config, discovery.WebSocketDebuggerURL)
}

func dial(parent context.Context, config Config, raw string) (*Client, error) {
	if _, err := endpoint(raw, true); err != nil {
		return nil, err
	}
	ctx, cancel := commandContext(parent, config.CommandTimeout)
	defer cancel()
	client, closeIdle := httpClient(config.HTTPClient, true)
	defer closeIdle()
	conn, response, err := websocket.Dial(ctx, raw, &websocket.DialOptions{HTTPClient: client, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		if response != nil && response.Body != nil {
			response.Body.Close()
		}
		return nil, safe(ctx, err)
	}
	conn.SetReadLimit(MessageLimit)
	return &Client{conn: conn, commandTimeout: config.CommandTimeout}, nil
}

// Command serializes this operation's commands and correlates both integer ID
// and flattened session. Events and unrelated responses cannot satisfy it.
func (c *Client) Command(parent context.Context, session, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ctx, cancel := commandContext(parent, c.commandTimeout)
	defer cancel()
	c.id++
	if params == nil {
		params = map[string]any{}
	}
	request := struct {
		ID      uint64 `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params"`
		Session string `json:"sessionId,omitempty"`
	}{c.id, method, params, session}
	data, err := json.Marshal(request)
	if err != nil || c.conn.Write(ctx, websocket.MessageText, data) != nil {
		return nil, safe(ctx, err)
	}
	for {
		kind, data, err := c.conn.Read(ctx)
		if err != nil {
			return nil, safe(ctx, err)
		}
		if kind != websocket.MessageText {
			return nil, ErrCommand
		}
		var frame struct {
			ID      json.RawMessage `json:"id"`
			Session string          `json:"sessionId"`
			Result  json.RawMessage `json:"result"`
			Error   json.RawMessage `json:"error"`
		}
		if json.Unmarshal(data, &frame) != nil {
			return nil, ErrCommand
		}
		if len(frame.ID) == 0 {
			continue
		}
		var id uint64
		if json.Unmarshal(frame.ID, &id) != nil || id != c.id || frame.Session != session {
			continue
		}
		if len(frame.Error) != 0 || len(frame.Result) == 0 || frame.Result[0] != '{' {
			return nil, ErrCommand
		}
		return frame.Result, nil
	}
}

func (c *Client) Close() { _ = c.conn.CloseNow() }
