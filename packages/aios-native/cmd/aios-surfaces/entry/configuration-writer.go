package entry

import (
	"context"
	"encoding/base64"
	"path/filepath"
	"regexp"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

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
