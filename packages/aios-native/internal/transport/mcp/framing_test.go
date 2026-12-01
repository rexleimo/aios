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
)

func TestServiceAcceptsLargeBufferedAndUnterminatedFrames(t *testing.T) {
	input := `{"jsonrpc":"2.0","id":"large","method":"tools/list","params":{"padding":"` + strings.Repeat("x", 4*1024*1024+32) + `"}}` + "\r\n" + `{"jsonrpc":"2.0","id":"final","method":"ping"}`
	var output bytes.Buffer
	if err := Serve(context.Background(), io.NopCloser(strings.NewReader(input)), &output, nil); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	var large, final map[string]any
	if err := decoder.Decode(&large); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Decode(&final); err != nil {
		t.Fatal(err)
	}
	tools := large["result"].(map[string]any)["tools"].([]any)
	if large["id"] != "large" || tools[0].(map[string]any)["name"] != "aios_shell" || final["id"] != "final" {
		t.Fatalf("large/final frame lost: %v %v", large, final)
	}
}

type terminalRead struct {
	bytes.Reader
	failure error
}

func (r *terminalRead) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		return n, r.failure
	}
	return n, err
}
func (*terminalRead) Close() error { return nil }

func TestServicePropagatesReadFailureAfterFinalFrame(t *testing.T) {
	failure := errors.New("input failed")
	input := &terminalRead{Reader: *bytes.NewReader([]byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)), failure: failure}
	var output bytes.Buffer
	err := Serve(context.Background(), input, &output, nil)
	if !errors.Is(err, failure) || !strings.Contains(output.String(), `"id":1`) {
		t.Fatalf("final read failure changed: %q %v", output.String(), err)
	}
}

func TestParentCancellationClosesPartialFrameAndCancelsPending(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	input, writer := io.Pipe()
	defer writer.Close()
	started, stopped := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	service := Service{Name: "pending", Version: "1", Call: func(ctx context.Context, _ string, _ json.RawMessage) (any, *RPCError) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, nil
	}}
	go func() { done <- ServeService(ctx, input, io.Discard, service) }()
	_, err := io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hold"}}`+"\n"+`{"partial":`)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("tool did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("partial frame prevented cancellation")
	}
	select {
	case <-stopped:
	default:
		t.Fatal("pending tool survived cancellation")
	}
	if _, err := writer.Write([]byte("more")); err == nil {
		t.Fatal("cancelled MCP retained input")
	}
}
