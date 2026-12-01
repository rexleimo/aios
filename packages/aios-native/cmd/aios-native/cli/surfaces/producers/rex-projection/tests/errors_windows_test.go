package rexprojection_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	r "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/rex-projection"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	"golang.org/x/sys/windows"
)

func denyDirectoryCreation(t *testing.T, dir string) func() {
	t.Helper()
	original, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	old, _, err := original.DACL()
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := original.Control()
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:(D;;0x00000004;;;" + user.User.Sid.String() + ")(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		t.Fatal(err)
	}
	deny, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, deny, nil); err != nil {
		t.Fatal(err)
	}
	restored := false
	restore := func() {
		if restored {
			return
		}
		flags := windows.SECURITY_INFORMATION(windows.DACL_SECURITY_INFORMATION | windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
		if control&windows.SE_DACL_PROTECTED != 0 {
			flags = windows.DACL_SECURITY_INFORMATION | windows.PROTECTED_DACL_SECURITY_INFORMATION
		}
		if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, flags, nil, nil, old, nil); err != nil {
			t.Error("restore owned Temp DACL", err)
		}
		restored = true
	}
	t.Cleanup(restore)
	if err = os.Mkdir(filepath.Join(dir, "denial-probe"), 0700); !os.IsPermission(err) {
		if err == nil {
			os.Remove(filepath.Join(dir, "denial-probe"))
		}
		t.Fatal("actual directory-creation denial not established", err)
	}
	return restore
}
func TestTransportZeroWithCanonicalErrorsRemainsIncomplete(t *testing.T) {
	service, roots := fixture(t)
	target := filepath.Join(service.Workspace, roots["codex"])
	put(t, filepath.Join(target, "user-note"), []byte("preserve\n"))
	before := snapshot(t, target)
	restore := denyDirectoryCreation(t, target)
	report, err := service.InstallSelected(context.Background(), l.Options{Scope: "project"}, []string{"codex"})
	var incomplete *r.Incomplete
	if !errors.As(err, &incomplete) || report.Status != "conflicts" || len(report.Errors) != 1 || len(report.Conflicts) != 0 {
		t.Fatalf("canonical nonempty errors treated as transport success: %+v %v", report, err)
	}
	equalReports(t, report, oracle(t, service, "codex", "project"))
	restore()
	if !reflect.DeepEqual(before, snapshot(t, target)) {
		t.Fatal("failed staging changed existing user bytes")
	}
	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 1 || entries[0].Name() != "user-note" {
		t.Fatal("failed stage leaked artifacts", entries, err)
	}
}
