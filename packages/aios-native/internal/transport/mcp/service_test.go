package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func TestServiceMetadataAndToolFailuresStayIsolated(t *testing.T) {
	service := Service{
		Name: "other-service", Version: "2.0.0", Tools: []any{map[string]any{"name": "echo"}},
		Call: func(_ context.Context, name string, args json.RawMessage) (any, *RPCError) {
			if name == "panic" {
				panic("private execution detail")
			}
			if name != "echo" {
				return nil, &RPCError{Code: -32601, Message: "Unknown tool: " + name}
			}
			var value map[string]any
			if json.Unmarshal(args, &value) != nil {
				return nil, &RPCError{Code: -32602, Message: "Invalid arguments"}
			}
			return value, nil
		},
	}
	frames := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"value":"☃"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"missing","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"panic","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"ping"}`,
	}
	var output bytes.Buffer
	err := ServeService(context.Background(), io.NopCloser(strings.NewReader(strings.Join(frames, "\n"))), &output, service)
	if err != nil {
		t.Fatal(err)
	}
	responses := map[int]map[string]any{}
	decoder := json.NewDecoder(&output)
	for range frames {
		var value map[string]any
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
		responses[int(value["id"].(float64))] = value
	}
	info := responses[1]["result"].(map[string]any)["serverInfo"].(map[string]any)
	if info["name"] != service.Name || info["version"] != service.Version {
		t.Fatalf("service identity changed: %v", info)
	}
	if responses[3]["result"].(map[string]any)["value"] != "☃" || responses[6]["error"] != nil {
		t.Fatal("tool/ping responses were not preserved")
	}
	if responses[4]["error"].(map[string]any)["code"] != float64(-32601) {
		t.Fatal("unknown tool lost its protocol error")
	}
	if failure := responses[5]["error"].(map[string]any); failure["code"] != float64(-32603) || failure["message"] != "Tool execution failed" {
		t.Fatalf("panic crossed the service boundary: %v", failure)
	}
}

func TestServiceControlMessagesRemainResponsive(t *testing.T) {
	input, writer := io.Pipe()
	outputReader, outputWriter := io.Pipe()
	defer outputReader.Close()
	defer outputWriter.Close()
	defer writer.Close()
	started := make(chan struct{})
	done := make(chan error, 1)
	service := Service{
		Name: "pending-service", Version: "1.0.0", Tools: []any{},
		Call: func(ctx context.Context, _ string, _ json.RawMessage) (any, *RPCError) {
			close(started)
			<-ctx.Done()
			return map[string]any{"cancelled": true}, nil
		},
	}
	go func() { done <- ServeService(context.Background(), input, outputWriter, service) }()
	responses := make(chan map[string]any, 3)
	go func() {
		decoder := json.NewDecoder(outputReader)
		for {
			var response map[string]any
			if decoder.Decode(&response) != nil {
				return
			}
			responses <- response
		}
	}()
	_, err := io.WriteString(writer, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hold","arguments":{}}}`+"\n")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("tool did not start")
	}
	_, err = io.WriteString(writer, strings.Join([]string{
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hold","arguments":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
	}, "\n")+"\n")
	if err != nil {
		t.Fatal(err)
	}
	seenPing, seenDuplicate, seenCancel := false, false, false
	for range 3 {
		select {
		case response := <-responses:
			if response["id"] == float64(2) && response["error"] == nil {
				seenPing = true
			}
			if failure, ok := response["error"].(map[string]any); ok && failure["code"] == float64(-32600) {
				seenDuplicate = true
			}
			if result, ok := response["result"].(map[string]any); ok && result["cancelled"] == true {
				seenCancel = true
			}
		case <-time.After(3 * time.Second):
			t.Fatal("control message blocked behind the active tool")
		}
	}
	_ = writer.Close()
	if err := <-done; err != nil || !seenPing || !seenDuplicate || !seenCancel {
		t.Fatalf("control results: ping=%v duplicate=%v cancel=%v error=%v", seenPing, seenDuplicate, seenCancel, err)
	}
}

