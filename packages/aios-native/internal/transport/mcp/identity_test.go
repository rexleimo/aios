package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

type controlSession struct {
	input  *io.PipeWriter
	output *json.Decoder
	done   chan error
}

func newControlSession(t *testing.T, call Handler) *controlSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	input, writer := io.Pipe()
	reader, output := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := ServeService(ctx, input, output, Service{Name: "identity", Version: "1", Call: call})
		_ = output.Close()
		done <- err
	}()
	s := &controlSession{writer, json.NewDecoder(bufio.NewReader(reader)), done}
	t.Cleanup(func() {
		cancel()
		_ = writer.Close()
		_ = reader.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("MCP control session did not stop")
		}
	})
	return s
}

func (s *controlSession) send(t *testing.T, frame string) {
	t.Helper()
	if _, err := io.WriteString(s.input, frame+"\n"); err != nil {
		t.Fatal(err)
	}
}
func (s *controlSession) receive(t *testing.T) map[string]json.RawMessage {
	t.Helper()
	var response map[string]json.RawMessage
	if err := s.output.Decode(&response); err != nil {
		t.Fatal(err)
	}
	return response
}

func TestCancellationUsesSharedTypedIdentityAndOriginalResponseToken(t *testing.T) {
	cases := []struct{ name, call, equivalent, wrong string }{
		{"numeric", "1e0", "1", `"1"`}, {"zero", "-0", "0", "null"},
		{"unicode-escape", `"\u0061\ud83d\ude00"`, `"a😀"`, `"a"`},
		{"string", `"1"`, `"1"`, "1"}, {"null", "null", "null", `"null"`},
		{"unsupported-bool", "true", "true", `"true"`}, {"unsupported-object", "{}", "{}", `"{}"`},
		{"unsupported-object-spelling", `{"a":1}`, `{"a":1}`, `{"a":1.0}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan context.Context, 1)
			s := newControlSession(t, func(ctx context.Context, _ string, _ json.RawMessage) (any, *RPCError) {
				started <- ctx
				<-ctx.Done()
				return map[string]bool{"cancelled": true}, nil
			})
			s.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"method":"tools/call","params":{"name":"hold","arguments":{}}}`, tc.call))
			var active context.Context
			select {
			case active = <-started:
			case <-time.After(time.Second):
				t.Fatal("tool did not start")
			}
			s.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":%s}}`, tc.wrong))
			s.send(t, `{"jsonrpc":"2.0","id":"control","method":"ping"}`)
			if got := s.receive(t); string(got["id"]) != `"control"` || active.Err() != nil {
				t.Fatalf("wrong typed/raw ID cancelled tool: %s", got["id"])
			}
			s.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":%s}}`, tc.equivalent))
			got := s.receive(t)
			if string(got["id"]) != tc.call || string(got["result"]) != `{"cancelled":true}` {
				t.Fatalf("cancellation or original token lost: %s", got)
			}
		})
	}
}

