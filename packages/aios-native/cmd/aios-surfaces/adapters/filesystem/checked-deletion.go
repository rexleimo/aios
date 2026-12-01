package filesystem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
)

type DeleteResult struct {
	Deleted                                        bool
	BackupPath, CommittedFingerprint, RecoveryPath string
}

func (store ConfigurationStore) DeleteChecked(ctx context.Context, file string, committed []byte, fingerprint, backup string, check func(context.Context) (bool, error)) (result DeleteResult, err error) {
	result.CommittedFingerprint = fingerprint
	if err = c.CheckWriterContext(ctx); err != nil {
		return
	}
	sum := sha256.Sum256(committed)
	if hex.EncodeToString(sum[:]) != fingerprint {
		return result, c.Failure("INVALID_REQUEST", "committedFingerprint does not match committedBase64", 400)
	}
	matches := func() error {
		current, readErr := store.Snapshot(ctx, file)
		if readErr != nil {
			return readErr
		}
		if !current.Exists || !bytes.Equal(current.Raw, committed) {
			return c.Failure("CONFIG_CHANGED", "config-changed-after-commit", 409)
		}
		return nil
	}
	if err = matches(); err != nil {
		return
	}
	if backup == "" {
		backup = filepath.Join(filepath.Dir(file), ".aios-config-backups")
	}
	if err = os.MkdirAll(backup, 0755); err != nil {
		return
	}
	stamp := strings.NewReplacer(":", "-", ".", "-").Replace(time.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	result.BackupPath = filepath.Join(backup, filepath.Base(file)+"."+stamp+"."+uuid.NewString()+".bak")
	if _, err = writeExclusive(result.BackupPath, committed); err != nil {
		return
	}
	if check != nil {
		var matched bool
		matched, err = check(ctx)
		if err != nil {
			return
		}
		if !matched {
			return result, c.Failure("REGISTRY_STALE", "the registry changed since it was read; reload before saving", 409)
		}
	}
	if err = c.CheckWriterContext(ctx); err != nil {
		return
	}
	if err = matches(); err != nil {
		return
	}
	err = os.Remove(file)
	result.Deleted = err == nil
	return
}
