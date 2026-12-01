// Package configuration is the single MCP document/checked-writer owner.
// Browser builds desired edits; it does not reimplement document grammars or
// commit policy. MCP ownership and integration ownership remain separate.
package configuration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats"
	jsondocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/json"
	tomldocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/toml"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type RootKey struct {
	Path       string        `json:"path"`
	CreateWith *values.Value `json:"createWith,omitempty"`
}
type Shape struct {
	Format           string    `json:"format"`
	EntryPath        string    `json:"entryPath"`
	AllowedFields    []string  `json:"allowedFields"`
	RequiresRootKeys []RootKey `json:"requiresRootKeys"`
	CreateIfMissing  *bool     `json:"createIfMissing,omitempty"`
}
type Edit struct {
	Action          string        `json:"action"`
	ServerName      string        `json:"serverName"`
	Entry           *values.Value `json:"entry"`
	Mode            string        `json:"mode"`
	DropEmptyBucket bool          `json:"dropEmptyBucket"`
	DropRootKeys    []string      `json:"dropRootKeys"`
	RootKeyValues   *values.Value `json:"rootKeyValues"`
	Keys            []RootKey     `json:"keys"`
}
type PlanRequest struct {
	ClientID string
	Scope    string
	FilePath string
	Edits    []Edit
	Shape    *Shape
	Targets  *values.Value
}
type EditOutcome struct {
	Action     string   `json:"action"`
	ServerName string   `json:"serverName,omitempty"`
	Status     string   `json:"status"`
	Filled     []string `json:"filled,omitempty"`
}
type EditPlan struct {
	Status          string        `json:"status"`
	Reason          string        `json:"reason,omitempty"`
	Text            string        `json:"text,omitempty"`
	Outcomes        []EditOutcome `json:"outcomes,omitempty"`
	Changed         bool          `json:"changed"`
	CreatedBucket   bool          `json:"createdBucket"`
	CreatedRootKeys []string      `json:"createdRootKeys"`
	UnknownFields   []string      `json:"unknownFields,omitempty"`
	MissingRootKeys []string      `json:"missingRootKeys,omitempty"`
	Original        Snapshot      `json:"-"`
	RemovalResidue  string        `json:"-"`
	DroppedRootKeys []string      `json:"-"`
}
type Snapshot struct {
	Path   string
	Exists bool
	Raw    []byte
}
type CommitRequest struct {
	Original      Snapshot
	Text          []byte
	BackupDir     string
	CheckRevision func(context.Context) (bool, error)
}
type CommitResult struct {
	Written              bool
	BackupPath           string
	CommittedFingerprint string
}
type FileStore interface {
	Snapshot(context.Context, string) (Snapshot, error)
	Commit(context.Context, CommitRequest) (CommitResult, error)
}
type Planner interface {
	PlanServerEdits(context.Context, PlanRequest) (EditPlan, error)
}
type DocumentWriter interface {
	WriteChecked(context.Context, CommitRequest) (CommitResult, error)
}
type Clock interface{ Now() time.Time }

type Service struct {
	Files   FileStore
	Catalog Catalog
	yaml    formats.Family
}

