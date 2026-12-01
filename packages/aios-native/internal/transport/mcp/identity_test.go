package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"testing"
	"time"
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
		{"UTF16", `"\u0061\ud800"`, `"a\uD800"`, `"a�"`},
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
