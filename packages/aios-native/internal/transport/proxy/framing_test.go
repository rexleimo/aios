package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

func TestLargeFramesAndLifetimeExceedFiniteProcessLimits(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(_ context.Context, request, response []byte) ([]byte, error) {
		return response, nil
	}})
	total := 0
	for id, size := range []int{5*1024*1024 + 17, 4*1024*1024 + 17} {
		payload := `"` + strings.Repeat("x", size) + `"`
		frame := fmt.Sprintf("{\"id\":%d,\"method\":\"tools/call\",\"params\":%s}\r\n", id, payload)
		s.send(t, frame)
		total += len(frame)
		if got := resultText(t, s.receive(t)); got != payload {
			t.Fatalf("large frame changed: got %d bytes, want %d", len(got), len(payload))
		}
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
	t.Logf("real upstream relayed %d cumulative request bytes; largest payload=%d (>4 MiB)", total, 5*1024*1024+17)
}

func TestUTF8ChunksCRLFAndUnterminatedFinalLine(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("partial")})
	if got := string(s.receive(t)); got != `{"id":1,"result":"€\ud800"}` {
		t.Fatalf("split UTF-8 or isolated surrogate changed: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}

	s = newSession(t, Config{Spec: fixtureSpec("raw")})
	frame := append([]byte("{\"method\":\"notice\",\"text\":\""), 0xe1, 0x80, 'x')
	frame = append(frame, []byte("\",\"surrogate\":\"\\ud800\"}")...)
	s.send(t, string(frame))
	_ = s.input.Close()
	if got, expected := s.receive(t), text16.DecodeUTF8(frame); string(got) != expected {
		t.Fatalf("Node UTF-8 decoding mismatch: %q, want %q", got, expected)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}

func TestOpaqueFieldsAndWhitespaceRemainLossless(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("raw")})
	frame := `{"method":"opaque", "id": "\ud800", "unknown": {"a":1e0,"a":2}, "_meta":{"foreign":"\u0000"}}`
	s.send(t, frame+"\r\n")
	if got := string(s.receive(t)); got != frame {
		t.Fatalf("raw JSON changed: %q", got)
	}
	// Raw echo has method, so it is a server request rather than a response.
	// Cancellation explicitly retires the original, still-unanswered request.
	s.cancel()
	if err := s.finish(t); err == nil {
		t.Fatal("cancelled relay reported success")
	}
}

func TestIsolatedSurrogateIDsDoNotCollide(t *testing.T) {
	seen := make(chan string, 2)
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Transform: func(_ context.Context, request, response []byte) ([]byte, error) {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(request, &fields)
		seen <- string(fields["id"])
		return response, nil
	}})
	s.send(t, "{\"id\":\"\\ud800\",\"method\":\"hold\"}\n")
	s.send(t, "{\"id\":\"�\",\"method\":\"ping\",\"params\":true}\n")
	for index, id := range []string{`"�"`, `"\ud800"`} {
		if index == 1 {
			s.send(t, "{\"method\":\"notifications/cancelled\"}\n")
		}
		if got := s.receive(t); !bytes.Contains(got, []byte(`"result":true`)) {
			if index != 1 || !bytes.Contains(got, []byte(`"cancelled"`)) {
				t.Fatalf("lost response: %s", got)
			}
		}
		if got := <-seen; got != id {
			t.Fatalf("surrogate ID changed: %s, want %s", got, id)
		}
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizationPreservesCallbackBoundary(t *testing.T) {
	s := newSession(t, Config{Spec: fixtureSpec("echo"), Normalize: func(line []byte) ([]byte, error) {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, line, "", "  "); err != nil {
			return nil, err
		}
		// Normalizers may return pretty JSON. Framing remains one atomic line.
		return pretty.Bytes(), nil
	}})
	s.send(t, "{\"id\":7,\"method\":\"ping\",\"params\":\"\\ud800\"}\n")
	if got := resultText(t, s.receive(t)); got != `"\ud800"` {
		t.Fatalf("normalization corrupted strings: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}

func TestInjectedShellSharesIdentityAndUnboundedFrames(t *testing.T) {
	started := make(chan context.Context, 2)
	s := newSession(t, Config{Start: func(ctx context.Context) (*Upstream, error) {
		input, inputWriter := io.Pipe()
		outputReader, output := io.Pipe()
		done := make(chan error, 1)
		go func() {
			err := mcp.Serve(ctx, input, output, func(ctx context.Context, _ shell.Request) shell.Result {
				started <- ctx
				<-ctx.Done()
				return shell.Result{Cancelled: true, ExitCode: -1}
			})
			_ = input.Close()
			_ = output.CloseWithError(err)
			done <- err
		}()
		var once sync.Once
		return &Upstream{Input: inputWriter, Output: outputReader, Wait: func() error { return <-done }, Close: func() { once.Do(func() { _ = input.Close(); _ = output.Close() }) }}, nil
	}})
	for _, identity := range [][3]string{{"1e0", "1", `"1"`}, {`"\u0061\ud800"`, `"a\uD800"`, "null"}} {
		s.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":"tools/call","params":{"name":"aios_shell","arguments":{"command":"hold"}}}`+"\n", identity[0]))
		active := <-started
		s.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":%s}}`+"\n", identity[2]))
		s.send(t, "{\"jsonrpc\":\"2.0\",\"id\":\"control\",\"method\":\"ping\"}\n")
		if got := s.receive(t); !bytes.Contains(got, []byte(`"id":"control"`)) || active.Err() != nil {
			t.Fatalf("typed cancellation control failed: %s", got)
		}
		s.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":%s}}`+"\n", identity[1]))
		response := s.receive(t)
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(response, &fields); err != nil {
			t.Fatal(err)
		}
		if string(fields["id"]) != identity[0] || !bytes.Contains(response, []byte("Command cancelled by client interrupt")) {
			t.Fatalf("injected cancellation lost response: %s", response)
		}
	}
	s.send(t, `{"jsonrpc":"2.0","id":"large","method":"tools/list","params":{"padding":"`+strings.Repeat("x", 4*1024*1024+32)+"\"}}\n")
	if got := s.receive(t); !bytes.Contains(got, []byte(`"name":"aios_shell"`)) || !bytes.Contains(got, []byte(`"id":"large"`)) {
		t.Fatalf("large injected catalog frame failed: %s", got)
	}
	if err := s.finish(t); err != nil {
		t.Fatal(err)
	}
}
