//go:build !windows

package repair_test

import (
	"os"
	"path/filepath"
	"testing"
)

func deny(t *testing.T, root string, c scenario) func() {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("INFRA: permission fixtures require unprivileged UID")
	}
	relative := ".aios/memo/.locks"
	if c.Kind == "permission-legacy" {
		relative = c.Root
	}
	dir := filepath.Join(root, relative)
	mode := os.FileMode(0000)
	if c.Permission == "create" {
		mode = 0500
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal("INFRA: deny: ", err)
	}
	restored := false
	restore := func() {
		if !restored {
			if err := os.Chmod(dir, 0755); err != nil {
				t.Error("INFRA: restore: ", err)
			}
			restored = true
		}
	}
	t.Cleanup(restore)
	if c.Permission == "read" {
		if _, err := os.ReadDir(dir); !os.IsPermission(err) {
			restore()
			t.Fatalf("INFRA: real read denial not established: %v", err)
		}
	} else {
		file, err := os.OpenFile(filepath.Join(dir, "denial-probe"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			file.Close()
			os.Remove(file.Name())
			restore()
			t.Fatal("INFRA: real create denial not established")
		}
		if !os.IsPermission(err) {
			restore()
			t.Fatalf("INFRA: unexpected create denial: %v", err)
		}
	}
	return restore
}
