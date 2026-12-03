package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/jsonrpc"
)

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type pendingCall struct {
	cancel    context.CancelFunc
	cancelled bool
	completed bool
}

type anonymousID uint64

type server struct {
	ctx           context.Context
	cancel        context.CancelFunc
	service       Service
	writer        *json.Encoder
	output        io.Writer
	writeMu       sync.Mutex
	writeErr      error
	mu            sync.Mutex
	pending       map[any]*pendingCall
	memoryPending map[any][]*pendingCall
	nextID        uint64
	wg            sync.WaitGroup
}

func (s *server) send(id json.RawMessage, result any, code int, description string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.encode(id, result, code, description)
}

// encode requires writeMu; transport failure cancels every active operation.
func (s *server) encode(id json.RawMessage, result any, code int, description string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	response := map[string]any{"jsonrpc": "2.0", "id": id}
	if code != 0 {
		response["error"] = map[string]any{"code": code, "message": description}
	} else {
		response["result"] = result
	}
	if err := s.writer.Encode(response); err != nil {
		if s.writeErr == nil {
			s.writeErr = err
		}
		s.cancel()
	}
}

func (s *server) dispatch(m message) {
	if m.Method == "notifications/cancelled" {
		var params struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(m.Params, &params) == nil {
			if s.service.Profile == AuthProfile && !validAuthID(params.RequestID) {
				return
			}
			s.mu.Lock()
			call := s.pending[requestKey(params.RequestID)]
			if call != nil {
				call.cancelled = true
			}
			s.mu.Unlock()
			if call != nil {
				call.cancel()
			}
		}
		return
	}
	if s.service.Profile == AuthProfile && m.Method == "notifications/initialized" {
		return
	}
	if len(m.ID) == 0 && s.service.Profile != AuthProfile {
		return
	}
	switch m.Method {
	case "initialize":
		version := s.service.ProtocolVersion
		if version == "" {
			version = "2024-11-05"
		}
		s.send(m.ID, map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": s.service.Name, "version": s.service.Version}}, 0, "")
	case "tools/list":
		tools := s.service.Tools
		if s.service.ListTools != nil {
			var fault *RPCError
			tools, fault = s.service.ListTools(s.ctx)
			if fault != nil {
				s.send(m.ID, nil, fault.Code, fault.Message)
				return
			}
		}
		if tools == nil {
			tools = []any{}
		}
		s.send(m.ID, map[string]any{"tools": tools}, 0, "")
	case "ping":
		if s.service.Profile == AuthProfile {
			s.send(m.ID, nil, -32601, "Unknown method: ping")
		} else {
			s.send(m.ID, map[string]any{}, 0, "")
		}
	case "tools/call":
		s.call(m)
	default:
		s.send(m.ID, nil, -32601, "Unknown method: "+m.Method)
	}
}

func (s *server) call(m message) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if s.service.Profile == AuthProfile {
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(m.Params, &fields)
		if raw, present := fields["name"]; present {
			var name any
			if json.Unmarshal(raw, &name) != nil {
				s.send(m.ID, nil, -32602, "Invalid tool parameters")
				return
			}
			if _, valid := name.(string); !valid {
				s.send(m.ID, nil, -32602, "Invalid tool parameters")
				return
			}
		}
	}
	if json.Unmarshal(m.Params, &params) != nil {
		s.send(m.ID, nil, -32602, "Invalid tool parameters")
		return
	}
	arguments := params.Arguments
	if s.service.Profile == AuthProfile {
		if len(arguments) == 0 {
			arguments = json.RawMessage("{}")
		} else if !object(arguments) {
			s.send(m.ID, nil, -32602, "Invalid tool arguments")
			return
		}
	} else if len(arguments) == 0 {
		arguments = m.Params
	}
	ctx, cancel := context.WithCancel(s.ctx)
	key := requestKey(m.ID)
	s.mu.Lock()
	if s.service.Profile == AuthProfile && len(m.ID) == 0 {
		s.nextID++
		key = anonymousID(s.nextID)
	}
	if _, exists := s.pending[key]; exists {
		s.mu.Unlock()
		cancel()
		s.send(m.ID, nil, -32600, "Duplicate in-flight request ID")
		return
	}
	call := &pendingCall{cancel: cancel}
	s.pending[key] = call
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer cancel()
		defer func() {
			if recover() != nil {
				s.finish(m.ID, key, call, nil, &RPCError{Code: -32603, Message: "Tool execution failed"})
			}
			s.mu.Lock()
			if s.pending[key] == call {
				delete(s.pending, key)
			}
			s.mu.Unlock()
		}()
		result, failure := s.service.Call(ctx, params.Name, arguments)
		s.finish(m.ID, key, call, result, failure)
	}()
}

