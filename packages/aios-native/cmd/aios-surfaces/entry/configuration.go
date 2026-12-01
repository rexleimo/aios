// Package entry composes concrete owners. Internal Browser packages receive a
// structural port and never import this outer command application.
package entry

import (
	"context"
	"encoding/base64"
	"fmt"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	yamldocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/yaml"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/assets"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func NewConfiguration() (*configuration.Service, error) {
	return NewConfigurationWithStore(filesystem.ConfigurationStore{})
}

// WithStore is a named IO seam: the concrete default is the same canonical
// checked writer used by main composition; an IO fixture cannot supply policy.
func NewConfigurationWithStore(files configuration.FileStore) (*configuration.Service, error) {
	if files == nil {
		return nil, fmt.Errorf("configuration filesystem unavailable")
	}
	catalog, err := configuration.NewCatalog(assets.Configuration)
	if err != nil {
		return nil, err
	}
	return configuration.New(files, catalog, yamldocument.Document{Profile: "yaml.lock.2.9.0"}), nil
}

type ConfigurationPort struct{ service *configuration.Service }

func NewConfigurationPort() (*ConfigurationPort, error) {
	owner, err := NewConfiguration()
	if err != nil {
		return nil, err
	}
	return &ConfigurationPort{service: owner}, nil
}
func NewConfigurationPortWithStore(files configuration.FileStore) (*ConfigurationPort, error) {
	owner, err := NewConfigurationWithStore(files)
	if err != nil {
		return nil, err
	}
	return &ConfigurationPort{service: owner}, nil
}

// The byte envelope is closed domain data, not executable code. A Browser-owned
// interface with these stdlib-only signatures can accept this port structurally.
func (port *ConfigurationPort) PlanServerEdits(ctx context.Context, raw []byte) ([]byte, error) {
	var request configuration.PlanRequest
	if err := text16.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	plan, err := port.service.PlanServerEdits(ctx, request)
	if err != nil {
		return nil, err
	}
	var original *values.Value = &values.Value{Kind: values.Null}
	if plan.Original.Exists {
		original = values.NewString(base64.StdEncoding.EncodeToString(plan.Original.Raw))
	}
	snapshot := values.NewObject(values.Field("filePath", values.NewString(plan.Original.Path)), values.Field("originalBase64", original))
	result := values.NewObject(values.Field("schema", values.NewString("aios.configuration.plan.v1")), values.Field("result", plan.SourceValue()), values.Field("snapshot", snapshot))
	return result.Encode("", false)
}
func (port *ConfigurationPort) WriteChecked(ctx context.Context, raw []byte) ([]byte, error) {
	return port.WriteCheckedWithRevision(ctx, raw, nil)
}
func (port *ConfigurationPort) WriteCheckedWithRevision(ctx context.Context, raw []byte, check func(context.Context) (bool, error)) ([]byte, error) {
	var request struct {
		FilePath       string  `json:"filePath"`
		OriginalBase64 *string `json:"originalBase64"`
		Text           string  `json:"text"`
		BackupDir      string  `json:"backupDir"`
	}
	if err := text16.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	original := configuration.Snapshot{Path: request.FilePath, Exists: request.OriginalBase64 != nil}
	if request.OriginalBase64 != nil {
		decoded, err := base64.StdEncoding.Strict().DecodeString(*request.OriginalBase64)
		if err != nil {
			return nil, err
		}
		original.Raw = decoded
	}
	result, commitError := port.service.WriteChecked(ctx, configuration.CommitRequest{Original: original, Text: []byte(text16.UTF8(request.Text)), BackupDir: request.BackupDir, CheckRevision: check})
	response := values.NewObject(values.Field("schema", values.NewString("aios.configuration.commit.v1")), values.Field("written", values.NewBool(result.Written)),
		values.Field("backupPath", values.NewString(result.BackupPath)), values.Field("committedFingerprint", values.NewString(result.CommittedFingerprint)))
	encoded, err := response.Encode("", false)
	if err != nil {
		return nil, err
	}
	return encoded, commitError
}
