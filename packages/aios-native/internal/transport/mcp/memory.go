package mcp

import (
	"encoding/json"
	"errors"

	jv "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Memory retains the original memory-mcp-server.mjs protocol. Notifications for
// known methods run normally; initialized is silent, and cancelled is unknown.
// EOF drains active calls instead of cancelling them. Parent/transport teardown
// still cancels the owner context and joins every operation.
func (s *server) receiveMemory(line []byte) error {
	message, err := jv.Parse(line)
	if err != nil {
		s.sendMemory(jv.Value{Kind: jv.Null}, nil, &RPCError{-32700, "Parse error"})
		return nil
	}
	if message.Kind == jv.Null {
		return errors.New("Cannot read properties of null (reading 'method')")
	}
	id, method := message.Get("id"), message.Get("method")
	if method.Kind == jv.String && method.Text == "notifications/initialized" {
		return nil
	}
	// Only strings select methods, matching the original strict equality checks.
	if method.Kind == jv.String {
		switch method.Text {
		case "initialize":
			s.sendMemory(id, struct {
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
					s.sendMemory(id, nil, fault)
					return nil
				}
			}
			if tools == nil {
				tools = []any{}
			}
			s.sendMemory(id, struct {
				Tools []any `json:"tools"`
			}{tools}, nil)
			return nil
		case "ping":
			s.sendMemory(id, struct{}{}, nil)
			return nil
		case "tools/call":
			params := message.Get("params")
			name, args := params.Get("name"), params.Get("arguments")
			if !args.Truthy() {
				args = jv.Obj()
			}
			if name.Kind != jv.String {
				s.sendMemory(id, nil, &RPCError{-32601, "Unknown tool: " + name.JSString()})
				return nil
			}
			raw, err := jv.Stringify(args, 0)
			if err != nil {
				return err
			}
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				defer func() {
					if recover() != nil {
						s.sendMemory(id, nil, &RPCError{-32603, "Tool execution failed"})
					}
				}()
				result, fault := s.service.Call(s.ctx, name.Text, json.RawMessage(raw))
				s.sendMemory(id, result, fault)
			}()
			return nil
		}
	}
	if id.Kind != jv.Undefined {
		s.sendMemory(id, nil, &RPCError{-32601, "Unknown method: " + method.JSString()})
	}
	return nil
}

func (s *server) sendMemory(id jv.Value, result any, fault *RPCError) {
	var rawID json.RawMessage
	if id.Kind != jv.Undefined {
		rawID, _ = jv.Stringify(id, 0)
	}
	response := struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id,omitempty"`
		Result  any             `json:"result,omitempty"`
		Error   any             `json:"error,omitempty"`
	}{JSONRPC: "2.0", ID: rawID, Result: result}
	if fault != nil {
		response.Result = nil
		response.Error = struct {
			Code    int           `json:"code"`
			Message text16.String `json:"message"`
		}{fault.Code, text16.String(fault.Message)}
	}
	data, err := text16.Marshal(response)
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