func authSession(t *testing.T, handler Handler) (func(string), func() map[string]json.RawMessage, func()) {
	t.Helper()
	input, client := io.Pipe()
	reader, output := io.Pipe()
	responses := make(chan map[string]json.RawMessage, 32)
	done := make(chan error, 1)
	go func() {
		defer close(responses)
		decoder := json.NewDecoder(reader)
		for {
			var value map[string]json.RawMessage
			if decoder.Decode(&value) != nil {
				return
			}
			responses <- value
		}
	}()
	go func() {
		done <- ServeService(context.Background(), input, output, Service{Name: "auth-fixture", Version: "0.1.0", ProtocolVersion: "2025-03-26", Profile: AuthProfile, Call: handler})
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			_ = client.Close()
			select {
			case err := <-done:
				if err != nil {
					t.Error(err)
				}
			case <-time.After(3 * time.Second):
				t.Error("Auth EOF failed to release active handlers")
			}
			_ = output.Close()
			_ = reader.Close()
			for extra := range responses {
				t.Errorf("unexpected response after cancellation/EOF: %s", extra)
			}
		})
	}
	t.Cleanup(stop)
	send := func(frame string) {
		t.Helper()
		if _, err := io.WriteString(client, frame+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	read := func() map[string]json.RawMessage {
		t.Helper()
		select {
		case frame := <-responses:
			if frame == nil {
				t.Fatal("response stream closed early")
			}
			return frame
		case <-time.After(3 * time.Second):
			t.Fatal("public MCP response timed out")
			return nil
		}
	}
	return send, read, stop
}

func authError(t *testing.T, frame map[string]json.RawMessage, code int) {
	t.Helper()
	var failure struct {
		Code int `json:"code"`
	}
	if json.Unmarshal(frame["error"], &failure) != nil || failure.Code != code {
		t.Fatalf("public protocol error: %s; expected %d", frame, code)
	}
}

func TestAuthProfileWireAndMalformedInputs(t *testing.T) {
	send, read, _ := authSession(t, func(_ context.Context, name string, args json.RawMessage) (any, *RPCError) {
		return map[string]any{"name": text16.String(name), "arguments": args}, nil
	})
	send(`{malformed`)
	send(`{"id":1,"method":"notifications/initialized"}`)
	send(`{"id":2,"method":"initialize"}`)
	first := read()
	if string(first["id"]) != "2" || !strings.Contains(string(first["result"]), `"protocolVersion":"2025-03-26"`) {
		t.Fatalf("profile initialization/ignored frames: %s", first)
	}
	for _, frame := range []string{`null`, `[]`, `42`, `{"id":true,"method":"tools/list"}`, `{"id":{},"method":"tools/list"}`, `{"id":1e400,"method":"tools/list"}`, `{"id":4,"jsonrpc":null,"method":"tools/list"}`, `{"id":4,"jsonrpc":1,"method":"tools/list"}`, `{"id":4,"jsonrpc":"1.0","method":"tools/list"}`, `{"id":4,"method":null}`} {
		send(frame)
		authError(t, read(), -32600)
	}
	for _, params := range []string{`null`, `[]`, `1`, `{"name":null}`, `{"name":true}`, `{"name":{}}`, `{"name":"echo","arguments":null}`, `{"name":"echo","arguments":[]}`, `{"name":"echo","arguments":1}`} {
		send(`{"id":5,"method":"tools/call","params":` + params + `}`)
		response := read()
		authError(t, response, -32602)
		var failure struct{ Message string }
		if err := json.Unmarshal(response["error"], &failure); err != nil {
			t.Fatal(err)
		}
		want := "Invalid tool parameters"
		if strings.Contains(params, `"arguments"`) {
			want = "Invalid tool arguments"
		}
		if failure.Message != want {
			t.Fatalf("malformed params/arguments: %q, want %q", failure.Message, want)
		}
	}
	send(`{"id":6,"method":"tools/call","params":{"name":"echo"}}`)
	value := read()
	if string(value["result"]) != `{"arguments":{},"name":"echo"}` {
		t.Fatalf("omitted arguments did not become an empty object: %s", value)
	}
	send(`{"method":"tools/list"}`)
	if value := read(); string(value["id"]) != "null" || string(value["result"]) != `{"tools":[]}` {
		t.Fatalf("IDless list: %s", value)
	}
	send(`{"id":7,"method":"ping"}`)
	authError(t, read(), -32601)
	send(`{"method":"\ud800"}`)
	value = read()
	var failure struct{ Message string }
	if text16.Unmarshal(value["error"], &failure) != nil || failure.Message != "Unknown method: "+text16.FromUnits([]uint16{0xd800}) || string(value["id"]) != "null" {
		t.Fatalf("unknown method lost UTF16 identity: %s", value)
	}
	send(`{"id":8,"method":"tools/list","params":{"padding":"` + strings.Repeat("x", 4*1024*1024+1) + `"}}`)
	if value := read(); string(value["id"]) != "8" || string(value["result"]) != `{"tools":[]}` {
		t.Fatalf("large complete Auth frame: %s", value)
	}
}

func TestAuthProfileCancellationAndTypedIdentity(t *testing.T) {
	for _, tc := range []struct{ name, request, cancellation string }{
		{"numeric", "1e0", "1"}, {"escaped", `"key"`, `"\u006bey"`}, {"null", "null", "null"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started, released := make(chan struct{}), make(chan struct{})
			send, read, stop := authSession(t, func(ctx context.Context, _ string, _ json.RawMessage) (any, *RPCError) {
				close(started)
				<-ctx.Done()
				close(released)
				return map[string]bool{"mustBeSuppressed": true}, nil
			})
			send(`{"id":` + tc.request + `,"method":"tools/call","params":{"name":"hold"}}`)
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("held call did not start")
			}
			send(`{"id":` + tc.cancellation + `,"method":"tools/call","params":{"name":"hold"}}`)
			authError(t, read(), -32600)
			send(`{"id":999,"method":"notifications/cancelled","params":{"requestId":` + tc.cancellation + `,"reason":"untrusted ignored reason"}}`)
			select {
			case <-released:
			case <-time.After(3 * time.Second):
				t.Fatal("canonical cancellation failed to release the operation")
			}
			send(`{"id":2,"method":"tools/list"}`)
			if value := read(); string(value["id"]) != "2" || value["error"] != nil {
				t.Fatalf("cancelled call produced a result or blocked control: %s", value)
			}
			stop()
		})
	}
}

