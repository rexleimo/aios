package policy

import (
	"encoding/json"
	"fmt"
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
	ReviewDeclaration                   Optional[json.RawMessage]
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
	}{{"explicitIntent", turn.ExplicitIntent}, {"reviewDeclaration", turn.ReviewDeclaration}, {"observations", turn.Observations}, {"completedCapabilities", turn.CompletedCapabilities}} {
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
	turn, _, _ := parseTurn(options)
	return turn
}

// 审查范围只来自结构化字段。裸 /review 是工作区快捷命令，正文不负责提供 Git 参数。
func ParseGateTurn(options p.Value) (DeclaredTurn, p.Value, error) {
	turn, name, body := parseTurn(options)
	review := options.Get("reviewDeclaration")
	intent := p.S(decoded(turn.ExplicitIntent.Value))
	if name == "review" && strings.HasPrefix(body, "--review-") {
		return turn, p.Null(), fmt.Errorf("inline review options are unsupported; use reviewDeclaration or separate CLI flags")
	}
	if name != "" && name != intent && (name == "review" || intent == "review") {
		return turn, p.Null(), fmt.Errorf("workflow command conflicts with explicit review intent")
	}
	if name == "review" && body == "" && !p.Has(options, "reviewDeclaration") {
		review = p.Object("scope", "worktree")
	}
	if review.Kind != p.Missing {
		if intent != "review" {
			return turn, p.Null(), fmt.Errorf("review scope requires explicit review intent")
		}
		if review.Kind != p.ObjectKind {
			return turn, p.Null(), fmt.Errorf("reviewDeclaration must be an object")
		}
	}
	return turn, review, nil
}

func parseTurn(options p.Value) (DeclaredTurn, string, string) {
	message := p.First(options.Get("task"), options.Get("objective"), options.Get("title"), options.Get("message"), p.Str(""))
	client := p.S(p.Or(options.Get("client"), "cli"))
	if client == "all" {
		client = "cli"
	}
	intent := options.Get("explicitIntent")
	name, body := splitCommand(p.S(message))
	if intent.Truthy() {
		intent = p.Str(Alias(Intent(intent)))
	} else if name != "" && name != "single" {
		intent = p.Str(Alias(name))
	} else {
		intent = p.Null()
	}
	v := DeclaredTurn{Message: p.S(message), Client: client, SessionID: p.S(options.Get("sessionId")), PolicyMode: p.S(options.Get("policyMode")), ExplicitIntent: Optional[json.RawMessage]{Present: true, Null: intent.Nullish(), Value: p.Bytes(intent, 0)}, NewWorkItem: options.Get("newWorkItem").Truthy()}
	if options.Get("workItem").Kind == p.StringKind {
		v.WorkItem = Optional[string]{Present: true, Value: p.S(options.Get("workItem"))}
	}
	if declaration := options.Get("reviewDeclaration"); declaration.Kind != p.Missing {
		v.ReviewDeclaration = Optional[json.RawMessage]{Present: true, Value: p.Bytes(declaration, 0)}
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
	return v, name, body
}
