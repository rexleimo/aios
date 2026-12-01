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

func TestMemoryProfileCancelledToolCallReturnsPromptly(t *testing.T) {
	input, client := io.Pipe()
	reader, output := io.Pipe()
	defer client.Close()
	defer reader.Close()
	defer output.Close()

	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- ServeService(context.Background(), input, output, Service{
			Name: "aios-memory", Version: "1.0.0", Profile: MemoryProfile,
			Call: func(ctx context.Context, _ string, _ json.RawMessage) (any, *RPCError) {
				close(started)
				<-ctx.Done()
				return map[string]any{
					"content": []map[string]any{{"type": "text", "text": "memory tool error: " + ctx.Err().Error()}},
					"isError": true,
				}, nil
			},
		})
	}()

	responses := make(chan map[string]any, 4)
	go func() {
		dec := json.NewDecoder(reader)
		for {
			var row map[string]any
			if dec.Decode(&row) != nil {
				return
			}
			responses <- row
		}
	}()

	_, _ = io.WriteString(client, `{"jsonrpc":"2.0","id":"blocked-write","method":"tools/call","params":{"name":"memory_write","arguments":{"text":"wait"}}}`+"\n")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("blocked memory tool call did not start")
	}

	_, _ = io.WriteString(client, `{"jsonrpc":"2.0","id":"control-ping","method":"ping"}`+"\n")
	select {
	case resp := <-responses:
		if resp["id"] != "control-ping" {
			t.Fatalf("expected ping response while tool blocked, got %v", resp)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ping blocked behind memory tool call")
	}

	_, _ = io.WriteString(client, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"blocked-write"}}`+"\n")
	select {
	case resp := <-responses:
		if resp["id"] != "blocked-write" {
			t.Fatalf("unexpected cancelled response id: %v", resp)
		}
		result, _ := resp["result"].(map[string]any)
		if result["isError"] != true {
			t.Fatalf("expected isError=true on cancelled memory call, got %v", resp)
		}
		items, _ := result["content"].([]any)
		if len(items) == 0 || !strings.Contains(strings.ToLower(items[0].(map[string]any)["text"].(string)), "cancel") {
			t.Fatalf("expected cancellation message, got %v", resp)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled memory tool call did not return promptly")
	}

	_ = client.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("memory server did not exit after EOF")
	}
}
