package policy

import (
	"encoding/json"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Optional[T any] struct {
	Present, Null bool
	Value         T
}
type DeclaredTurn struct {
	Message                             text16.String
	ExplicitIntent                      Optional[json.RawMessage]
	Observations, CompletedCapabilities Optional[json.RawMessage]
	Client, SessionID, PolicyMode       text16.String
	WorkItem                            Optional[text16.String]
	NewWorkItem                         bool
}

func decoded(raw []byte) j.Value {
	value, err := j.Parse(raw)
	if err != nil {
		return p.Of(nil)
	}
	return value
}
func Request(turn DeclaredTurn) j.Value {
	v := p.Object("message", string(turn.Message), "client", string(turn.Client), "sessionId", string(turn.SessionID), "policyMode", string(turn.PolicyMode), "newWorkItem", turn.NewWorkItem)
	for _, entry := range []struct {
		key   string
		value Optional[json.RawMessage]
	}{{"explicitIntent", turn.ExplicitIntent}, {"observations", turn.Observations}, {"completedCapabilities", turn.CompletedCapabilities}} {
		if entry.value.Present {
			v.Set(entry.key, decoded(entry.value.Value))
		}
	}
	if turn.WorkItem.Present {
		id := text16.TrimSpace(string(turn.WorkItem.Value))
		if id != "" {
			id = p.Slug(id)
		}
		v.Set("workItemId", j.Str(id))
	}
	return v
}
func ParseDeclaredTurn(options j.Value) DeclaredTurn {
	message := j.First(options.Get("task"), options.Get("objective"), options.Get("title"), options.Get("message"), j.Str(""))
	client := p.S(p.Or(options.Get("client"), "cli"))
	if client == "all" {
		client = "cli"
	}
	intent := options.Get("explicitIntent")
	_, declared := ParseCommand(p.S(message))
	if intent.Truthy() {
		intent = j.Str(Alias(Intent(intent)))
	} else {
		intent = declared
	}
	v := DeclaredTurn{Message: text16.String(p.S(message)), Client: text16.String(client), SessionID: text16.String(p.S(options.Get("sessionId"))), PolicyMode: text16.String(p.S(options.Get("policyMode"))), ExplicitIntent: Optional[json.RawMessage]{Present: true, Null: intent.Nullish(), Value: p.Bytes(intent, 0)}, NewWorkItem: options.Get("newWorkItem").Truthy()}
	if options.Get("workItem").Kind == j.String {
		v.WorkItem = Optional[text16.String]{Present: true, Value: text16.String(p.S(options.Get("workItem")))}
	}
	for _, key := range []string{"observations", "completedCapabilities"} {
		value := options.Get(key)
		if value.Kind == j.Array {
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
