package schema

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
)

type missing struct{}

func field(row contextdb.Record, key string) any {
	if value, exists := row[key]; exists {
		return value
	}
	return missing{}
}
func nullish(value any) bool {
	if value == nil {
		return true
	}
	_, ok := value.(missing)
	return ok
}
func truthy(value any) bool {
	if nullish(value) {
		return false
	}
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0 && !math.IsNaN(v)
	case int:
		return v != 0
	case int64:
		return v != 0
	}
	return true
}
func asString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case missing:
		return "undefined"
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		if math.IsNaN(v) {
			return "NaN"
		}
		if math.IsInf(v, 1) {
			return "Infinity"
		}
		if math.IsInf(v, -1) {
			return "-Infinity"
		}
		if v == 0 {
			return "0"
		}
		if math.Trunc(v) == v && math.Abs(v) < 1e15 {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			if !nullish(item) {
				parts[i] = asString(item)
			}
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(v, ",")
	case map[string]any:
		return "[object Object]"
	default:
		return fmt.Sprint(v)
	}
}
func asNumber(value any) float64 {
	if nullish(value) {
		if value == nil {
			return 0
		}
		return math.NaN()
	}
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return 0
		}
		n, err := strconv.ParseFloat(s, 64)
		if err != nil && !math.IsInf(n, 0) {
			return math.NaN()
		}
		return n
	}
	return math.NaN()
}
func normalized(value any, fallback string) string {
	if nullish(value) {
		return fallback
	}
	text := strings.TrimSpace(asString(value))
	if text == "" {
		return fallback
	}
	return text
}
func fields(raw any) contextdb.Record {
	if row, ok := raw.(map[string]any); ok {
		return row
	}
	if row, ok := raw.(contextdb.Record); ok {
		return row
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

func Continuity(input contextdb.Record, session, now string) (contextdb.Record, error) {
	session = normalized(session, "")
	if session == "" {
		return nil, fmt.Errorf("continuity summary requires sessionId")
	}
	return contextdb.Record{
		"schemaVersion": 1,
		"sessionId":     session,
		"intent":        normalized(field(input, "intent"), "continue current session"),
		"summary":       normalized(field(input, "summary"), "No checkpoint summary recorded yet."),
		"touchedFiles":  stringArray(field(input, "touchedFiles")),
		"nextActions":   stringArray(field(input, "nextActions")),
		"updatedAt":     normalized(field(input, "updatedAt"), now),
	}, nil
}

func Handoff(input contextdb.Record, session, now string) (contextdb.Record, error) {
	from := field(input, "fromSessionId")
	if !truthy(from) {
		from = session
	}
	agent, role := field(input, "agentType"), field(input, "role")
	nested := fields(field(input, "fromAgent"))
	if !truthy(agent) {
		agent = field(nested, "agentType")
	}
	if !truthy(role) {
		role = field(nested, "role")
	}
	id := normalized(from, "")
	agentType, agentRole := normalized(agent, ""), normalized(role, "")
	if id == "" && truthy(field(input, "fromAgent")) {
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
	lineage := asNumber(field(input, "schemaVersion")) >= 3 || base != "" || revision != "" || packet != "" || receipt != "" || len(refs) > 0
	version := 2
	if lineage {
		version = 3
	}
	changes := []any{}
	if rows, ok := field(input, "workspaceChanges").([]any); ok {
		for _, item := range rows {
			if item == nil {
				return nil, fmt.Errorf("workspaceChanges entry cannot be null")
			}
			row := fields(item)
			changes = append(changes, contextdb.Record{
				"file":      normalized(field(row, "file"), ""),
				"operation": normalized(field(row, "operation"), ""),
				"summary":   normalized(field(row, "summary"), ""),
			})
		}
	}
	out := contextdb.Record{
		"schemaVersion": version,
		"fromAgent": contextdb.Record{
			"sessionId": id,
			"agentType": agentType,
			"role":      agentRole,
		},
		"intent":           normalized(field(input, "intent"), ""),
		"progress":         normalized(field(input, "progress"), ""),
		"nextActions":      stringArray(field(input, "nextActions")),
		"blockers":         stringArray(field(input, "blockers")),
		"touchedFiles":     stringArray(field(input, "touchedFiles")),
		"workspaceChanges": changes,
		"pendingWrites":    stringArray(field(input, "pendingWrites")),
		"confidence":       confidence,
		"assumptions":      stringArray(field(input, "assumptions")),
		"updatedAt":        normalized(field(input, "updatedAt"), now),
	}
	if lineage {
		out["baseRevision"] = base
		out["contextRevision"] = revision
		out["packetRef"] = packet
		out["receiptRef"] = receipt
		out["verificationRefs"] = refs
	}
	return out, nil
}

func Fields(value contextdb.Record) contextdb.Record { return fields(value) }
