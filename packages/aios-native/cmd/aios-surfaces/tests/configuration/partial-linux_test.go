//go:build linux

package configuration_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
)

func TestRealPartialWriteRetainsRecovery(t *testing.T) {
	mount := os.Getenv("AIOS_CONFIG_PARTIAL_ROOT")
	if mount == "" {
		t.Fatal("fixture requires separately bounded 128 KiB tmpfs")
	}
	root, err := os.MkdirTemp(mount, "configuration-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	file := filepath.Join(root, "config")
	original := []byte("original configuration\n")
	putBytes(t, file, original)
	foreign := filepath.Join(root, "foreign.keep")
	putBytes(t, foreign, []byte("foreign recovery data"))
	store := filesystem.ConfigurationStore{}
	snapshot, err := store.Snapshot(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.Commit(context.Background(), configuration.CommitRequest{Original: snapshot, Text: bytes.Repeat([]byte("payload\n"), 128*1024)})
	if !errors.Is(err, syscall.ENOSPC) || result.Written {
		t.Fatalf("expected actual partial disk-full failure: %+v %v", result, err)
	}
	if !bytes.Equal(readBytes(t, file), original) || !bytes.Equal(readBytes(t, result.BackupPath), original) || string(readBytes(t, foreign)) != "foreign recovery data" {
		t.Fatal("partial write lost original, backup, or foreign data")
	}
	noTemps(t, root)
	t.Log("actual bounded tmpfs write returned ENOSPC; original, source backup, and foreign recovery data retained; owned partial temp removed")
}
