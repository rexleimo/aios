package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

func TestMalformedFrameDoesNotPreventLaterPing(t *testing.T) {
	input := io.NopCloser(strings.NewReader("{broken\n" + `{"jsonrpc":"2.0","id":"ping","method":"ping"}` + "\n"))
	var output bytes.Buffer
	if err := Serve(context.Background(), input, &output, nil); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	var first, second map[string]any
	if err := decoder.Decode(&first); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&second); err != nil {
		t.Fatal(err)
	}
	if first["error"].(map[string]any)["code"] != float64(-32700) || second["id"] != "ping" {
		t.Fatalf("unexpected protocol responses: %v %v", first, second)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("transport closed") }

func TestBrokenOutputCancelsAnActiveRequest(t *testing.T) {
	input, writer := io.Pipe()
	defer writer.Close()
	started := make(chan struct{})
	stopped := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- Serve(context.Background(), input, brokenWriter{}, func(ctx context.Context, _ shell.Request) shell.Result {
			close(started)
			<-ctx.Done()
			close(stopped)
			return shell.Result{Cancelled: true, ExitCode: -1}
		})
	}()
	_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"aios_shell","arguments":{"command":"test"}}}`+"\n")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	_, _ = io.WriteString(writer, `{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n")
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "transport closed") {
			t.Fatalf("missing output failure: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("failed transport did not stop the server")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("active command was not cancelled")
	}
}
