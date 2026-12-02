package policy

import (
	"encoding/json"
	"strings"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

type Optional[T any] struct {
	Present, Null bool
	Value         T
}
type DeclaredTurn struct {
	Message                             string
	ExplicitIntent                      Optional[json.RawMessage]
	Observations, CompletedCapabilities Optional[json.RawMessage]
	Client, SessionID, PolicyMode       string
	WorkItem                            Optional[string]
	NewWorkItem                         bool
}

func decoded(raw []byte) p.Value {
	value, err := p.Parse(raw)
	if err != nil {
		return p.Null()
	}
	return value
}
func Request(turn DeclaredTurn) p.Value {
	v := p.Object("message", turn.Message, "client", turn.Client, "sessionId", turn.SessionID, "policyMode", turn.PolicyMode, "newWorkItem", turn.NewWorkItem)
	for _, entry := range []struct {
		key   string
		value Optional[json.RawMessage]
	}{{"explicitIntent", turn.ExplicitIntent}, {"observations", turn.Observations}, {"completedCapabilities", turn.CompletedCapabilities}} {
		if entry.value.Present {
			v.Set(entry.key, decoded(entry.value.Value))
		}
	}
	if turn.WorkItem.Present {
		id := strings.TrimSpace(turn.WorkItem.Value)
		if id != "" {
			id = p.Slug(id)
		}
		v.Set("workItemId", p.Str(id))
	}
	return v
}
func ParseDeclaredTurn(options p.Value) DeclaredTurn {
	message := p.First(options.Get("task"), options.Get("objective"), options.Get("title"), options.Get("message"), p.Str(""))
	client := p.S(p.Or(options.Get("client"), "cli"))
	if client == "all" {
		client = "cli"
	}
	intent := options.Get("explicitIntent")
	_, declared := ParseCommand(p.S(message))
	if intent.Truthy() {
		intent = p.Str(Alias(Intent(intent)))
	} else {
		intent = declared
	}
	v := DeclaredTurn{Message: p.S(message), Client: client, SessionID: p.S(options.Get("sessionId")), PolicyMode: p.S(options.Get("policyMode")), ExplicitIntent: Optional[json.RawMessage]{Present: true, Null: intent.Nullish(), Value: p.Bytes(intent, 0)}, NewWorkItem: options.Get("newWorkItem").Truthy()}
	if options.Get("workItem").Kind == p.StringKind {
		v.WorkItem = Optional[string]{Present: true, Value: p.S(options.Get("workItem"))}
	}
	for _, key := range []string{"observations", "completedCapabilities"} {
		value := options.Get(key)
		if value.Kind == p.ArrayKind {
			entry := Optional[json.RawMessage]{Present: true, Value: p.Bytes(value, 0)}
			if key == "observations" {
				v.Observations = entry
			} else {
				v.CompletedCapabilities = entry
			}
		}
	}
	return v
}