// New receives the actual YAML syntax owner, not a policy callback. Entry binds
// the authenticated profile's concrete document; missing YAML is unavailable.
func New(files FileStore, catalog Catalog, yaml formats.Family) *Service {
	return &Service{Files: files, Catalog: catalog, yaml: yaml}
}
func (s *Service) family(format string) formats.Family {
	switch format {
	case "json", "gemini-json", "zcode-json", "opencode-json":
		return jsondocument.Document{}
	case "toml":
		return tomldocument.Document{}
	case "yaml":
		return s.yaml
	default:
		return nil
	}
}
func rejected(reason string, outcomes []EditOutcome) EditPlan {
	return EditPlan{Status: "rejected", Reason: reason, Outcomes: outcomes}
}
func (s *Service) PlanServerEdits(ctx context.Context, request PlanRequest) (result EditPlan, err error) {
	shape := request.Shape
	if shape == nil {
		if request.ClientID == "" || request.Scope == "" {
			return rejected("landing-shape-missing", nil), nil
		}
		if s.Catalog == nil {
			return EditPlan{}, fmt.Errorf("configuration landing catalog unavailable")
		}
		landing, err := s.Catalog.Resolve(request.ClientID, request.Scope, request.Targets)
		if err != nil {
			return rejected("landing-unresolved: "+err.Error(), nil), nil
		}
		shape = &landing.Shape
	}
	family := s.family(shape.Format)
	if family == nil {
		return rejected("landing-format-not-wired:"+shape.Format, nil), nil
	}
	original, err := s.Files.Snapshot(ctx, request.FilePath)
	if err != nil {
		return EditPlan{}, err
	}
	// Rejected edits still carry the captured absent/existing byte identity. The
	// caller must not mistake a rejected existing document for a missing file.
	defer func() { result.Original = original }()
	if !original.Exists && shape.CreateIfMissing != nil && !*shape.CreateIfMissing {
		result := rejected("landing-file-missing", nil)
		result.Original = original
		return result, nil
	}
	text := decodeSnapshot(original)
	hasText := original.Exists
	outcomes := []EditOutcome{}
	createdBucket := false
	rootKeys := []string{}
	removalResidue := ""
	droppedRootKeys := []string{}
	entryPath := strings.Split(shape.EntryPath, ".")
	for _, edit := range request.Edits {
		if edit.Action == "ensure-root-keys" {
			keys := edit.Keys
			if keys == nil {
				keys = shape.RequiresRootKeys
			}
			if len(keys) == 0 {
				continue
			}
			rootEditor, ok := family.(formats.RootKeys)
			if !ok {
				return rejected("root-keys-unsupported-family:"+shape.Format, outcomes), nil
			}
			filled := []string{}
			for _, key := range keys {
				next, added, err := rootEditor.EnsureRootKey(text, key.Path, key.CreateWith)
				if err != nil {
					return EditPlan{}, err
				}
				text = next
				if added {
					filled = append(filled, key.Path)
				}
			}
			hasText = true
			rootKeys = append(rootKeys, filled...)
			status := "unchanged"
			if len(filled) > 0 {
				status = "inserted"
			}
			outcomes = append(outcomes, EditOutcome{Action: "ensure-root-keys", Status: status, Filled: filled})
			missing := []string{}
			for _, key := range keys {
				if !rootEditor.HasRootKey(text, key.Path) {
					missing = append(missing, key.Path)
				}
			}
			if len(missing) > 0 {
				result := rejected("root-keys-missing", outcomes)
				result.MissingRootKeys = missing
				return result, nil
			}
			continue
		}
		if edit.Action == "remove" {
			planned, status, reason, err := planRemove(family, shape.Format, text, entryPath, edit)
			if err != nil {
				return EditPlan{}, err
			}
			outcomes = append(outcomes, EditOutcome{Action: "remove", ServerName: edit.ServerName, Status: status})
			if status == "rejected" {
				return rejected(reason, outcomes), nil
			}
			if status == "removed" {
				text = planned.Text
				hasText = true
				removalResidue = planned.Residue
				droppedRootKeys = append(droppedRootKeys, planned.DroppedRootKeys...)
			}
			continue
		}
		if shape.AllowedFields != nil && edit.Entry != nil && (edit.Entry.Kind == values.Object || edit.Entry.Kind == values.Array) {
			unknown := []string{}
			for _, key := range edit.Entry.Keys() {
				if !contains(shape.AllowedFields, key) {
					unknown = append(unknown, key)
				}
			}
			if len(unknown) > 0 {
				result := rejected("unknown-field", outcomes)
				result.UnknownFields = unknown
				return result, nil
			}
		}
		mode := edit.Mode
		if mode == "" {
			mode = "upsert"
		}
		planned, status, reason := planUpsert(family, shape, text, hasText, entryPath, edit.ServerName, edit.Entry, mode)
		outcomes = append(outcomes, EditOutcome{Action: "upsert", ServerName: edit.ServerName, Status: status})
		if status == "rejected" || status == "conflict" {
			return rejected(reason, outcomes), nil
		}
		if status == "inserted" || status == "upserted" {
			text = planned.Text
			hasText = true
			createdBucket = createdBucket || planned.CreatedBucket
			rootKeys = append(rootKeys, planned.CreatedRootKeys...)
		}
	}
	changed := text != decodeSnapshot(original)
	status := "unchanged"
	if changed {
		status = "planned"
	}
	return EditPlan{Status: status, Text: text, Outcomes: outcomes, Changed: changed, CreatedBucket: createdBucket, CreatedRootKeys: rootKeys, Original: original, RemovalResidue: removalResidue, DroppedRootKeys: droppedRootKeys}, nil
}
func planUpsert(family formats.Family, shape *Shape, raw string, exists bool, path []string, name string, entry *values.Value, mode string) (formats.EditResult, string, string) {
	current := formats.ReadResult{Entries: values.NewObject()}
	var err error
	if exists {
		current, err = family.Read(raw, path)
		if err != nil {
			return formats.EditResult{}, "rejected", "landing-unparsable: " + err.Error()
		}
	}
	if previous := current.Entries.Get(name); previous != nil {
		if values.Equal(previous, entry) {
			return formats.EditResult{}, "unchanged", ""
		}
		if mode == "insert" {
			return formats.EditResult{}, "conflict", "entry-exists-differs"
		}
		result, err := family.Replace(raw, path, name, entry)
		if err != nil {
			return formats.EditResult{}, "rejected", "replace-failed: " + err.Error()
		}
		return result, "upserted", ""
	}
	result, err := family.Insert(raw, path, name, entry)
	if err != nil {
		return formats.EditResult{}, "rejected", "insert-failed: " + err.Error()
	}
	filled := []string{}
	if len(shape.RequiresRootKeys) > 0 {
		rootEditor, ok := family.(formats.RootKeys)
		if !ok {
			return formats.EditResult{}, "rejected", "root-keys-unsupported-family:" + shape.Format
		}
		for _, key := range shape.RequiresRootKeys {
			var added bool
			result.Text, added, err = rootEditor.EnsureRootKey(result.Text, key.Path, key.CreateWith)
			if err != nil {
				return formats.EditResult{}, "rejected", "insert-failed: " + err.Error()
			}
			if added {
				filled = append(filled, key.Path)
			}
		}
		for _, key := range shape.RequiresRootKeys {
			if !rootEditor.HasRootKey(result.Text, key.Path) {
				return formats.EditResult{}, "rejected", "root-keys-missing"
			}
		}
	}
	if err := family.Parseable(result.Text); err != nil {
		return formats.EditResult{}, "rejected", "post-write-invalid: " + err.Error()
	}
	verified, err := family.Read(result.Text, path)
	if err != nil {
		return formats.EditResult{}, "rejected", "post-write-invalid: " + err.Error()
	}
	if verified.Entries.Get(name) == nil {
		return formats.EditResult{}, "rejected", "post-write-verify-failed"
	}
	result.CreatedRootKeys = filled
	return result, "inserted", ""
}
func planRemove(family formats.Family, format, raw string, path []string, edit Edit) (formats.EditResult, string, string, error) {
	result, err := family.Remove(raw, path, edit.ServerName)
	if err != nil {
		return result, "rejected", "remove-failed: " + err.Error(), nil
	}
	if !result.Changed {
		return result, "not-found", result.Reason, nil
	}
	if result.Residue == "empty-bucket" && edit.DropEmptyBucket && len(path) > 0 {
		dropped, err := family.Remove(result.Text, path[:len(path)-1], path[len(path)-1])
		if err != nil {
			return result, "", "", err
		}
		if dropped.Changed {
			result.Text, result.Residue = dropped.Text, ""
		}
	}
	if len(edit.DropRootKeys) > 0 {
		rootEditor, ok := family.(formats.RootKeys)
		if !ok {
			return result, "rejected", "root-keys-unsupported-family:" + format, nil
		}
		result.Text, result.DroppedRootKeys, err = rootEditor.DropRootKeys(result.Text, edit.DropRootKeys, edit.RootKeyValues)
		if err != nil {
			return result, "", "", err
		}
	}
	if err := family.Parseable(result.Text); err != nil {
		return result, "rejected", "post-remove-invalid: " + err.Error(), nil
	}
	after, err := family.Read(result.Text, path)
	if err != nil {
		return result, "rejected", "post-remove-invalid: " + err.Error(), nil
	}
	if after.Entries.Get(edit.ServerName) != nil {
		return result, "rejected", "post-remove-still-present", nil
	}
	return result, "removed", "", nil
}
func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}
func (s *Service) WriteChecked(ctx context.Context, request CommitRequest) (CommitResult, error) {
	if s.Files == nil {
		return CommitResult{}, fmt.Errorf("configuration filesystem unavailable")
	}
	return s.Files.Commit(ctx, request)
}
