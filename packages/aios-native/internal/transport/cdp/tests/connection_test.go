package cdp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

func check(t *testing.T, condition bool, message string) {
	t.Helper()
	if !condition {
		t.Fatal(message)
	}
}

func fixture(t *testing.T, answer func(context.Context, *websocket.Conn, []byte)) (*httptest.Server, cdp.Config) {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			_ = json.NewEncoder(w).Encode(map[string]string{"webSocketDebuggerUrl": "ws" + strings.TrimPrefix(server.URL, "http") + "/socket"})
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, data, err := conn.Read(ctx)
		if err == nil {
			answer(ctx, conn, data)
		}
	}))
	t.Cleanup(server.Close)
	return server, cdp.Config{URL: server.URL, HTTPClient: server.Client()}
}

func write(ctx context.Context, conn *websocket.Conn, value any) {
	data, _ := json.Marshal(value)
	_ = conn.Write(ctx, websocket.MessageText, data)
}

func TestCommandCorrelatesSessionAndIgnoresEvents(t *testing.T) {
	_, config := fixture(t, func(ctx context.Context, c *websocket.Conn, data []byte) {
		var request map[string]any
		_ = json.Unmarshal(data, &request)
		write(ctx, c, map[string]any{"method": "Runtime.event"})
		write(ctx, c, map[string]any{"id": 99, "sessionId": "s", "result": map[string]any{"wrong": true}})
		write(ctx, c, map[string]any{"id": request["id"], "sessionId": "other", "result": map[string]any{"wrong": true}})
		write(ctx, c, map[string]any{"id": request["id"], "sessionId": "s", "result": map[string]any{"ok": true}})
	})
	client, err := cdp.Open(context.Background(), config)
	check(t, err == nil, "fixture connection failed")
	defer client.Close()
	data, err := client.Command(context.Background(), "s", "Network.enable", nil)
	check(t, err == nil && string(data) == `{"ok":true}`, "unrelated session/id completed wrong command")
}

func TestMalformedAndErrorResponsesAreSafe(t *testing.T) {
	for _, response := range []string{`[]`, `{"id":1,"error":{"message":"fixture-private-payload"}}`, `{"id":1,"result":null}`, `{"id":1,"result":[]}`, `invalid`} {
		t.Run(fmt.Sprintf("frame-%d", len(response)), func(t *testing.T) {
			_, config := fixture(t, func(ctx context.Context, c *websocket.Conn, _ []byte) {
				_ = c.Write(ctx, websocket.MessageText, []byte(response))
			})
			client, err := cdp.Open(context.Background(), config)
			check(t, err == nil, "fixture connection failed")
			defer client.Close()
			_, err = client.Command(context.Background(), "", "Method", nil)
			check(t, err == cdp.ErrCommand, "unsafe/malformed frame classification")
		})
	}
}

func TestCommandCancellationAndHandshakeDeadline(t *testing.T) {
	ready := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	_, config := fixture(t, func(ctx context.Context, c *websocket.Conn, _ []byte) { close(ready); <-release })
	client, err := cdp.Open(context.Background(), config)
	check(t, err == nil, "fixture connection failed")
	defer client.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := client.Command(ctx, "", "Hold", nil); done <- err }()
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("command not admitted")
	}
	cancel()
	select {
	case err := <-done:
		check(t, err == cdp.ErrTimeout, "cancel class incorrect")
	case <-time.After(time.Second):
		t.Fatal("command ignored cancellation")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	ctx, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stop()
	_, err = cdp.Open(ctx, cdp.Config{URL: server.URL, HTTPClient: server.Client()})
	check(t, err == cdp.ErrTimeout, "discovery ignored deadline")
}

func TestEndpointSyntaxIsNotAnAuthoritySafelist(t *testing.T) {
	for _, raw := range []string{"file:///tmp/cdp", "ws://127.0.0.1:1", "http:///missing-host", "http://%invalid"} {
		_, err := cdp.Open(context.Background(), cdp.Config{URL: raw})
		check(t, err == cdp.ErrEndpoint, "invalid connector scheme accepted")
	}
}

func TestFiveSecondCommandDeadlineAndHandshakeCancellation(t *testing.T) {
	ready, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	_, config := fixture(t, func(ctx context.Context, c *websocket.Conn, _ []byte) { close(ready); <-release })
	client, err := cdp.Open(context.Background(), config)
	check(t, err == nil, "fixture connection failed")
	defer client.Close()
	start := time.Now()
	_, err = client.Command(context.Background(), "", "Hold", nil)
	check(t, err == cdp.ErrTimeout && time.Since(start) >= 4*time.Second && time.Since(start) < 7*time.Second, "per-command5s deadline not enforced")
	select {
	case <-ready:
	default:
		t.Fatal("deadline occurred before operation admitted")
	}
	opening := make(chan struct{})
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/version" {
			fmt.Fprintf(w, `{"webSocketDebuggerUrl":"ws%s/socket"}`, strings.TrimPrefix(server.URL, "http"))
			return
		}
		close(opening)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := cdp.Open(ctx, cdp.Config{URL: server.URL, HTTPClient: server.Client()}); done <- err }()
	select {
	case <-opening:
	case <-time.After(time.Second):
		t.Fatal("handshake not admitted")
	}
	cancel()
	select {
	case err := <-done:
		check(t, err == cdp.ErrTimeout, "handshake cancel classified incorrectly")
	case <-time.After(time.Second):
		t.Fatal("handshake ignored cancellation")
	}
}
