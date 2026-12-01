package filesystem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	p "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections"
	"os"
	"path/filepath"
)

type ProjectionStore struct{ ConfigurationStore }

// replaceProjection reuses the sole configuration checked writer/deleter.
// The application's original snapshot is checked under that owner's protocol.
func (store ProjectionStore) replaceProjection(ctx context.Context, original c.Snapshot, next []byte, remove bool) (err error) {
	backup, err := os.MkdirTemp("", "aios-projection-write-")
	if err != nil {
		return err
	}
	// This directory is exclusively owned and outside the target tree. Keep it
	// on failure for recovery; successful checked operations leave no residue.
	defer func() {
		if err == nil {
			err = os.RemoveAll(backup)
		}
	}()
	if remove {
		if !original.Exists {
			return nil
		}
		digest := sha256.Sum256(original.Raw)
		result, err := store.DeleteChecked(ctx, original.Path, original.Raw, hex.EncodeToString(digest[:]), backup, nil)
		if err != nil {
			return fmt.Errorf("projection delete backup=%s recovery=%s: %w", result.BackupPath, result.RecoveryPath, err)
		}
		return nil
	}
	result, err := store.Commit(ctx, c.CommitRequest{Original: original, Text: next, BackupDir: backup})
	if err != nil {
		return fmt.Errorf("projection write backup=%s fingerprint=%s: %w", result.BackupPath, result.CommittedFingerprint, err)
	}
	if !result.Written {
		return fmt.Errorf("projection checked writer did not commit: %s", original.Path)
	}
	saved, err := store.Snapshot(ctx, original.Path)
	if err != nil {
		return fmt.Errorf("projection readback backup=%s: %w", result.BackupPath, err)
	}
	if !saved.Exists || !bytes.Equal(saved.Raw, next) {
		return fmt.Errorf("projection readback mismatch; recovery backup=%s", result.BackupPath)
	}
	return nil
}

type CodemapStore struct{ IntegrationStore }

func (CodemapStore) Exists(file string) bool { return Exists(file) }
func (CodemapStore) Read(ctx context.Context, file string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return os.ReadFile(file)
}
func (CodemapStore) ModifiedMillis(file string) (float64, bool) {
	info, err := os.Stat(file)
	if err != nil {
		return 0, false
	}
	return float64(info.ModTime().UnixNano()) / 1000000, true
}

func (store ProjectionStore) Write(ctx context.Context, file string, raw []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	original, err := store.writeSnapshot(ctx, file)
	if err != nil {
		return err
	}
	return store.replaceProjection(ctx, original, raw, false)
}
func (store ProjectionStore) Remove(ctx context.Context, file string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	original, err := store.writeSnapshot(ctx, file)
	if err != nil {
		return err
	}
	return store.replaceProjection(ctx, original, nil, true)
}

func (store ProjectionStore) writeSnapshot(ctx context.Context, file string) (c.Snapshot, error) {
	if original, ok := p.OriginalWriteSnapshot(ctx); ok {
		if filepath.Clean(original.Path) != filepath.Clean(file) {
			return c.Snapshot{}, fmt.Errorf("projection write snapshot path mismatch")
		}
		return original, nil
	}
	return store.Snapshot(ctx, file)
}
