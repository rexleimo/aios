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
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	private "github.com/rexleimo/aios/packages/aios-native/internal/transport/filesystem"
)

type ConfigurationStore struct{ Clock configuration.Clock }

func (ConfigurationStore) Snapshot(ctx context.Context, file string) (configuration.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return configuration.Snapshot{}, err
	}
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return configuration.Snapshot{Path: file}, nil
	}
	if err != nil {
		return configuration.Snapshot{}, err
	}
	return configuration.Snapshot{Path: file, Exists: true, Raw: raw}, nil
}
func sourceBytes(raw []byte) []byte { return []byte(text16.UTF8(text16.DecodeUTF8(raw))) }
func safeSegment(value string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, value)
}
func writeExclusive(file string, raw []byte) (bool, error) {
	result, err := private.WriteExclusive(file, bytes.NewReader(raw))
	if err != nil {
		// The canonical owner may have retained an incomplete private file. An
		// error is not ownership proof and never authorizes pathname cleanup.
		return false, err
	}
	if result.SchemaVersion != 1 || !result.Private || result.Bytes != int64(len(raw)) {
		return false, fmt.Errorf("canonical private writer returned incomplete publication evidence")
	}
	return true, nil
}
func (store ConfigurationStore) Commit(ctx context.Context, request configuration.CommitRequest) (configuration.CommitResult, error) {
	result := configuration.CommitResult{}
	original := request.Original
	if err := configuration.CheckWriterContext(ctx); err != nil {
		return result, err
	}
	if original.Exists {
		directory := request.BackupDir
		if directory == "" {
			directory = filepath.Join(filepath.Dir(original.Path), ".aios-config-backups")
		}
		if err := os.MkdirAll(directory, 0755); err != nil {
			return result, err
		}
		now := time.Now()
		if store.Clock != nil {
			now = store.Clock.Now()
		}
		stamp := strings.NewReplacer(":", "-", ".", "-").Replace(now.UTC().Format("2006-01-02T15:04:05.000Z"))
		result.BackupPath = filepath.Join(directory, filepath.Base(original.Path)+"."+stamp+"."+uuid.NewString()+".bak")
		if _, err := writeExclusive(result.BackupPath, sourceBytes(original.Raw)); err != nil {
			return result, err
		}
	} else if err := os.MkdirAll(filepath.Dir(original.Path), 0755); err != nil {
		return result, err
	}
	temporary := filepath.Join(filepath.Dir(original.Path), fmt.Sprintf(".%s.%d.%s.tmp", safeSegment(filepath.Base(original.Path)), os.Getpid(), uuid.NewString()))
	created, renamed := false, false
	defer func() {
		if created && !renamed {
			_ = os.Remove(temporary)
		}
	}()
	var err error
	created, err = writeExclusive(temporary, request.Text)
	if err != nil {
		return result, err
	}
	current, err := store.Snapshot(ctx, original.Path)
	if err != nil {
		return result, err
	}
	expected := sourceBytes(original.Raw)
	if current.Exists != original.Exists || current.Exists && !bytes.Equal(current.Raw, expected) {
		return result, nil
	}
	if request.CheckRevision != nil {
		matched, err := request.CheckRevision(ctx)
		if err != nil {
			return result, err
		}
		if !matched {
			return result, nil
		}
	}
	if err := configuration.CheckWriterContext(ctx); err != nil {
		return result, err
	}
	if err := os.Rename(temporary, original.Path); err != nil {
		return result, err
	}
	renamed = true
	digest := sha256.Sum256(request.Text)
	result.Written = true
	result.CommittedFingerprint = hex.EncodeToString(digest[:])
	return result, nil
}
