package repair_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
)

func deny(t *testing.T, root string, c scenario) func() {
	t.Helper()
	// Resolve the Windows command explicitly: a Git-for-Windows `whoami` earlier
	// on PATH rejects the /user and /fo flags this check needs.
	whoami := filepath.Join(os.Getenv("SystemRoot"), "System32", "whoami.exe")
	raw, err := exec.Command(whoami, "/user", "/fo", "csv", "/nh").Output()
	if err != nil {
		t.Fatal("INFRA: owned Temp SID: ", err)
	}
	sid := regexp.MustCompile(`S-1-[0-9-]+`).FindString(string(raw))
	if sid == "" {
		t.Fatal("INFRA: SID missing")
	}
	relative := ".aios/memo/.locks"
	if c.Kind == "permission-legacy" {
		relative = c.Root
	}
	dir := filepath.Join(root, relative)
	right := "RD"
	if c.Permission == "create" {
		right = "WD"
	}
	if out, err := exec.Command("icacls", dir, "/deny", "*"+sid+":("+right+")").CombinedOutput(); err != nil {
		t.Fatalf("INFRA: owned Temp ACL deny: %v %s", err, out)
	}
	restored := false
	restore := func() {
		if !restored {
			if out, err := exec.Command("icacls", dir, "/remove:d", "*"+sid).CombinedOutput(); err != nil {
				t.Errorf("INFRA: owned Temp ACL restore: %v %s", err, out)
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