func TestAuthProfileIDlessIndependenceAndEOFCleanup(t *testing.T) {
	started := make(chan string, 3)
	cancelled := make(chan string, 3)
	left, right := make(chan struct{}), make(chan struct{})
	send, read, stop := authSession(t, func(ctx context.Context, _ string, args json.RawMessage) (any, *RPCError) {
		var value struct{ Label string }
		_ = json.Unmarshal(args, &value)
		started <- value.Label
		var release <-chan struct{}
		if value.Label == "left" {
			release = left
		} else if value.Label == "right" {
			release = right
		}
		select {
		case <-release:
			return map[string]string{"label": value.Label}, nil
		case <-ctx.Done():
			cancelled <- value.Label
			return map[string]bool{"mustBeSuppressed": true}, nil
		}
	})
	for _, label := range []string{"left", "right", "explicit"} {
		id := ""
		if label == "explicit" {
			id = `"id":null,`
		}
		send(`{` + id + `"method":"tools/call","params":{"name":"hold","arguments":{"label":"` + label + `"}}}`)
		select {
		case actual := <-started:
			if actual != label {
				t.Fatalf("wrong call started: %s", actual)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("IDless and null calls collided")
		}
	}
	send(`{"method":"notifications/cancelled","params":{"requestId":null}}`)
	select {
	case label := <-cancelled:
		if label != "explicit" {
			t.Fatalf("null cancellation targeted an IDless call: %s", label)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("explicit null call did not cancel")
	}
	close(left)
	close(right)
	seen := map[string]bool{}
	for range 2 {
		value := read()
		var result struct{ Label string }
		if json.Unmarshal(value["result"], &result) != nil || string(value["id"]) != "null" || (result.Label != "left" && result.Label != "right") || seen[result.Label] {
			t.Fatalf("independent IDless completion: %s", value)
		}
		seen[result.Label] = true
	}
	send(`{"id":8,"method":"tools/call","params":{"name":"hold","arguments":{"label":"eof"}}}`)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("EOF cleanup operation did not start")
	}
	stop()
	select {
	case label := <-cancelled:
		if label != "eof" {
			t.Fatalf("wrong operation released on EOF: %s", label)
		}
	default:
		t.Fatal("EOF returned before handler cleanup")
	}
}

func TestAuthProfileCompletionBeforeCancellationAndIDReuse(t *testing.T) {
	send, read, _ := authSession(t, func(context.Context, string, json.RawMessage) (any, *RPCError) {
		return map[string]bool{"completed": true}, nil
	})
	for range 2 {
		send(`{"id":1,"method":"tools/call","params":{}}`)
		if value := read(); string(value["id"]) != "1" || string(value["result"]) != `{"completed":true}` {
			t.Fatalf("completed ID was not reusable: %s", value)
		}
		send(`{"method":"notifications/cancelled","params":{"requestId":1}}`)
		send(`{"method":"notifications/cancelled","params":{"requestId":{}}}`)
	}
}
