package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	ids "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/assets/clients"
)

func trimSpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return (unicode.IsSpace(r) && r != '\u0085') || r == '\ufeff' })
}

type Client struct {
	ID, Instruction, ProjectSource, SkillRoot, AgentRoot, MetadataRoot, RuntimeID string
	Capabilities                                                                  []string
}
type Entry struct {
	Tier, MetadataRoot string
	Outputs            []string
}
type Manifest struct {
	Clients []Client
	Entries map[string]Entry
}

func String(object *v.Value, key string) string {
	if object == nil {
		return ""
	}
	value := object.Get(key)
	if value == nil {
		return ""
	}
	return value.CoerceString()
}
func VersionOne(object *v.Value) bool {
	if object == nil {
		return false
	}
	value := object.Get("schemaVersion")
	return value != nil && value.Kind == v.Number && value.Numeric == 1
}
func stringField(object *v.Value, key string) bool {
	if object == nil {
		return false
	}
	value := object.Get(key)
	return value != nil && value.Kind == v.String
}
func Strings(value *v.Value) ([]string, error) {
	if value == nil || value.Kind != v.Array {
		return nil, fmt.Errorf("expected array of strings")
	}
	out := []string{}
	for _, item := range value.Items {
		if item.Kind != v.String {
			return nil, fmt.Errorf("expected string item")
		}
		out = append(out, item.CoerceString())
	}
	return out, nil
}
func JSON(file string) (*v.Value, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return v.Parse(raw)
}
func Load(root string) (*Manifest, error) {
	declarations, err := Declaration(filepath.Join(root, "scripts/lib/foundation/clients/selection/core/definitions.mjs"), "CLIENT_DEFINITIONS")
	if err != nil {
		return nil, err
	}
	if declarations.Kind != v.Object {
		return nil, fmt.Errorf("client definitions must be an object")
	}
	known, err := ids.Definitions()
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{}
	for _, id := range known {
		allowed[id.ID] = true
	}
	out := &Manifest{Entries: map[string]Entry{}}
	for _, id := range declarations.Keys() {
		if !allowed[id] {
			return nil, fmt.Errorf("unsupported canonical client %s", id)
		}
		item := declarations.Get(id)
		caps, err := Strings(item.Get("capabilities"))
		if err != nil {
			return nil, fmt.Errorf("%s capabilities: %w", id, err)
		}
		out.Clients = append(out.Clients, Client{ID: id, Instruction: String(item, "instructionFileName"), ProjectSource: String(item, "nativeProjectSourceFile"), SkillRoot: String(item, "projectSkillRoot"), AgentRoot: String(item, "agentTargetRoot"), MetadataRoot: String(item, "nativeMetadataRoot"), RuntimeID: String(item, "runtimeClientId"), Capabilities: caps})
	}
	raw, err := JSON(filepath.Join(root, "config/native-sync-manifest.json"))
	if err != nil {
		return nil, err
	}
	if raw.Kind != v.Object || !VersionOne(raw) || !stringField(raw, "managedBy") || String(raw, "managedBy") != "aios" {
		return nil, fmt.Errorf("native manifest must be an object with schemaVersion1 managedBy aios")
	}
	markers := raw.Get("markers")
	if markers == nil || markers.Kind != v.Object || !stringField(markers, "markdownBegin") || !stringField(markers, "markdownEnd") || trimSpace(String(markers, "markdownBegin")) == "" || trimSpace(String(markers, "markdownEnd")) == "" {
		return nil, fmt.Errorf("native manifest markers must be non-empty")
	}
	entries := raw.Get("clients")
	if entries == nil || entries.Kind != v.Object {
		return nil, fmt.Errorf("native manifest clients must be an object")
	}
	for _, id := range entries.Keys() {
		if !allowed[id] {
			return nil, fmt.Errorf("native manifest unknown client entry: %s", id)
		}
		entry := entries.Get(id)
		tier, meta := String(entry, "tier"), String(entry, "metadataRoot")
		if entry.Kind != v.Object || !stringField(entry, "tier") || !stringField(entry, "metadataRoot") || (tier != "deep" && tier != "compatibility") || trimSpace(meta) == "" {
			return nil, fmt.Errorf("native manifest invalid entry: %s", id)
		}
		outputs := entry.Get("outputs")
		if outputs == nil || outputs.Kind != v.Array || len(outputs.Items) == 0 {
			return nil, fmt.Errorf("native manifest outputs missing for %s", id)
		}
		paths := []string{}
		for _, item := range outputs.Items {
			if item.Truthy() {
				if value := trimSpace(item.CoerceString()); value != "" {
					paths = append(paths, value)
				}
			}
		}
		out.Entries[id] = Entry{Tier: tier, MetadataRoot: meta, Outputs: paths}
	}
	return out, nil
}
func (c Client) Has(capability string) bool {
	for _, item := range c.Capabilities {
		if item == capability {
			return true
		}
	}
	return false
}
func (m *Manifest) Select(selection, capability string) ([]Client, error) {
	if selection == "" {
		selection = "all"
	}
	selection = strings.ToLower(trimSpace(selection))
	selected := []Client{}
	found := false
	for _, client := range m.Clients {
		if selection == "all" || selection == client.ID {
			found = true
			if client.Has(capability) {
				selected = append(selected, client)
			}
		}
	}
	if !found {
		return nil, fmt.Errorf("unsupported native client: %s", selection)
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("requested client lacks %s capability", capability)
	}
	return selected, nil
}