func (s *server) finish(id json.RawMessage, key any, call *pendingCall, result any, failure *RPCError) {
	code, description := 0, ""
	if failure != nil {
		code, description = failure.Code, failure.Message
	}
	if s.service.Profile != AuthProfile {
		s.send(id, result, code, description)
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	if call.cancelled || call.completed || s.ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	// Completion and cancellation commit under one lock. Remove only this call,
	// so a later reuse of its ID cannot be cancelled or deleted by old cleanup.
	call.completed = true
	if s.pending[key] == call {
		delete(s.pending, key)
	}
	s.mu.Unlock()
	s.encode(id, result, code, description)
}

func object(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	return json.Unmarshal(raw, &fields) == nil && fields != nil
}

func validAuthID(raw json.RawMessage) bool {
	id, ok := jsonrpc.ParseID(raw)
	return ok && id.IsFinite()
}

func (s *server) receive(line []byte) {
	if s.service.Profile != AuthProfile {
		var m message
		if json.Unmarshal(line, &m) != nil {
			s.send(nil, nil, -32700, "Parse error")
		} else if m.JSONRPC != "2.0" || m.Method == "" {
			s.send(m.ID, nil, -32600, "Invalid Request")
		} else {
			s.dispatch(m)
		}
		return
	}
	if !json.Valid(line) {
		return
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(line, &fields) != nil || fields == nil {
		s.send(nil, nil, -32600, "Invalid Request")
		return
	}
	id := fields["id"]
	if len(id) != 0 && !validAuthID(id) {
		s.send(nil, nil, -32600, "Invalid Request")
		return
	}
	var m message
	if json.Unmarshal(line, &m) != nil || m.Method == "" || (fields["jsonrpc"] != nil && m.JSONRPC != "2.0") {
		s.send(id, nil, -32600, "Invalid Request")
		return
	}
	if m.Method != "notifications/cancelled" && m.Method != "notifications/initialized" {
		if len(m.Params) == 0 {
			m.Params = json.RawMessage("{}")
		} else if !object(m.Params) {
			s.send(id, nil, -32602, "Invalid tool parameters")
			return
		}
	}
	s.dispatch(m)
}

// Valid identities share the relay's canonical key. Unsupported raw forms keep
// the service's existing exact-token handling, in a distinct Go key type.
func requestKey(raw json.RawMessage) any {
	if id, ok := jsonrpc.ParseID(raw); ok {
		return id
	}
	return string(raw)
}

func ServeService(parent context.Context, input io.ReadCloser, output io.Writer, service Service) error {
	if err := validateService(service); err != nil {
		return err
	}
	if output == os.Stdout {
		// Let Encode return EPIPE so the server can cancel work and join its
		// handlers before the stdio process exits.
		brokenPipe := make(chan os.Signal, 1)
		signal.Notify(brokenPipe, syscall.SIGPIPE)
		defer signal.Stop(brokenPipe)
	}
	if service.Tools == nil {
		service.Tools = []any{}
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s := &server{ctx: ctx, cancel: cancel, service: service, writer: json.NewEncoder(output), output: output, pending: map[any]*pendingCall{}}
	finished := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = input.Close()
		case <-finished:
		}
	}()
	defer close(finished)
	readErr := jsonrpc.EachLine(input, func(line []byte) error {
		if service.Profile == MemoryProfile {
			return s.receiveMemory(line)
		}
		s.receive(line)
		return ctx.Err()
	})
	s.mu.Lock()
	if service.Profile == AuthProfile {
		for _, call := range s.pending {
			call.cancelled = true
		}
	}
	if service.Profile != MemoryProfile {
		cancel()
	}
	s.mu.Unlock()
	s.wg.Wait()
	if s.writeErr != nil {
		return fmt.Errorf("write MCP response: %w", s.writeErr)
	}
	if readErr != nil && !errors.Is(readErr, io.EOF) && parent.Err() == nil {
		return fmt.Errorf("read MCP input: %w", readErr)
	}
	return nil
}
