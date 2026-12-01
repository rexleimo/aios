package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestConcurrentCancellationAndJavaScriptIDs(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(_ context.Context, request, response []byte) ([]byte, error) {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(request, &fields)
		mu.Lock()
		methods = append(methods, string(fields["method"]))
		mu.Unlock()
		return response, nil
	}})
	s.send(t, "{\"id\":1e0,\"method\":\"hold\"}\n")
	for _, id := range []string{`"1"`, "null", "2"} {
		s.send(t, "{\"id\":"+id+",\"method\":\"ping\",\"params\":"+id+"}\n")
		if got := resultText(t, s.receive(t)); got != id {
			t.Fatalf("ID/result mismatch: %s, want %s", got, id)
		}
	}
	start := time.Now()
	s.send(t, "{\"method\":\"notifications/cancelled\",\"params\":{\"requestId\":1}}\n")
	if got := resultText(t, s.receive(t)); got != `"cancelled"` || time.Since(start) > time.Second {
		t.Fatalf("notification was blocked: %s", got)
	}
	// The fixture answers 1e0 with 1: Number equality must find the held request.
	s.send(t, "{\"id\":1,\"method\":\"ping\",\"params\":\"reused\"}\n")
	if got := resultText(t, s.receive(t)); got != `"reused"` {
		t.Fatalf("completed ID retained: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(methods) != 5 || methods[3] != `"hold"` {
		t.Fatalf("request correlation failed: %v", methods)
	}
}

func TestServerMessagesAndClientResponsesAreTransparent(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("server"), Transform: func(_ context.Context, request, response []byte) ([]byte, error) {
		return nil, errors.New("server messages must not be transformed")
	}})
	for _, expected := range []string{"notifications/progress", "sampling/createMessage", "unmatched"} {
		if got := s.receive(t); !bytes.Contains(got, []byte(expected)) {
			t.Fatalf("lost server message: %s", got)
		}
	}
	s.send(t, "{\"id\":55,\"result\":{\"answer\":true}}\n")
	if got := s.receive(t); !bytes.Contains(got, []byte(`"answer":true`)) {
		t.Fatalf("client response not forwarded: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatalf("client response was tracked as pending: %v", err)
	}
}

func TestServerRequestIDMayOverlapPendingClientID(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("server-collision"), Transform: func(_ context.Context, request, response []byte) ([]byte, error) {
		if !bytes.Contains(request, []byte(`"hold"`)) || !bytes.Contains(response, []byte(`"completed"`)) {
			return nil, errors.New("server request or client response consumed pending call")
		}
		return response, nil
	}})
	s.send(t, "{\"id\":55,\"method\":\"hold\"}\n")
	if got := s.receive(t); !bytes.Contains(got, []byte(`"sampling/createMessage"`)) {
		t.Fatalf("server request was mistaken for response: %s", got)
	}
	s.send(t, "{\"id\":55,\"result\":\"sampled\"}\n")
	if got := resultText(t, s.receive(t)); got != `"completed"` {
		t.Fatalf("lost original client request: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}

func TestStderrRemainsBinaryAndUncapped(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("stderr")})
	s.send(t, "{\"id\":1,\"method\":\"ping\",\"params\":true}\n")
	if got := resultText(t, s.receive(t)); got != "true" {
		t.Fatalf("protocol mixed with stderr: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
	want := strings.Repeat("diagnostic\x00\xff\n", 400000)
	if got := s.stderr.buf.String(); got != want {
		t.Fatalf("stderr changed: got %d bytes, want %d", len(got), len(want))
	}
}

func TestParseErrorAndUpstreamRecovery(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("invalid")})
	s.send(t, " \r\n{bad\r\n")
	if got := string(s.receive(t)); got != `{"jsonrpc":"2.0","error":{"code":-32700,"message":"Parse error"},"id":null}` {
		t.Fatalf("wrong parse error: %s", got)
	}
	s.send(t, "{\"id\":9,\"method\":\"ping\",\"params\":true}\n")
	if got := resultText(t, s.receive(t)); got != "true" {
		t.Fatalf("recovery failed: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
	if diagnostic := s.stderr.buf.String(); !strings.Contains(diagnostic, "invalid upstream JSON: {invalid upstream") {
		t.Fatalf("missing stderr diagnostic: %q", diagnostic)
	}
}

func TestTransformDoesNotBlockControlOrChangePayload(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(ctx context.Context, request, response []byte) ([]byte, error) {
		if bytes.Contains(request, []byte(`"tools/call"`)) {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return response, nil
	}})
	payload := `{"content":[{"type":"image","data":"AAAB//8=","mimeType":"image/png"},{"type":"audio","data":"AAAA"},{"type":"resource","resource":{"text":"\u0000\ud800🙂"}}],"structuredContent":{"x":[1e0]},"_meta":{"foreign":true},"unknown":{"order":1}}`
	s.send(t, "{\"id\":1,\"method\":\"tools/call\",\"params\":"+payload+"}\n")
	<-started
	s.send(t, "{\"id\":2,\"method\":\"ping\",\"params\":\"fast\"}\n")
	if got := resultText(t, s.receive(t)); got != `"fast"` {
		t.Fatalf("transform blocked control response: %s", got)
	}
	close(release)
	if got := resultText(t, s.receive(t)); got != payload {
		t.Fatalf("lossless payload changed: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}

func TestUpstreamArgvEnvironmentAndCwd(t *testing.T) {
	spec := fixtureSpec("echo", "space arg", `quote"arg`, "", "中文🙂", `trailing\`)
	spec.Cwd = t.TempDir()
	spec.Env = append(os.Environ(), "AIOS_PROXY_VALUE=unchanged value")
	s := newSession(t, Config{Spec: spec})
	s.send(t, "{\"id\":1,\"method\":\"inspect\"}\n")
	var observed struct {
		Args []string
		Cwd  string
		Env  string
	}
	if err := json.Unmarshal([]byte(resultText(t, s.receive(t))), &observed); err != nil {
		t.Fatal(err)
	}
	if observed.Cwd != spec.Cwd || observed.Env != "unchanged value" || strings.Join(observed.Args, "\x00") != strings.Join(spec.Args[2:], "\x00") {
		t.Fatalf("launch context changed: %+v", observed)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}
