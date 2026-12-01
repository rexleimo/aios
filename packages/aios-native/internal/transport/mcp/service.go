package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/shell"
)

type RPCError struct {
	Code    int
	Message string
}

type Handler func(context.Context, string, json.RawMessage) (any, *RPCError)

// Profile selects an existing service's complete wire and cancellation contract.
// It does not expose independently combinable protocol switches.
type Profile uint8

const (
	DefaultProfile Profile = iota
	AuthProfile
	MemoryProfile
)

// Service keeps protocol lifecycle independent from each tool's domain.
type Service struct {
	Name    string
	Version string
	Tools   []any
	// ListTools reads a fresh owner snapshot for each tools/list invocation.
	ListTools       func(context.Context) ([]any, *RPCError)
	Call            Handler
	ProtocolVersion string
	Profile         Profile
}

type Executor func(context.Context, shell.Request) shell.Result

type TeamOrchestrator interface {
	MCPOrchestrateDefinition() []byte
	MCPOrchestrate(context.Context, []byte, []byte) ([]byte, error)
}

// ComposeMemory selects the complete Memory wire profile without replacing its
// business owner. Discovery uses the live owner when supplied, otherwise an
// immutable static fallback; each result owns its JSON bytes.
func ComposeMemory(base Service) (Service, error) {
	if err := validateService(base); err != nil {
		return Service{}, err
	}
	static, err := snapshotTools(base.Tools)
	if err != nil {
		return Service{}, err
	}
	listing := base.ListTools
	base.Profile = MemoryProfile
	base.Tools, err = snapshotTools(static)
	if err != nil {
		return Service{}, err
	}
	base.ListTools = func(ctx context.Context) ([]any, *RPCError) {
		if err := ctx.Err(); err != nil {
			return nil, &RPCError{Code: -32603, Message: err.Error()}
		}
		tools := static
		if listing != nil {
			var fault *RPCError
			tools, fault = listing(ctx)
			if fault != nil {
				return nil, fault
			}
		}
		copied, err := snapshotTools(tools)
		if err != nil {
			return nil, &RPCError{Code: -32603, Message: err.Error()}
		}
		return copied, nil
	}
	return base, nil
}

func snapshotTools(tools []any) ([]any, error) {
	result := make([]any, 0, len(tools))
	for _, tool := range tools {
		raw, err := text16.Marshal(tool)
		if err != nil {
			return nil, err
		}
		if !json.Valid(raw) {
			return nil, errors.New("MCP tool definition is not valid JSON")
		}
		result = append(result, append(json.RawMessage{}, raw...))
	}
	return result, nil
}

// ComposeTeam extends the complete host base. Team owns orchestration policy;
// caller context is copied and cannot be replaced by tool arguments.
func ComposeTeam(base Service, team TeamOrchestrator, callContext []byte) (Service, error) {
	if err := validateService(base); err != nil {
		return Service{}, err
	}
	if team == nil {
		return Service{}, errors.New("Team MCP orchestrator is required")
	}
	var definition struct{ Name string }
	raw := append(json.RawMessage{}, team.MCPOrchestrateDefinition()...)
	if json.Unmarshal(raw, &definition) != nil || definition.Name != "aios_orchestrate" {
		return Service{}, errors.New("Team MCP definition must declare aios_orchestrate")
	}
	for _, tool := range base.Tools {
		encoded, err := text16.Marshal(tool)
		if err != nil {
			return Service{}, err
		}
		var existing struct{ Name string }
		if json.Unmarshal(encoded, &existing) == nil && existing.Name == definition.Name {
			return Service{}, errors.New("Team MCP tool already registered")
		}
	}
	host := append([]byte{}, callContext...)
	if listing := base.ListTools; listing != nil {
		base.ListTools = appendTeamListing(listing, raw)
	}
	base.Tools = append(append([]any{}, base.Tools...), raw)
	fallback := base.Call
	base.Call = func(ctx context.Context, name string, arguments json.RawMessage) (any, *RPCError) {
		if name != definition.Name {
			return fallback(ctx, name, arguments)
		}
		result, err := team.MCPOrchestrate(ctx, append([]byte{}, arguments...), append([]byte{}, host...))
		if err != nil {
			var failure interface{ MCPFailure() (int, string) }
			if errors.As(err, &failure) {
				code, message := failure.MCPFailure()
				return nil, &RPCError{Code: code, Message: message}
			}
			return nil, &RPCError{Code: -32603, Message: err.Error()}
		}
		if !json.Valid(result) {
			return nil, &RPCError{Code: -32603, Message: "Team MCP returned invalid JSON"}
		}
		return json.RawMessage(result), nil
	}
	return base, nil
}

func appendTeamListing(list func(context.Context) ([]any, *RPCError), definition json.RawMessage) func(context.Context) ([]any, *RPCError) {
	return func(ctx context.Context) ([]any, *RPCError) {
		tools, fault := list(ctx)
		if fault != nil {
			return nil, fault
		}
		for _, tool := range tools {
			raw, err := text16.Marshal(tool)
			if err != nil {
				return nil, &RPCError{Code: -32603, Message: err.Error()}
			}
			var existing struct{ Name string }
			if json.Unmarshal(raw, &existing) == nil && existing.Name == "aios_orchestrate" {
				return nil, &RPCError{Code: -32603, Message: "Team MCP tool already registered"}
			}
		}
		return append(append([]any{}, tools...), append(json.RawMessage{}, definition...)), nil
	}
}

// Serve preserves the original Shell entry for existing callers.
func Serve(parent context.Context, input io.ReadCloser, output io.Writer, execute Executor) error {
	return ServeService(parent, input, output, Service{
		Name: "aios-shell", Version: "1.0.0", Tools: []any{shellTool},
		Call: func(ctx context.Context, name string, arguments json.RawMessage) (any, *RPCError) {
			if name != "aios_shell" {
				return nil, &RPCError{Code: -32601, Message: "Unknown tool: " + name}
			}
			var request shell.Request
			if json.Unmarshal(arguments, &request) != nil || request.Command == "" {
				return nil, &RPCError{Code: -32602, Message: "Missing or invalid \"command\" parameter"}
			}
			request.Command = text16.TrimSpace(request.Command)
			if execute == nil {
				return nil, &RPCError{Code: -32603, Message: "Shell executor is unavailable"}
			}
			return content(execute(ctx, request)), nil
		},
	})
}

func validateService(service Service) error {
	if service.Name == "" || service.Version == "" || service.Call == nil {
		return errors.New("MCP service requires name, version and tool handler")
	}
	if service.Profile != DefaultProfile && service.Profile != AuthProfile && service.Profile != MemoryProfile {
		return errors.New("Unknown MCP service profile")
	}
	return nil
}
