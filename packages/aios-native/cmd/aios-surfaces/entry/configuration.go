// Package entry composes concrete owners. Internal Browser packages receive a
// structural port and never import this outer command application.
package entry

import (
	"context"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	yamldocument "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/formats/yaml"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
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

func (port *ConfigurationPort) ResolveTargets(ctx context.Context, raw []byte) ([]byte, error) {
	result := v.NewObject(v.Field("targets", v.NewArray()), v.Field("skipped", v.NewArray()))
	request, err := c.ClosedRequest(raw, "targets", "rootDir", "projectRoot", "homeDir", "env", "clientHomeOverrides")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	root, err := c.AbsoluteField(request, "rootDir")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	project, err := c.AbsoluteField(request, "projectRoot")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	home, err := c.AbsoluteField(request, "homeDir")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	env, err := c.StringMap(request, "env")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	overrides, err := c.StringMap(request, "clientHomeOverrides")
	if err != nil {
		return c.ByteResponse("targets", result, err)
	}
	if err = ctx.Err(); err != nil {
		return c.ByteResponse("targets", result, err)
	}
	homes := ClientHomes(Invocation{HomeDir: home, Env: env})
	for client, value := range overrides {
		value = strings.TrimSpace(value)
		if value == "~" {
			value = home
		} else if strings.HasPrefix(value, "~/") || strings.HasPrefix(value, "~\\") {
			value = filepath.Join(home, value[2:])
		} else if value != "" && !filepath.IsAbs(value) {
			value = filepath.Join(project, value)
		}
		homes[client] = value
	}
	catalog := port.service.Catalog.(*c.DeclaredCatalog)
	targets, skipped, err := catalog.BrowserTargets(root, project, homes, filesystem.Exists)
	if err == nil {
		result.Set("targets", targets)
		result.Set("skipped", skipped)
	}
	return c.ByteResponse("targets", result, err)
}
func (port *ConfigurationPort) IsVolatileRoot(ctx context.Context, raw []byte) ([]byte, error) {
	result := v.NewObject(v.Field("volatile", v.NewBool(false)), v.Field("reason", v.NewString("")))
	request, err := c.ClosedRequest(raw, "volatility", "path", "rootDir", "tmpDir", "env")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	candidate, err := c.AbsoluteField(request, "path")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	if _, err = c.AbsoluteField(request, "rootDir"); err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	tmp, err := c.AbsoluteField(request, "tmpDir")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	env, err := c.StringMap(request, "env")
	if err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	if err = ctx.Err(); err != nil {
		return c.ByteResponse("volatility", result, err)
	}
	volatile := filesystem.IsVolatileRoot(candidate, tmp, env)
	reason := "persistent-root"
	if volatile {
		reason = "volatile-root"
	}
	result.Set("volatile", v.NewBool(volatile))
	result.Set("reason", v.NewString(reason))
	return c.ByteResponse("volatility", result, nil)
}
func (port *ConfigurationPort) NormalizeMCPEntry(ctx context.Context, raw []byte) ([]byte, error) {
	result := v.NewObject()
	request, err := c.ClosedRequest(raw, "normalize", "clientId", "entry")
	if err != nil {
		return c.ByteResponse("normalize", result, err)
	}
	client := request.Get("clientId")
	if client.Kind != v.String {
		return c.ByteResponse("normalize", result, c.Failure("INVALID_REQUEST", "clientId must be a canonical string", 400))
	}
	if err = ctx.Err(); err == nil {
		var entry *v.Value
		entry, err = c.NormalizeBrowserEntry(client.Text, request.Get("entry"))
		if err == nil {
			result.Set("entry", entry)
		}
	}
	return c.ByteResponse("normalize", result, err)
}

func (port *ConfigurationPort) WithRegistryWriter(ctx context.Context, raw []byte, callback func(context.Context) error) ([]byte, error) {
	result := v.NewObject(v.Field("acquired", v.NewBool(false)), v.Field("released", v.NewBool(false)), v.Field("callbackCompleted", v.NewBool(false)), v.Field("nested", v.NewBool(false)), v.Field("lockPath", v.NewString("")), v.Field("revision", v.NewString("")))
	request, err := c.ClosedRequest(raw, "registry-writer", "rootDir", "registryPath", "expectedRevision")
	if err != nil {
		return c.ByteResponse("registry-writer", result, err)
	}
	root, err := c.AbsoluteField(request, "rootDir")
	if err != nil {
		return c.ByteResponse("registry-writer", result, err)
	}
	file, err := c.AbsoluteField(request, "registryPath")
	if err != nil {
		return c.ByteResponse("registry-writer", result, err)
	}
	expectedValue := request.Get("expectedRevision")
	var expected *string
	if expectedValue.Kind == v.String {
		expected = &expectedValue.Text
	} else if expectedValue.Kind != v.Null {
		return c.ByteResponse("registry-writer", result, c.Failure("INVALID_REQUEST", "expectedRevision must be an explicit string or null", 400))
	}
	actual, err := filesystem.WithRegistryWriter(ctx, root, file, expected, callback)
	result.Set("acquired", v.NewBool(actual.Acquired))
	result.Set("released", v.NewBool(actual.Released))
	result.Set("callbackCompleted", v.NewBool(actual.CallbackCompleted))
	result.Set("nested", v.NewBool(actual.Nested))
	result.Set("lockPath", v.NewString(actual.LockPath))
	result.Set("revision", v.NewString(actual.Revision))
	return c.ByteResponse("registry-writer", result, err)
}
func (port *ConfigurationPort) DeleteChecked(ctx context.Context, raw []byte, check func(context.Context) (bool, error)) ([]byte, error) {
	result := v.NewObject(v.Field("deleted", v.NewBool(false)), v.Field("backupPath", v.NewString("")), v.Field("committedFingerprint", v.NewString("")), v.Field("recoveryPath", v.NewString("")))
	request, err := c.ClosedRequest(raw, "delete", "filePath", "committedBase64", "committedFingerprint", "backupDir")
	if err != nil {
		return c.ByteResponse("delete", result, err)
	}
	file, err := c.AbsoluteField(request, "filePath")
	if err != nil {
		return c.ByteResponse("delete", result, err)
	}
	encoded, fingerprint := request.Get("committedBase64"), request.Get("committedFingerprint")
	if encoded.Kind != v.String || fingerprint.Kind != v.String || !regexp.MustCompile(`^[a-f0-9]{64}$`).MatchString(fingerprint.Text) {
		return c.ByteResponse("delete", result, c.Failure("INVALID_REQUEST", "committedBase64 and lowercase SHA256 fingerprint are required", 400))
	}
	committed, err := base64.StdEncoding.Strict().DecodeString(encoded.Text)
	if err != nil || base64.StdEncoding.EncodeToString(committed) != encoded.Text {
		return c.ByteResponse("delete", result, c.Failure("INVALID_REQUEST", "committedBase64 must be canonical base64", 400))
	}
	backup := ""
	if value := request.Get("backupDir"); value.Kind == v.String && filepath.IsAbs(value.Text) {
		backup = value.Text
	} else if value.Kind != v.Null {
		return c.ByteResponse("delete", result, c.Failure("INVALID_REQUEST", "backupDir must be an absolute string or null", 400))
	}
	store, ok := port.service.Files.(interface {
		DeleteChecked(context.Context, string, []byte, string, string, func(context.Context) (bool, error)) (filesystem.DeleteResult, error)
	})
	if !ok {
		return c.ByteResponse("delete", result, c.Failure("CONFIGURATION_UNAVAILABLE", "checked deletion is unavailable from the configured filesystem", 503))
	}
	actual, err := store.DeleteChecked(ctx, file, committed, fingerprint.Text, backup, check)
	result.Set("deleted", v.NewBool(actual.Deleted))
	result.Set("backupPath", v.NewString(actual.BackupPath))
	result.Set("committedFingerprint", v.NewString(actual.CommittedFingerprint))
	result.Set("recoveryPath", v.NewString(actual.RecoveryPath))
	return c.ByteResponse("delete", result, err)
}
