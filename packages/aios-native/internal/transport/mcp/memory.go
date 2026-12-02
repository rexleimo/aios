package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func marshalJSON(value any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func isMemoryTruthy(value any, present bool) bool {
	if !present || value == nil {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	case string:
		return v != ""
	default:
		return true
	}
}

func formatMemoryValue(value any, present bool) string {
	if !present {
		return "undefined"
	}
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(v)
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'g', -1, 64)
	case map[string]any:
		return "[object Object]"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			if item != nil {
				parts[i] = formatMemoryValue(item, true)
			}
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(v)
	}
}

// Memory retains the original memory-mcp-server.mjs protocol. Notifications for
// known methods run normally; initialized is silent, and cancelled keeps the
// original answer (unknown method when it carries an id) while still releasing
// the call it names. EOF drains active calls instead of cancelling them.
// Parent/transport teardown still cancels the owner context and joins every
// operation.
func (s *server) receiveMemory(line []byte) error {
	var decoded any
	if err := json.Unmarshal(line, &decoded); err != nil {
		s.sendMemory(json.RawMessage("null"), nil, &RPCError{-32700, "Parse error"})
		return nil
	}
	if decoded == nil {
		return errors.New("Cannot read properties of null (reading 'method')")
	}
	obj, ok := decoded.(map[string]any)
	if !ok {
		return nil
	}
	idVal, hasID := obj["id"]
	var rawID json.RawMessage
	if hasID {
		encoded, err := marshalJSON(idVal)
		if err != nil {
			return err
		}
		rawID = encoded
	}
	methodVal, hasMethod := obj["method"]
	method, methodIsString := methodVal.(string)
	if methodIsString && method == "notifications/initialized" {
		return nil
	}
	// A cancellation must release the call it names even though this profile
	// still answers an id-bearing cancellation as an unknown method below.
	if methodIsString && method == "notifications/cancelled" {
		if params, ok := obj["params"].(map[string]any); ok {
			if reqID, exists := params["requestId"]; exists {
				if encoded, err := marshalJSON(reqID); err == nil {
					s.cancelMemoryCall(encoded)
				}
			}
		}
	}
	// Only strings select methods, matching the original strict equality checks.
	if methodIsString {
		switch method {
		case "initialize":
			s.sendMemory(rawID, struct {
				ProtocolVersion string `json:"protocolVersion"`
				Capabilities    any    `json:"capabilities"`
				ServerInfo      any    `json:"serverInfo"`
			}{"2024-11-05", struct {
				Tools any `json:"tools"`
			}{struct{}{}}, struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			}{s.service.Name, s.service.Version}}, nil)
			return nil
		case "tools/list":
			tools := s.service.Tools
			if s.service.ListTools != nil {
				var fault *RPCError
				tools, fault = s.service.ListTools(s.ctx)
				if fault != nil {
					s.sendMemory(rawID, nil, fault)
					return nil
				}
			}
			if tools == nil {
				tools = []any{}
			}
			s.sendMemory(rawID, struct {
				Tools []any `json:"tools"`
			}{tools}, nil)
			return nil
		case "ping":
			s.sendMemory(rawID, struct{}{}, nil)
			return nil
		case "tools/call":
			params, _ := obj["params"].(map[string]any)
			nameVal, hasName := params["name"]
			argsVal, hasArgs := params["arguments"]
			name, nameIsString := nameVal.(string)
			if !nameIsString {
				s.sendMemory(rawID, nil, &RPCError{-32601, "Unknown tool: " + formatMemoryValue(nameVal, hasName)})
				return nil
			}
			var raw []byte
			if !isMemoryTruthy(argsVal, hasArgs) {
				raw = []byte("{}")
			} else {
				var err error
				raw, err = marshalJSON(argsVal)
				if err != nil {
					return err
				}
			}
			ctx, cleanup := s.registerMemoryCall(rawID)
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer cleanup()
				defer func() {
					if recover() != nil {
						s.sendMemory(rawID, nil, &RPCError{-32603, "Tool execution failed"})
					}
				}()
				result, fault := s.service.Call(ctx, name, json.RawMessage(raw))
				s.sendMemory(rawID, result, fault)
			}()
			return nil
		}
	}
	if hasID {
		s.sendMemory(rawID, nil, &RPCError{-32601, "Unknown method: " + formatMemoryValue(methodVal, hasMethod)})
	}
	return nil
}

func memoryRequestKey(rawID json.RawMessage) (any, bool) {
	if len(rawID) == 0 {
		return nil, false
	}
	return requestKey(rawID), true
}

func (s *server) registerMemoryCall(rawID json.RawMessage) (context.Context, func()) {
	ctx, cancel := context.WithCancel(s.ctx)
	key, ok := memoryRequestKey(rawID)
	if !ok {
		return ctx, cancel
	}
	call := &pendingCall{cancel: cancel}
	s.mu.Lock()
	if s.memoryPending == nil {
		s.memoryPending = map[any][]*pendingCall{}
	}
	s.memoryPending[key] = append(s.memoryPending[key], call)
	s.mu.Unlock()
	return ctx, func() {
		cancel()
		s.mu.Lock()
		calls := s.memoryPending[key]
		for i, existing := range calls {
			if existing == call {
				calls = append(calls[:i], calls[i+1:]...)
				break
			}
		}
		if len(calls) == 0 {
			delete(s.memoryPending, key)
		} else {
			s.memoryPending[key] = calls
		}
		s.mu.Unlock()
	}
}

func (s *server) cancelMemoryCall(rawID json.RawMessage) {
	key, ok := memoryRequestKey(rawID)
	if !ok {
		return
	}
	s.mu.Lock()
	calls := append([]*pendingCall(nil), s.memoryPending[key]...)
	for _, call := range calls {
		call.cancelled = true
	}
	s.mu.Unlock()
	for _, call := range calls {
		call.cancel()
	}
}

func (s *server) sendMemory(rawID json.RawMessage, result any, fault *RPCError) {
	response := struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id,omitempty"`
		Result  any             `json:"result,omitempty"`
		Error   any             `json:"error,omitempty"`
	}{JSONRPC: "2.0", ID: rawID, Result: result}
	if fault != nil {
		response.Result = nil
		response.Error = struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}{fault.Code, fault.Message}
	}
	data, err := marshalJSON(response)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err == nil {
		_, err = s.output.Write(append(data, '\n'))
	}
	if err != nil {
		if s.writeErr == nil {
			s.writeErr = err
		}
		s.cancel()
	}
}
