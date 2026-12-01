package schema

import (
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func field(row contextdb.Record, key string) any {
	if value, exists := row[key]; exists {
		return value
	}
	return text16.Undefined{}
}
func normalized(value any, fallback string) string {
	if text16.Nullish(value) {
		return fallback
	}
	text := text16.TrimSpace(text16.JSString(value))
	if text == "" {
		return fallback
	}
	return text
}
func fields(raw any) contextdb.Record {
	if row, ok := raw.(map[string]any); ok {
		return row
	}
	if row, ok := raw.(*text16.Object); ok {
		out := contextdb.Record{}
		for _, member := range row.Entries() {
			out[member.Key] = member.Value
		}
		return out
	}
	return contextdb.Record{}
}
func stringArray(raw any) []string {
	var input []any
	switch value := raw.(type) {
	case []any:
		input = value
	case []string:
		for _, item := range value {
			input = append(input, item)
		}
	case string:
		for _, item := range strings.Split(value, "|") {
			input = append(input, item)
		}
	}
	out, seen := []string{}, map[string]bool{}
	for _, item := range input {
		value := normalized(item, "")
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func Continuity(input contextdb.Record, session, now string) (*text16.Object, error) {
	session = normalized(session, "")
	if session == "" {
		return nil, fmt.Errorf("continuity summary requires sessionId")
	}
	return text16.Ordered(
		text16.Field{Key: "schemaVersion", Value: 1}, text16.Field{Key: "sessionId", Value: session},
		text16.Field{Key: "intent", Value: normalized(field(input, "intent"), "continue current session")},
		text16.Field{Key: "summary", Value: normalized(field(input, "summary"), "No checkpoint summary recorded yet.")},
		text16.Field{Key: "touchedFiles", Value: stringArray(field(input, "touchedFiles"))},
		text16.Field{Key: "nextActions", Value: stringArray(field(input, "nextActions"))},
		text16.Field{Key: "updatedAt", Value: normalized(field(input, "updatedAt"), now)},
	), nil
}

func Handoff(input contextdb.Record, session, now string) (*text16.Object, error) {
	from := field(input, "fromSessionId")
	if !text16.JSTruthy(from) {
		from = session
	}
	agent, role := field(input, "agentType"), field(input, "role")
	nested := fields(field(input, "fromAgent"))
	if !text16.JSTruthy(agent) {
		agent = field(nested, "agentType")
	}
	if !text16.JSTruthy(role) {
		role = field(nested, "role")
	}
	id := normalized(from, "")
	agentType, agentRole := normalized(agent, ""), normalized(role, "")
	if id == "" && text16.JSTruthy(field(input, "fromAgent")) {
		id, agentType, agentRole = normalized(field(nested, "sessionId"), ""), normalized(field(nested, "agentType"), ""), normalized(field(nested, "role"), "")
	}
	if id == "" {
		return nil, fmt.Errorf("handoff packet requires fromSessionId")
	}
	if !validAgent(agentType) {
		return nil, fmt.Errorf("invalid agentType: %s", agentType)
	}
	if agentRole != "planner" && agentRole != "implementer" && agentRole != "reviewer" && agentRole != "orchestrator" {
		return nil, fmt.Errorf("invalid role: %s", agentRole)
	}
	confidence := normalized(field(input, "confidence"), "medium")
	if confidence != "high" && confidence != "medium" && confidence != "low" {
		return nil, fmt.Errorf("invalid confidence: %s", confidence)
	}
	base, revision := normalized(field(input, "baseRevision"), ""), normalized(field(input, "contextRevision"), "")
	packet, receipt := normalized(field(input, "packetRef"), ""), normalized(field(input, "receiptRef"), "")
	refs := stringArray(field(input, "verificationRefs"))
	lineage := text16.JSNumber(field(input, "schemaVersion")) >= 3 || base != "" || revision != "" || packet != "" || receipt != "" || len(refs) > 0
	version := 2
	if lineage {
		version = 3
	}
	changes := []any{}
	if rows, ok := field(input, "workspaceChanges").([]any); ok {
		for _, item := range rows {
			if item == nil {
				return nil, &text16.ValueError{Name: "TypeError", Message: "Cannot read properties of null (reading 'file')"}
			}
			row := fields(item)
			changes = append(changes, text16.Ordered(text16.Field{Key: "file", Value: normalized(field(row, "file"), "")}, text16.Field{Key: "operation", Value: normalized(field(row, "operation"), "")}, text16.Field{Key: "summary", Value: normalized(field(row, "summary"), "")}))
		}
	}
	out := text16.Ordered(text16.Field{Key: "schemaVersion", Value: version},
		text16.Field{Key: "fromAgent", Value: text16.Ordered(text16.Field{Key: "sessionId", Value: id}, text16.Field{Key: "agentType", Value: agentType}, text16.Field{Key: "role", Value: agentRole})},
		text16.Field{Key: "intent", Value: normalized(field(input, "intent"), "")}, text16.Field{Key: "progress", Value: normalized(field(input, "progress"), "")},
		text16.Field{Key: "nextActions", Value: stringArray(field(input, "nextActions"))}, text16.Field{Key: "blockers", Value: stringArray(field(input, "blockers"))}, text16.Field{Key: "touchedFiles", Value: stringArray(field(input, "touchedFiles"))},
		text16.Field{Key: "workspaceChanges", Value: changes}, text16.Field{Key: "pendingWrites", Value: stringArray(field(input, "pendingWrites"))}, text16.Field{Key: "confidence", Value: confidence}, text16.Field{Key: "assumptions", Value: stringArray(field(input, "assumptions"))}, text16.Field{Key: "updatedAt", Value: normalized(field(input, "updatedAt"), now)})
	if lineage {
		out.Set("baseRevision", base)
		out.Set("contextRevision", revision)
		out.Set("packetRef", packet)
		out.Set("receiptRef", receipt)
		out.Set("verificationRefs", refs)
	}
	return out, nil
}

func Fields(value *text16.Object) contextdb.Record { return fields(value) }
