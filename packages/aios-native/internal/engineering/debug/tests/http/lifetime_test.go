package http_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	app "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug"
	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/domain"
	api "github.com/rexleimo/aios/packages/aios-native/internal/engineering/debug/http"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func start(t *testing.T, c app.Config) *app.Runtime {
	t.Helper()
	c.DataDir = filepath.Join(t.TempDir(), "data")
	r, e := app.Start(context.Background(), c)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := r.Close(); e != nil {
			t.Error(e)
		}
	})
	return r
}
func connect(t *testing.T, port int) net.Conn {
	t.Helper()
	c, e := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}
func TestSSEContracts(t *testing.T) {
	t.Run("SSE-order", func(t *testing.T) {
		subscribed := make(chan struct{}, 1)
		emitted := make(chan struct{}, 1)
		events := api.NewEventBus()
		events.OnSubscribe = func() { subscribed <- struct{}{} }
		r := start(t, app.Config{Port: 0, Events: events})
		events.OnEmit = func(v d.Value) {
			rows, e := r.Store.ReadLogs(d.U)
			if e != nil || len(rows.Items) != 1 {
				t.Error("publish preceded append")
			}
			emitted <- struct{}{}
		}
		conn := connect(t, r.Port())
		_, _ = io.WriteString(conn, "GET /api/events HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n")
		<-subscribed
		_ = conn.SetReadDeadline(time.Now().Add(25 * time.Millisecond))
		b := make([]byte, 1)
		if n, e := conn.Read(b); n != 0 || e == nil {
			t.Fatal("unexpected eager frame/header flush")
		}
		_ = conn.SetReadDeadline(time.Time{})
		result, e := http.Post(fmt.Sprintf("http://127.0.0.1:%d/api/logs/single", r.Port()), "application/json", strings.NewReader(`{"id":"a","timestamp":0,"level":"info","message":"<>&"}`))
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := io.ReadAll(result.Body)
		_ = result.Body.Close()
		select {
		case <-emitted:
		default:
			t.Fatal("ingest reply preceded event")
		}
		if string(raw) != `{"success":true}` {
			t.Fatal(string(raw))
		}
		response, e := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "GET"})
		if e != nil {
			t.Fatal(e)
		}
		if response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("Cache-Control") != "no-cache" || response.Header.Get("Connection") != "keep-alive" {
			t.Fatal(response.Header)
		}
		reader := bufio.NewReader(response.Body)
		line, e := reader.ReadString('\n')
		if e != nil || line != "data: {\"id\":\"a\",\"timestamp\":0,\"level\":\"info\",\"message\":\"<>&\"}\n" {
			t.Fatal(line, e)
		}
		line, e = reader.ReadString('\n')
		if e != nil || line != "\n" {
			t.Fatal(line, e)
		}
		_ = r.Close()
		_ = response.Body.Close()
	})
	t.Run("SSE-disconnect", func(t *testing.T) {
		events := api.NewEventBus()
		subscribed := make(chan struct{}, 2)
		events.OnSubscribe = func() { subscribed <- struct{}{} }
		r := start(t, app.Config{Port: 0, Events: events})
		a, b := connect(t, r.Port()), connect(t, r.Port())
		for _, c := range []net.Conn{a, b} {
			_, _ = io.WriteString(c, "GET /api/events HTTP/1.1\r\nHost: fixture\r\n\r\n")
			<-subscribed
		}
		if events.Subscribers() != 2 {
			t.Fatal("subscriptions")
		}
		_ = a.Close()
		deadline := time.NewTimer(time.Second)
		defer deadline.Stop()
		for events.Subscribers() != 1 {
			select {
			case <-deadline.C:
				t.Fatal("disconnected subscriber retained")
			default:
				time.Sleep(time.Millisecond)
			}
		}
		_ = r.Close()
		if events.Subscribers() != 0 {
			t.Fatal("owned SSE handler not joined")
		}
	})
}

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("synthetic broken stdout") }
func TestRuntimeOwnership(t *testing.T) {
	t.Run("LIFE-startup-fail", func(t *testing.T) {
		var acquired net.Listener
		r, e := app.Start(context.Background(), app.Config{Port: 0, DataDir: filepath.Join(t.TempDir(), "data"), Listen: func(network, address string) (net.Listener, error) {
			var e error
			acquired, e = net.Listen(network, address)
			return acquired, e
		}, AfterBind: func() error { return errors.New("synthetic post-bind failure") }})
		if e == nil || r == nil {
			t.Fatal("startup failure missing")
		}
		c, e := net.DialTimeout("tcp4", acquired.Addr().String(), 50*time.Millisecond)
		if e == nil {
			_ = c.Close()
			t.Fatal("startup listener leaked")
		}
		if e := r.Close(); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("LIFE-write-fail", func(t *testing.T) {
		r := start(t, app.Config{Port: 0})
		in, writer := io.Pipe()
		done := make(chan error, 1)
		go func() { done <- r.Serve(context.Background(), in, broken{}) }()
		_, _ = io.WriteString(writer, "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n")
		if e := <-done; e == nil || !strings.Contains(e.Error(), "broken stdout") {
			t.Fatal(e)
		}
		_ = writer.Close()
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if e := r.Close(); e != nil {
					t.Error(e)
				}
			}()
		}
		wg.Wait()
		c, e := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", r.Port()), 50*time.Millisecond)
		if e == nil {
			_ = c.Close()
			t.Fatal("owned HTTP survived failed stdout")
		}
	})
	t.Run("Embedding-close", func(t *testing.T) {
		r := start(t, app.Config{Port: 0})
		in, w := io.Pipe()
		done := make(chan error, 1)
		go func() { done <- r.Serve(context.Background(), in, io.Discard) }()
		if e := r.Close(); e != nil {
			t.Fatal(e)
		}
		_ = w.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("wire reader not settled")
		}
	})
}
