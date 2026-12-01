package filesystem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
)

// TransactionStore owns cooperative file locks and checked ledger/recovery IO.
// Lock release uses only the paths created by this invocation; no PID/age reclaim.
type TransactionStore struct {
	ConfigurationStore
	TempRoot string
}

func (store TransactionStore) Acquire(ctx context.Context, files []string) (func() error, error) {
	directory := store.TempRoot
	if directory == "" {
		directory = os.TempDir()
	}
	locks := []string{}
	release := func() error {
		var failures []error
		for i := len(locks) - 1; i >= 0; i-- {
			failures = append(failures, os.Remove(locks[i]))
		}
		locks = nil
		return errors.Join(failures...)
	}
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for _, file := range files {
		sum := sha256.Sum256([]byte(file))
		lock := filepath.Join(directory, "aios-mcp-"+hex.EncodeToString(sum[:])+".lock")
		for {
			handle, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err == nil {
				if err = handle.Close(); err != nil {
					_ = release()
					return nil, err
				}
				locks = append(locks, lock)
				break
			}
			if !errors.Is(err, os.ErrExist) {
				_ = release()
				return nil, err
			}
			timer := time.NewTimer(25 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				_ = release()
				return nil, ctx.Err()
			case <-deadline.C:
				timer.Stop()
				_ = release()
				return nil, fmt.Errorf("transaction-busy")
			case <-timer.C:
			}
		}
	}
	return release, nil
}
func (store TransactionStore) SaveLedger(ctx context.Context, original c.Snapshot, raw []byte) (bool, error) {
	return store.replace(ctx, original, c.Snapshot{Path: original.Path, Exists: true, Raw: raw})
}
func (store TransactionStore) RestoreChecked(ctx context.Context, current, original c.Snapshot) (bool, error) {
	return store.replace(ctx, current, original)
}
func (store TransactionStore) replace(ctx context.Context, expected, next c.Snapshot) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	current, err := store.Snapshot(ctx, expected.Path)
	if err != nil {
		return false, err
	}
	if current.Exists != expected.Exists || current.Exists && !bytes.Equal(current.Raw, expected.Raw) {
		return false, nil
	}
	if !next.Exists {
		if !current.Exists {
			return true, nil
		}
		return true, os.Remove(expected.Path)
	}
	if err := os.MkdirAll(filepath.Dir(expected.Path), 0755); err != nil {
		return false, err
	}
	temporary := filepath.Join(filepath.Dir(expected.Path), "."+filepath.Base(expected.Path)+"."+uuid.NewString()+".tmp")
	created, err := writeExclusive(temporary, next.Raw)
	if created {
		defer os.Remove(temporary)
	}
	if err != nil {
		return false, err
	}
	current, err = store.Snapshot(ctx, expected.Path)
	if err != nil {
		return false, err
	}
	if current.Exists != expected.Exists || current.Exists && !bytes.Equal(current.Raw, expected.Raw) {
		return false, nil
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := os.Rename(temporary, expected.Path); err != nil {
		return false, err
	}
	return true, nil
}
