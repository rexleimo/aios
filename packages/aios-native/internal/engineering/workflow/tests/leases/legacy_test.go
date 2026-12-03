package leases_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	directorylink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
)

func TestLegacyLockWireAndSameProcessBusy(t *testing.T) {
	root := t.TempDir()
	release, err := lease.LegacyRex(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	raw, err := os.ReadFile(filepath.Join(root, ".rex-harness", ".state.lock"))
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := p.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Get("schemaVersion").Num != 1 || p.S(metadata.Get("kind")) != "aios.rex-state-lock.v1" || metadata.Get("pid").Num != float64(os.Getpid()) || p.Trim(metadata.Get("ownerToken")) == "" || p.Trim(metadata.Get("acquiredAt")) == "" {
		t.Fatalf("legacy lock metadata changed: %s", raw)
	}
	_, err = lease.LegacyRex(context.Background(), root)
	var busy *lease.BusyError
	if !errors.As(err, &busy) || busy.Code() != "AIOS_REX_STORE_BUSY" || busy.Error() != "rex activation store is busy" {
		t.Fatalf("legacy same-process busy changed: %v", err)
	}
}
func TestLegacyStalePrecedesCurrentPIDCheck(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, ".rex-harness", ".state.lock")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, p.Bytes(p.Object("ownerToken", "historical", "pid", os.Getpid()), 0), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	release, err := lease.LegacyRex(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err = release(); err != nil {
		t.Fatal(err)
	}
}
func TestLegacyInvalidDirectoryAndLinkRemainIntact(t *testing.T) {
	for _, kind := range []string{"directory", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, ".rex-harness", ".state.lock")
			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				t.Fatal(err)
			}
			if kind == "directory" {
				if err := os.Mkdir(target, 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				other := filepath.Join(root, "other")
				if runtime.GOOS == "windows" {
					if err := os.Mkdir(other, 0700); err != nil {
						t.Fatal(err)
					}
					if err := directorylink.Create(other, target); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.WriteFile(other, []byte("original"), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(other, target); err != nil {
						t.Fatal(err)
					}
				}
			}
			if _, err := lease.LegacyRex(context.Background(), root); err == nil {
				t.Fatal("invalid legacy lock was accepted")
			}
			if _, err := os.Lstat(target); err != nil {
				t.Fatal("invalid target was removed")
			}
		})
	}
}
