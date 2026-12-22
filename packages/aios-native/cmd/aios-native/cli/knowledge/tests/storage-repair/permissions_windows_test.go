package repair_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// disableBackupBypass turns off backup/restore privileges for this process
// while a denial fixture is active. Elevated sessions (for example CI shells)
// often enable them, which lets directory opens bypass ACL checks.
func disableBackupBypass(t *testing.T) func() {
	t.Helper()
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		t.Fatal("INFRA: open process token: ", err)
	}
	var size uint32
	_ = windows.GetTokenInformation(token, windows.TokenPrivileges, nil, 0, &size)
	if size == 0 {
		token.Close()
		t.Fatal("INFRA: query token privileges: empty buffer")
	}
	buf := make([]byte, size)
	if err := windows.GetTokenInformation(token, windows.TokenPrivileges, &buf[0], size, &size); err != nil {
		token.Close()
		t.Fatal("INFRA: query token privileges: ", err)
	}
	current := (*windows.Tokenprivileges)(unsafe.Pointer(&buf[0]))
	var disabled []windows.LUID
	for _, name := range []string{"SeBackupPrivilege", "SeRestorePrivilege"} {
		var luid windows.LUID
		if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &luid); err != nil {
			token.Close()
			t.Fatal("INFRA: lookup privilege ", name, ": ", err)
		}
		for _, privilege := range current.AllPrivileges() {
			if privilege.Luid != luid || privilege.Attributes&windows.SE_PRIVILEGE_ENABLED == 0 {
				continue
			}
			state := windows.Tokenprivileges{PrivilegeCount: 1}
			state.Privileges[0] = windows.LUIDAndAttributes{Luid: luid}
			if err := windows.AdjustTokenPrivileges(token, false, &state, 0, nil, nil); err != nil {
				token.Close()
				t.Fatal("INFRA: disable privilege ", name, ": ", err)
			}
			disabled = append(disabled, luid)
		}
	}
	if len(disabled) == 0 {
		token.Close()
		return func() {}
	}
	return func() {
		for _, luid := range disabled {
			state := windows.Tokenprivileges{PrivilegeCount: 1}
			state.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
			if err := windows.AdjustTokenPrivileges(token, false, &state, 0, nil, nil); err != nil {
				t.Errorf("INFRA: restore token privilege: %v", err)
			}
		}
		token.Close()
	}
}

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
	resume := disableBackupBypass(t)
	restored := false
	restore := func() {
		if !restored {
			if out, err := exec.Command("icacls", dir, "/remove:d", "*"+sid).CombinedOutput(); err != nil {
				t.Errorf("INFRA: owned Temp ACL restore: %v %s", err, out)
			}
			resume()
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
