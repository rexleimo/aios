package settings

import (
	"fmt"
	"maps"
	"math"
	"sort"
	"strconv"
	"strings"
)

type ConfigError struct{ Message, Path string }

func (e *ConfigError) Error() string {
	if e.Path != "" {
		return e.Path + ": " + e.Message
	}
	return e.Message
}

func invalid(message, path string) error { return &ConfigError{message, path} }

func stringifyScalar(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		if math.Trunc(v) == v && math.Abs(v) < 1e15 {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'g', -1, 64)
	default:
		return fmt.Sprint(v)
	}
}

func hostEditable(document map[string]any, compare func(string, string) int) []map[string]any {
	rows := []map[string]any{}
	clients, _ := document["clients"].(map[string]any)
	for key, rawEntry := range clients {
		entry, _ := rawEntry.(map[string]any)
		capabilities := entry["capabilities"]
		if capabilities == nil {
			capabilities = []any{}
		}
		limits := entry["limits"]
		if limits == nil {
			limits = []any{}
		}
		row := map[string]any{
			"clientId":     key,
			"capabilities": capabilities,
			"limits":       limits,
		}
		if targetLevel, exists := entry["targetLevel"]; exists {
			row["targetLevel"] = targetLevel
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(a, b int) bool {
		return compare(rows[a]["clientId"].(string), rows[b]["clientId"].(string)) < 0
	})
	return rows
}

func applyHost(document map[string]any, edits []any) (map[string]any, error) {
	if document == nil {
		return nil, invalid("the document must be an object", "")
	}
	byID := map[string]map[string]any{}
	order := []string{}
	for _, rawEdit := range edits {
		edit, _ := rawEdit.(map[string]any)
		key := stringifyScalar(edit["clientId"])
		if _, ok := byID[key]; !ok {
			order = append(order, key)
		}
		byID[key] = edit
	}
	origClients, _ := document["clients"].(map[string]any)
	clients := make(map[string]any, len(origClients))
	for id, rawEntry := range origClients {
		if edit, ok := byID[id]; ok {
			delete(byID, id)
			for _, key := range []string{"capabilities", "limits"} {
				value := edit[key]
				_, isArr := value.([]any)
				_, isStr := value.(string)
				if !isArr && !isStr {
					return nil, fmt.Errorf("edit.%s is not iterable", key)
				}
			}
			cloned := map[string]any{}
			if origEntry, ok := rawEntry.(map[string]any); ok && origEntry != nil {
				cloned = maps.Clone(origEntry)
			}
			for _, key := range []string{"targetLevel", "capabilities", "limits"} {
				if value, exists := edit[key]; exists {
					cloned[key] = value
				} else {
					delete(cloned, key)
				}
			}
			clients[id] = cloned
		} else {
			clients[id] = rawEntry
		}
	}
	unknown := []string{}
	for _, id := range order {
		if _, ok := byID[id]; ok {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > 0 {
		return nil, invalid("unknown client(s): "+strings.Join(unknown, ", "), "clients")
	}
	next := maps.Clone(document)
	next["clients"] = clients
	return next, nil
}

func validateHost(document map[string]any, axes []string) error {
	if document == nil {
		return invalid("the document must be an object", "")
	}
	if _, ok := document["schemaVersion"].(float64); !ok {
		return invalid("schemaVersion must be a number", "schemaVersion")
	}
	clients, ok := document["clients"].(map[string]any)
	if !ok || clients == nil {
		return invalid("clients must be an object", "clients")
	}
	known := map[string]bool{}
	for _, axis := range axes {
		known[axis] = true
	}
	ids := make([]string, 0, len(clients))
	for id := range clients {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		entry, ok := clients[id].(map[string]any)
		at := "clients." + id
		if !ok || entry == nil {
			return invalid("must be an object", at)
		}
		level, _ := entry["targetLevel"].(string)
		if level != "L0" && level != "L1" && level != "L2" && level != "L3" {
			return invalid("targetLevel must be one of L0, L1, L2, L3", at+".targetLevel")
		}
		fields, ok := entry["capabilities"].([]any)
		if !ok {
			return invalid("capabilities must be an array", at+".capabilities")
		}
		seen := map[string]bool{}
		duplicate := false
		for _, rawAxis := range fields {
			axis, ok := rawAxis.(string)
			if !ok || axis == "" {
				return invalid("capability entries must be non-empty strings", at+".capabilities")
			}
			if len(known) > 0 && !known[axis] {
				return invalid(fmt.Sprintf("unknown capability %q", axis), at+".capabilities")
			}
			if seen[axis] {
				duplicate = true
			}
			seen[axis] = true
		}
		if duplicate {
			return invalid("duplicate capabilities", at+".capabilities")
		}
		limits, ok := entry["limits"].([]any)
		if !ok {
			return invalid("limits must be an array", at+".limits")
		}
		for _, rawLimit := range limits {
			if _, ok := rawLimit.(string); !ok {
				return invalid("limits entries must be strings", at+".limits")
			}
		}
	}
	return nil
}

func joinArray(value any, separator string) string {
	items, _ := value.([]any)
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, stringifyScalar(item))
	}
	return strings.Join(parts, separator)
}

func hostDiff(before, after []map[string]any) []map[string]any {
	changes := []map[string]any{}
	old := map[string]map[string]any{}
	for _, row := range before {
		old[stringifyScalar(row["clientId"])] = row
	}
	for _, row := range after {
		id := stringifyScalar(row["clientId"])
		previous, ok := old[id]
		fields := []string{}
		if !ok {
			fields = append(fields, "added")
		} else {
			if stringifyScalar(row["targetLevel"]) != stringifyScalar(previous["targetLevel"]) {
				fields = append(fields, "targetLevel")
			}
			if joinArray(row["capabilities"], ",") != joinArray(previous["capabilities"], ",") {
				fields = append(fields, "capabilities")
			}
			if joinArray(row["limits"], "\n") != joinArray(previous["limits"], "\n") {
				fields = append(fields, "limits")
			}
		}
		if len(fields) > 0 {
			changes = append(changes, map[string]any{"clientId": id, "fields": fields})
		}
	}
	return changes
}
