package transport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

func TestMemoryProfileMatchesActualOriginalServer(t *testing.T) {
	var fixture struct {
		Tools []json.RawMessage
		Rows  []struct{ Input, Output string }
	}
	raw, err := os.ReadFile("testdata/memory-original.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	tools := make([]any, len(fixture.Tools))
	for i, tool := range fixture.Tools {
		tools[i] = tool
	}
	for _, row := range fixture.Rows {
		t.Run(row.Input, func(t *testing.T) {
			var output bytes.Buffer
			err := mcp.ServeService(context.Background(), io.NopCloser(strings.NewReader(row.Input)), &output,
				mcp.Service{Name: "aios-memory", Version: "1.0.0", Profile: mcp.MemoryProfile, Tools: tools,
					Call: func(_ context.Context, name string, _ json.RawMessage) (any, *mcp.RPCError) {
						return nil, &mcp.RPCError{Code: -32601, Message: "Unknown tool: " + name}
					}})
			if err != nil {
				t.Fatal(err)
			}
			actual := strings.TrimSuffix(output.String(), "\n")
			// Envelope member order is not a JSON-RPC behavior; compare decoded
			// objects while retaining exact UTF-16/numeric/string value tokens.
			var actualJSON, expectedJSON any
			if actual == "" && row.Output == "" {
				return
			}
			if err := text16.Unmarshal([]byte(actual), &actualJSON); err != nil {
				t.Fatal(actual, err)
			}
			if err := text16.Unmarshal([]byte(row.Output), &expectedJSON); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actualJSON, expectedJSON) {
				t.Fatalf("actual=%s original=%s", actual, row.Output)
			}
		})
	}
}

func TestMemoryProfileOriginalWireAndEOFDrain(t *testing.T) {
	service := mcp.Service{Name: "aios-memory", Version: "1.0.0", Profile: mcp.MemoryProfile,
		Tools: []any{json.RawMessage(`{"name":"echo"}`)},
		Call: func(ctx context.Context, name string, args json.RawMessage) (any, *mcp.RPCError) {
			if name != "echo" {
				return nil, &mcp.RPCError{Code: -32601, Message: "Unknown tool: " + name}
			}
			select {
			case <-time.After(20 * time.Millisecond):
				return json.RawMessage(args), nil
			case <-ctx.Done():
				return nil, &mcp.RPCError{Code: -32603, Message: "EOF cancelled active call"}
			}
		}}
	frames := "\ufeff{bad}\r" + strings.Join([]string{
		`{"method":"initialize","id":1}`,
		`{"method":"tools/list"}`,
		`{"method":"ping","id":null}`,
		`{"method":"notifications/initialized","id":8}`,
		`{"method":"notifications/cancelled","id":9,"params":{"requestId":2}}`,
		`{"method":"tools/call","id":2,"params":{"name":"echo","arguments":{"snow":"\ud800","html":"<&>"}}}`,
		`{"method":"tools/call","id":2,"params":{"name":"echo","arguments":false}}`,
		`{"method":"tools/call","params":{"name":"echo","arguments":["x"]}}`,
		`{"method":"tools/call","id":3,"params":{"name":7}}`,
		`{"jsonrpc":"wrong","method":"ping","id":9007199254740993}`,
		`{"id":4}`,
		`17`,
	}, "\r\n")
	var output bytes.Buffer
	if err := mcp.ServeService(context.Background(), io.NopCloser(strings.NewReader(frames)), &output, service); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`{"jsonrpc":"2.0","id":null,"error":{"code":-32700,"message":"Parse error"}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"aios-memory","version":"1.0.0"}}}`,
		`{"jsonrpc":"2.0","result":{"tools":[{"name":"echo"}]}}`,
		`{"jsonrpc":"2.0","id":null,"result":{}}`,
		`{"jsonrpc":"2.0","id":9,"error":{"code":-32601,"message":"Unknown method: notifications/cancelled"}}`,
		`{"jsonrpc":"2.0","id":2,"result":{"snow":"\ud800","html":"<&>"}}`,
		`{"jsonrpc":"2.0","id":2,"result":{}}`,
		`{"jsonrpc":"2.0","result":["x"]}`,
		`{"jsonrpc":"2.0","id":3,"error":{"code":-32601,"message":"Unknown tool: 7"}}`,
		`{"jsonrpc":"2.0","id":9007199254740992,"result":{}}`,
		`{"jsonrpc":"2.0","id":4,"error":{"code":-32601,"message":"Unknown method: undefined"}}`,
	}
	actual := strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	if len(actual) != len(want) {
		t.Fatalf("wire count %d, want %d: %s", len(actual), len(want), output.String())
	}
	for _, expected := range want {
		found := false
		for i, row := range actual {
			if row == expected {
				actual = append(actual[:i], actual[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing exact Memory wire bytes %s; remaining=%q", expected, actual)
		}
	}
}

func TestMemoryProfileCancellationNotificationCancelsOwner(t *testing.T) {
	input, client := io.Pipe()
	reader, output := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer client.Close()
	defer reader.Close()
	defer output.Close()
	started, stopped := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- mcp.ServeService(ctx, input, output, mcp.Service{
			Name: "aios-memory", Version: "1.0.0", Profile: mcp.MemoryProfile,
			Call: func(ctx context.Context, _ string, _ json.RawMessage) (any, *mcp.RPCError) {
				close(started)
				<-ctx.Done()
				close(stopped)
				return map[string]bool{"cancelled": true}, nil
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
	_, _ = io.WriteString(client, `{"id":1,"method":"tools/call","params":{"name":"hold"}}`+"\n")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("tool did not start")
	}
	_, _ = io.WriteString(client, `{"id":2,"method":"ping"}`+"\n")
	select {
	case response := <-responses:
		if response["id"] != float64(2) {
			t.Fatal(response)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ping blocked behind tool")
	}
	_, _ = io.WriteString(client, `{"method":"notifications/cancelled","params":{"requestId":1}}`+"\n")
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("cancellation notification did not reach Memory call")
	}
	select {
	case response := <-responses:
		if response["id"] != float64(1) {
			t.Fatal(response)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled Memory call did not return response")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("parent teardown did not join")
	}
}
