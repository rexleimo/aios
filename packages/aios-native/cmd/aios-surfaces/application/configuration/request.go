package configuration

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

// Explicit JSON null is a configured default, whereas a missing createWith is
// undefined. A pointer decoded by encoding/json alone collapses that distinction.
func (key *RootKey) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := text16.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if name := fields["path"]; name != nil {
		if err := text16.Unmarshal(name, &key.Path); err != nil {
			return err
		}
	}
	key.CreateWith = nil
	if value, present := fields["createWith"]; present {
		parsed, err := values.Parse(value)
		if err != nil {
			return err
		}
		key.CreateWith = parsed
	}
	return nil
}
func (edit *Edit) UnmarshalJSON(raw []byte) error {
	type ordinary Edit
	var result ordinary
	if err := text16.Unmarshal(raw, &result); err != nil {
		return err
	}
	*edit = Edit(result)
	var fields map[string]json.RawMessage
	if err := text16.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if value, present := fields["entry"]; present {
		parsed, err := values.Parse(value)
		if err != nil {
			return err
		}
		edit.Entry = parsed
	}
	return nil
}
func stringList(items []string) *values.Value {
	result := values.NewArray()
	for _, item := range items {
		result.Items = append(result.Items, values.NewString(item))
	}
	return result
}

// SourceValue retains the original planner's field presence and member order.
// The peer envelope adds a snapshot separately and never changes this projection.
func (plan EditPlan) SourceValue() *values.Value {
	result := values.NewObject(values.Field("status", values.NewString(plan.Status)))
	if plan.Status == "planned" || plan.Status == "unchanged" {
		result.Set("text", values.NewString(plan.Text))
		outcomes := values.NewArray()
		for _, outcome := range plan.Outcomes {
			row := values.NewObject(values.Field("action", values.NewString(outcome.Action)))
			if outcome.Action != "ensure-root-keys" {
				row.Set("serverName", values.NewString(outcome.ServerName))
			}
			row.Set("status", values.NewString(outcome.Status))
			if outcome.Action == "ensure-root-keys" {
				row.Set("filled", stringList(outcome.Filled))
			}
			outcomes.Items = append(outcomes.Items, row)
		}
		result.Set("outcomes", outcomes)
		result.Set("createdBucket", values.NewBool(plan.CreatedBucket))
		result.Set("createdRootKeys", stringList(plan.CreatedRootKeys))
		result.Set("changed", values.NewBool(plan.Changed))
		return result
	}
	result.Set("reason", values.NewString(plan.Reason))
	if plan.Reason == "landing-file-missing" {
		result.Set("filePath", values.NewString(plan.Original.Path))
	}
	if plan.UnknownFields != nil {
		result.Set("unknownFields", stringList(plan.UnknownFields))
	}
	if plan.MissingRootKeys != nil {
		result.Set("missingRootKeys", stringList(plan.MissingRootKeys))
	}
	if plan.Outcomes != nil {
		rows := values.NewArray()
		for _, outcome := range plan.Outcomes {
			row := values.NewObject(values.Field("action", values.NewString(outcome.Action)))
			if outcome.Action != "ensure-root-keys" {
				row.Set("serverName", values.NewString(outcome.ServerName))
			}
			row.Set("status", values.NewString(outcome.Status))
			if outcome.Action == "ensure-root-keys" {
				row.Set("filled", stringList(outcome.Filled))
			}
			rows.Items = append(rows.Items, row)
		}
		result.Set("outcomes", rows)
	}
	return result
}

type Landing struct {
	Shape
	ClientID           string   `json:"clientId"`
	Scope              string   `json:"scope"`
	File               string   `json:"file"`
	RequiredFields     []string `json:"requiredFields"`
	UnknownFieldPolicy string   `json:"unknownFieldPolicy"`
	UnverifiedFields   []string `json:"unverifiedFields"`
	Writable           bool     `json:"writable"`
	Registered         bool     `json:"registered"`
	Note               string   `json:"note"`
}
type Catalog interface {
	Resolve(string, string, *values.Value) (Landing, error)
}
type EntryVerdict struct {
	OK                           bool
	Reason                       string
	UnknownFields, MissingFields []string
	Writable                     bool
	UnknownFieldPolicy           string
}

func AssertEntryAllowed(landing Landing, entry *values.Value) EntryVerdict {
	keys := entry.Keys()
	unknown, missing := []string{}, []string{}
	for _, key := range keys {
		if !contains(landing.AllowedFields, key) {
			unknown = append(unknown, key)
		}
	}
	for _, key := range landing.RequiredFields {
		if !contains(keys, key) {
			missing = append(missing, key)
		}
	}
	reason := "ok"
	if !landing.Writable {
		reason = "landing-not-writable"
	} else if len(missing) > 0 {
		reason = "required-field-missing"
	} else if len(unknown) > 0 {
		reason = "unknown-field"
	}
	return EntryVerdict{OK: len(unknown) == 0 && len(missing) == 0 && landing.Writable, Reason: reason, UnknownFields: unknown, MissingFields: missing, Writable: landing.Writable, UnknownFieldPolicy: landing.UnknownFieldPolicy}
}
func decodeSnapshot(snapshot Snapshot) string {
	if !snapshot.Exists {
		return ""
	}
	return text16.DecodeUTF8(snapshot.Raw)
}
func RequireLanding(catalog Catalog, client, scope string) (Landing, error) {
	if catalog == nil {
		return Landing{}, fmt.Errorf("MCP landing catalog unavailable")
	}
	return catalog.Resolve(client, scope, nil)
}

func (s *Service) ReadServers(ctx context.Context, landing Landing, file string) (*values.Value, Snapshot, string, error) {
	if !landing.Writable {
		return nil, Snapshot{Path: file}, "rejected", fmt.Errorf("landing-not-writable")
	}
	original, err := s.Files.Snapshot(ctx, file)
	if err != nil {
		return nil, original, "error", err
	}
	family := s.family(landing.Format)
	if family == nil {
		return nil, original, "format-not-wired", fmt.Errorf("landing-format-not-wired:%s", landing.Format)
	}
	if !original.Exists {
		return values.NewObject(), original, "absent", nil
	}
	result, err := family.Read(decodeSnapshot(original), strings.Split(landing.EntryPath, "."))
	if err != nil {
		return nil, original, "error", err
	}
	return result.Entries, original, "ok", nil
}
func (s *Service) LandingDrift() *values.Value {
	if catalog, ok := s.Catalog.(interface{ Drift() *values.Value }); ok {
		return catalog.Drift()
	}
	return values.NewArray()
}

func (s *Service) Landings(targets *values.Value) []Landing {
	result := []Landing{}
	for _, client := range []string{"codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"} {
		for _, scope := range []string{"home", "project"} {
			if landing, err := s.Catalog.Resolve(client, scope, targets); err == nil {
				result = append(result, landing)
			}
		}
	}
	return result
}
