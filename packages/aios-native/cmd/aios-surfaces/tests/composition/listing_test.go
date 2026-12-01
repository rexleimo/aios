package composition_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

func TestCanonicalDynamicListToolsWire(t *testing.T) {
	snapshot := 0
	service := mcp.Service{Name: "host", Version: "1", Tools: []any{map[string]any{"name": "base"}},
		Call: func(context.Context, string, json.RawMessage) (any, *mcp.RPCError) { return "original", nil },
		ListTools: func(ctx context.Context) ([]any, *mcp.RPCError) {
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
			snapshot++
			switch snapshot {
			case 1:
				return []any{map[string]any{"name": "base"}}, nil
			case 2:
				return []any{map[string]any{"name": "base"}, map[string]any{"name": "aios_judge"}}, nil
			case 3:
				return nil, &mcp.RPCError{Code: -32019, Message: "configuration unavailable"}
			default:
				return nil, nil
			}
		},
	}
	frames := []string{`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, `{"jsonrpc":"2.0","id":3,"method":"tools/list"}`, `{"jsonrpc":"2.0","id":4,"method":"tools/list"}`}
	var output bytes.Buffer
	if err := mcp.ServeService(context.Background(), io.NopCloser(strings.NewReader(strings.Join(frames, "\n"))), &output, service); err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(&output)
	for id, count := range []int{1, 2, -1, 0} {
		var frame struct {
			ID     int
			Result struct{ Tools []any }
			Error  *struct {
				Code    int
				Message string
			}
		}
		if err := decoder.Decode(&frame); err != nil {
			t.Fatal(err)
		}
		if frame.ID != id+1 {
			t.Fatalf("request identity: %+v", frame)
		}
		if count == -1 {
			if frame.Error == nil || frame.Error.Code != -32019 || frame.Error.Message != "configuration unavailable" {
				t.Fatalf("owner fault lost: %+v", frame)
			}
		} else if frame.Error != nil || len(frame.Result.Tools) != count {
			t.Fatalf("independent availability snapshot: %+v", frame)
		}
	}
	if len(service.Tools) != 1 {
		t.Fatal("static host slice mutated")
	}
}

type listingTeam struct{}

func (listingTeam) MCPOrchestrateDefinition() []byte {
	return []byte(`{"name":"aios_orchestrate","inputSchema":{"type":"object"}}`)
}
func (listingTeam) MCPOrchestrate(context.Context, []byte, []byte) ([]byte, error) {
	return []byte(`{"actual":"team"}`), nil
}

func TestTeamRetainsDynamicHostAndFaults(t *testing.T) {
	tools := []any{map[string]any{"name": "base"}}
	base := mcp.Service{Name: "host", Version: "1", Tools: tools, Call: func(context.Context, string, json.RawMessage) (any, *mcp.RPCError) { return "original", nil }}
	fault := &mcp.RPCError{Code: -32018, Message: "host failed"}
	base.ListTools = func(context.Context) ([]any, *mcp.RPCError) { return tools, nil }
	composed, err := mcp.ComposeTeam(base, listingTeam{}, []byte(`{"workspace":"caller"}`))
	if err != nil {
		t.Fatal(err)
	}
	listed, e := composed.ListTools(context.Background())
	if e != nil || len(listed) != 2 || len(tools) != 1 {
		t.Fatalf("host+team listing %v %v", listed, e)
	}
	tools = []any{map[string]any{"name": "aios_orchestrate"}}
	if _, e = composed.ListTools(context.Background()); e == nil || e.Code != -32603 {
		t.Fatal("dynamic collision accepted")
	}
	base.ListTools = func(context.Context) ([]any, *mcp.RPCError) { return nil, fault }
	composed, err = mcp.ComposeTeam(base, listingTeam{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, e = composed.ListTools(context.Background()); e != fault {
		t.Fatal("typed host error replaced")
	}
	actual, e := composed.Call(context.Background(), "base", json.RawMessage(`{}`))
	if e != nil || actual != "original" {
		t.Fatal("host call changed")
	}
}
