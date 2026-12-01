package settings

import (
	"fmt"
	"sort"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

type ConfigError struct{ Message, Path string }

func (e *ConfigError) Error() string {
	if e.Path != "" {
		return e.Path + ": " + e.Message
	}
	return e.Message
}
func invalid(message, path string) error { return &ConfigError{message, path} }
func hostEditable(document j.Value, compare func(string, string) int) j.Value {
	rows := []j.Value{}
	for _, key := range document.Get("clients").Keys() {
		entry := document.Get("clients").Get(key)
		capabilities, limits := entry.Get("capabilities"), entry.Get("limits")
		if capabilities.Nullish() {
			capabilities = j.Arr()
		}
		if limits.Nullish() {
			limits = j.Arr()
		}
		rows = append(rows, j.Obj(j.Field("clientId", j.Str(key)), j.Field("targetLevel", entry.Get("targetLevel")), j.Field("capabilities", capabilities), j.Field("limits", limits)))
	}
	sort.SliceStable(rows, func(a, b int) bool { return compare(rows[a].Get("clientId").Text, rows[b].Get("clientId").Text) < 0 })
	return j.Arr(rows...)
}
func applyHost(document, edits j.Value) (j.Value, error) {
	byID := map[string]j.Value{}
	order := []string{}
	for _, edit := range edits.Items {
		key := edit.Get("clientId").JSString()
		if _, ok := byID[key]; !ok {
			order = append(order, key)
		}
		byID[key] = edit
	}
	clients := j.Obj()
	for _, id := range document.Get("clients").Keys() {
		entry := document.Get("clients").Get(id)
		if edit, ok := byID[id]; ok {
			delete(byID, id)
			for _, key := range []string{"capabilities", "limits"} {
				value := edit.Get(key)
				if value.Kind != j.Array && value.Kind != j.String {
					return j.Value{}, fmt.Errorf("edit.%s is not iterable", key)
				}
			}
			for _, key := range []string{"targetLevel", "capabilities", "limits"} {
				entry.Set(key, edit.Get(key))
			}
		}
		clients.Set(id, entry)
	}
	unknown := []string{}
	for _, id := range order {
		if _, ok := byID[id]; ok {
			unknown = append(unknown, id)
		}
	}
	if len(unknown) > 0 {
		return j.Value{}, invalid("unknown client(s): "+strings.Join(unknown, ", "), "clients")
	}
	document.Set("clients", clients)
	return document, nil
}
func validateHost(document j.Value, axes []string) error {
	if document.Kind != j.Object {
		return invalid("the document must be an object", "")
	}
	if document.Get("schemaVersion").Kind != j.Number {
		return invalid("schemaVersion must be a number", "schemaVersion")
	}
	clients := document.Get("clients")
	if clients.Kind != j.Object {
		return invalid("clients must be an object", "clients")
	}
	known := map[string]bool{}
	for _, axis := range axes {
		known[axis] = true
	}
	for _, id := range clients.Keys() {
		entry := clients.Get(id)
		at := "clients." + id
		if entry.Kind != j.Object {
			return invalid("must be an object", at)
		}
		level := entry.Get("targetLevel").Text
		if level != "L0" && level != "L1" && level != "L2" && level != "L3" {
			return invalid("targetLevel must be one of L0, L1, L2, L3", at+".targetLevel")
		}
		fields := entry.Get("capabilities")
		if fields.Kind != j.Array {
			return invalid("capabilities must be an array", at+".capabilities")
		}
		seen := map[string]bool{}
		duplicate := false
		for _, axis := range fields.Items {
			if axis.Kind != j.String || axis.Text == "" {
				return invalid("capability entries must be non-empty strings", at+".capabilities")
			}
			if len(known) > 0 && !known[axis.Text] {
				return invalid(fmt.Sprintf("unknown capability %q", axis.Text), at+".capabilities")
			}
			if seen[axis.Text] {
				duplicate = true
			}
			seen[axis.Text] = true
		}
		if duplicate {
			return invalid("duplicate capabilities", at+".capabilities")
		}
		if entry.Get("limits").Kind != j.Array {
			return invalid("limits must be an array", at+".limits")
		}
		for _, limit := range entry.Get("limits").Items {
			if limit.Kind != j.String {
				return invalid("limits entries must be strings", at+".limits")
			}
		}
	}
	return nil
}
func joinArray(value j.Value, separator string) string {
	parts := []string{}
	for _, item := range value.Items {
		parts = append(parts, item.JSString())
	}
	return strings.Join(parts, separator)
}
func hostDiff(before, after j.Value) j.Value {
	changes := []j.Value{}
	old := map[string]j.Value{}
	for _, row := range before.Items {
		old[row.Get("clientId").Text] = row
	}
	for _, row := range after.Items {
		id := row.Get("clientId").Text
		previous, ok := old[id]
		fields := []j.Value{}
		if !ok {
			fields = append(fields, j.Str("added"))
		} else {
			if row.Get("targetLevel").Text != previous.Get("targetLevel").Text {
				fields = append(fields, j.Str("targetLevel"))
			}
			if joinArray(row.Get("capabilities"), ",") != joinArray(previous.Get("capabilities"), ",") {
				fields = append(fields, j.Str("capabilities"))
			}
			if joinArray(row.Get("limits"), "\n") != joinArray(previous.Get("limits"), "\n") {
				fields = append(fields, j.Str("limits"))
			}
		}
		if len(fields) > 0 {
			changes = append(changes, j.Obj(j.Field("clientId", j.Str(id)), j.Field("fields", j.Arr(fields...))))
		}
	}
	return j.Arr(changes...)
}
