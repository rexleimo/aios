package plugins

import (
	"fmt"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

// RegistryView validates duplicates before filtering disabled entries. Mutation
// intentionally uses RegistryRaw's more permissive legacy reader.
func RegistryView(doc *v.Value) (*v.Value, error) {
	if doc == nil || doc.Kind != v.Object {
		return nil, fmt.Errorf("plugins registry: root must be an object")
	}
	if version := doc.Get("schemaVersion"); version == nil || version.Kind != v.Number || version.Numeric != 1 {
		return nil, fmt.Errorf("plugins registry: unsupported schemaVersion %s", jsonString(doc.Get("schemaVersion")))
	}
	entries := doc.Get("plugins")
	if entries == nil || entries.Kind != v.Array {
		return nil, fmt.Errorf("plugins registry: plugins must be an array")
	}
	out := v.NewArray()
	seen := map[string]bool{}
	for _, entry := range entries.Items {
		if entry == nil || entry.Kind != v.Object {
			return nil, fmt.Errorf("plugins registry: each plugin must be an object")
		}
		id := truthyText(entry.Get("id"))
		if id == "" || seen[id] {
			return nil, fmt.Errorf("plugins registry: missing or duplicate plugin id %s", jsonString(v.NewString(id)))
		}
		seen[id] = true
		if disabled(entry) {
			continue
		}
		out.Items = append(out.Items, registryEntry(id, truthyText(entry.Get("manifest")), true))
	}
	return out, nil
}

func RegistryRaw(doc *v.Value) *v.Value {
	out := v.NewArray()
	entries := doc.Get("plugins")
	if entries == nil || entries.Kind != v.Array {
		return out
	}
	for _, entry := range entries.Items {
		out.Items = append(out.Items, registryEntry(truthyText(entry.Get("id")), truthyText(entry.Get("manifest")), !disabled(entry)))
	}
	return out
}

func ChangeRegistry(doc *v.Value, action, id, manifest string) (*v.Value, error) {
	id = truthyText(v.NewString(id))
	if id == "" {
		return nil, fmt.Errorf("plugin id is required")
	}
	current := RegistryRaw(doc)
	index := -1
	for i, entry := range current.Items {
		if entry.Get("id").Text == id {
			index = i
			break
		}
	}
	changed := true
	var selected *v.Value
	switch action {
	case "add":
		if index >= 0 {
			return nil, fmt.Errorf("plugin %s already installed", id)
		}
		current.Items = append(current.Items, registryEntry(id, truthyText(v.NewString(manifest)), true))
		selected = v.NewObject(v.Field("id", v.NewString(id)))
	case "remove", "enable", "disable":
		if index < 0 {
			return nil, fmt.Errorf("plugin %s not installed", id)
		}
		selected = current.Items[index]
		if action == "remove" {
			current.Items = append(current.Items[:index], current.Items[index+1:]...)
		} else {
			next := action == "enable"
			changed = selected.Get("enabled").Bool != next
			selected.Set("enabled", v.NewBool(next))
		}
	default:
		return nil, fmt.Errorf("unknown plugin action %s", jsonString(v.NewString(action)))
	}
	return v.NewObject(v.Field("plugins", current), v.Field("changed", v.NewBool(changed)), v.Field("plugin", selected)), nil
}

func disabled(entry *v.Value) bool {
	value := entry.Get("enabled")
	return value != nil && value.Kind == v.Boolean && !value.Bool
}
func registryEntry(id, manifest string, enabled bool) *v.Value {
	return v.NewObject(v.Field("id", v.NewString(id)), v.Field("manifest", v.NewString(manifest)), v.Field("enabled", v.NewBool(enabled)))
}