func TestEquivalentPendingIDsRejectDuplicateWithoutCancellingOriginal(t *testing.T) {
	started := make(chan context.Context, 1)
	s := newControlSession(t, func(ctx context.Context, _ string, _ json.RawMessage) (any, *RPCError) {
		started <- ctx
		<-ctx.Done()
		return true, nil
	})
	s.send(t, `{"jsonrpc":"2.0","id":1e0,"method":"tools/call","params":{"name":"hold"}}`)
	active := <-started
	s.send(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hold"}}`)
	got := s.receive(t)
	var failure RPCError
	if err := json.Unmarshal(got["error"], &failure); err != nil || failure.Code != -32600 || string(got["id"]) != "1" || active.Err() != nil {
		t.Fatalf("duplicate contract changed: %v %s", err, got)
	}
	s.send(t, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1.0}}`)
	if got := s.receive(t); string(got["id"]) != "1e0" || string(got["result"]) != "true" {
		t.Fatalf("original request lost: %s", got)
	}
}

func TestMemoryCompositionStaticFallbackOwnsEachSnapshot(t *testing.T) {
	tool := map[string]any{"name": "memory_recall", "inputSchema": map[string]any{"type": "object"}}
	base := Service{Name: "aios-memory", Version: "1.0.0", ProtocolVersion: "owner-protocol", Tools: []any{tool}, Call: func(_ context.Context, _ string, raw json.RawMessage) (any, *RPCError) { return raw, nil }}
	actual, err := ComposeMemory(base)
	if err != nil {
		t.Fatal(err)
	}
	tool["name"] = "caller mutation"
	first, fault := actual.ListTools(context.Background())
	if fault != nil || string(first[0].(json.RawMessage)) != `{"inputSchema":{"type":"object"},"name":"memory_recall"}` {
		t.Fatalf("fallback did not retain owner snapshot: %s %+v", first, fault)
	}
	first[0].(json.RawMessage)[0] = '!'
	actual.Tools[0].(json.RawMessage)[0] = '!'
	second, fault := actual.ListTools(context.Background())
	if fault != nil || !json.Valid(second[0].(json.RawMessage)) {
		t.Fatal("listing bytes shared across requests", fault)
	}
	if actual.Profile != MemoryProfile || actual.Name != base.Name || actual.Version != base.Version || actual.ProtocolVersion != base.ProtocolVersion {
		t.Fatal("Memory composition replaced owner metadata")
	}
	result, failure := actual.Call(context.Background(), "memory_recall", json.RawMessage(`{"query":"owner"}`))
	if failure != nil || string(result.(json.RawMessage)) != `{"query":"owner"}` {
		t.Fatal("Memory business call replaced", failure)
	}
}

func TestMemoryCompositionReadsLiveDiscoveryAndPreservesTypedFault(t *testing.T) {
	tool := map[string]any{"name": "first"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var observed context.Context
	var failure *RPCError
	base := Service{Name: "memory-owner", Version: "1", ListTools: func(ctx context.Context) ([]any, *RPCError) { observed = ctx; return []any{tool}, failure }, Call: func(context.Context, string, json.RawMessage) (any, *RPCError) { return nil, nil }}
	actual, err := ComposeMemory(base)
	if err != nil {
		t.Fatal(err)
	}
	first, fault := actual.ListTools(ctx)
	if fault != nil || observed != ctx || string(first[0].(json.RawMessage)) != `{"name":"first"}` {
		t.Fatal("live owner/context not used", fault)
	}
	tool["name"] = "second"
	second, fault := actual.ListTools(ctx)
	if fault != nil || string(second[0].(json.RawMessage)) != `{"name":"second"}` || string(first[0].(json.RawMessage)) != `{"name":"first"}` {
		t.Fatal("discovery stale or earlier snapshot mutated", fault)
	}
	failure = &RPCError{Code: -32071, Message: "actual discovery failure"}
	if _, got := actual.ListTools(ctx); got != failure {
		t.Fatal("typed owner fault replaced", got)
	}
	cancel()
	observed = nil
	if _, got := actual.ListTools(ctx); got == nil || observed != nil {
		t.Fatal("cancelled listing reached live owner", got)
	}
}

func TestPublicShellContentDecodesEachStreamBeforeComposition(t *testing.T) {
	stdout := string([]byte{0xff, 0xff, 'O', 0xe2, 0x82})
	stderr := string([]byte{0xac, 0xff, 0xff, 'E'})
	// Independently fixed Node Buffer results for the reviewer's byte fixture.
	outText, errText := "��O�", "���E"
	text := func(value string) map[string]string { return map[string]string{"type": "text", "text": value} }
	cases := []struct {
		name   string
		result shell.Result
		want   []map[string]string
	}{
		{"stdout", shell.Result{Stdout: stdout}, []map[string]string{text(outText)}},
		{"stderr", shell.Result{Stderr: stderr}, []map[string]string{text(""), text("[stderr] " + errText)}},
		{"normal", shell.Result{Stdout: stdout, Stderr: stderr}, []map[string]string{text(outText), text("[stderr] " + errText)}},
		{"error", shell.Result{Stdout: stdout, Stderr: stderr, ExitCode: 7}, []map[string]string{text("Exit code: 7\n" + errText + "\n" + outText)}},
		{"cancel", shell.Result{Stdout: stdout, Stderr: stderr, ExitCode: -1, Cancelled: true}, []map[string]string{text("Command cancelled by client interrupt\n" + outText + errText)}},
		{"timeout-truncated", shell.Result{Stdout: stdout, Stderr: stderr, ExitCode: -1, TimedOut: true, Truncated: true}, []map[string]string{text("Exit code: -1 (timed out)\n" + errText + "\n" + outText), text("[output truncated: retained limit is 8 MiB; command pipes were fully drained]")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"aios_shell","arguments":{"command":"fixture"}}}` + "\n"))
			var output bytes.Buffer
			if err := Serve(context.Background(), input, &output, func(context.Context, shell.Request) shell.Result { return tc.result }); err != nil {
				t.Fatal(err)
			}
			var response struct {
				Result struct {
					Content []map[string]string `json:"content"`
				} `json:"result"`
			}
			if err := json.Unmarshal(output.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(response.Result.Content, tc.want) {
				t.Fatalf("content=%q want=%q", response.Result.Content, tc.want)
			}
		})
	}
}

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
